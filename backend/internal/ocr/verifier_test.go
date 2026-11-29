package ocr_test

import (
	"testing"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/ocr"
)

func TestMaskAadhaarStringAndSanitize(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"spaced aadhaar", "Aadhaar 1234 5678 9012 verified", "Aadhaar XXXX-XXXX-9012 verified"},
		{"dashed aadhaar", "9876-5432-1098", "XXXX-XXXX-1098"},
		{"compact aadhaar", "432187654821", "XXXX-XXXX-4821"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ocr.MaskAadhaarString(tc.in)
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}

	sanitized := ocr.SanitizeExtractedFields("aadhaar", map[string]any{
		"aadhaar_number": "123456784821",
		"ifsc_code":      "sbin0004321",
	})
	if sanitized["masked_id_number"] != "XXXX-XXXX-4821" {
		t.Fatalf("expected masked_id_number XXXX-XXXX-4821, got %v", sanitized["masked_id_number"])
	}
	if _, exists := sanitized["aadhaar_number"]; exists {
		t.Fatalf("raw aadhaar_number key must be removed after sanitization")
	}
	if sanitized["ifsc_code"] != "SBIN0004321" {
		t.Fatalf("expected uppercased IFSC, got %v", sanitized["ifsc_code"])
	}
}

func TestVerifyVaultConsistency_FlagsMismatchAndExpiry(t *testing.T) {
	now := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	docs := []models.CitizenDocument{
		{
			ID: "d1", DocType: "aadhaar", ImageQuality: "good",
			ExtractedData: map[string]any{"full_name": "Sunita Devi"},
		},
		{
			ID: "d2", DocType: "bank_passbook", ImageQuality: "good",
			ExtractedData: map[string]any{"full_name": "Sunita Verma", "ifsc_code": "SBIN0004321"},
		},
		{
			ID: "d3", DocType: "income_certificate", ImageQuality: "good",
			IssuedAt: "2024-01-01", ExpiresAt: "2025-01-01",
			ExtractedData: map[string]any{"full_name": "Sunita Devi", "annual_income_inr": 80000},
		},
	}

	warnings := ocr.VerifyVaultConsistency(docs, now)
	codes := map[string]bool{}
	for _, w := range warnings {
		codes[w.Code] = true
	}

	if !codes["NAME_MISMATCH_ACROSS_DOCS"] {
		t.Fatalf("expected NAME_MISMATCH_ACROSS_DOCS warning, got %+v", warnings)
	}
	if !codes["DOCUMENT_EXPIRED"] {
		t.Fatalf("expected DOCUMENT_EXPIRED warning, got %+v", warnings)
	}
	if ocr.HighestSeverity(warnings) != "HIGH" {
		t.Fatalf("expected HIGH severity overall, got %s", ocr.HighestSeverity(warnings))
	}
}
