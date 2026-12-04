package rag

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
)

// MySchemeRecord mirrors the 16-column JSON schema of gov_myscheme_data.json (Apache-2.0).
type MySchemeRecord struct {
	SchemeName        string `json:"Scheme Name"`
	SchemeSlug        string `json:"Scheme Slug"`
	Level             string `json:"Level"`
	StateUTMinistry   string `json:"State / UT / Ministry"`
	ApplicationMode   string `json:"Application Mode"`
	TagsCategories    string `json:"Tags / Categories"`
	Description       string `json:"Description"`
	EligibilityFull   string `json:"Eligibility Criteria"`
	EligibilityGen    string `json:"Eligibility (General)"`
	Exclusions        string `json:"Exclusions / Ineligibility"`
	Benefits          string `json:"Benefits"`
	ApplicationProc   string `json:"Application Process"`
	DocumentsRequired string `json:"Documents Required"`
	FAQs              string `json:"Frequently Asked Questions (FAQs)"`
	OfficialLink      string `json:"Official Link"`
	MySchemeURL       string `json:"MyScheme URL"`
}

// ResolveMySchemeDatasetPath locates gov_myscheme_data.json or .json.gz in data/myscheme/.
func ResolveMySchemeDatasetPath() string {
	candidates := []string{
		filepath.Join("data", "myscheme", "gov_myscheme_data.json"),
		filepath.Join("data", "myscheme", "gov_myscheme_data.json.gz"),
		filepath.Join("backend", "data", "myscheme", "gov_myscheme_data.json"),
		filepath.Join("backend", "data", "myscheme", "gov_myscheme_data.json.gz"),
		filepath.Join("..", "..", "data", "myscheme", "gov_myscheme_data.json"),
		filepath.Join("..", "..", "data", "myscheme", "gov_myscheme_data.json.gz"),
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() && info.Size() > 1000 {
			return c
		}
	}
	return ""
}

