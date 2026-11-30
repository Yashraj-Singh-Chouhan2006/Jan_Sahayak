package agent

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/gemini"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/i18n"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/rag"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
)

// Orchestrator coordinates RAG retrieval, Vault inspection, Gemini reasoning,
// and autonomous form autofill for conversational voice turns.
type Orchestrator struct {
	store     store.Store
	ai        gemini.AIClient
	retriever *rag.Retriever
}

// NewOrchestrator builds an Orchestrator with required dependencies.
func NewOrchestrator(st store.Store, ai gemini.AIClient, retriever *rag.Retriever) *Orchestrator {
	return &Orchestrator{
		store:     st,
		ai:        ai,
		retriever: retriever,
	}
}

// HandleVoiceTurn processes a citizen or operator voice command against their pre-uploaded
// Document Vault and the official MyScheme RAG corpus.
func (o *Orchestrator) HandleVoiceTurn(ctx context.Context, claims models.UserClaims, req models.VoiceTurnRequest) (*models.VoiceTurnResponse, error) {
	if strings.TrimSpace(req.CitizenID) == "" {
		return nil, fmt.Errorf("citizen_id is required")
	}
	if strings.TrimSpace(req.Transcript) == "" {
		return nil, fmt.Errorf("transcript is required")
	}
	if req.Language == "" {
		req.Language = "hi-IN"
	}
	langSpec := i18n.NormalizeLanguage(req.Language)
	req.Language = langSpec.Code

	citizenSummary, err := o.store.GetCitizen(ctx, claims, req.CitizenID)
	if err != nil {
		return nil, err
	}
	docs, err := o.store.ListDocumentsByCitizen(ctx, claims, req.CitizenID)
	if err != nil {
		return nil, err
	}

	var conv *models.Conversation
	if req.ConversationID != "" {
		conv, err = o.store.GetConversation(ctx, claims, req.ConversationID)
		if err != nil {
			return nil, err
		}
	} else {
		conv = &models.Conversation{
			CitizenID:         citizenSummary.ID,
			InitiatedByUserID: claims.UserID,
			CollectedAnswers:  map[string]any{},
			Status:            "active",
		}
		if err := o.store.CreateConversation(ctx, conv); err != nil {
			return nil, fmt.Errorf("create conversation: %w", err)
		}
	}

	for k, v := range req.Answers {
		conv.CollectedAnswers[k] = v
	}

	history, err := o.store.ListTurns(ctx, conv.ID, 8)
	if err != nil {
		return nil, fmt.Errorf("list turns: %w", err)
	}

	// Only lock RAG retrieval to the previous ActiveSchemeSlug when the user's message
	// is genuinely continuing that active workflow (e.g. "No", "Yes", "submit", "I uploaded...").
	// Any new question searches freely across all 2,066+ MyScheme records!
	explicitSlug := rag.DetectExplicitSchemeSlug(req.Transcript)
	continuing := conv.ActiveSchemeSlug != "" && explicitSlug == "" && isLikelyContinuation(req.Transcript)
	targetHint := explicitSlug
	activeSchemeForPrompt := ""
	if targetHint == "" && continuing && conv.ActiveSchemeSlug != "" {
		targetHint = conv.ActiveSchemeSlug
		activeSchemeForPrompt = conv.ActiveSchemeSlug
	} else if explicitSlug != "" {
		activeSchemeForPrompt = explicitSlug
	}

	chunks, err := o.retriever.RetrieveContext(ctx, &citizenSummary.Citizen, req.Transcript, targetHint, 8)
	if err != nil {
		return nil, fmt.Errorf("rag retrieval: %w", err)
	}

	candidateSchemes := o.collectCandidateSchemes(ctx, chunks, activeSchemeForPrompt)

	promptIn := gemini.AgentPromptInput{
		Transcript:       req.Transcript,
		Language:         req.Language,
		ActiveSchemeSlug: activeSchemeForPrompt,
		IsContinuation:   continuing,
		Vault: gemini.VaultSnapshot{
			CitizenID:          citizenSummary.ID,
			FullName:           citizenSummary.FullName,
			StateCode:          citizenSummary.StateCode,
			District:           citizenSummary.District,
			UploadedDocTypes:   citizenSummary.UploadedDocTypes,
			ProfileData:        citizenSummary.ProfileData,
			ValidationWarnings: citizenSummary.ValidationWarnings,
		},
		CollectedAnswers: conv.CollectedAnswers,
		ExplicitAnswers:  req.Answers,
		RetrievedChunks:  chunks,
		CandidateSchemes: candidateSchemes,
		History:          history,
	}

	decision, err := o.ai.RunAgentTurn(ctx, promptIn)
	if err != nil {
		return nil, fmt.Errorf("agent turn: %w", err)
	}

	for k, v := range decision.ExtractedAnswers {
		conv.CollectedAnswers[k] = v
	}
	if decision.Intent == "OUT_OF_SCOPE" {
		// Clear sticky active scheme when user asks an unrelated out-of-bounds question.
		conv.ActiveSchemeSlug = ""
	} else if decision.TargetSchemeSlug != "" {
		conv.ActiveSchemeSlug = decision.TargetSchemeSlug
	}

	var draft *models.Application
	if decision.Intent != "OUT_OF_SCOPE" && (decision.ShouldAutofill || decision.ShouldSubmit) && conv.ActiveSchemeSlug != "" {
		scheme, err := o.store.GetSchemeBySlug(ctx, conv.ActiveSchemeSlug)
		if err == nil {
			existingApps, _ := o.store.ListApplications(ctx, claims, citizenSummary.ID, "")
			var existingDraft *models.Application
			for i := range existingApps {
				if existingApps[i].SchemeSlug == scheme.Slug && existingApps[i].Status != "submitted" {
					existingDraft = &existingApps[i]
					break
				}
			}

			draft = BuildApplicationDraft(&citizenSummary.Citizen, docs, scheme, conv, nil, claims.UserID, existingDraft)
			if existingDraft != nil {
				_ = o.store.UpdateApplication(ctx, draft)
			} else {
				_ = o.store.CreateApplication(ctx, draft)
			}

			if decision.ShouldSubmit && draft.Status == "ready" && draft.RiskLevel != "HIGH" {
				now := time.Now().UTC()
				draft.Status = "submitted"
				draft.SubmittedAt = &now
				draft.TrackingRef = GenerateTrackingRef(scheme.Slug, draft.ID)
				_ = o.store.UpdateApplication(ctx, draft)
				conv.Status = "completed"
				decision.ReplyHi = fmt.Sprintf("बधाई हो %s जी! आपका %s आवेदन सफलतापूर्वक सबमिट हो गया है। ट्रैकिंग नंबर: %s", citizenSummary.FullName, scheme.NameHi, draft.TrackingRef)
				decision.ReplyEn = fmt.Sprintf("Submitted! Your %s application was submitted cleanly. Tracking Reference: %s", scheme.NameEn, draft.TrackingRef)
				decision.ReplyLocalized = i18n.LocalizeGeneralReply(langSpec.Code, decision.ReplyHi, decision.ReplyEn)
				decision.SpeechText = decision.ReplyLocalized
			}
		}
	}

	_ = o.store.UpdateConversation(ctx, conv)

	chunkIDs := make([]string, 0, len(chunks))
	for _, c := range chunks {
		if c.ID != "" {
			chunkIDs = append(chunkIDs, c.ID)
		}
	}

	_ = o.store.AppendTurn(ctx, &models.ConversationTurn{
		ConversationID: conv.ID,
		Role:           "user",
		Transcript:     req.Transcript,
		Language:       req.Language,
	})
	_ = o.store.AppendTurn(ctx, &models.ConversationTurn{
		ConversationID:    conv.ID,
		Role:              "assistant",
		Transcript:        decision.ReplyLocalized,
		Language:          req.Language,
		RetrievedChunkIDs: chunkIDs,
		StructuredOutput: map[string]any{
			"intent":           decision.Intent,
			"target_scheme":    decision.TargetSchemeSlug,
			"should_autofill":  decision.ShouldAutofill,
			"follow_ups_count": len(decision.FollowUpQuestions),
		},
	})

	missingPrompts := buildMissingDocumentPrompts(langSpec.Code, decision.MatchedSchemes, candidateSchemes)
	replyLoc := strings.TrimSpace(decision.ReplyLocalized)
	if replyLoc == "" {
		if langSpec.Code == "en-IN" {
			replyLoc = decision.ReplyEn
		} else {
			replyLoc = decision.ReplyHi
		}
	}
	rawSpeech := strings.TrimSpace(decision.SpeechText)
	if rawSpeech == "" {
		rawSpeech = replyLoc
	}
	cleanSpeech := i18n.BuildCleanSpeechText(langSpec.Code, rawSpeech)

	return &models.VoiceTurnResponse{
		ConversationID:         conv.ID,
		Language:               langSpec.Code,
		LanguageLabel:          langSpec.NativeName,
		Intent:                 decision.Intent,
		ReplyLocalized:         replyLoc,
		ReplyHi:                decision.ReplyHi,
		ReplyEn:                decision.ReplyEn,
		SpeechText:             cleanSpeech,
		MatchedSchemes:         decision.MatchedSchemes,
		FollowUpQuestions:      decision.FollowUpQuestions,
		MissingDocumentPrompts: missingPrompts,
		ApplicationDraft:       draft,
	}, nil
}

