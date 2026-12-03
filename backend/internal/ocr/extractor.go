package ocr

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	aadhaar12DigitRegex = regexp.MustCompile(`\b(\d{4})[\s-]?(\d{4})[\s-]?(\d{4})\b`)
	ifscRegex           = regexp.MustCompile(`^[A-Z]{4}0[A-Z0-9]{6}$`)
)

// MaskAadhaarString redacts any 12-digit Aadhaar sequence into XXXX-XXXX-<last4>.
func MaskAadhaarString(input string) string {
	return aadhaar12DigitRegex.ReplaceAllStringFunc(input, func(match string) string {
		digits := strings.ReplaceAll(strings.ReplaceAll(match, " ", ""), "-", "")
		if len(digits) != 12 {
			return match
		}
		return fmt.Sprintf("XXXX-XXXX-%s", digits[8:])
	})
}

// SanitizeExtractedFields enforces PII masking across all extracted document fields
// before data is persisted in Postgres or returned to clients.
func SanitizeExtractedFields(docType string, fields map[string]any) map[string]any {
	if fields == nil {
		return map[string]any{}
	}
	sanitized := make(map[string]any, len(fields))
	for k, v := range fields {
		switch val := v.(type) {
		case string:
			trimmed := strings.TrimSpace(val)
			if k == "ifsc_code" {
				trimmed = strings.ToUpper(trimmed)
			}
			// Never mistake a valid bank account or Samagra ID for Aadhaar, while masking 12-digit
			// Aadhaar sequences everywhere else (including free text, address, and previews).
			if k != "account_number" && k != "bank_account_no" && k != "samagra_id" {
				trimmed = MaskAadhaarString(trimmed)
				if (docType == "aadhaar" || strings.Contains(k, "aadhaar")) && len(trimmed) == 12 && isAllDigits(trimmed) {
					trimmed = "XXXX-XXXX-" + trimmed[8:]
				}
			}
			sanitized[k] = trimmed
		default:
			sanitized[k] = v
		}
	}
	if masked, ok := sanitized["aadhaar_number"].(string); ok {
		sanitized["masked_id_number"] = MaskAadhaarString(masked)
		delete(sanitized, "aadhaar_number")
	}
	return sanitized
}

// IsValidIFSC validates Indian bank IFSC codes (11 characters, 5th char '0').
func IsValidIFSC(code string) bool {
	return ifscRegex.MatchString(strings.ToUpper(strings.TrimSpace(code)))
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
