package gemini

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestDemoFallbackOCR_NeverInjectsPlaceholderPersonas(t *testing.T) {
	ai := NewDemoFallbackClient(1536)

	// Valid PNG bytes with zero extractable text must NOT populate synthetic "Ramesh Patel" fields.
	minimalPNG := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53,
		0xde, 0x00, 0x00, 0x00, 0x0c, 0x49, 0x44, 0x41,
		0x54, 0x08, 0xd7, 0x63, 0xf8, 0xcf, 0xc0, 0x00,
		0x00, 0x03, 0x01, 0x01, 0x00, 0x18, 0xdd, 0x8d,
		0xb0, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e,
		0x44, 0xae, 0x42, 0x60, 0x82,
	}

	res, err := ai.ExtractDocumentOCR(context.Background(), "citizen_aadhaar.png", "image/png", minimalPNG, "aadhaar")
	if err != nil {
		t.Fatalf("ExtractDocumentOCR error: %v", err)
	}
	if len(res.ExtractedFields) != 0 {
		t.Fatalf("expected 0 extracted fields on unparsed binary PNG, got placeholder/extra fields: %+v", res.ExtractedFields)
	}
	if res.ImageQuality != "unreadable" {
		t.Fatalf("expected unreadable image_quality when zero text extracted, got %q", res.ImageQuality)
	}
}

func TestSanitizeGeminiErr_RedactsAPIKeys(t *testing.T) {
	rawErr := errors.New(`Post "https://generativelanguage.googleapis.com/v1beta/models/gemini-2.5-flash:generateContent?key=AIzaSyDummySecretKey1234567890abcd": 403 Forbidden (key AIzaSyAnotherLeak9999999999999)`)
	clean := sanitizeGeminiErr(rawErr).Error()
	if strings.Contains(clean, "AIzaSy") || strings.Contains(clean, "DummySecretKey") || strings.Contains(clean, "AnotherLeak") {
		t.Fatalf("API key leaked after sanitization: %s", clean)
	}
	if !strings.Contains(clean, "[REDACTED]") {
		t.Fatalf("expected redaction marker in sanitized error: %s", clean)
	}
}