func (o *Orchestrator) collectCandidateSchemes(ctx context.Context, chunks []models.SchemeChunk, prioritySlug string) []models.Scheme {
	seen := make(map[string]bool)
	var out []models.Scheme

	addSlug := func(slug string) {
		if slug == "" || seen[slug] {
			return
		}
		if sc, err := o.store.GetSchemeBySlug(ctx, slug); err == nil {
			seen[slug] = true
			out = append(out, *sc)
		}
	}

	addSlug(prioritySlug)
	for _, ch := range chunks {
		addSlug(ch.SchemeSlug)
		if len(out) >= 6 {
			break
		}
	}
	return out
}

func isLikelyContinuation(transcript string) bool {
	low := strings.ToLower(strings.TrimSpace(transcript))
	words := strings.Fields(low)

	newTopicMarkers := []string{
		"?", "weather", "cricket", "joke", "what", "who", "how", "why", "which",
		"scholarship", "स्कॉलरशिप", "छात्रवृत्ति", "obc", "ओबीसी", "pension", "पेंशन",
		"mudra", "ladli", "ayushman", "awas", "kisan", "matsya", "sukanya", "vishwakarma",
		"क्या", "कौन", "कैसे", "मौसम",
	}
	for _, nt := range newTopicMarkers {
		if strings.Contains(low, nt) || strings.Contains(transcript, nt) {
			return false
		}
	}

	continuationMarkers := []string{
		"haan", "han", "yes", "nahi", "nahin", "no", "हाँ", "हां", "नहीं", "ना",
		"married", "widow", "widowed", "divorced", "विवाहित", "विधवा",
		"submit", "सबमिट", "confirm", "jama", "uploaded", "upload kar diya", "apply now",
		"tailor", "silai", "shop", "dukan", "kutcha", "कच्चा",
	}
	if len(words) <= 9 {
		for _, m := range continuationMarkers {
			if strings.Contains(low, m) || strings.Contains(transcript, m) {
				return true
			}
		}
	}
	return false
}

