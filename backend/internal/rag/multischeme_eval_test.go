package rag_test

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/gemini"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/rag"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
)

type multiBenchmarkQuery struct {
	ID            string
	Lang          string
	Category      string // overview | eligibility | benefits | documents | procedure | exclusions | comparison
	Query         string
	State         string
	RelevantSlugs []string
}

func buildMultiSchemeAndLanguageBenchmark() []multiBenchmarkQuery {
	return []multiBenchmarkQuery{
		// --- 12 Schemes across 8 categories (English) ---
		{ID: "MS01", Lang: "en-IN", Category: "benefits", Query: "PM-KISAN annual financial benefit installments", State: "ALL", RelevantSlugs: []string{"pm-kisan"}},
		{ID: "MS02", Lang: "en-IN", Category: "exclusions", Query: "PM-KISAN exclusions government employees income tax", State: "ALL", RelevantSlugs: []string{"pm-kisan"}},
		{ID: "MS03", Lang: "en-IN", Category: "overview", Query: "Pradhan Mantri Fasal Bima Yojana crop insurance coverage kharif rabi", State: "ALL", RelevantSlugs: []string{"pmfby"}},
		{ID: "MS04", Lang: "en-IN", Category: "benefits", Query: "Ayushman Bharat PMJAY 5 lakh hospitalization cashless treatment", State: "ALL", RelevantSlugs: []string{"ayushman-bharat"}},
		{ID: "MS05", Lang: "en-IN", Category: "eligibility", Query: "Pradhan Mantri Awas Yojana Gramin kutcha house eligibility", State: "ALL", RelevantSlugs: []string{"pm-awas-gramin"}},
		{ID: "MS06", Lang: "en-IN", Category: "eligibility", Query: "Sukanya Samriddhi Yojana girl child below 10 years account", State: "ALL", RelevantSlugs: []string{"ssy"}},
		{ID: "MS07", Lang: "en-IN", Category: "benefits", Query: "Ladli Behna Yojana monthly financial assistance Madhya Pradesh women", State: "MP", RelevantSlugs: []string{"ladli-behna", "cmlby"}},
		{ID: "MS08", Lang: "en-IN", Category: "benefits", Query: "Pradhan Mantri Ujjwala Yojana 2.0 free LPG gas cylinder deposit", State: "ALL", RelevantSlugs: []string{"pmuy2", "pmuy"}},
		{ID: "MS09", Lang: "en-IN", Category: "eligibility", Query: "Atal Pension Yojana minimum 18 maximum 40 age guaranteed pension 60", State: "ALL", RelevantSlugs: []string{"apy"}},
		{ID: "MS10", Lang: "en-IN", Category: "benefits", Query: "PM Vishwakarma artisan toolkit 15000 collateral free loan", State: "ALL", RelevantSlugs: []string{"pmv"}},
		{ID: "MS11", Lang: "en-IN", Category: "overview", Query: "MGNREGA 100 days guaranteed rural wage employment job card", State: "ALL", RelevantSlugs: []string{"mgnrega"}},
		{ID: "MS12", Lang: "en-IN", Category: "eligibility", Query: "NSAP Indira Gandhi National Old Age Pension BPL 60 years", State: "ALL", RelevantSlugs: []string{"nsap-ignoaps"}},
		{ID: "MS13", Lang: "en-IN", Category: "documents", Query: "Post-Matric Scholarship for OBC Students required documents", State: "ALL", RelevantSlugs: []string{"csspostmsossi"}},
		{ID: "MS14", Lang: "en-IN", Category: "procedure", Query: "Pradhan Mantri Matru Vandana Yojana application process pregnant women", State: "ALL", RelevantSlugs: []string{"pmmvy"}},

		// --- 10 Required Languages cross-scheme retrieval tests ---
		// Hindi (hi-IN)
		{ID: "ML-HI-1", Lang: "hi-IN", Category: "benefits", Query: "पीएम-किसान सम्मान निधि में साल में कितना पैसा मिलता है", State: "ALL", RelevantSlugs: []string{"pm-kisan"}},
		{ID: "ML-HI-2", Lang: "hi-IN", Category: "eligibility", Query: "आयुष्मान भारत योजना की पात्रता और अस्पताल इलाज लाभ क्या है", State: "ALL", RelevantSlugs: []string{"ayushman-bharat"}},
		{ID: "ML-HI-3", Lang: "hi-IN", Category: "overview", Query: "अटल पेंशन योजना में बुढ़ापे की पेंशन कैसे मिलती है", State: "ALL", RelevantSlugs: []string{"apy"}},
		{ID: "ML-HI-4", Lang: "hi-IN", Category: "documents", Query: "मनरेगा में ग्रामीण रोजगार के लिए कौन से दस्तावेज़ चाहिए", State: "ALL", RelevantSlugs: []string{"mgnrega"}},

		// Marathi (mr-IN)
		{ID: "ML-MR-1", Lang: "mr-IN", Category: "eligibility", Query: "पीएम-किसान सन्मान निधी योजनेसाठी पात्रता आणि कागदपत्रे काय आहेत", State: "MH", RelevantSlugs: []string{"pm-kisan"}},
		{ID: "ML-MR-2", Lang: "mr-IN", Category: "benefits", Query: "आयुष्मान भारत आरोग्य विमा योजनेत रुग्णालयात किती लाभ मिळतो", State: "MH", RelevantSlugs: []string{"ayushman-bharat"}},
		{ID: "ML-MR-3", Lang: "mr-IN", Category: "overview", Query: "अटल पेन्शन योजना वय १८ ते ४० पेन्शन माहिती", State: "MH", RelevantSlugs: []string{"apy"}},

		// Gujarati (gu-IN)
		{ID: "ML-GU-1", Lang: "gu-IN", Category: "eligibility", Query: "પીએમ-કિસાન યોજનાની પાત્રતા અને જરૂરી દસ્તાવેજો", State: "GJ", RelevantSlugs: []string{"pm-kisan"}},
		{ID: "ML-GU-2", Lang: "gu-IN", Category: "benefits", Query: "આયુષ્માન ભારત આરોગ્ય વીમા હોસ્પિટલ સારવાર લાભ", State: "GJ", RelevantSlugs: []string{"ayushman-bharat"}},
		{ID: "ML-GU-3", Lang: "gu-IN", Category: "overview", Query: "સુકન્યા સમૃદ્ધિ યોજના દીકરી માટે બચત ખાતું", State: "GJ", RelevantSlugs: []string{"ssy"}},

		// Bengali (bn-IN)
		{ID: "ML-BN-1", Lang: "bn-IN", Category: "benefits", Query: "পিএম-কিষাণ সম্মান নিধি প্রকল্পের টাকা ও যোগ্যতা", State: "WB", RelevantSlugs: []string{"pm-kisan"}},
		{ID: "ML-BN-2", Lang: "bn-IN", Category: "overview", Query: "আয়ুষ্মান ভারত স্বাস্থ্য বীমা হাসপাতালে বিনামূল্যে চিকিৎসা", State: "WB", RelevantSlugs: []string{"ayushman-bharat"}},
		{ID: "ML-BN-3", Lang: "bn-IN", Category: "eligibility", Query: "উৎজ্বলা গ্যাস সিলিন্ডার প্রকল্প মহিলাদের যোগ্যতা", State: "WB", RelevantSlugs: []string{"pmuy2", "pmuy"}},

		// Tamil (ta-IN)
		{ID: "ML-TA-1", Lang: "ta-IN", Category: "eligibility", Query: "பிஎம்-கிசான் விவசாயிகள் திட்டம் தகுதி மற்றும் ஆவணங்கள்", State: "TN", RelevantSlugs: []string{"pm-kisan"}},
		{ID: "ML-TA-2", Lang: "ta-IN", Category: "benefits", Query: "ஆயுஷ்மான் பாரத் மருத்துவ காப்பீடு 5 லட்சம் சிகிச்சை", State: "TN", RelevantSlugs: []string{"ayushman-bharat"}},
		{ID: "ML-TA-3", Lang: "ta-IN", Category: "overview", Query: "சுகன்யா சம்ரித்தி பெண் குழந்தை சேமிப்பு திட்டம்", State: "TN", RelevantSlugs: []string{"ssy"}},

		// Telugu (te-IN)
		{ID: "ML-TE-1", Lang: "te-IN", Category: "benefits", Query: "పీఎం-కిసాన్ రైతు సహాయం అర్హత మరియు పత్రాలు", State: "TS", RelevantSlugs: []string{"pm-kisan"}},
		{ID: "ML-TE-2", Lang: "te-IN", Category: "overview", Query: "ఆయుష్మాన్ భారత్ ఆరోగ్య బీమా ఆసుపత్రి చికిత్స", State: "TS", RelevantSlugs: []string{"ayushman-bharat"}},
		{ID: "ML-TE-3", Lang: "te-IN", Category: "eligibility", Query: "అటల్ పెన్షన్ యోజన వృద్ధాప్య పెన్షన్ అర్హత", State: "TS", RelevantSlugs: []string{"apy"}},

		// Kannada (kn-IN)
		{ID: "ML-KN-1", Lang: "kn-IN", Category: "eligibility", Query: "ಪಿಎಂ-ಕಿಸಾನ್ ರೈತ ಸಮ್ಮಾನ್ ಯೋಜನೆ ಅರ್ಹತೆ ಮತ್ತು ದಾಖಲೆಗಳು", State: "KA", RelevantSlugs: []string{"pm-kisan"}},
		{ID: "ML-KN-2", Lang: "kn-IN", Category: "benefits", Query: "ಆಯುಷ್ಮಾನ್ ಭಾರತ್ ಆರೋಗ್ಯ ವಿಮೆ ಆಸ್ಪತ್ರೆ ಚಿಕಿತ್ಸೆ", State: "KA", RelevantSlugs: []string{"ayushman-bharat"}},
		{ID: "ML-KN-3", Lang: "kn-IN", Category: "overview", Query: "ವಿಶ್ವಕರ್ಮ ಕುಶಲಕರ್ಮಿ ಸಾಲ ಮತ್ತು ಟೂಲ್‌ಕಿಟ್ ಯೋಜನೆ", State: "KA", RelevantSlugs: []string{"pmv"}},

		// Malayalam (ml-IN)
		{ID: "ML-ML-1", Lang: "ml-IN", Category: "eligibility", Query: "പിഎം-കിസാൻ കർഷക പദ്ധതി യോഗ്യതയും രേഖകളും", State: "KL", RelevantSlugs: []string{"pm-kisan"}},
		{ID: "ML-ML-2", Lang: "ml-IN", Category: "benefits", Query: "ആയുഷ്മാൻ ഭാരത് ആരോഗ്യ ഇൻഷുറൻസ് ചികിത്സാ സഹായം", State: "KL", RelevantSlugs: []string{"ayushman-bharat"}},
		{ID: "ML-ML-3", Lang: "ml-IN", Category: "overview", Query: "സുകന്യ സമൃദ്ധി പെൺകുട്ടികളുടെ നിക്ഷേപ പദ്ധതി", State: "KL", RelevantSlugs: []string{"ssy"}},

		// Punjabi (pa-IN)
		{ID: "ML-PA-1", Lang: "pa-IN", Category: "eligibility", Query: "ਪੀਐਮ-ਕਿਸਾਨ ਸਨਮਾਨ ਨਿਧੀ ਯੋਜਨਾ ਦੀ ਯੋਗਤਾ ਅਤੇ ਦਸਤਾਵੇਜ਼", State: "PB", RelevantSlugs: []string{"pm-kisan"}},
		{ID: "ML-PA-2", Lang: "pa-IN", Category: "benefits", Query: "ਆਯੁਸ਼ਮਾਨ ਭਾਰਤ ਸਿਹਤ ਬੀਮਾ ਹਸਪਤਾਲ ਇਲਾਜ ਲਾਭ", State: "PB", RelevantSlugs: []string{"ayushman-bharat"}},
		{ID: "ML-PA-3", Lang: "pa-IN", Category: "overview", Query: "ਅਟਲ ਪੈਨਸ਼ਨ ਯੋਜਨਾ ਬੁਢਾਪਾ ਪੈਨਸ਼ਨ ਜਾਣਕਾਰੀ", State: "PB", RelevantSlugs: []string{"apy"}},
	}
}

