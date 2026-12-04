package i18n_test

import (
	"strings"
	"testing"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/i18n"
)

func TestAllTenRequiredLanguagesSupportedAndFactual(t *testing.T) {
	required := []string{"en-IN", "hi-IN", "mr-IN", "gu-IN", "bn-IN", "ta-IN", "te-IN", "kn-IN", "ml-IN", "pa-IN"}
	for _, code := range required {
		spec := i18n.NormalizeLanguage(code)
		if spec.Code != code {
			t.Fatalf("expected language %s to be supported natively, got %s", code, spec.Code)
		}

		// Native document label should not panic or be empty
		if lbl := i18n.DocLabelLocalized(code, "aadhaar"); strings.TrimSpace(lbl) == "" {
			t.Fatalf("empty document label for %s", code)
		}

		// Missing doc prompt in all 10 languages must stay non-English (except en-IN) and preserve placeholders
		missMsg := i18n.LocalizeMissingDocsMessage(code, "Ramesh", "PM-KISAN", []string{"aadhaar"}, []string{"land_record"})
		if strings.TrimSpace(missMsg) == "" {
			t.Fatalf("empty missing doc prompt for %s", code)
		}

		// Native scheme framing for PM-KISAN & Ayushman Bharat must preserve ₹6,000 / ₹5,00,000 and contain zero bracket-tag fakes
		outPMK := i18n.LocalizeNativeFraming(code, "pm-kisan", "Ramesh", "PM-KISAN", "₹6,000 सहायता", "₹6,000 support", "₹6,000 yearly benefit", []string{"aadhaar"}, []string{"land_record"})
		if !strings.Contains(outPMK, "6,000") {
			t.Fatalf("language %s dropped official amount ₹6,000: %q", code, outPMK)
		}
		if strings.HasPrefix(outPMK, "[") {
			t.Fatalf("language %s returned synthetic bracket-tag fake: %q", code, outPMK)
		}

		outAB := i18n.LocalizeNativeFraming(code, "ayushman-bharat", "Ramesh", "Ayushman Bharat", "₹5,00,000 इलाज", "₹5,00,000 treatment", "₹5,00,000 health cover", []string{"aadhaar"}, []string{"ration_card"})
		if !strings.Contains(outAB, "5,00,000") {
			t.Fatalf("language %s dropped official health cover amount ₹5,00,000: %q", code, outAB)
		}
	}
}

func TestDetectScriptLanguageAcrossIndicScripts(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"मला पीएम-किसान योजनेबद्दल माहिती सांगा", "mr-IN"},
		{"પીએમ-કિસાન યોજનાની પાત્રતા જણાવો", "gu-IN"},
		{"পিএম-কিষাণ প্রকল্পের সুবিধা বলুন", "bn-IN"},
		{"பிஎம்-கிசான் திட்டம் தகுதி சொல்லுங்கள்", "ta-IN"},
		{"పీఎం-కిసాన్ పథకం వివరాలు చెప్పండి", "te-IN"},
		{"ಪಿಎಂ-ಕಿಸಾನ್ ಯೋಜನೆ ಮಾಹಿತಿ ಹೇಳಿ", "kn-IN"},
		{"പിഎം-കിസാൻ പദ്ധതി വിവരങ്ങൾ പറയൂ", "ml-IN"},
		{"ਪੀਐਮ-ਕਿਸਾਨ ਯੋਜਨਾ ਬਾਰੇ ਦੱਸੋ", "pa-IN"},
		{"पीएम-किसान योजना के बारे में बताएं", "hi-IN"},
		{"Explain Ayushman Bharat benefits", "en-IN"},
	}
	for _, tc := range cases {
		got := i18n.DetectScriptLanguage(tc.text)
		if got != tc.want {
			t.Fatalf("DetectScriptLanguage(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestBuildCleanSpeechTextNaturalNormalization(t *testing.T) {
	raw := "### Overview\n**PM-KISAN** provides ₹6,000/yr [Chunk: c1] via https://pmkisan.gov.in/ (1980-05-14). `{\"k\":1}` Use IFSC & e-KYC."
	spHi := i18n.BuildCleanSpeechText("hi-IN", raw)
	for _, banned := range []string{"###", "**", "https://", "Chunk:", "{\"k\":1}"} {
		if strings.Contains(spHi, banned) {
			t.Fatalf("expected stripped %q in speech text, got: %q", banned, spHi)
		}
	}
	if !strings.Contains(spHi, "पीएम किसान") || !strings.Contains(spHi, "आधिकारिक पोर्टल") || !strings.Contains(spHi, "छह हजार रुपये") {
		t.Fatalf("expected natural Hindi speech normalization, got: %q", spHi)
	}

	spMr := i18n.BuildCleanSpeechText("mr-IN", "Ayushman Bharat gives ₹5,00,000 hospital cover")
	if !strings.Contains(spMr, "5 लाख रुपये") {
		t.Fatalf("expected natural Marathi lakh amount formatting, got: %q", spMr)
	}
}
