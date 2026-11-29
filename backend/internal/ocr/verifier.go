package ocr

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
)

// EvaluateSingleDocument checks image quality, certificate expiry, and format rules
// on an individual Document Vault item.
func EvaluateSingleDocument(doc *models.CitizenDocument, now time.Time) []models.ValidationWarning {
	var warnings []models.ValidationWarning

	if doc.ImageQuality != "" && doc.ImageQuality != "good" {
		warnings = append(warnings, models.ValidationWarning{
			Code:        "LOW_IMAGE_CLARITY",
			Severity:    "HIGH",
			MessageEn:   fmt.Sprintf("Document image quality is '%s'. Please re-upload a clear photo to avoid portal rejection.", doc.ImageQuality),
			MessageHi:   "दस्तावेज़ की फोटो साफ नहीं है। आवेदन अस्वीकृति से बचने के लिए कृपया साफ फोटो दोबारा अपलोड करें।",
			RelatedDocs: []string{doc.DocType},
		})
	}

	if doc.ExpiresAt != "" {
		if exp, err := time.Parse("2006-01-02", doc.ExpiresAt); err == nil {
			if exp.Before(now.Truncate(24 * time.Hour)) {
				warnings = append(warnings, models.ValidationWarning{
					Code:        "DOCUMENT_EXPIRED",
					Severity:    "HIGH",
					MessageEn:   fmt.Sprintf("%s expired on %s. Renew before submitting applications.", humanDocLabel(doc.DocType), doc.ExpiresAt),
					MessageHi:   fmt.Sprintf("%s की वैधता %s को समाप्त हो चुकी है। आवेदन से पहले नया प्रमाणपत्र बनवाएं।", humanDocLabelHi(doc.DocType), doc.ExpiresAt),
					RelatedDocs: []string{doc.DocType},
				})
			}
		}
	} else if doc.DocType == "income_certificate" && doc.IssuedAt != "" {
		if issued, err := time.Parse("2006-01-02", doc.IssuedAt); err == nil {
			if now.Sub(issued) > 365*24*time.Hour {
				warnings = append(warnings, models.ValidationWarning{
					Code:        "INCOME_CERTIFICATE_STALE",
					Severity:    "HIGH",
					MessageEn:   fmt.Sprintf("Income certificate issued on %s is over 1 year old and is likely invalid in most states.", doc.IssuedAt),
					MessageHi:   fmt.Sprintf("आय प्रमाणपत्र (%s) 1 वर्ष से अधिक पुराना है और अमान्य हो सकता है।", doc.IssuedAt),
					RelatedDocs: []string{doc.DocType},
				})
			}
		}
	}

	if doc.DocType == "bank_passbook" {
		if ifsc, ok := doc.ExtractedData["ifsc_code"].(string); ok && ifsc != "" && !IsValidIFSC(ifsc) {
			warnings = append(warnings, models.ValidationWarning{
				Code:        "INVALID_IFSC_FORMAT",
				Severity:    "HIGH",
				MessageEn:   fmt.Sprintf("Extracted IFSC code '%s' does not match standard 11-character format.", ifsc),
				MessageHi:   fmt.Sprintf("बैंक पासबुक का IFSC कोड '%s' सही प्रारूप में नहीं है।", ifsc),
				RelatedDocs: []string{doc.DocType},
			})
		}
	}

	return warnings
}

