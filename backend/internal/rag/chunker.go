package rag

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
)

// ParsedScheme bundles structured scheme catalog metadata and text chunks
// parsed from a Markdown guideline file in backend/data/schemes/.
type ParsedScheme struct {
	Scheme models.Scheme
	Chunks []models.SchemeChunk
}

// LoadSchemesFromDir scans all *.md scheme guideline files and builds
// structured metadata plus overlapping RAG chunks.
func LoadSchemesFromDir(dir string) ([]ParsedScheme, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read schemes dir %q: %w", dir, err)
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	var results []ParsedScheme
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read scheme file %q: %w", path, err)
		}
		parsed, err := ParseSchemeMarkdown(string(raw), entry.Name())
		if err != nil {
			return nil, fmt.Errorf("parse scheme file %q: %w", path, err)
		}
		results = append(results, parsed)
	}
	return results, nil
}

// ParseSchemeMarkdown extracts scheme metadata and chunks sections with overlap.
func ParseSchemeMarkdown(markdown, filename string) (ParsedScheme, error) {
	now := time.Now().UTC()
	lines := strings.Split(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n")

	slug := strings.TrimSuffix(filename, filepath.Ext(filename))
	scheme := models.Scheme{
		Slug:         slug,
		Level:        "central",
		StateCode:    "ALL",
		Category:     "welfare",
		IsActive:     true,
		RequiredDocs: []string{},
		EligibilityRules: map[string]any{
			"source_file": filename,
		},
		CreatedAt: now,
		UpdatedAt: now,
	}

	type section struct {
		title string
		lines []string
	}
	var sections []section
	var current *section

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# ") && scheme.NameEn == "" {
			scheme.NameEn = strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
			continue
		}
		if strings.HasPrefix(trimmed, "## ") {
			if current != nil {
				sections = append(sections, *current)
			}
			current = &section{title: strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))}
			continue
		}
		if current == nil {
			// Parse top-level bullet metadata before first ## section.
			if strings.HasPrefix(trimmed, "- **") {
				parseMetaBullet(trimmed, &scheme)
			}
			continue
		}
		current.lines = append(current.lines, line)
	}
	if current != nil {
		sections = append(sections, *current)
	}

	for _, sec := range sections {
		body := strings.TrimSpace(strings.Join(sec.lines, "\n"))
		if strings.EqualFold(sec.title, "Benefits") {
			parseBenefitSection(body, &scheme)
		}
		if strings.EqualFold(sec.title, "Required Documents") {
			parseRequiredDocs(body, &scheme)
		}
	}

	scheme.FormSchema = DefaultFormSchema(scheme.Slug)
	scheme.EligibilityRules = DefaultEligibilityRules(scheme.Slug, scheme.EligibilityRules)

	var chunks []models.SchemeChunk
	chunkIdx := 0
	for _, sec := range sections {
		body := strings.TrimSpace(strings.Join(sec.lines, "\n"))
		if body == "" {
			continue
		}
		subChunks := ChunkTextWithOverlap(body, 1500, 260)
		for _, text := range subChunks {
			contentWithHeader := fmt.Sprintf("[Scheme: %s (%s) | Level: %s | State: %s | Section: %s]\n%s",
				scheme.NameEn, scheme.Slug, scheme.Level, scheme.StateCode, sec.title, text)
			chunks = append(chunks, models.SchemeChunk{
				SchemeSlug:   scheme.Slug,
				SchemeNameEn: scheme.NameEn,
				SchemeNameHi: scheme.NameHi,
				ChunkIndex:   chunkIdx,
				SectionTitle: sec.title,
				Content:      contentWithHeader,
				Metadata: map[string]any{
					"slug":       scheme.Slug,
					"level":      scheme.Level,
					"state_code": scheme.StateCode,
					"category":   scheme.Category,
					"section":    sec.title,
				},
			})
			chunkIdx++
		}
	}

	return ParsedScheme{
		Scheme: scheme,
		Chunks: chunks,
	}, nil
}