func buildMissingDocumentPrompts(langCode string, matched []models.MatchedSchemeResult, schemes []models.Scheme) []models.MissingDocumentPrompt {
	seen := make(map[string]bool)
	schemeNames := make(map[string]string, len(schemes))
	for _, s := range schemes {
		schemeNames[s.Slug] = s.NameEn
	}

	var prompts []models.MissingDocumentPrompt
	for _, ms := range matched {
		sName := schemeNames[ms.Slug]
		if sName == "" {
			sName = ms.NameEn
		}
		for _, docType := range ms.MissingDocs {
			if seen[docType] {
				continue
			}
			seen[docType] = true
			lblEn := i18n.DocLabelLocalized("en-IN", docType)
			lblHi := i18n.DocLabelLocalized("hi-IN", docType)
			lblLoc := i18n.DocLabelLocalized(langCode, docType)
			reasonEn := fmt.Sprintf("Required to complete %s application.", sName)
			reasonLoc := reasonEn
			if langCode == "hi-IN" {
				reasonLoc = fmt.Sprintf("%s आवेदन पूरा करने के लिए आवश्यक।", ms.NameHi)
			}
			prompts = append(prompts, models.MissingDocumentPrompt{
				DocType:         docType,
				LabelEn:         lblEn,
				LabelHi:         lblHi,
				LabelLocalized:  lblLoc,
				SchemeSlug:      ms.Slug,
				Required:        true,
				ReasonEn:        reasonEn,
				ReasonLocalized: reasonLoc,
			})
		}
	}
	if prompts == nil {
		prompts = []models.MissingDocumentPrompt{}
	}
	return prompts
}

// GenerateTrackingRef builds a deterministic-looking official portal tracking ID for MVP submissions.
func GenerateTrackingRef(schemeSlug, appID string) string {
	shortScheme := strings.ToUpper(strings.ReplaceAll(schemeSlug, "-", ""))
	if len(shortScheme) > 7 {
		shortScheme = shortScheme[:7]
	}
	suffix := strings.ToUpper(strings.ReplaceAll(appID, "-", ""))
	if len(suffix) > 6 {
		suffix = suffix[:6]
	}
	return fmt.Sprintf("JS-%s-2026-%s", shortScheme, suffix)
}
