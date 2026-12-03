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

func TestParseOCRTextFieldsAndLineupCatalog(t *testing.T) {
	raw := "Samagra Family ID: 104829315\nName: Sunita Devi\nCaste: OBC\nAadhaar: 1234 5678 9012"
	docType, fields, _ := ocr.ParseOCRTextFields(raw, "scan.txt", "auto")
	if docType != "samagra_id" {
		t.Fatalf("expected detected docType samagra_id, got %q", docType)
	}
	if fields["samagra_id"] != "104829315" {
		t.Fatalf("expected samagra_id 104829315, got %v", fields["samagra_id"])
	}
	if fields["masked_id_number"] != "XXXX-XXXX-9012" {
		t.Fatalf("expected masked aadhaar XXXX-XXXX-9012, got %v", fields["masked_id_number"])
	}

	lineup := ocr.BuildCitizenLineup([]models.CitizenDocument{
		{ID: "d1", DocType: "aadhaar", IsVerifiedByUser: true},
		{ID: "d2", DocType: "samagra_id", IsVerifiedByUser: false},
	})
	if len(lineup) < 9 {
		t.Fatalf("expected full document lineup >= 9 slots, got %d", len(lineup))
	}
	statusByType := map[string]string{}
	for _, item := range lineup {
		statusByType[item.DocType] = item.Status
	}
	if statusByType["aadhaar"] != "verified" || statusByType["samagra_id"] != "pending_verify" || statusByType["caste_certificate"] != "missing" {
		t.Fatalf("unexpected lineup statuses: %+v", statusByType)
	}
}

func TestSanitizeExtractedFields_PreservesBankAccountAndSamagraID(t *testing.T) {
	sanitized := ocr.SanitizeExtractedFields("bank_passbook", map[string]any{
		"account_number":  "309182736455",
		"bank_account_no": "998877665544",
		"samagra_id":      "104829315012",
		"address":         "Ward 4 Near Temple Aadhaar 123456789012 Sehore",
		"ifsc_code":       "sbin0001234",
	})

	if sanitized["account_number"] != "309182736455" {
		t.Fatalf("12-digit bank account_number was wrongly masked as Aadhaar: %v", sanitized["account_number"])
	}
	if sanitized["bank_account_no"] != "998877665544" {
		t.Fatalf("12-digit bank_account_no was wrongly masked as Aadhaar: %v", sanitized["bank_account_no"])
	}
	if sanitized["samagra_id"] != "104829315012" {
		t.Fatalf("samagra_id was wrongly masked: %v", sanitized["samagra_id"])
	}
	if sanitized["address"] != "Ward 4 Near Temple Aadhaar XXXX-XXXX-9012 Sehore" {
		t.Fatalf("expected free-text Aadhaar in address to be masked, got %v", sanitized["address"])
	}
	if sanitized["ifsc_code"] != "SBIN0001234" {
		t.Fatalf("expected uppercase IFSC, got %v", sanitized["ifsc_code"])
	}
}
