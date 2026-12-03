package agent

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/gemini"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/i18n"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/ocr"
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
	// Deterministically mask any 12-digit Aadhaar spoken or typed in transcript before RAG, LLM, or persistence.
	req.Transcript = ocr.MaskAadhaarString(req.Transcript)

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
		if conv.CitizenID != citizenSummary.ID {
			return nil, store.ErrForbidden
		}
	} else {
		conv = &models.Conversation{
			CitizenID:         citizenSummary.ID,
			InitiatedByUserID: claims.UserID,
			CollectedAnswers:  map[string]any{},
			Status:            "active",
		}
		if err := o.store.CreateConversation(ctx, claims, conv); err != nil {
			return nil, fmt.Errorf("create conversation: %w", err)
		}
	}

	for k, v := range req.Answers {
		conv.CollectedAnswers[k] = v
	}

	history, err := o.store.ListTurns(ctx, claims, conv.ID, 12)
	if err != nil {
		return nil, fmt.Errorf("list turns: %w", err)
	}

	// Only lock RAG retrieval to the previous ActiveSchemeSlug when the user's message
	// is genuinely continuing that active workflow (e.g. "No", "Yes", "submit", "I uploaded...").
	// Any new question searches freely across all 2,066+ MyScheme records!
	explicitSlug := rag.DetectExplicitSchemeSlug(req.Transcript)
	continuing := conv.ActiveSchemeSlug != "" && explicitSlug == "" && !isExplicitNewDomainOrOffTopic(req.Transcript)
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
	verifyAndGroundDecision(decision, chunks, candidateSchemes, activeSchemeForPrompt)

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
			var persistErr error
			if existingDraft != nil {
				persistErr = o.store.UpdateApplication(ctx, claims, draft)
			} else {
				persistErr = o.store.CreateApplication(ctx, claims, draft)
			}
			if persistErr != nil {
				return nil, fmt.Errorf("persist application draft: %w", persistErr)
			}

			// Voice submission strictly enforces LOW risk (MEDIUM/HIGH require explicit UI review) and citizen consent,
			// and always marks the output as a local packet — never claiming official portal filing.
			if decision.ShouldSubmit && draft.Status == "ready" && draft.RiskLevel == "LOW" && citizenSummary.ConsentGiven {
				now := time.Now().UTC()
				draft.Status = "submitted"
				draft.SubmissionMode = "local_packet_prepared"
				draft.Disclaimer = "Locally prepared application packet ONLY — NOT submitted to any official government portal. File on the scheme's official portal using this verified PDF packet and reference ID."
				draft.SubmittedAt = &now
				draft.TrackingRef = GenerateTrackingRef(scheme.Slug, draft.ID)
				if err := o.store.UpdateApplication(ctx, claims, draft); err != nil {
					return nil, fmt.Errorf("finalize local packet: %w", err)
				}
				conv.Status = "completed"
				decision.ReplyHi = fmt.Sprintf("%s जी, आपका %s स्थानीय आवेदन पैकेट तैयार है (रेफ़रंस: %s)। यह आधिकारिक पोर्टल पर स्वतः सबमिट नहीं हुआ है — कृपया PDF डाउनलोड कर आधिकारिक पोर्टल पर जमा करें।", citizenSummary.FullName, scheme.NameHi, draft.TrackingRef)
				decision.ReplyEn = fmt.Sprintf("Application packet prepared locally for %s (Ref: %s). NOTE: It has NOT been submitted to an official government portal — download the PDF and file it on the official portal.", scheme.NameEn, draft.TrackingRef)
				decision.ReplyLocalized = i18n.LocalizeGeneralReply(langSpec.Code, decision.ReplyHi, decision.ReplyEn)
				decision.SpeechText = decision.ReplyLocalized
			} else if decision.ShouldSubmit && (draft.RiskLevel != "LOW" || !citizenSummary.ConsentGiven) {
				decision.ReplyHi = fmt.Sprintf("%s जी, पैकेट तैयार करने से पहले कृपया आवेदन प्रिव्यू में दी गई चेतावनी/सहमति की जांच करें (जोखिम स्तर: %s)।", citizenSummary.FullName, draft.RiskLevel)
				decision.ReplyEn = fmt.Sprintf("Before preparing your packet for %s, please review and acknowledge warnings/consent in the Application Preview (Risk level: %s).", scheme.NameEn, draft.RiskLevel)
				decision.ReplyLocalized = i18n.LocalizeGeneralReply(langSpec.Code, decision.ReplyHi, decision.ReplyEn)
				decision.SpeechText = decision.ReplyLocalized
			}
		}
	}

	if err := o.store.UpdateConversation(ctx, claims, conv); err != nil {
		log.Printf("WARN update conversation failed (conv=%s): %v", conv.ID, err)
	}

	chunkIDs := make([]string, 0, len(chunks))
	for _, c := range chunks {
		if c.ID != "" {
			chunkIDs = append(chunkIDs, c.ID)
		}
	}

	if err := o.store.AppendTurn(ctx, claims, &models.ConversationTurn{
		ConversationID: conv.ID,
		Role:           "user",
		Transcript:     req.Transcript,
		Language:       req.Language,
	}); err != nil {
		log.Printf("WARN append user turn failed (conv=%s): %v", conv.ID, err)
	}
	if err := o.store.AppendTurn(ctx, claims, &models.ConversationTurn{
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
	}); err != nil {
		log.Printf("WARN append assistant turn failed (conv=%s): %v", conv.ID, err)
	}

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

