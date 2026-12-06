package agent

import (
	"fmt"
	"strings"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/rag"
)

const (
	recentSchemesKey      = "_recent_schemes"
	lastLanguageKey       = "_last_language"
	recommendedSchemesKey = "_recommended_schemes"
)

// TopicResolution captures how a user utterance resolves conversational scheme context.
type TopicResolution struct {
	TargetSlugs       []string
	ActiveSchemeSlug  string
	PreviousSlug      string
	IsContinuation    bool
	TopicSwitched     bool
	IsComparison      bool
	IsBroadDiscovery  bool
	IsOutOfScope      bool
	ReturningToRecent bool
}

// ResolveTopicContext determines active/target schemes from the current turn, conversation history,
// explicit scheme mentions, comparison cues, topic return cues, broad ambiguous queries, and off-topic resets.
// Rule: Explicit scheme mentions, broad category requests, comparisons, and off-topic resets ALWAYS override stale history.
func ResolveTopicContext(transcript, currentActive string, collected map[string]any) TopicResolution {
	res := TopicResolution{
		PreviousSlug: getPreviousScheme(currentActive, collected),
	}

	if isExplicitOffTopic(transcript) && len(rag.DetectExplicitSchemeSlugs(transcript)) == 0 {
		res.IsOutOfScope = true
		res.TopicSwitched = currentActive != ""
		return res
	}

	explicitSlugs := rag.DetectExplicitSchemeSlugs(transcript)
	if len(explicitSlugs) == 0 && currentActive == "" {
		if selected := ResolveRecommendedSelection(transcript, collected); selected != "" {
			explicitSlugs = []string{selected}
		}
	}
	isCompare := isComparisonRequest(transcript, len(explicitSlugs))
	isReturn := isReturnToEarlierRequest(transcript)
	isBroad := len(explicitSlugs) == 0 && !isCompare && isBroadAmbiguousCategoryQuery(transcript)

	// 1. Explicit comparison (2+ named schemes OR "compare both/these/them" with prior scheme)
	if isCompare {
		res.IsComparison = true
		if len(explicitSlugs) >= 2 {
			res.TargetSlugs = explicitSlugs[:2]
			res.ActiveSchemeSlug = explicitSlugs[0]
			res.PreviousSlug = explicitSlugs[1]
			res.TopicSwitched = currentActive != "" && explicitSlugs[0] != currentActive
			return res
		}
		if len(explicitSlugs) == 1 && currentActive != "" && explicitSlugs[0] != currentActive {
			res.TargetSlugs = []string{currentActive, explicitSlugs[0]}
			res.ActiveSchemeSlug = explicitSlugs[0]
			res.PreviousSlug = currentActive
			res.TopicSwitched = true
			return res
		}
		if currentActive != "" && res.PreviousSlug != "" && res.PreviousSlug != currentActive {
			res.TargetSlugs = []string{currentActive, res.PreviousSlug}
			res.ActiveSchemeSlug = currentActive
			return res
		}
	}

	// 2. Explicit return to an earlier scheme ("return to previous", "go back to PM-KISAN")
	if isReturn {
		if len(explicitSlugs) >= 1 {
			res.TargetSlugs = []string{explicitSlugs[0]}
			res.ActiveSchemeSlug = explicitSlugs[0]
			res.TopicSwitched = currentActive != "" && explicitSlugs[0] != currentActive
			res.ReturningToRecent = true
			return res
		}
		if res.PreviousSlug != "" && res.PreviousSlug != currentActive {
			res.TargetSlugs = []string{res.PreviousSlug}
			res.ActiveSchemeSlug = res.PreviousSlug
			res.TopicSwitched = true
			res.ReturningToRecent = true
			return res
		}
	}

	// 3. Explicit new scheme mentioned (single scheme takes priority over active context)
	if len(explicitSlugs) >= 1 {
		primary := explicitSlugs[0]
		res.TargetSlugs = []string{primary}
		res.ActiveSchemeSlug = primary
		if currentActive != "" && primary != currentActive {
			res.TopicSwitched = true
			res.PreviousSlug = currentActive
		} else if currentActive == primary && isFollowUpContinuation(transcript) {
			res.IsContinuation = true
		}
		return res
	}

	// 4. Broad ambiguous category discovery (e.g., "Tell me about farmer schemes", "Show pension schemes")
	if isBroad {
		res.IsBroadDiscovery = true
		res.TopicSwitched = currentActive != ""
		res.TargetSlugs = nil // Retrieve freely across all matching category schemes
		return res
	}

	// 5. Genuine follow-up continuation ("Who is eligible?", "What documents are required?", "No govt employee", "submit")
	if currentActive != "" && (isFollowUpContinuation(transcript) || isShortContextualReply(transcript)) {
		res.IsContinuation = true
		res.ActiveSchemeSlug = currentActive
		res.TargetSlugs = []string{currentActive}
		return res
	}

	// 6. Open search when active scheme is empty or user asks a brand new descriptive question
	if currentActive != "" && isImplicitNewTopicPivot(transcript) {
		res.TopicSwitched = true
		res.TargetSlugs = nil
		return res
	}

	if currentActive != "" {
		res.IsContinuation = true
		res.ActiveSchemeSlug = currentActive
		res.TargetSlugs = []string{currentActive}
	}
	return res
}