// LoadMySchemeDataset reads gov_myscheme_data.json(.gz) and converts all real schemes
// into normalized models.Scheme + sectioned SchemeChunks ready for RAG indexing.
func LoadMySchemeDataset(path string, maxSchemes int) ([]ParsedScheme, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open myscheme dataset %q: %w", path, err)
	}
	defer f.Close()

	var reader io.Reader = f
	if strings.HasSuffix(strings.ToLower(path), ".gz") {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return nil, fmt.Errorf("open gzip reader: %w", err)
		}
		defer gz.Close()
		reader = gz
	}

	var records []MySchemeRecord
	if err := json.NewDecoder(reader).Decode(&records); err != nil {
		return nil, fmt.Errorf("decode myscheme json: %w", err)
	}

	if maxSchemes > 0 && len(records) > maxSchemes {
		records = records[:maxSchemes]
	}

	now := time.Now().UTC()
	out := make([]ParsedScheme, 0, len(records))
	seenSlugs := make(map[string]bool, len(records))

	for _, rec := range records {
		slug := strings.TrimSpace(rec.SchemeSlug)
		if slug == "" || seenSlugs[slug] {
			continue
		}
		seenSlugs[slug] = true

		level := "central"
		stateCode := "ALL"
		ministry := strings.TrimSpace(rec.StateUTMinistry)
		if strings.Contains(strings.ToLower(rec.Level), "state") {
			level = "state"
			stateCode = InferStateCode(ministry)
		}

		reqDocs := InferRequiredDocsFromText(rec.DocumentsRequired)
		category := inferPrimaryCategory(rec.TagsCategories)
		benefitSummary := firstCleanSentence(rec.Benefits, 220)
		if benefitSummary == "" {
			benefitSummary = firstCleanSentence(rec.Description, 220)
		}

		sourceURL := strings.TrimSpace(rec.OfficialLink)
		if sourceURL == "" {
			sourceURL = strings.TrimSpace(rec.MySchemeURL)
		}

		scheme := models.Scheme{
			Slug:             slug,
			NameEn:           strings.TrimSpace(rec.SchemeName),
			NameHi:           strings.TrimSpace(rec.SchemeName), // Enriched schemes in data/schemes/*.md override with Hindi names
			Ministry:         ministry,
			Level:            level,
			StateCode:        stateCode,
			Category:         category,
			BenefitSummaryEn: benefitSummary,
			BenefitSummaryHi: benefitSummary,
			RequiredDocs:     reqDocs,
			FormSchema:       BuildDynamicFormSchema(slug, reqDocs),
			EligibilityRules: map[string]any{
				"source":           "myscheme.gov.in",
				"application_mode": strings.TrimSpace(rec.ApplicationMode),
				"tags":             strings.TrimSpace(rec.TagsCategories),
				"myscheme_url":     strings.TrimSpace(rec.MySchemeURL),
				"official_link":    strings.TrimSpace(rec.OfficialLink),
			},
			SourceURL: sourceURL,
			IsActive:  true,
			CreatedAt: now,
			UpdatedAt: now,
		}
		applyFlagshipMetadataOverlay(&scheme)

		var chunks []models.SchemeChunk
		chunkIdx := 0
		addSection := func(secTitle, rawText string) {
			txt := cleanDatasetText(rawText)
			if txt == "" || strings.EqualFold(txt, "Not Available") {
				return
			}
			for _, sub := range ChunkTextWithOverlap(txt, 1600, 260) {
				content := fmt.Sprintf("[Scheme: %s (%s) | Level: %s | State: %s | Tags: %s | Section: %s]\n%s",
					scheme.NameEn, scheme.Slug, scheme.Level, scheme.StateCode, rec.TagsCategories, secTitle, sub)
				chunks = append(chunks, models.SchemeChunk{
					SchemeSlug:   scheme.Slug,
					SchemeNameEn: scheme.NameEn,
					SchemeNameHi: scheme.NameHi,
					ChunkIndex:   chunkIdx,
					SectionTitle: secTitle,
					Content:      content,
					Metadata: map[string]any{
						"slug":         scheme.Slug,
						"level":        scheme.Level,
						"state_code":   scheme.StateCode,
						"category":     scheme.Category,
						"section":      secTitle,
						"tags":         rec.TagsCategories,
						"myscheme_url": rec.MySchemeURL,
					},
				})
				chunkIdx++
			}
		}

		overviewBody := strings.TrimSpace(rec.Description)
		if rec.Benefits != "" {
			overviewBody = strings.TrimSpace(overviewBody + "\nBenefits: " + rec.Benefits)
		}
		addSection("Overview & Benefits", overviewBody)

		eligText := strings.TrimSpace(rec.EligibilityGen)
		if eligText == "" {
			eligText = strings.TrimSpace(rec.EligibilityFull)
		}
		addSection("Eligibility Criteria", eligText)
		addSection("Exclusions / Ineligibility", rec.Exclusions)
		addSection("Documents Required & Application Process", strings.TrimSpace("Documents: "+rec.DocumentsRequired+"\nProcess: "+rec.ApplicationProc))
		addSection("Frequently Asked Questions", rec.FAQs)

		out = append(out, ParsedScheme{
			Scheme: scheme,
			Chunks: chunks,
		})
	}

	return out, nil
}

// InferRequiredDocsFromText extracts standardized Document Vault doc_types from free-text MyScheme requirements.
func InferRequiredDocsFromText(text string) []string {
	low := strings.ToLower(text)
	checks := []struct {
		docType  string
		keywords []string
	}{
		{"aadhaar", []string{"aadhaar", "aadhar", "uidai"}},
		{"bank_passbook", []string{"bank", "passbook", "ifsc", "cancelled cheque", "account details"}},
		{"income_certificate", []string{"income certificate", "annual income", "bpl"}},
		{"caste_certificate", []string{"caste", "community certificate", "sc/st", "obc certificate"}},
		{"ration_card", []string{"ration card", "antyodaya", "family id"}},
		{"samagra_id", []string{"samagra", "sssm"}},
		{"land_record", []string{"land", "khatauni", "khasra", "7/12", "ror", "patta"}},
		{"pan", []string{"pan card", "permanent account number"}},
		{"domicile_certificate", []string{"domicile", "residence certificate", "resident proof", "nativity"}},
		{"photo", []string{"photograph", "passport size photo", "passport photo"}},
	}
	var docs []string
	for _, chk := range checks {
		for _, kw := range chk.keywords {
			if strings.Contains(low, kw) {
				docs = append(docs, chk.docType)
				break
			}
		}
	}
	if len(docs) == 0 {
		docs = []string{"aadhaar", "bank_passbook"}
	}
	return docs
}

