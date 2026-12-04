package rag

import (
	"context"
	"fmt"
	"strings"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
)

// Embedder generates dense vector embeddings for text queries and scheme chunks.
type Embedder interface {
	EmbedText(ctx context.Context, text string) ([]float32, error)
}

// ChunkSearcher queries stored scheme chunks by hybrid lexical+vector similarity and optional filters.
type ChunkSearcher interface {
	SearchSchemeChunks(ctx context.Context, queryText string, queryVec []float32, stateCode, schemeSlug string, limit int) ([]models.SchemeChunk, error)
}

// Retriever performs hybrid metadata + BM25 + vector retrieval over official scheme chunks.
type Retriever struct {
	embedder Embedder
	searcher ChunkSearcher
}

// NewRetriever builds a Retriever backed by an Embedder and ChunkSearcher.
func NewRetriever(embedder Embedder, searcher ChunkSearcher) *Retriever {
	return &Retriever{
		embedder: embedder,
		searcher: searcher,
	}
}

// RetrieveContext embeds ONLY the user's query (expanded across Indian languages)
// without injecting state codes into search text, using citizen state strictly as metadata affinity.
func (r *Retriever) RetrieveContext(ctx context.Context, citizen *models.Citizen, query string, targetSchemeSlug string, limit int) ([]models.SchemeChunk, error) {
	if targetSchemeSlug != "" {
		return r.RetrieveContextMulti(ctx, citizen, query, []string{targetSchemeSlug}, limit)
	}
	detected := DetectExplicitSchemeSlugs(query)
	return r.RetrieveContextMulti(ctx, citizen, query, detected, limit)
}

// RetrieveContextMulti retrieves grounded chunks for zero, one, or multiple targeted schemes cleanly.
// When multiple schemes are explicitly compared, chunks from each scheme are retrieved proportionally
// so neither scheme crowds out the other.
func (r *Retriever) RetrieveContextMulti(ctx context.Context, citizen *models.Citizen, query string, targetSlugs []string, limit int) ([]models.SchemeChunk, error) {
	if limit <= 0 {
		limit = 8
	}

	enriched := ExpandMultilingualSearchTerms(query)
	vec, err := r.embedder.EmbedText(ctx, enriched)
	if err != nil {
		return nil, fmt.Errorf("embed rag query: %w", err)
	}

	stateCode := ""
	if citizen != nil && citizen.StateCode != "" {
		stateCode = citizen.StateCode
	}

	if len(targetSlugs) > 1 {
		perSlug := limit / len(targetSlugs)
		if perSlug < 2 {
			perSlug = 2
		}
		perBuckets := make([][]models.SchemeChunk, 0, len(targetSlugs))
		for _, slug := range targetSlugs {
			if slug == "" {
				continue
			}
			ch, sErr := r.searcher.SearchSchemeChunks(ctx, enriched, vec, stateCode, slug, perSlug+1)
			if sErr != nil {
				return nil, fmt.Errorf("search scheme %s: %w", slug, sErr)
			}
			if len(ch) == 0 && stateCode != "" {
				ch, _ = r.searcher.SearchSchemeChunks(ctx, enriched, vec, "", slug, perSlug+1)
			}
			perBuckets = append(perBuckets, ch)
		}
		// Interleave chunks evenly across compared schemes up to limit.
		var merged []models.SchemeChunk
		maxIdx := 0
		for _, b := range perBuckets {
			if len(b) > maxIdx {
				maxIdx = len(b)
			}
		}
		for pos := 0; pos < maxIdx && len(merged) < limit; pos++ {
			for _, b := range perBuckets {
				if pos < len(b) && len(merged) < limit {
					merged = append(merged, b[pos])
				}
			}
		}
		return merged, nil
	}

	singleSlug := ""
	if len(targetSlugs) == 1 {
		singleSlug = targetSlugs[0]
	}

	chunks, err := r.searcher.SearchSchemeChunks(ctx, enriched, vec, stateCode, singleSlug, limit)
	if err != nil {
		return nil, fmt.Errorf("search scheme chunks: %w", err)
	}

	if len(chunks) == 0 && stateCode != "" {
		chunks, err = r.searcher.SearchSchemeChunks(ctx, enriched, vec, "", singleSlug, limit)
		if err != nil {
			return nil, fmt.Errorf("fallback search scheme chunks: %w", err)
		}
	}

	return chunks, nil
}

// DetectExplicitSchemeSlug identifies a single scheme slug when unambiguously named (or "" if 0 or >1 schemes).
func DetectExplicitSchemeSlug(text string) string {
	slugs := DetectExplicitSchemeSlugs(text)
	if len(slugs) == 1 {
		return slugs[0]
	}
	return ""
}