// VerifyVaultConsistency compares fields across all documents in a citizen's vault
// to catch common rejection triggers (like Aadhaar vs Bank Passbook name mismatch).
func VerifyVaultConsistency(docs []models.CitizenDocument, now time.Time) []models.ValidationWarning {
	var all []models.ValidationWarning
	seenCodes := make(map[string]struct{})
	addWarning := func(w models.ValidationWarning) {
		key := w.Code + ":" + strings.Join(w.RelatedDocs, ",")
		if _, exists := seenCodes[key]; exists {
			return
		}
		seenCodes[key] = struct{}{}
		all = append(all, w)
	}

	var aadhaarDoc *models.CitizenDocument
	for i := range docs {
		doc := &docs[i]
		for _, w := range EvaluateSingleDocument(doc, now) {
			addWarning(w)
		}
		if doc.DocType == "aadhaar" {
			aadhaarDoc = doc
		}
	}

	if aadhaarDoc != nil {
		aadhaarName, _ := aadhaarDoc.ExtractedData["full_name"].(string)
		for i := range docs {
			other := &docs[i]
			if other.ID == aadhaarDoc.ID {
				continue
			}
			otherName, _ := other.ExtractedData["full_name"].(string)
			if aadhaarName != "" && otherName != "" {
				sim := NameSimilarity(aadhaarName, otherName)
				if sim < 0.82 {
					addWarning(models.ValidationWarning{
						Code:      "NAME_MISMATCH_ACROSS_DOCS",
						Severity:  "MEDIUM",
						MessageEn: fmt.Sprintf("Name mismatch: Aadhaar has '%s' while %s has '%s'. DBT/portal verification may fail.", aadhaarName, humanDocLabel(other.DocType), otherName),
						MessageHi: fmt.Sprintf("नाम में अंतर: आधार में '%s' और %s में '%s' दर्ज है। डीबीटी/आवेदन अटक सकता है।", aadhaarName, humanDocLabelHi(other.DocType), otherName),
						RelatedDocs: []string{"aadhaar", other.DocType},
					})
				}
			}
		}
	}

	return all
}

// HighestSeverity returns the worst warning level among a list of warnings.
func HighestSeverity(warnings []models.ValidationWarning) string {
	highest := "LOW"
	for _, w := range warnings {
		if w.Severity == "HIGH" {
			return "HIGH"
		}
		if w.Severity == "MEDIUM" {
			highest = "MEDIUM"
		}
	}
	return highest
}

// NameSimilarity computes normalized Levenshtein similarity (0.0 to 1.0)
// after stripping honorifics and normalizing whitespace.
func NameSimilarity(a, b string) float64 {
	na := normalizePersonName(a)
	nb := normalizePersonName(b)
	if na == "" || nb == "" {
		return 1.0
	}
	if na == nb {
		return 1.0
	}
	dist := levenshtein(na, nb)
	maxLen := math.Max(float64(len(na)), float64(len(nb)))
	if maxLen == 0 {
		return 1.0
	}
	return 1.0 - (float64(dist) / maxLen)
}

func normalizePersonName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	replacer := strings.NewReplacer(".", " ", ",", " ", "-", " ")
	s = replacer.Replace(s)
	tokens := strings.Fields(s)
	filtered := make([]string, 0, len(tokens))
	for _, t := range tokens {
		switch t {
		case "shri", "smt", "kumari", "mr", "mrs", "ms", "ku":
			continue
		default:
			filtered = append(filtered, t)
		}
	}
	return strings.Join(filtered, " ")
}

func levenshtein(a, b string) int {
	ra := []rune(a)
	rb := []rune(b)
	if len(ra) == 0 {
		return len(rb)
	}
	if len(rb) == 0 {
		return len(ra)
	}
	prev := make([]int, len(rb)+1)
	curr := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		curr[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			m := del
			if ins < m {
				m = ins
			}
			if sub < m {
				m = sub
			}
			curr[j] = m
		}
		prev, curr = curr, prev
	}
	return prev[len(rb)]
}

func humanDocLabel(docType string) string {
	switch docType {
	case "aadhaar":
		return "Aadhaar Card"
	case "bank_passbook":
		return "Bank Passbook"
	case "income_certificate":
		return "Income Certificate"
	case "caste_certificate":
		return "Caste Certificate"
	case "land_record":
		return "Land Record (Khatauni)"
	case "ration_card":
		return "Ration Card"
	case "domicile_certificate":
		return "Domicile Certificate"
	case "pan":
		return "PAN Card"
	default:
		return docType
	}
}

func humanDocLabelHi(docType string) string {
	switch docType {
	case "aadhaar":
		return "आधार कार्ड"
	case "bank_passbook":
		return "बैंक पासबुक"
	case "income_certificate":
		return "आय प्रमाणपत्र"
	case "caste_certificate":
		return "जाति प्रमाणपत्र"
	case "land_record":
		return "खतौनी / भूमि रिकॉर्ड"
	case "ration_card":
		return "राशन कार्ड"
	case "domicile_certificate":
		return "निवास प्रमाणपत्र"
	case "pan":
		return "पैन कार्ड"
	default:
		return docType
	}
}