// RecordSchemeHistory updates the deduplicated MRU scheme stack inside conv.CollectedAnswers.
func RecordSchemeHistory(collected map[string]any, activeSlug string) {
	if collected == nil || activeSlug == "" {
		return
	}
	hist := getRecentSchemeStack(collected)
	updated := make([]string, 0, 5)
	updated = append(updated, activeSlug)
	for _, s := range hist {
		if s != "" && s != activeSlug {
			updated = append(updated, s)
			if len(updated) >= 5 {
				break
			}
		}
	}
	collected[recentSchemesKey] = updated
}

// RecordRecommendedSchemes stores the ordered list of scheme slugs recommended to the citizen
// so ordinal replies ("1", "pehli wali", "second") can resolve to the chosen scheme.
func RecordRecommendedSchemes(collected map[string]any, slugs []string) {
	if collected == nil || len(slugs) == 0 {
		return
	}
	clean := make([]string, 0, len(slugs))
	seen := make(map[string]bool, len(slugs))
	for _, s := range slugs {
		if s != "" && !seen[s] {
			seen[s] = true
			clean = append(clean, s)
		}
	}
	if len(clean) > 0 {
		collected[recommendedSchemesKey] = clean
	}
}

// ResolveRecommendedSelection maps ordinal or selection replies ("1", "pehli wali", "second")
// to a previously recommended scheme slug.
func ResolveRecommendedSelection(transcript string, collected map[string]any) string {
	recs := getStringSliceFromMap(collected, recommendedSchemesKey)
	if len(recs) == 0 {
		return ""
	}
	low := strings.ToLower(strings.TrimSpace(transcript))
	idx := -1
	switch {
	case containsAnyTokenOrPhrase(low, []string{"1", "1st", "first", "pehli", "pehla", "pahli", "pahla", "पहली", "पहला", "एक"}):
		idx = 0
	case containsAnyTokenOrPhrase(low, []string{"2", "2nd", "second", "doosri", "dusri", "doosra", "dusra", "दूसरी", "दूसरा", "दो"}):
		idx = 1
	case containsAnyTokenOrPhrase(low, []string{"3", "3rd", "third", "teesri", "tisri", "teesra", "तीसरी", "तीसरा", "तीन"}):
		idx = 2
	case containsAnyTokenOrPhrase(low, []string{"4", "4th", "fourth", "chauthi", "chautha", "चौथी", "चौथा", "चार"}):
		idx = 3
	}
	if idx >= 0 && idx < len(recs) {
		return recs[idx]
	}
	return ""
}

func containsAnyTokenOrPhrase(low string, candidates []string) bool {
	words := strings.Fields(strings.NewReplacer(",", " ", ".", " ", "!", " ", "?", " ").Replace(low))
	wordSet := make(map[string]bool, len(words))
	for _, w := range words {
		wordSet[w] = true
	}
	for _, c := range candidates {
		if strings.Contains(c, " ") {
			if strings.Contains(low, c) {
				return true
			}
		} else if wordSet[c] {
			return true
		}
	}
	return false
}