// BuildDynamicFormSchema creates an autofillable form schema for ANY MyScheme scheme using
// standard identity fields plus any scheme-specific documents detected.
func BuildDynamicFormSchema(slug string, reqDocs []string) []models.FormFieldSpec {
	// Use curated detailed schemas for flagship schemes when available.
	if slug == "pm-kisan" || slug == "ladli-behna" || slug == "ayushman-bharat" || slug == "pm-mudra" || slug == "pm-awas-gramin" {
		return DefaultFormSchema(slug)
	}

	fields := []models.FormFieldSpec{
		{Key: "applicant_name", LabelEn: "Applicant Full Name", LabelHi: "आवेदक का पूरा नाम", Type: "string", Required: true, VaultPaths: []string{"full_name", "applicant_name"}},
		{Key: "dob", LabelEn: "Date of Birth", LabelHi: "जन्म तिथि", Type: "date", Required: true, VaultPaths: []string{"dob"}},
		{Key: "gender", LabelEn: "Gender", LabelHi: "लिंग", Type: "string", Required: true, VaultPaths: []string{"gender"}},
		{Key: "aadhaar_masked", LabelEn: "Aadhaar Number (Masked)", LabelHi: "आधार संख्या", Type: "string", Required: true, VaultPaths: []string{"masked_id_number"}},
		{Key: "state_code", LabelEn: "State", LabelHi: "राज्य", Type: "string", Required: true, VaultPaths: []string{"state_code", "state"}},
		{Key: "district", LabelEn: "District", LabelHi: "जिला", Type: "string", Required: true, VaultPaths: []string{"district"}},
	}

	docSet := make(map[string]bool, len(reqDocs))
	for _, d := range reqDocs {
		docSet[d] = true
	}
	if docSet["bank_passbook"] {
		fields = append(fields,
			models.FormFieldSpec{Key: "bank_name", LabelEn: "Bank Name", LabelHi: "बैंक का नाम", Type: "string", Required: true, VaultPaths: []string{"bank_name"}},
			models.FormFieldSpec{Key: "bank_account_no", LabelEn: "Bank Account Number", LabelHi: "बैंक खाता संख्या", Type: "string", Required: true, VaultPaths: []string{"account_number"}},
			models.FormFieldSpec{Key: "bank_ifsc", LabelEn: "IFSC Code", LabelHi: "IFSC कोड", Type: "string", Required: true, VaultPaths: []string{"ifsc_code"}},
		)
	}
	if docSet["income_certificate"] {
		fields = append(fields, models.FormFieldSpec{Key: "annual_income_inr", LabelEn: "Annual Family Income (INR)", LabelHi: "वार्षिक आय (₹)", Type: "number", Required: true, VaultPaths: []string{"annual_income_inr"}})
	}
	if docSet["caste_certificate"] {
		fields = append(fields, models.FormFieldSpec{Key: "caste_category", LabelEn: "Caste Category", LabelHi: "जाति श्रेणी", Type: "string", Required: false, VaultPaths: []string{"caste_category"}})
	}
	if docSet["ration_card"] {
		fields = append(fields, models.FormFieldSpec{Key: "ration_card_number", LabelEn: "Ration Card Number", LabelHi: "राशन कार्ड नंबर", Type: "string", Required: true, VaultPaths: []string{"ration_card_number"}})
	}
	if docSet["samagra_id"] {
		fields = append(fields, models.FormFieldSpec{Key: "samagra_id", LabelEn: "Samagra ID", LabelHi: "समग्र आईडी", Type: "string", Required: true, VaultPaths: []string{"samagra_id"}})
	}
	if docSet["land_record"] {
		fields = append(fields,
			models.FormFieldSpec{Key: "khasra_number", LabelEn: "Land Survey / Khasra Number", LabelHi: "खसरा नंबर", Type: "string", Required: true, VaultPaths: []string{"khasra_number"}},
			models.FormFieldSpec{Key: "land_area_hectares", LabelEn: "Land Area (Hectares)", LabelHi: "भूमि क्षेत्रफल", Type: "number", Required: true, VaultPaths: []string{"land_area_hectares"}},
		)
	}
	if docSet["pan"] {
		fields = append(fields, models.FormFieldSpec{Key: "pan_number", LabelEn: "PAN Number", LabelHi: "पैन नंबर", Type: "string", Required: true, VaultPaths: []string{"pan_number"}})
	}
	return fields
}