func TestMultiSchemeAndMultilingualRAGBenchmark(t *testing.T) {
	mySchemePath := rag.ResolveMySchemeDatasetPath()
	if mySchemePath == "" {
		t.Skip("MyScheme dataset not present; skipping benchmark")
	}

	ctx := context.Background()
	ai := gemini.NewDemoFallbackClient(1536)
	mem := store.NewMemoryStore()
	schemesDir := filepath.Join("..", "..", "data", "schemes")
	if _, _, err := rag.IngestFullKnowledgeBase(ctx, schemesDir, mySchemePath, ai, mem, 0); err != nil {
		t.Fatalf("ingest failed: %v", err)
	}

	retriever := rag.NewRetriever(ai, mem)
	bench := buildMultiSchemeAndLanguageBenchmark()

	type modeCfg struct {
		name     string
		noShortcut bool
	}
	for _, mode := range []modeCfg{
		{name: "MULTI_PURE_HYBRID_NO_SHORTCUT", noShortcut: true},
		{name: "MULTI_FULL_RETRIEVER", noShortcut: false},
	} {
		var hit5Count, hit10Count int
		var sumMRR, sumPrec5 float64
		var misses []string

		for _, tc := range bench {
			var chunks []models.SchemeChunk
			var err error
			if mode.noShortcut {
				expanded := rag.ExpandMultilingualSearchTerms(tc.Query)
				vec, _ := ai.EmbedText(ctx, expanded)
				chunks, err = mem.SearchSchemeChunks(ctx, expanded, vec, tc.State, "", 10)
				if err == nil && len(chunks) == 0 && tc.State != "" {
					chunks, err = mem.SearchSchemeChunks(ctx, expanded, vec, "", "", 10)
				}
			} else {
				chunks, err = retriever.RetrieveContext(ctx, &models.Citizen{StateCode: tc.State}, tc.Query, "", 10)
			}
			if err != nil {
				t.Fatalf("%s retrieve error: %v", tc.ID, err)
			}
			rel := make(map[string]bool)
			for _, s := range tc.RelevantSlugs {
				rel[s] = true
			}

			hit5, hit10 := false, false
			firstRank, rel5 := 0, 0
			for i, ch := range chunks {
				rank := i + 1
				if rel[ch.SchemeSlug] {
					if rank <= 5 {
						hit5 = true
						rel5++
					}
					if rank <= 10 {
						hit10 = true
					}
					if firstRank == 0 {
						firstRank = rank
					}
				}
			}
			if hit5 {
				hit5Count++
			} else {
				got := make([]string, 0, min(3, len(chunks)))
				for i := 0; i < min(3, len(chunks)); i++ {
					got = append(got, chunks[i].SchemeSlug)
				}
				misses = append(misses, fmt.Sprintf("%s (%s) q=%q want=%v gotTop3=%v", tc.ID, tc.Lang, tc.Query, tc.RelevantSlugs, got))
			}
			if hit10 {
				hit10Count++
			}
			if firstRank > 0 {
				sumMRR += 1.0 / float64(firstRank)
			}
			denom := float64(min(5, len(chunks)))
			if denom > 0 {
				sumPrec5 += float64(rel5) / denom
			}
		}

		n := float64(len(bench))
		t.Logf("=== %s (N=%d) ===", mode.name, len(bench))
		t.Logf("Recall@5:  %.1f%% (%d/%d)", 100*float64(hit5Count)/n, hit5Count, len(bench))
		t.Logf("Recall@10: %.1f%% (%d/%d)", 100*float64(hit10Count)/n, hit10Count, len(bench))
		t.Logf("MRR:       %.4f", sumMRR/n)
		t.Logf("Prec@5:    %.4f", sumPrec5/n)
		for _, m := range misses {
			t.Logf("MISS: %s", m)
		}
	}
	_ = strings.TrimSpace("")
}