func getStringSliceFromMap(collected map[string]any, key string) []string {
	if collected == nil {
		return nil
	}
	raw, ok := collected[key]
	if !ok || raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s := strings.TrimSpace(fmt.Sprintf("%v", item)); s != "" && s != "<nil>" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func getRecentSchemeStack(collected map[string]any) []string {
	if collected == nil {
		return nil
	}
	raw, ok := collected[recentSchemesKey]
	if !ok || raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s := strings.TrimSpace(fmt.Sprintf("%v", item)); s != "" && s != "<nil>" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func getPreviousScheme(currentActive string, collected map[string]any) string {
	for _, s := range getRecentSchemeStack(collected) {
		if s != "" && s != currentActive {
			return s
		}
	}
	return ""
}

// IsolateConversationHistory trims stale history turns from different schemes after a topic pivot
// so old scheme discussions never override new queries.
func IsolateConversationHistory(history []models.ConversationTurn, res TopicResolution) []models.ConversationTurn {
	if len(history) == 0 || res.IsOutOfScope {
		return nil
	}
	if !res.TopicSwitched && !res.IsBroadDiscovery && !res.IsComparison {
		return history
	}
	// When topic switched or user started broad discovery, keep only turns aligned with current target slugs
	// (up to last 4 turns), never dragging unrelated scheme chunks/replies into the next prompt.
	targetSet := make(map[string]bool, len(res.TargetSlugs))
	for _, s := range res.TargetSlugs {
		targetSet[s] = true
	}
	var filtered []models.ConversationTurn
	for _, turn := range history {
		if turn.StructuredOutput != nil {
			if ts, ok := turn.StructuredOutput["target_scheme"].(string); ok && ts != "" && len(targetSet) > 0 && !targetSet[ts] {
				continue
			}
		}
		if res.TopicSwitched && turn.StructuredOutput == nil && !res.IsComparison {
			// Skip bare user turns from before an explicit topic switch unless comparing.
			continue
		}
		filtered = append(filtered, turn)
	}
	if len(filtered) > 4 {
		filtered = filtered[len(filtered)-4:]
	}
	return filtered
}

func isComparisonRequest(transcript string, numExplicit int) bool {
	low := strings.ToLower(transcript)
	if numExplicit >= 2 {
		return true
	}
	markers := []string{
		"compare", "comparison", "difference between", "versus", " vs ", "both schemes",
		"तुलना", "अंतर", "दोनों योजनाओं", "दोनों योजना", "तुलनात्मक",
		"तुलना करा", "फरक", "दोन्ही योजना",
		"સરખામણી", "તફાવત", "બંને યોજના",
		"তুলনা", "পার্থক্য", "দুটি প্রকল্প",
		"ஒப்பீடு", "வேறுபாடு", "இரண்டு திட்ட",
		"పోలిక", "తేడా", "రెండు పథకాల",
		"ಹೋಲಿಕೆ", "ವ್ಯತ್ಯಾಸ", "ಎರಡು ಯೋಜನೆ",
		"താരതമ്യം", "വ്യത്യാസം", "രണ്ട് പദ്ധതി",
		"ਤੁਲਨਾ", "ਫ਼ਰਕ", "ਦੋਵਾਂ ਸਕੀਮਾਂ",
	}
	for _, m := range markers {
		if strings.Contains(low, m) || strings.Contains(transcript, m) {
			return true
		}
	}
	return false
}

func isReturnToEarlierRequest(transcript string) bool {
	low := strings.ToLower(transcript)
	markers := []string{
		"return to", "back to", "go back", "previous scheme", "earlier scheme", "first scheme",
		"वापस जाओ", "वापस चलें", "पिछली योजना", "पहली योजना", "लौटें", "पर वापस",
		"मागील योजना", "परत जा", "पाठीमागे",
		"પાછા જાઓ", "અગાઉની યોજના",
		"আগের প্রকল্পে", "ফিরে যাও",
		"முந்தைய திட்டம்", "திரும்பு",
		"మునుపటి పథకం", "వెనక్కి",
		"ಹಿಂದಿನ ಯೋಜನೆ", "ಹಿಂತಿರುಗಿ",
		"മുമ്പത്തെ പദ്ധതി", "തിരികെ",
		"ਪਿਛਲੀ ਸਕੀਮ", "ਵਾਪਸ ਜਾਓ",
	}
	for _, m := range markers {
		if strings.Contains(low, m) || strings.Contains(transcript, m) {
			return true
		}
	}
	return false
}

func isBroadAmbiguousCategoryQuery(transcript string) bool {
	low := strings.ToLower(strings.TrimSpace(transcript))
	markers := []string{
		"farmer scheme", "farmer schemes", "agriculture scheme", "pension scheme", "pension schemes",
		"health scheme", "health schemes", "housing scheme", "women scheme", "education scheme", "education schemes",
		"scholarship scheme", "employment scheme", "loan scheme", "government schemes for",
		"which schemes", "what schemes", "list schemes", "show schemes",
		"education", "scholarship", "padhai", "college", "school", "student", "vidyarthi",
		"health", "hospital", "ilaj", "bimari", "housing", "awas", "business", "msme", "startup",
		"किसान योजना", "किसानों की योजना", "पेंशन योजनाएं", "स्वास्थ्य योजनाएं", "महिला योजनाएं", "छात्रवृत्ति योजनाएं",
		"पढ़ाई", "छात्रवृत्ति", "स्कॉलरशिप", "शिक्षा", "कॉलेज", "स्कूल", "विद्यार्थी",
		"कौन सी योजना", "योजनाएं बताओ", "शेतकरी योजना", "ખેડૂત યોજના", "কৃষক প্রকল্প",
		"விவசாயி திட்ட", "రైతు పథక", "ರೈತ ಯೋಜನೆ", "കർഷക പദ്ധതി", "ਕਿਸਾਨ ਸਕੀਮ",
	}
	for _, m := range markers {
		if strings.Contains(low, m) || strings.Contains(transcript, m) {
			return true
		}
	}
	return false
}

func isFollowUpContinuation(transcript string) bool {
	low := strings.ToLower(strings.TrimSpace(transcript))
	cues := []string{
		"who is eligible", "am i eligible", "eligibility", "required documents", "what documents",
		"documents required", "its benefits", "what are the benefits", "how much", "how to apply",
		"exclusion", "exclusions", "not eligible", "ineligible", "apply for it", "fill it", "submit it",
		"group d", "class iv", "uncle", "brother", "tractor", "not sure", "don't know",
		"पात्र", "पात्रता", "दस्तावेज़", "दस्तावेज", "लाभ", "फायदे", "अप्लाई कर दो", "भर दो", "सबमिट", "कितना मिलता",
		"कागदपत्रे", "ફાયદા", "પાત્રતા", "દસ્તાવેજો", "যোগ্যতা", "নথি", "தகுதி", "ஆவணங்கள்",
		"అర్హత", "పత్రాలు", "ಅರ್ಹತೆ", "ದಾಖಲೆಗಳು", "യോഗ്യത", "രേഖകൾ", "ਯੋਗਤਾ", "ਦਸਤਾਵੇਜ਼",
	}
	for _, c := range cues {
		if strings.Contains(low, c) || strings.Contains(transcript, c) {
			return true
		}
	}
	return false
}

func isShortContextualReply(transcript string) bool {
	words := strings.Fields(strings.TrimSpace(transcript))
	if len(words) <= 6 && !isImplicitNewTopicPivot(transcript) && !isExplicitOffTopic(transcript) {
		return true
	}
	return false
}

func isImplicitNewTopicPivot(transcript string) bool {
	low := strings.ToLower(strings.TrimSpace(transcript))
	pivots := []string{
		"now tell me", "now explain", "what about", "tell me about", "explain ",
		"other scheme", "different scheme", "switch to", "instead", "skip this", "forgot to ask",
		"education", "scholarship", "padhai", "housing", "health", "business", "pension",
		"अब बताओ", "अब इसके बारे में", "दूसरी योजना", "इसके अलावा",
		"पढ़ाई", "छात्रवृत्ति", "स्कॉलरशिप", "शिक्षा",
		"आता सांगा", "હવે જણાવો", "এবার বলুন", "இப்போது சொல்லுங்கள்", "ఇప్పుడు చెప్పండి",
		"ಈಗ ಹೇಳಿ", "ഇപ്പോൾ പറയൂ", "ਹੁਣ ਦੱਸੋ",
	}
	for _, p := range pivots {
		if strings.Contains(low, p) || strings.Contains(transcript, p) {
			return true
		}
	}
	return false
}

func isExplicitOffTopic(transcript string) bool {
	low := strings.ToLower(strings.TrimSpace(transcript))
	offTopicMarkers := []string{
		"weather", "temperature", "rain", "mausam", "मौसम", "cricket", "football", "ipl",
		"virat kohli", "joke", "poem", "movie", "song", "recipe", "biryani", "bitcoin",
		"stock price", "khana kya", "खाना क्या", "धूप कैसी", "iphone", "python code", "binary search",
	}
	for _, ot := range offTopicMarkers {
		if strings.Contains(low, ot) || strings.Contains(transcript, ot) {
			return true
		}
	}
	return false
}