// isExplicitNewDomainOrOffTopic distinguishes a genuine topic/domain switch or out-of-bounds
// chit-chat from natural nuanced follow-up replies, uncertainties, or clarifications (of any length).
func isExplicitNewDomainOrOffTopic(transcript string) bool {
	low := strings.ToLower(strings.TrimSpace(transcript))

	offTopicMarkers := []string{
		"weather", "temperature", "rain", "mausam", "मौसम", "cricket", "football", "ipl",
		"virat kohli", "joke", "poem", "movie", "song", "recipe", "biryani", "bitcoin",
		"stock price", "khana kya", "खाना क्या", "धूप कैसी",
	}
	for _, ot := range offTopicMarkers {
		if strings.Contains(low, ot) || strings.Contains(transcript, ot) {
			return true
		}
	}

	explicitSwitchMarkers := []string{
		"other scheme", "different scheme", "instead", "skip this", "forgot to ask",
		"scholarship", "स्कॉलरशिप", "छात्रवृत्ति", "pension", "पेंशन",
		"matsya", "sukanya", "vishwakarma", "ujjwala",
	}
	for _, sw := range explicitSwitchMarkers {
		if strings.Contains(low, sw) || strings.Contains(transcript, sw) {
			return true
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

// verifyAndGroundDecision strips fabricated scheme slugs or non-existent chunk citations
// emitted by generative models and restores grounded retrieved chunks where needed.
func verifyAndGroundDecision(decision *gemini.AgentLLMOutput, chunks []models.SchemeChunk, candidates []models.Scheme, fallbackSlug string) {
	if decision == nil {
		return
	}
	validSlugs := make(map[string]bool, len(candidates)+len(chunks)+1)
	if fallbackSlug != "" {
		validSlugs[fallbackSlug] = true
	}
	for _, sc := range candidates {
		if sc.Slug != "" {
			validSlugs[sc.Slug] = true
		}
	}
	chunkByID := make(map[string]models.SchemeChunk, len(chunks))
	chunksBySlug := make(map[string][]models.SchemeChunk)
	for _, ch := range chunks {
		if ch.SchemeSlug != "" {
			validSlugs[ch.SchemeSlug] = true
			chunksBySlug[ch.SchemeSlug] = append(chunksBySlug[ch.SchemeSlug], ch)
		}
		if ch.ID != "" {
			chunkByID[ch.ID] = ch
		}
	}

	if decision.Intent == "OUT_OF_SCOPE" {
		decision.TargetSchemeSlug = ""
		decision.MatchedSchemes = []models.MatchedSchemeResult{}
		return
	}

	if decision.TargetSchemeSlug != "" && !validSlugs[decision.TargetSchemeSlug] {
		if fallbackSlug != "" {
			decision.TargetSchemeSlug = fallbackSlug
		} else if len(chunks) > 0 {
			decision.TargetSchemeSlug = chunks[0].SchemeSlug
		} else {
			decision.TargetSchemeSlug = ""
		}
	}

	verifiedMatched := make([]models.MatchedSchemeResult, 0, len(decision.MatchedSchemes))
	for _, ms := range decision.MatchedSchemes {
		if !validSlugs[ms.Slug] {
			continue
		}
		var verifiedCitations []models.Citation
		seenCite := make(map[string]bool)
		for _, c := range ms.Citations {
			real, ok := chunkByID[c.ChunkID]
			if !ok || seenCite[real.ID] {
				continue
			}
			seenCite[real.ID] = true
			snip := real.Content
			if len(snip) > 220 {
				snip = snip[:220] + "..."
			}
			verifiedCitations = append(verifiedCitations, models.Citation{
				ChunkID:    real.ID,
				SchemeSlug: real.SchemeSlug,
				Section:    real.SectionTitle,
				Snippet:    snip,
				Similarity: real.Similarity,
			})
		}
		if len(verifiedCitations) == 0 {
			for _, ch := range chunksBySlug[ms.Slug] {
				snip := ch.Content
				if len(snip) > 220 {
					snip = snip[:220] + "..."
				}
				verifiedCitations = append(verifiedCitations, models.Citation{
					ChunkID:    ch.ID,
					SchemeSlug: ch.SchemeSlug,
					Section:    ch.SectionTitle,
					Snippet:    snip,
					Similarity: ch.Similarity,
				})
				if len(verifiedCitations) >= 3 {
					break
				}
			}
		}
		ms.Citations = verifiedCitations
		verifiedMatched = append(verifiedMatched, ms)
	}
	decision.MatchedSchemes = verifiedMatched
}