// ChunkTextWithOverlap splits text cleanly on rune/paragraph/word boundaries so multi-byte
// Indic scripts (Devanagari, Tamil, Bengali, etc.) never suffer mid-codepoint UTF-8 corruption.
func ChunkTextWithOverlap(text string, maxChars, overlap int) []string {
	text = strings.TrimSpace(text)
	runes := []rune(text)
	if len(runes) <= maxChars {
		return []string{text}
	}

	var chunks []string
	start := 0
	for start < len(runes) {
		end := start + maxChars
		if end >= len(runes) {
			chunk := strings.TrimSpace(string(runes[start:]))
			if chunk != "" {
				chunks = append(chunks, chunk)
			}
			break
		}
		// Backtrack on rune boundaries to nearest newline or space.
		cut := end
		for cut > start+maxChars/2 {
			if runes[cut] == '\n' || runes[cut] == ' ' {
				break
			}
			cut--
		}
		if cut <= start+maxChars/2 {
			cut = end
		}
		chunk := strings.TrimSpace(string(runes[start:cut]))
		if chunk != "" {
			chunks = append(chunks, chunk)
		}
		nextStart := cut - overlap
		if nextStart <= start {
			nextStart = cut
		}
		start = nextStart
	}
	return chunks
}

func parseMetaBullet(line string, s *models.Scheme) {
	// Format: - **Key**: Value
	clean := strings.TrimPrefix(line, "- **")
	parts := strings.SplitN(clean, "**:", 2)
	if len(parts) != 2 {
		return
	}
	key := strings.ToLower(strings.TrimSpace(parts[0]))
	val := strings.TrimSpace(parts[1])
	switch key {
	case "slug":
		s.Slug = val
	case "ministry":
		s.Ministry = val
	case "level":
		s.Level = strings.ToLower(val)
	case "state code":
		s.StateCode = strings.ToUpper(val)
	case "category":
		s.Category = strings.ToLower(val)
	case "hindi name":
		s.NameHi = val
	}
}

func parseBenefitSection(body string, s *models.Scheme) {
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.Contains(trimmed, "**Hindi Summary**:") {
			parts := strings.SplitN(trimmed, "**Hindi Summary**:", 2)
			if len(parts) == 2 {
				s.BenefitSummaryHi = strings.TrimSpace(parts[1])
			}
		} else if strings.Contains(trimmed, "**Financial Benefit**:") || strings.Contains(trimmed, "**Health Cover**:") || strings.Contains(trimmed, "**Unit Assistance**:") || strings.Contains(trimmed, "**Collateral-Free Business Loan Categories**:") {
			if idx := strings.Index(trimmed, ":"); idx >= 0 && s.BenefitSummaryEn == "" {
				s.BenefitSummaryEn = strings.TrimSpace(trimmed[idx+1:])
			}
		}
	}
	if s.BenefitSummaryEn == "" {
		s.BenefitSummaryEn = strings.Split(body, "\n")[0]
	}
}

func parseRequiredDocs(body string, s *models.Scheme) {
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "- **") {
			continue
		}
		rest := strings.TrimPrefix(trimmed, "- **")
		parts := strings.SplitN(rest, "**:", 2)
		if len(parts) < 1 {
			continue
		}
		docType := strings.TrimSpace(parts[0])
		if strings.Contains(strings.ToLower(trimmed), "(optional") {
			continue
		}
		s.RequiredDocs = append(s.RequiredDocs, docType)
	}
}