// InferStateCode maps Indian State/UT names to 2-letter codes.
func InferStateCode(name string) string {
	low := strings.ToLower(strings.TrimSpace(name))
	states := map[string]string{
		"andhra pradesh": "AP", "arunachal pradesh": "AR", "assam": "AS", "bihar": "BR",
		"chhattisgarh": "CG", "goa": "GA", "gujarat": "GJ", "haryana": "HR",
		"himachal pradesh": "HP", "jharkhand": "JH", "karnataka": "KA", "kerala": "KL",
		"madhya pradesh": "MP", "maharashtra": "MH", "manipur": "MN", "meghalaya": "ML",
		"mizoram": "MZ", "nagaland": "NL", "odisha": "OD", "punjab": "PB",
		"rajasthan": "RJ", "sikkim": "SK", "tamil nadu": "TN", "telangana": "TS",
		"tripura": "TR", "uttar pradesh": "UP", "uttarakhand": "UK", "west bengal": "WB",
		"delhi": "DL", "jammu and kashmir": "JK", "ladakh": "LA", "puducherry": "PY",
		"chandigarh": "CH", "lakshadweep": "LD", "andaman": "AN", "dadra": "DN",
	}
	for k, code := range states {
		if strings.Contains(low, k) {
			return code
		}
	}
	return "ALL"
}

func inferPrimaryCategory(tags string) string {
	low := strings.ToLower(tags)
	switch {
	case strings.Contains(low, "agri") || strings.Contains(low, "farmer") || strings.Contains(low, "fish"):
		return "agriculture"
	case strings.Contains(low, "women") || strings.Contains(low, "girl") || strings.Contains(low, "widow"):
		return "women_welfare"
	case strings.Contains(low, "health") || strings.Contains(low, "medical"):
		return "healthcare"
	case strings.Contains(low, "education") || strings.Contains(low, "scholar") || strings.Contains(low, "student"):
		return "education"
	case strings.Contains(low, "housing") || strings.Contains(low, "awas"):
		return "housing"
	case strings.Contains(low, "business") || strings.Contains(low, "msme") || strings.Contains(low, "entrepreneur") || strings.Contains(low, "loan"):
		return "msme_livelihood"
	case strings.Contains(low, "pension") || strings.Contains(low, "senior"):
		return "social_security"
	default:
		return "welfare"
	}
}

func cleanDatasetText(s string) string {
	s = strings.ReplaceAll(s, "�", " ")
	s = strings.ReplaceAll(s, "", " ")
	s = strings.ReplaceAll(s, "", " ")
	s = bulletInsideNumRe.ReplaceAllString(s, "$1$2")
	return strings.TrimSpace(s)
}

var bulletInsideNumRe = regexp.MustCompile(`([0-9][,0-9.]*)\s*•\s*([0-9]+)`)