// DetectExplicitSchemeSlugs detects all flagship scheme slugs explicitly referenced in the utterance across all 10 languages.
func DetectExplicitSchemeSlugs(text string) []string {
	low := strings.ToLower(text)

	type schemeAliasPattern struct {
		slug     string
		patterns []string
	}
	catalog := []schemeAliasPattern{
		{
			slug: "pm-kisan",
			patterns: []string{
				"pm-kisan", "pm kisan", "kisan samman", "pmkisan",
				"पीएम-किसान", "पीएम किसान", "किसान सम्मान", "पीएम-किसान सन्मान",
				"পিএম-কিষাণ", "পিএম কিষাণ", "কিষাণ সম্মান",
				"பிஎம்-கிசான்", "பிஎம் கிசான்",
				"పీఎం-కిసాన్", "పీఎం కిసాన్",
				"પીએમ-કિસાન", "પીએમ કિસાન",
				"ಪಿಎಂ-ಕಿಸಾನ್", "ಪಿಎಂ ಕಿಸಾನ್",
				"ਪੀਐਮ-ਕਿਸਾਨ", "ਪੀਐਮ ਕਿਸਾਨ",
				"പിഎം-കിസാൻ", "പിഎം കിസാൻ",
				"ପିଏମ-କିସାନ",
			},
		},
		{
			slug: "ayushman-bharat",
			patterns: []string{
				"ayushman", "pmjay", "pm-jay", "jan arogya",
				"आयुष्मान", "आयुष्यमान", "जन आरोग्य",
				"ஆயுஷ்மான்", "ఆయుష్మాన్", "આયુષ્માન",
				"আয়ুষ্মান", "ಆಯುಷ್ಮಾನ್", "ਆਯੁਸ਼ਮਾਨ", "ആയുഷ്മാൻ",
			},
		},
		{
			slug: "pm-awas-gramin",
			patterns: []string{
				"pm awas", "pmay-g", "pm-awas", "pradhan mantri awas", "pmay",
				"आवास योजना", "पीएम आवास", "प्रधानमंत्री आवास",
				"આવાસ યોજના", "আবাস যোজনা", "ஆவாஸ்", "ఆవాస్", "ಆವಾಸ್", "ਆਵਾਸ", "ആവാസ്",
			},
		},
		{
			slug: "ssy",
			patterns: []string{
				"sukanya", "samriddhi", "ssy",
				"सुकन्या", "সুকন্যা", "சுகன்யா", "సుకన్య", "સુકન્યા", "ಸುಕನ್ಯಾ", "ਸੁਕੰਨਿਆ", "സുകന്യ",
			},
		},
		{
			slug: "pmuy2",
			patterns: []string{
				"ujjwala", "pmuy",
				"उज्ज्वला", "उज्वला", "উৎজ্বলা", "উজ্জ্বলা", "உஜ்வாலா", "ఉజ్జ్వల", "ઉજ્જ્વલા", "ઉજ્જવલા", "ಉಜ್ವಲ", "ਉੱਜਵਲਾ", "ഉജ്ജ്വല",
			},
		},
		{
			slug: "apy",
			patterns: []string{
				"atal pension", "apy",
				"अटल पेंशन", "अटल पेन्शन", "অটল পেনশন", "அடல் பென்ஷன்", "అటల్ పెన్షన్", "અટલ પેન્શન", "ಅಟಲ್ ಪಿಂಚಣಿ", "ਅਟਲ ਪੈਨਸ਼ਨ", "അടൽ പെൻഷൻ",
			},
		},
		{
			slug: "pmv",
			patterns: []string{
				"vishwakarma", "pm vishwakarma",
				"विश्वकर्मा", "বিশ্বকর্মা", "விஸ்வகர்மா", "విశ్వకర్మ", "વિશ્વકર્મા", "ವಿಶ್ವಕರ್ಮ", "ਵਿਸ਼ਵਕਰਮਾ", "വിശ്വകർമ്മ",
			},
		},
		{
			slug: "mgnrega",
			patterns: []string{
				"mgnrega", "mnrega", "nrega", "mahatma gandhi national rural employment",
				"मनरेगा", "नरेगा", "महात्मा गांधी राष्ट्रीय ग्रामीण रोजगार",
				"মগনরেগা", "মনরেগা", "மகாத்மா காந்தி தேசிய ஊரக", "మహాత్మా గాంధీ జాతీయ గ్రామీణ", "મનરેગા", "ಮನರೇಗಾ", "ਮਨਰੇਗਾ", "മഹാത്മാഗാന്ധി ദേശീയ ഗ്രാമീണ",
			},
		},
		{
			slug: "nsap-ignoaps",
			patterns: []string{
				"nsap", "ignoaps", "indira gandhi national old age pension",
				"इंदिरा गांधी राष्ट्रीय वृद्धावस्था",
			},
		},
		{
			slug: "pmfby",
			patterns: []string{
				"fasal bima", "pmfby",
				"फसल बीमा", "पीक विमा", "ফসল বীমা", "பயிர் காப்பீடு", "పంట బీమా", "પાક વીમો", "ಬೆಳೆ ವಿಮೆ", "ਫਸਲ ਬੀਮਾ", "വിള ഇൻഷുറൻസ്",
			},
		},
		{
			slug: "csspostmsossi",
			patterns: []string{
				"post-matric scholarship for obc", "post matric scholarship for obc", "obc scholarship", "csspostmsossi",
				"ओबीसी छात्रवृत्ति", "ओबीसी शिष्यवृत्ती", "ওবিসি স্কলারশিপ",
			},
		},
		{
			slug: "pm-mudra",
			patterns: []string{
				"mudra", "pmmy",
				"मुद्रा", "মুদ্রা", "முத்ரா", "ముద్రా", "મુદ્રા", "ಮುದ್ರಾ", "ਮੁਦਰਾ", "മുദ്ര",
			},
		},
		{
			slug: "pmmvy",
			patterns: []string{
				"matru vandana", "pmmvy",
				"मातृ वंदना",
			},
		},
		{
			slug: "ladli-behna",
			patterns: []string{
				"ladli behna", "ladli-behna", "cmlby",
				"लाड़ली बहना", "लाडली बहना",
			},
		},
		{
			slug: "kcc",
			patterns: []string{
				"kisan credit card", "kcc",
				"किसान क्रेडिट कार्ड",
			},
		},
	}

	var found []string
	seen := make(map[string]bool)
	for _, entry := range catalog {
		for _, pat := range entry.patterns {
			if strings.Contains(low, pat) || strings.Contains(text, pat) {
				if !seen[entry.slug] {
					seen[entry.slug] = true
					found = append(found, entry.slug)
				}
				break
			}
		}
	}
	return found
}