// DefaultFormSchema returns the structured official application fields for each seeded scheme,
// specifying exact VaultPaths so Autofill pulls data automatically from pre-uploaded docs.
func DefaultFormSchema(slug string) []models.FormFieldSpec {
	commonIdentity := []models.FormFieldSpec{
		{Key: "applicant_name", LabelEn: "Applicant Full Name", LabelHi: "आवेदक का पूरा नाम", Type: "string", Required: true, VaultPaths: []string{"full_name", "applicant_name"}},
		{Key: "father_or_spouse_name", LabelEn: "Father / Spouse Name", LabelHi: "पिता / पति का नाम", Type: "string", Required: false, VaultPaths: []string{"father_or_spouse_name"}},
		{Key: "dob", LabelEn: "Date of Birth", LabelHi: "जन्म तिथि", Type: "date", Required: true, VaultPaths: []string{"dob"}},
		{Key: "gender", LabelEn: "Gender", LabelHi: "लिंग", Type: "string", Required: true, VaultPaths: []string{"gender"}},
		{Key: "aadhaar_masked", LabelEn: "Aadhaar Number (Masked)", LabelHi: "आधार संख्या", Type: "string", Required: true, VaultPaths: []string{"masked_id_number", "aadhaar_masked"}},
		{Key: "state_code", LabelEn: "State", LabelHi: "राज्य", Type: "string", Required: true, VaultPaths: []string{"state_code", "state"}},
		{Key: "district", LabelEn: "District", LabelHi: "जिला", Type: "string", Required: true, VaultPaths: []string{"district"}},
	}

	bankFields := []models.FormFieldSpec{
		{Key: "bank_name", LabelEn: "Bank Name", LabelHi: "बैंक का नाम", Type: "string", Required: true, VaultPaths: []string{"bank_name"}},
		{Key: "bank_account_no", LabelEn: "Bank Account Number", LabelHi: "बैंक खाता संख्या", Type: "string", Required: true, VaultPaths: []string{"account_number", "bank_account_no"}},
		{Key: "bank_ifsc", LabelEn: "IFSC Code", LabelHi: "IFSC कोड", Type: "string", Required: true, VaultPaths: []string{"ifsc_code", "bank_ifsc"}},
	}

	switch slug {
	case "pm-kisan":
		fields := append([]models.FormFieldSpec{}, commonIdentity...)
		fields = append(fields, bankFields...)
		fields = append(fields,
			models.FormFieldSpec{Key: "khasra_number", LabelEn: "Land Survey / Khasra Number", LabelHi: "खसरा / खतौनी नंबर", Type: "string", Required: true, VaultPaths: []string{"khasra_number"}},
			models.FormFieldSpec{Key: "land_area_hectares", LabelEn: "Cultivable Land Area (Hectares)", LabelHi: "कृषि भूमि क्षेत्रफल (हेक्टेयर)", Type: "number", Required: true, VaultPaths: []string{"land_area_hectares"}},
			models.FormFieldSpec{Key: "family_govt_employee_or_taxpayer", LabelEn: "Family Govt Employee or Income Tax Payer?", LabelHi: "परिवार में सरकारी नौकरी या आयकरदाता?", Type: "boolean", Required: true, VaultPaths: []string{"family_govt_employee_or_taxpayer"}},
		)
		return fields
	case "ladli-behna":
		fields := append([]models.FormFieldSpec{}, commonIdentity...)
		fields = append(fields, bankFields...)
		fields = append(fields,
			models.FormFieldSpec{Key: "samagra_id", LabelEn: "Samagra ID / Family ID", LabelHi: "समग्र आईडी", Type: "string", Required: true, VaultPaths: []string{"samagra_id"}},
			models.FormFieldSpec{Key: "annual_income_inr", LabelEn: "Annual Family Income (INR)", LabelHi: "वार्षिक पारिवारिक आय (₹)", Type: "number", Required: true, VaultPaths: []string{"annual_income_inr"}},
			models.FormFieldSpec{Key: "marital_status", LabelEn: "Marital Status", LabelHi: "वैवाहिक स्थिति", Type: "string", Required: true, VaultPaths: []string{"marital_status"}},
			models.FormFieldSpec{Key: "owns_four_wheeler_or_excess_land", LabelEn: "Owns 4-Wheeler or >5 Acres Land?", LabelHi: "चार पहिया वाहन या 5 एकड़ से अधिक भूमि?", Type: "boolean", Required: true, VaultPaths: []string{"owns_four_wheeler_or_excess_land"}},
		)
		return fields
	case "ayushman-bharat":
		fields := append([]models.FormFieldSpec{}, commonIdentity...)
		fields = append(fields,
			models.FormFieldSpec{Key: "ration_card_number", LabelEn: "Ration Card / Family ID", LabelHi: "राशन कार्ड / परिवार आईडी", Type: "string", Required: true, VaultPaths: []string{"ration_card_number", "masked_id_number"}},
			models.FormFieldSpec{Key: "annual_income_inr", LabelEn: "Annual Household Income (INR)", LabelHi: "वार्षिक पारिवारिक आय (₹)", Type: "number", Required: false, VaultPaths: []string{"annual_income_inr"}},
			models.FormFieldSpec{Key: "family_member_count", LabelEn: "Total Family Members", LabelHi: "परिवार के कुल सदस्य", Type: "number", Required: true, VaultPaths: []string{"family_member_count"}},
		)
		return fields
	case "pm-mudra":
		fields := append([]models.FormFieldSpec{}, commonIdentity...)
		fields = append(fields, bankFields...)
		fields = append(fields,
			models.FormFieldSpec{Key: "pan_number", LabelEn: "PAN Number", LabelHi: "पैन नंबर", Type: "string", Required: true, VaultPaths: []string{"pan_number"}},
			models.FormFieldSpec{Key: "business_activity", LabelEn: "Business / Enterprise Activity", LabelHi: "व्यवसाय का प्रकार", Type: "string", Required: true, VaultPaths: []string{"business_activity", "occupation"}},
			models.FormFieldSpec{Key: "requested_loan_amount_inr", LabelEn: "Requested Mudra Loan (INR)", LabelHi: "मांगी गई ऋण राशि (₹)", Type: "number", Required: true, VaultPaths: []string{"requested_loan_amount_inr"}},
			models.FormFieldSpec{Key: "has_existing_loan_default", LabelEn: "Any Previous Bank Loan Default?", LabelHi: "पिछला कोई बैंक ऋण बकाया/डिफ़ॉल्ट?", Type: "boolean", Required: true, VaultPaths: []string{"has_existing_loan_default"}},
		)
		return fields
	case "pm-awas-gramin":
		fields := append([]models.FormFieldSpec{}, commonIdentity...)
		fields = append(fields, bankFields...)
		fields = append(fields,
			models.FormFieldSpec{Key: "ration_card_number", LabelEn: "Ration Card / Job Card ID", LabelHi: "राशन कार्ड / जॉब कार्ड नंबर", Type: "string", Required: true, VaultPaths: []string{"ration_card_number"}},
			models.FormFieldSpec{Key: "annual_income_inr", LabelEn: "Annual Household Income (INR)", LabelHi: "वार्षिक पारिवारिक आय (₹)", Type: "number", Required: true, VaultPaths: []string{"annual_income_inr"}},
			models.FormFieldSpec{Key: "current_housing_kutcha_or_houseless", LabelEn: "Living in Kutcha House or Houseless?", LabelHi: "कच्चा मकान या बेघर स्थिति?", Type: "boolean", Required: true, VaultPaths: []string{"current_housing_kutcha_or_houseless"}},
		)
		return fields
	default:
		return commonIdentity
	}
}

// DefaultEligibilityRules populates structured rule thresholds for deterministic risk checking.
func DefaultEligibilityRules(slug string, base map[string]any) map[string]any {
	rules := make(map[string]any, len(base)+4)
	for k, v := range base {
		rules[k] = v
	}
	switch slug {
	case "ladli-behna":
		rules["required_gender"] = "Female"
		rules["required_state"] = "MP"
		rules["max_annual_income_inr"] = 250000
		rules["min_age"] = 21
		rules["max_age"] = 59
	case "pm-kisan":
		rules["requires_land_record"] = true
		rules["min_age"] = 18
	case "pm-awas-gramin":
		rules["max_annual_income_inr"] = 180000
	case "pm-mudra":
		rules["max_loan_inr"] = 1000000
		rules["min_age"] = 18
	}
	return rules
}
