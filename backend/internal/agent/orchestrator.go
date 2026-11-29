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
// Document Vault and official scheme RAG chunks.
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

	targetHint := rag.DetectExplicitSchemeSlug(req.Transcript)
	if targetHint == "" {
		targetHint = conv.ActiveSchemeSlug
	}

	chunks, err := o.retriever.RetrieveContext(ctx, &citizenSummary.Citizen, req.Transcript, targetHint, 8)
	if err != nil {
		return nil, fmt.Errorf("rag retrieval: %w", err)
	}

	allSchemes, err := o.store.ListSchemes(ctx, "", "", "")
	if err != nil {
		return nil, fmt.Errorf("list candidate schemes: %w", err)
	}

	promptIn := gemini.AgentPromptInput{
		Transcript:       req.Transcript,
		Language:         req.Language,
		ActiveSchemeSlug: conv.ActiveSchemeSlug,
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
		CandidateSchemes: allSchemes,
		History:          history,
	}

	decision, err := o.ai.RunAgentTurn(ctx, promptIn)
	if err != nil {
		return nil, fmt.Errorf("agent turn: %w", err)
	}

	// Merge extracted answers & active scheme into conversation state.
	for k, v := range decision.ExtractedAnswers {
		conv.CollectedAnswers[k] = v
	}
	if decision.TargetSchemeSlug != "" {
		conv.ActiveSchemeSlug = decision.TargetSchemeSlug
	}

	// Re-evaluate follow-up questions / autofill readiness after answer extraction.
	if conv.ActiveSchemeSlug != "" && (decision.Intent == "APPLY_SCHEME" || decision.Intent == "FOLLOWUP_ANSWER" || decision.ShouldAutofill) {
		// In live LLM mode, ensure should_autofill triggers if no follow-up questions remain.
		if len(decision.FollowUpQuestions) == 0 {
			decision.ShouldAutofill = true
		}
	}

	var draft *models.Application
	if (decision.ShouldAutofill || decision.ShouldSubmit) && conv.ActiveSchemeSlug != "" {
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
				decision.SpeechText = decision.ReplyHi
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
		Transcript:        decision.ReplyHi,
		Language:          req.Language,
		RetrievedChunkIDs: chunkIDs,
		StructuredOutput: map[string]any{
			"intent":           decision.Intent,
			"target_scheme":    decision.TargetSchemeSlug,
			"should_autofill":  decision.ShouldAutofill,
			"follow_ups_count": len(decision.FollowUpQuestions),
		},
	})

	// Build actionable MissingDocumentPrompts whenever required docs for a matched scheme are absent from Vault.
	missingPrompts := buildMissingDocumentPrompts(langSpec.Code, decision.MatchedSchemes, allSchemes)
	replyLoc := strings.TrimSpace(decision.ReplyLocalized)
	if replyLoc == "" {
		if langSpec.Code == "en-IN" {
			replyLoc = decision.ReplyEn
		} else {
			replyLoc = decision.ReplyHi
		}
	}

	return &models.VoiceTurnResponse{
		ConversationID:         conv.ID,
		Language:               langSpec.Code,
		LanguageLabel:          langSpec.NativeName,
		Intent:                 decision.Intent,
		ReplyLocalized:         replyLoc,
		ReplyHi:                decision.ReplyHi,
		ReplyEn:                decision.ReplyEn,
		SpeechText:             decision.SpeechText,
		MatchedSchemes:         decision.MatchedSchemes,
		FollowUpQuestions:      decision.FollowUpQuestions,
		MissingDocumentPrompts: missingPrompts,
		ApplicationDraft:       draft,
	}, nil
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