func applyFlagshipMetadataOverlay(scheme *models.Scheme) {
	if scheme == nil {
		return
	}
	overlays := map[string]struct {
		NameHi    string
		SummaryHi string
		Category  string
	}{
		"ssy": {
			NameHi:    "सुकन्या समृद्धि योजना (SSY)",
			SummaryHi: "10 वर्ष से कम उम्र की बालिका के लिए कर-मुक्त बचत खाता एवं उच्च ब्याज दर सुरक्षा।",
			Category:  "women_welfare",
		},
		"apy": {
			NameHi:    "अटल पेंशन योजना (APY)",
			SummaryHi: "18 से 40 वर्ष के असंगठित क्षेत्र के नागरिकों के लिए 60 वर्ष की आयु के बाद ₹1,000 से ₹5,000 मासिक गारंटीड पेंशन।",
			Category:  "social_security",
		},
		"pmv": {
			NameHi:    "पीएम विश्वकर्मा योजना (PMV)",
			SummaryHi: "पारंपरिक कारीगरों और शिल्पकारों को कौशल प्रशिक्षण, ₹15,000 टूलकिट सहायता और रियायती ऋण।",
			Category:  "msme_livelihood",
		},
		"pmuy": {
			NameHi:    "प्रधानमंत्री उज्ज्वला योजना (PMUY)",
			SummaryHi: "गरीब परिवार की वयस्क महिलाओं को निःशुल्क एलपीजी गैस कनेक्शन (₹1,600 सहायता)।",
			Category:  "women_welfare",
		},
		"pmuy2": {
			NameHi:    "प्रधानमंत्री उज्ज्वला योजना 2.0 (PMUY 2.0)",
			SummaryHi: "पात्र परिवार की वयस्क महिलाओं को बिना सुरक्षा जमा के एलपीजी कनेक्शन, पहला रिफिल व चूल्हा सहायता।",
			Category:  "women_welfare",
		},
		"mgnrega": {
			NameHi:    "महात्मा गांधी राष्ट्रीय ग्रामीण रोजगार गारंटी अधिनियम (मनरेगा)",
			SummaryHi: "ग्रामीण परिवारों के वयस्क सदस्यों को प्रति वर्ष 100 दिनों के अकुशल शारीरिक रोजगार की कानूनी गारंटी।",
			Category:  "employment",
		},
		"nsap-ignoaps": {
			NameHi:    "इंदिरा गांधी राष्ट्रीय वृद्धावस्था पेंशन योजना (NSAP)",
			SummaryHi: "गरीबी रेखा से नीचे (BPL) 60 वर्ष या उससे अधिक आयु के वरिष्ठ नागरिकों को मासिक वृद्धावस्था पेंशन।",
			Category:  "social_security",
		},
		"pmfby": {
			NameHi:    "प्रधानमंत्री फसल बीमा योजना (PMFBY)",
			SummaryHi: "खरीफ और रबी फसलों के प्राकृतिक आपदा या कीट नुकसान पर किसानों को व्यापक फसल बीमा सुरक्षा।",
			Category:  "agriculture",
		},
		"csspostmsossi": {
			NameHi:    "ओबीसी छात्रों के लिए पोस्ट-मैट्रिक छात्रवृत्ति योजना",
			SummaryHi: "भारत में अध्ययनरत ओबीसी छात्रों को ट्यूशन शुल्क और रखरखाव भत्ते हेतु वित्तीय सहायता।",
			Category:  "education",
		},
		"pmmvy": {
			NameHi:    "प्रधानमंत्री मातृ वंदना योजना (PMMVY)",
			SummaryHi: "गर्भवती एवं स्तनपान कराने वाली माताओं को मजदूरी क्षतिपूर्ति एवं पोषण हेतु मातृत्व नकद सहायता।",
			Category:  "women_welfare",
		},
		"kcc": {
			NameHi:    "किसान क्रेडिट कार्ड (KCC)",
			SummaryHi: "किसानों को खेती, बीज, खाद और कृषि आवश्यकताओं हेतु सस्ते ब्याज पर अल्पकालिक कृषि ऋण।",
			Category:  "agriculture",
		},
		"pmmy": {
			NameHi:    "प्रधानमंत्री मुद्रा योजना (PMMY)",
			SummaryHi: "सूक्ष्म एवं लघु उद्यमों को शिशु, किशोर और तरुण श्रेणियों में गैर-कृषि व्यवसाय ऋण।",
			Category:  "msme_livelihood",
		},
	}
	if ov, ok := overlays[scheme.Slug]; ok {
		scheme.NameHi = ov.NameHi
		scheme.BenefitSummaryHi = ov.SummaryHi
		if ov.Category != "" {
			scheme.Category = ov.Category
		}
	}
}

func firstCleanSentence(s string, maxLen int) string {
	s = cleanDatasetText(strings.ReplaceAll(s, "\n", " "))
	if s == "" || strings.EqualFold(s, "Not Available") {
		return ""
	}
	if len(s) > maxLen {
		return s[:maxLen-3] + "..."
	}
	return s
}
