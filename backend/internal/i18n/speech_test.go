package i18n_test

import (
	"strings"
	"testing"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/i18n"
)

func TestBuildCleanSpeechText(t *testing.T) {
	en := i18n.BuildCleanSpeechText("en-IN", "Benefits: ₹6,000 per year and ₹2,50,000 cap across 2,066+ schemes. Vault has [aadhaar, bank_passbook]. Visit https://pmkisan.gov.in/")
	if !strings.Contains(en, "six thousand rupees") {
		t.Fatalf("expected 'six thousand rupees', got %q", en)
	}
	if !strings.Contains(en, "two lakh fifty thousand rupees") {
		t.Fatalf("expected 'two lakh fifty thousand rupees', got %q", en)
	}
	if !strings.Contains(en, "over two thousand sixty six") {
		t.Fatalf("expected 'over two thousand sixty six', got %q", en)
	}
	if strings.Contains(en, "https://") || strings.Contains(en, "bank_passbook") {
		t.Fatalf("expected URL and raw underscores stripped, got %q", en)
	}

	hi := i18n.BuildCleanSpeechText("hi-IN", "प्रति वर्ष ₹6,000 सहायता और सीमा ₹2,50,000 है। आधार: XXXX-XXXX-4821")
	if !strings.Contains(hi, "छह हजार रुपये") {
		t.Fatalf("expected 'छह हजार रुपये', got %q", hi)
	}
	if !strings.Contains(hi, "दो लाख पचास हजार रुपये") {
		t.Fatalf("expected 'दो लाख पचास हजार रुपये', got %q", hi)
	}
	if strings.Contains(hi, "XXXX") {
		t.Fatalf("expected masked X sequence replaced with spoken ending phrase, got %q", hi)
	}
}
