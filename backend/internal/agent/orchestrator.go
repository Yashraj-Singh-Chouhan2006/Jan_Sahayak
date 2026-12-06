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

	if conv.CollectedAnswers == nil {
		conv.CollectedAnswers = map[string]any{}
	}
	for k, v := range req.Answers {
		conv.CollectedAnswers[k] = v
	}

	langStr := strings.TrimSpace(req.Language)
	if langStr == "" {
		if prevLang, ok := conv.CollectedAnswers[lastLanguageKey].(string); ok && prevLang != "" {
			langStr = prevLang
		}
		if detected := i18n.DetectScriptLanguage(req.Transcript); detected != "" && (langStr == "" || detected != "en-IN") {
			langStr = detected
		}
	} else if detected := i18n.DetectScriptLanguage(req.Transcript); detected != "" && detected != "en-IN" && detected != "hi-IN" {
		// Auto-adapt if citizen switches natively into a distinct regional script (Marathi/Tamil/Bengali/etc.)
		langStr = detected
	}
	if langStr == "" {
		langStr = "hi-IN"
	}
	langSpec := i18n.NormalizeLanguage(langStr)
	req.Language = langSpec.Code
	conv.CollectedAnswers[lastLanguageKey] = langSpec.Code

	history, err := o.store.ListTurns(ctx, claims, conv.ID, 12)
	if err != nil {
		return nil, fmt.Errorf("list turns: %w", err)
	}

	topic := ResolveTopicContext(req.Transcript, conv.ActiveSchemeSlug, conv.CollectedAnswers)
	// Multi-topic memory isolation: when switching topics or starting a new broad category,
	// archive the previous topic's problem/intake/recommendations into _topic_memories and reset active slots
	// so old context (e.g. Kisan) never pollutes a new topic (e.g. Education).
	if topic.TopicSwitched || topic.IsBroadDiscovery || topic.IsOutOfScope {
		archiveAndResetTopicMemory(conv.CollectedAnswers, topic.PreviousSlug)
	}
	filteredHistory := IsolateConversationHistory(history, topic)

	activeSchemeForPrompt := topic.ActiveSchemeSlug
	targetSlugs := topic.TargetSlugs

	var chunks []models.SchemeChunk
	if !topic.IsOutOfScope {
		retrievalQuery := req.Transcript
		retrievalLimit := 10
		if len(targetSlugs) == 0 && !topic.TopicSwitched && !topic.IsBroadDiscovery {
			if probCtx, ok := conv.CollectedAnswers["_problem_context"].(string); ok && strings.TrimSpace(probCtx) != "" {
				retrievalQuery = strings.TrimSpace(probCtx + " " + req.Transcript)
				retrievalLimit = 16
			}
		}
		chunks, err = o.retriever.RetrieveContextMulti(ctx, &citizenSummary.Citizen, retrievalQuery, targetSlugs, retrievalLimit)
		if err != nil {
			return nil, fmt.Errorf("rag retrieval: %w", err)
		}
	}

	candidateSchemes := o.collectCandidateSchemesMulti(ctx, chunks, targetSlugs)

	promptIn := gemini.AgentPromptInput{
		Transcript:         req.Transcript,
		Language:           req.Language,
		ActiveSchemeSlug:   activeSchemeForPrompt,
		TargetSchemeSlugs:  targetSlugs,
		PreviousSchemeSlug: topic.PreviousSlug,
		IsContinuation:     topic.IsContinuation,
		IsComparison:       topic.IsComparison,
		IsBroadDiscovery:   topic.IsBroadDiscovery,
		TopicSwitched:      topic.TopicSwitched,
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
		History:          filteredHistory,
	}

	decision, err := o.ai.RunAgentTurn(ctx, promptIn)
	if err != nil {
		return nil, fmt.Errorf("agent turn: %w", err)
	}
	verifyAndGroundDecision(decision, chunks, candidateSchemes, activeSchemeForPrompt)

	for k, v := range decision.ExtractedAnswers {
		conv.CollectedAnswers[k] = v
	}
	if len(decision.MatchedSchemes) > 0 {
		recSlugs := make([]string, 0, len(decision.MatchedSchemes))
		for _, ms := range decision.MatchedSchemes {
			if ms.Slug != "" {
				recSlugs = append(recSlugs, ms.Slug)
			}
		}
		RecordRecommendedSchemes(conv.CollectedAnswers, recSlugs)
	}
	if decision.Intent == "OUT_OF_SCOPE" || topic.IsOutOfScope {
		// Clear sticky active scheme when user asks an unrelated out-of-bounds question.
		conv.ActiveSchemeSlug = ""
	} else if topic.IsBroadDiscovery && decision.TargetSchemeSlug == "" {
		// Ambiguous category search leaves single-scheme lock cleared until citizen clarifies.
		conv.ActiveSchemeSlug = ""
	} else if decision.TargetSchemeSlug != "" {
		conv.ActiveSchemeSlug = decision.TargetSchemeSlug
		RecordSchemeHistory(conv.CollectedAnswers, decision.TargetSchemeSlug)
		for _, extra := range targetSlugs {
			if extra != "" && extra != decision.TargetSchemeSlug {
				RecordSchemeHistory(conv.CollectedAnswers, extra)
			}
		}
	} else if topic.TopicSwitched {
		conv.ActiveSchemeSlug = activeSchemeForPrompt
		RecordSchemeHistory(conv.CollectedAnswers, activeSchemeForPrompt)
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

func (o *Orchestrator) collectCandidateSchemesMulti(ctx context.Context, chunks []models.SchemeChunk, prioritySlugs []string) []models.Scheme {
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

	for _, ps := range prioritySlugs {
		addSlug(ps)
	}
	for _, ch := range chunks {
		addSlug(ch.SchemeSlug)
		if len(out) >= 12 {
			break
		}
	}
	return out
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
			reasonHi := fmt.Sprintf("%s आवेदन पूरा करने के लिए आवश्यक।", ms.NameHi)
			reasonLoc := i18n.LocalizeGeneralReply(langCode, reasonHi, reasonEn)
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

func archiveAndResetTopicMemory(collected map[string]any, prevSlug string) {
	if collected == nil {
		return
	}
	memMap, _ := collected["_topic_memories"].(map[string]any)
	if memMap == nil {
		memMap = map[string]any{}
	}
	key := prevSlug
	if key == "" {
		key = "general"
	}
	snapshot := map[string]any{}
	for _, k := range []string{"_problem_context", "_intake_asked", "_intake_answered", "_recommended_schemes"} {
		if v, ok := collected[k]; ok {
			snapshot[k] = v
			delete(collected, k)
		}
	}
	if len(snapshot) > 0 {
		memMap[key] = snapshot
		collected["_topic_memories"] = memMap
	}
}
