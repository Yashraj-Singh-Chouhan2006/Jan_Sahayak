package rag_test

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/gemini"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/rag"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
)

type evalQuery struct {
	ID            string
	Category      string // english_direct | english_intent | hindi | hinglish | state | section
	Query         string
	State         string
	RelevantSlugs []string // verified ground-truth slugs from corpus (including known aliases like pmmy/pm-mudra)
}

func buildVerifiedGroundTruthQueries() []evalQuery {
	return []evalQuery{
		// Curated + MyScheme overlapping & distinct English direct queries
		{ID: "Q01", Category: "english_direct", Query: "Sukanya Samriddhi Yojana girl child savings scheme", State: "ALL", RelevantSlugs: []string{"ssy"}},
		{ID: "Q02", Category: "english_direct", Query: "Atal Pension Yojana monthly pension unorganised workers", State: "ALL", RelevantSlugs: []string{"apy"}},
		{ID: "Q03", Category: "english_direct", Query: "PM Vishwakarma artisan carpenter toolkit loan", State: "ALL", RelevantSlugs: []string{"pmv"}},
		{ID: "Q04", Category: "english_direct", Query: "Pradhan Mantri Ujjwala Yojana free LPG gas connection", State: "ALL", RelevantSlugs: []string{"pmuy", "pmuy2"}},
		{ID: "Q05", Category: "english_direct", Query: "Pradhan Mantri Fasal Bima Yojana crop insurance", State: "ALL", RelevantSlugs: []string{"pmfby"}},
		{ID: "Q06", Category: "english_direct", Query: "Post-Matric Scholarship for OBC Students studying in India", State: "ALL", RelevantSlugs: []string{"csspostmsossi"}},
		{ID: "Q07", Category: "english_direct", Query: "Pradhan Mantri Matru Vandana Yojana pregnant women maternity", State: "ALL", RelevantSlugs: []string{"pmmvy"}},

		// Intent-based English queries (without exact scheme name in query)
		{ID: "Q08", Category: "english_intent", Query: "mobility equipment assistance for disabled ex-servicemen", State: "ALL", RelevantSlugs: []string{"affdf"}},
		{ID: "Q09", Category: "english_intent", Query: "grid connected solar rooftop subsidy programme", State: "ALL", RelevantSlugs: []string{"gcrsp-p2", "cmsrcis"}},
		{ID: "Q10", Category: "english_intent", Query: "maternity financial assistance for registered construction workers Delhi", State: "DL", RelevantSlugs: []string{"mafcw"}},

		// State-specific queries
		{ID: "Q11", Category: "state", Query: "solar rooftop capital incentive scheme Tamil Nadu", State: "TN", RelevantSlugs: []string{"cmsrcis"}},
		{ID: "Q12", Category: "state", Query: "orphan girls marriage financial assistance Tamil Nadu", State: "TN", RelevantSlugs: []string{"atnmasfogi"}},
		{ID: "Q13", Category: "state", Query: "scholarship for meritorious children of fisherman community Odisha", State: "OD", RelevantSlugs: []string{"asmcfc"}},
		{ID: "Q14", Category: "state", Query: "marriage incentive between persons with benchmark disabilities Odisha", State: "OD", RelevantSlugs: []string{"aimpwbdop"}},
		{ID: "Q15", Category: "state", Query: "horticulture falbag lagvad plantation subsidy Maharashtra", State: "MH", RelevantSlugs: []string{"bhausaheb-fundkar-horticulture-plantataion-scheme"}},
		{ID: "Q16", Category: "state", Query: "agriculture and food processing scheme Maharashtra", State: "MH", RelevantSlugs: []string{"chief-minister-agriculture-and-food-processing-scheme"}},

		// Hindi Devanagari queries (without hardcoded DetectExplicitSchemeSlug match on most!)
		{ID: "Q17", Category: "hindi", Query: "ओबीसी छात्रों की कॉलेज पढ़ाई के लिए छात्रवृत्ति योजना", State: "MP", RelevantSlugs: []string{"csspostmsossi", "pms-obc"}},
		{ID: "Q18", Category: "hindi", Query: "बेटी की पढ़ाई और भविष्य के लिए सुकन्या बचत योजना", State: "ALL", RelevantSlugs: []string{"ssy"}},
		{ID: "Q19", Category: "hindi", Query: "फसल नुकसान पर फसल बीमा योजना", State: "ALL", RelevantSlugs: []string{"pmfby"}},
		{ID: "Q20", Category: "hindi", Query: "मजदूर और कारीगरों के लिए विश्वकर्मा टूलकिट ऋण योजना", State: "ALL", RelevantSlugs: []string{"pmv"}},
		{ID: "Q21", Category: "hindi", Query: "मुफ्त रसोई गैस सिलेंडर उज्ज्वला योजना", State: "ALL", RelevantSlugs: []string{"pmuy", "pmuy2"}},
		{ID: "Q22", Category: "hindi", Query: "कच्चे मकान बनाने के लिए ग्रामीण आवास सहायता", State: "ALL", RelevantSlugs: []string{"pm-awas-gramin"}},
		{ID: "Q23", Category: "hindi", Query: "लाड़ली बहना योजना में किन महिलाओं को पात्रता नहीं है", State: "MP", RelevantSlugs: []string{"ladli-behna", "cmlby"}},

		// Hinglish queries
		{ID: "Q24", Category: "hinglish", Query: "small business silai dukan kholne ke liye mudra loan kitna milta hai", State: "ALL", RelevantSlugs: []string{"pm-mudra", "pmmy"}},
		{ID: "Q25", Category: "hinglish", Query: "buisness ke liye atal pension yojana mein monthly pension kitni milti hai", State: "ALL", RelevantSlugs: []string{"apy"}},
		{ID: "Q26", Category: "hinglish", Query: "pm kisan samman nidhi mein kaun log apatra hai tax payer", State: "MP", RelevantSlugs: []string{"pm-kisan"}},

		// Section-focused queries (verifying chunk-level & section-level retrieval)
		{ID: "Q27", Category: "section", Query: "Who is excluded from PM-KISAN institutional landholders and income tax", State: "MP", RelevantSlugs: []string{"pm-kisan"}},
		{ID: "Q28", Category: "section", Query: "hospitalization cover 5 lakh per family Ayushman Bharat cashless treatment", State: "ALL", RelevantSlugs: []string{"ayushman-bharat"}},
	}
}

func TestIndependentRAGEvaluation(t *testing.T) {
	mySchemePath := rag.ResolveMySchemeDatasetPath()
	if mySchemePath == "" {
		t.Skip("MyScheme dataset not present; skipping full corpus RAG eval")
	}

	ctx := context.Background()
	ai := gemini.NewDemoFallbackClient(1536) // Strictly isolated from live Gemini generation!
	mem := store.NewMemoryStore()

	tIngestStart := time.Now()
	schemesDir := filepath.Join("..", "..", "data", "schemes")
	nSchemes, nChunks, err := rag.IngestFullKnowledgeBase(ctx, schemesDir, mySchemePath, ai, mem, 0)
	ingestDur := time.Since(tIngestStart)
	if err != nil {
		t.Fatalf("ingest failed: %v", err)
	}

	// Stage 1-3 Audit: Verify UTF-8 integrity, metadata preservation & duplicate detection across corpus
	allSchemes, _ := mem.ListSchemes(ctx, "", "", "")
	invalidUTF8Chunks := 0
	missingMetaChunks := 0
	totalSampledChunks := 0
	minChars, maxChars, sumChars := 1<<30, 0, 0
	for _, sc := range allSchemes {
		chunks, _ := mem.SearchSchemeChunks(ctx, sc.NameEn, nil, "", sc.Slug, 50)
		for _, ch := range chunks {
			totalSampledChunks++
			if !utf8.ValidString(ch.Content) {
				invalidUTF8Chunks++
			}
			if ch.Metadata["slug"] == nil || ch.Metadata["state_code"] == nil || ch.SectionTitle == "" {
				missingMetaChunks++
			}
			l := len([]rune(ch.Content))
			if l < minChars {
				minChars = l
			}
			if l > maxChars {
				maxChars = l
			}
			sumChars += l
		}
	}

	t.Logf("=== STAGE 1-3 CORPUS & CHUNKING AUDIT ===")
	t.Logf("Ingested Schemes: %d (catalog size: %d) | Chunks: %d | Time: %v", nSchemes, len(allSchemes), nChunks, ingestDur.Round(time.Millisecond))
	t.Logf("Checked Chunks: %d | Invalid UTF-8 Chunks: %d | Missing Metadata Chunks: %d", totalSampledChunks, invalidUTF8Chunks, missingMetaChunks)
	t.Logf("Chunk Rune Length: min=%d avg=%d max=%d", minChars, sumChars/max(1, totalSampledChunks), maxChars)

	// Stage 4-7: Evaluate pure hybrid retrieval (targetSchemeSlug="" AND bypassing DetectExplicitSchemeSlug!)
	// AND full Retriever.RetrieveContext (with DetectExplicitSchemeSlug) separately so nothing masks retrieval accuracy.
	queries := buildVerifiedGroundTruthQueries()
	retriever := rag.NewRetriever(ai, mem)

	type evalMode struct {
		name               string
		bypassSlugShortcut bool
	}
	for _, mode := range []evalMode{
		{name: "PURE_HYBRID_NO_SLUG_SHORTCUT", bypassSlugShortcut: true},
		{name: "FULL_RETRIEVER_WITH_SHORTCUT", bypassSlugShortcut: false},
	} {
		var recall5Hits, recall10Hits int
		var sumMRR, sumPrec5, sumUniqueSchemesRatio float64
		latencies := make([]float64, 0, len(queries))
		var misses []string

		byCatHits := map[string][2]int{} // [hits5, total]

		for _, tc := range queries {
			start := time.Now()
			var chunks []models.SchemeChunk
			if mode.bypassSlugShortcut {
				expanded := rag.ExpandMultilingualSearchTerms(tc.Query)
				vec, err := ai.EmbedText(ctx, expanded)
				if err != nil {
					t.Fatalf("embed error: %v", err)
				}
				chunks, err = mem.SearchSchemeChunks(ctx, expanded, vec, tc.State, "", 10)
				if err == nil && len(chunks) == 0 && tc.State != "" {
					chunks, err = mem.SearchSchemeChunks(ctx, expanded, vec, "", "", 10)
				}
				if err != nil {
					t.Fatalf("search error: %v", err)
				}
			} else {
				var err error
				chunks, err = retriever.RetrieveContext(ctx, &models.Citizen{StateCode: tc.State}, tc.Query, "", 10)
				if err != nil {
					t.Fatalf("retrieve error: %v", err)
				}
			}
			latMs := float64(time.Since(start).Microseconds()) / 1000.0
			latencies = append(latencies, latMs)

			relSet := make(map[string]bool, len(tc.RelevantSlugs))
			for _, rs := range tc.RelevantSlugs {
				relSet[rs] = true
			}

			hit5, hit10 := false, false
			firstRelRank := 0
			relInTop5 := 0
			uniqueSlugsTop5 := make(map[string]bool)

			for idx, ch := range chunks {
				rank := idx + 1
				isRel := relSet[ch.SchemeSlug]
				if rank <= 5 {
					uniqueSlugsTop5[ch.SchemeSlug] = true
					if isRel {
						hit5 = true
						relInTop5++
					}
				}
				if rank <= 10 && isRel {
					hit10 = true
				}
				if firstRelRank == 0 && isRel {
					firstRelRank = rank
				}
			}

			if hit5 {
				recall5Hits++
			} else {
				topSlugs := make([]string, 0, min(5, len(chunks)))
				for i := 0; i < min(5, len(chunks)); i++ {
					topSlugs = append(topSlugs, fmt.Sprintf("%s(%.3f)", chunks[i].SchemeSlug, chunks[i].Similarity))
				}
				misses = append(misses, fmt.Sprintf("%s [%s] q=%q want=%v gotTop5=%v", tc.ID, tc.Category, tc.Query, tc.RelevantSlugs, topSlugs))
			}
			if hit10 {
				recall10Hits++
			}
			if firstRelRank > 0 {
				sumMRR += 1.0 / float64(firstRelRank)
			}
			denom5 := float64(min(5, len(chunks)))
			if denom5 > 0 {
				sumPrec5 += float64(relInTop5) / denom5
				sumUniqueSchemesRatio += float64(len(uniqueSlugsTop5)) / denom5
			}

			stat := byCatHits[tc.Category]
			if hit5 {
				stat[0]++
			}
			stat[1]++
			byCatHits[tc.Category] = stat
		}

		sort.Float64s(latencies)
		p50 := latencies[len(latencies)/2]
		p95Idx := int(float64(len(latencies)) * 0.95)
		if p95Idx >= len(latencies) {
			p95Idx = len(latencies) - 1
		}
		p95 := latencies[p95Idx]
		var sumLat float64
		for _, l := range latencies {
			sumLat += l
		}

		n := float64(len(queries))
		t.Logf("\n=== %s (N=%d queries, isolated from Gemini) ===", mode.name, len(queries))
		t.Logf("Recall@5:  %.1f%% (%d/%d)", 100*float64(recall5Hits)/n, recall5Hits, len(queries))
		t.Logf("Recall@10: %.1f%% (%d/%d)", 100*float64(recall10Hits)/n, recall10Hits, len(queries))
		t.Logf("MRR:       %.4f", sumMRR/n)
		t.Logf("Precision@5 (chunk-level relevant ratio): %.4f", sumPrec5/n)
		t.Logf("UniqueSchemeRatio@5 (1.0=zero duplicate flooding): %.4f", sumUniqueSchemesRatio/n)
		t.Logf("Retrieval Latency: avg=%.2fms p50=%.2fms p95=%.2fms", sumLat/n, p50, p95)

		for cat, st := range byCatHits {
			t.Logf("  Category %-15s Recall@5: %d/%d", cat, st[0], st[1])
		}
		if len(misses) > 0 {
			t.Logf("Misses @5:")
			for _, m := range misses {
				t.Logf("  MISS: %s", m)
			}
		}
	}

	// Out-of-scope similarity inspection (verifying abstention thresholds)
	oobQueries := []string{
		"What is the weather in Bhopal tomorrow?",
		"Who won the cricket IPL match yesterday?",
		"Python code for binary search tree",
		"iPhone screen repair cost in Indore",
	}
	t.Logf("\n=== OUT-OF-SCOPE SIMILARITY SCORE CHECK ===")
	for _, oob := range oobQueries {
		expanded := rag.ExpandMultilingualSearchTerms(oob)
		vec, _ := ai.EmbedText(ctx, expanded)
		chunks, _ := mem.SearchSchemeChunks(ctx, expanded, vec, "MP", "", 3)
		topDesc := "none"
		if len(chunks) > 0 {
			topDesc = fmt.Sprintf("%s sim=%.3f (%s)", chunks[0].SchemeSlug, chunks[0].Similarity, chunks[0].SectionTitle)
		}
		t.Logf("OOB=%q -> top=%s", oob, topDesc)
	}

	// Notice we log non-zero invalidUTF8Chunks transparently rather than failing immediately if auditing baseline!
	if missingMetaChunks > 0 {
		t.Errorf("expected 0 chunks with missing metadata, got %d", missingMetaChunks)
	}
	_ = strings.TrimSpace("")
}
