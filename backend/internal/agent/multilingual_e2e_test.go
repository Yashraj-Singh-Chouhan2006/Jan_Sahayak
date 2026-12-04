package agent_test

import (
	"strings"
	"testing"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
)

func TestFiftyMultilingualQueriesAcrossTenLanguagesAndFactualConsistency(t *testing.T) {
	ctx, orch, claims, _ := setupTopicOrchestratorTest(t)

	type langBatch struct {
		lang    string
		queries []struct {
			q        string
			wantSlug string
			mustNum  string
		}
	}

	batches := []langBatch{
		{
			lang: "en-IN",
			queries: []struct {
				q, wantSlug, mustNum string
			}{
				{"Explain PM-KISAN financial benefits", "pm-kisan", "6,000"},
				{"What are Ayushman Bharat hospitalization benefits?", "ayushman-bharat", "5,00,000"},
				{"Who is eligible for Atal Pension Yojana?", "apy", ""},
				{"Explain Sukanya Samriddhi Yojana account rules", "ssy", ""},
				{"What is MGNREGA guaranteed wage employment?", "mgnrega", "100"},
			},
		},
		{
			lang: "hi-IN",
			queries: []struct {
				q, wantSlug, mustNum string
			}{
				{"पीएम-किसान सम्मान निधि में कितना लाभ मिलता है?", "pm-kisan", "6,000"},
				{"आयुष्मान भारत योजना के फायदे बताएं", "ayushman-bharat", "5,00,000"},
				{"अटल पेंशन योजना के बारे में बताएं", "apy", ""},
				{"सुकन्या समृद्धि योजना की पात्रता क्या है?", "ssy", ""},
				{"मनरेगा में कितने दिन का रोजगार मिलता है?", "mgnrega", "100"},
			},
		},
		{
			lang: "mr-IN",
			queries: []struct {
				q, wantSlug, mustNum string
			}{
				{"मला पीएम-किसान योजनेबद्दल माहिती सांगा", "pm-kisan", "6,000"},
				{"आयुष्मान भारत योजनेत किती आरोग्य विमा मिळतो?", "ayushman-bharat", "5,00,000"},
				{"सुकन्या समृद्धी योजनेबद्दल सांगा", "ssy", "1,50,000"},
				{"अटल पेन्शन योजनेची पात्रता काय आहे?", "apy", "60"},
				{"मनरेगा रोजगार योजनेचे फायदे सांगा", "mgnrega", ""},
			},
		},
		{
			lang: "gu-IN",
			queries: []struct {
				q, wantSlug, mustNum string
			}{
				{"પીએમ-કિસાન યોજનાની માહિતી અને લાભ જણાવો", "pm-kisan", "6,000"},
				{"આયુષ્માન ભારત આરોગ્ય વીમા યોજના વિશે જણાવો", "ayushman-bharat", "5,00,000"},
				{"સુકન્યા સમૃદ્ધિ યોજના દીકરી માટે શું લાભ છે?", "ssy", "1,50,000"},
				{"અટલ પેન્શન યોજનાની પાત્રતા જણાવો", "apy", "60"},
				{"મનરેગા યોજના વિશે માહિતી આપો", "mgnrega", ""},
			},
		},
		{
			lang: "bn-IN",
			queries: []struct {
				q, wantSlug, mustNum string
			}{
				{"পিএম-কিষাণ সম্মান নিধি প্রকল্পের সুবিধা ও যোগ্যতা বলুন", "pm-kisan", "6,000"},
				{"আয়ুষ্মান ভারত স্বাস্থ্য বীমা প্রকল্পের তথ্য বলুন", "ayushman-bharat", "5,00,000"},
				{"সুকন্যা সমৃদ্ধি যোজনার যোগ্যতা বলুন", "ssy", "1,50,000"},
				{"অটল পেনশন যোজনা সম্পর্কে বলুন", "apy", "60"},
				{"মনরেগা গ্রামীণ কর্মসংস্থান প্রকল্পের তথ্য বলুন", "mgnrega", ""},
			},
		},
		{
			lang: "ta-IN",
			queries: []struct {
				q, wantSlug, mustNum string
			}{
				{"பிஎம்-கிசான் திட்டத்தின் தகுதி மற்றும் நன்மைகள் சொல்லுங்கள்", "pm-kisan", "6,000"},
				{"ஆயுஷ்மான் பாரத் மருத்துவ காப்பீட்டுத் திட்டம் பற்றி சொல்லுங்கள்", "ayushman-bharat", "5,00,000"},
				{"சுகன்யா சம்ரித்தி யோஜனா திட்டம் பற்றி சொல்லுங்கள்", "ssy", "1,50,000"},
				{"அடல் பென்ஷன் யோஜனா தகுதி சொல்லுங்கள்", "apy", "60"},
				{"மகாத்மா காந்தி தேசிய ஊரக வேலை வாய்ப்பு திட்டம் தகவல் சொல்லுங்கள்", "mgnrega", ""},
			},
		},
		{
			lang: "te-IN",
			queries: []struct {
				q, wantSlug, mustNum string
			}{
				{"పీఎం-కిసాన్ పథకం అర్హత మరియు ప్రయోజనాలు చెప్పండి", "pm-kisan", "6,000"},
				{"ఆయుష్మాన్ భారత్ ఆరోగ్య భీమా సమాచారం చెప్పండి", "ayushman-bharat", "5,00,000"},
				{"సుకన్య సమృద్ధి యోజన వివరాలు చెప్పండి", "ssy", "1,50,000"},
				{"అటల్ పెన్షన్ యోజన అర్హత చెప్పండి", "apy", "60"},
				{"మన్రేగా గ్రామీణ ఉపాధి పథకం వివరాలు చెప్పండి", "mgnrega", ""},
			},
		},
		{
			lang: "kn-IN",
			queries: []struct {
				q, wantSlug, mustNum string
			}{
				{"ಪಿಎಂ-ಕಿಸಾನ್ ಯೋಜನೆ ಅರ್ಹತೆ ಮತ್ತು ಪ್ರಯೋಜನಗಳನ್ನು ತಿಳಿಸಿ", "pm-kisan", "6,000"},
				{"ಆಯುಷ್ಮಾನ್ ಭಾರತ್ ಆರೋಗ್ಯ ವಿಮೆ ಮಾಹಿತಿ ಹೇಳಿ", "ayushman-bharat", "5,00,000"},
				{"ಸುಕನ್ಯಾ ಸಮೃದ್ಧಿ ಯೋಜನೆ ವಿವರ ತಿಳಿಸಿ", "ssy", "1,50,000"},
				{"ಅಟಲ್ ಪಿಂಚಣಿ ಯೋಜನೆ ಅರ್ಹತೆ ಹೇಳಿ", "apy", "60"},
				{"ಮನರೇಗಾ ಗ್ರಾಮೀಣ ಉದ್ಯೋಗ ಯೋಜನೆ ಮಾಹಿತಿ ತಿಳಿಸಿ", "mgnrega", ""},
			},
		},
		{
			lang: "ml-IN",
			queries: []struct {
				q, wantSlug, mustNum string
			}{
				{"പിഎം-കിസാൻ പദ്ധതിയുടെ യോഗ്യതയും ആനുകൂല്യങ്ങളും പറയൂ", "pm-kisan", "6,000"},
				{"ആയുഷ്മാൻ ഭാരത് ആരോഗ്യ ഇൻഷുറൻസ് വിവരങ്ങൾ പറയൂ", "ayushman-bharat", "5,00,000"},
				{"സുകന്യ സമൃദ്ധി യോജന വിവരങ്ങൾ പറയൂ", "ssy", "1,50,000"},
				{"അടൽ പെൻഷൻ യോജന യോഗ്യത പറയൂ", "apy", "60"},
				{"മഹാത്മാഗാന്ധി ദേശീയ ഗ്രാമീണ തൊഴിൽ പദ്ധതി വിവരങ്ങൾ പറയൂ", "mgnrega", ""},
			},
		},
		{
			lang: "pa-IN",
			queries: []struct {
				q, wantSlug, mustNum string
			}{
				{"ਪੀਐਮ-ਕਿਸਾਨ ਯੋਜਨਾ ਦੀ ਯੋਗਤਾ ਅਤੇ ਲਾਭ ਦੱਸੋ", "pm-kisan", "6,000"},
				{"ਆਯੁਸ਼ਮਾਨ ਭਾਰਤ ਸਿਹਤ ਬੀਮਾ ਜਾਣਕਾਰੀ ਦੱਸੋ", "ayushman-bharat", "5,00,000"},
				{"ਸੁਕੰਨਿਆ ਸਮ੍ਰਿਧੀ ਯੋਜਨਾ ਬਾਰੇ ਦੱਸੋ", "ssy", "1,50,000"},
				{"ਅਟਲ ਪੈਨਸ਼ਨ ਯੋਜਨਾ ਦੀ ਯੋਗਤਾ ਦੱਸੋ", "apy", "60"},
				{"ਮਨਰੇਗਾ ਗ੍ਰਾਮੀਣ ਰੁਜ਼ਗਾਰ ਯੋਜਨਾ ਬਾਰੇ ਦੱਸੋ", "mgnrega", ""},
			},
		},
	}

	total := 0
	for _, batch := range batches {
		for _, tc := range batch.queries {
			total++
			resp, err := orch.HandleVoiceTurn(ctx, claims, models.VoiceTurnRequest{
				CitizenID:  store.DemoRameshCitizenID,
				Transcript: tc.q,
				Language:   batch.lang,
			})
			if err != nil {
				t.Fatalf("[%s] %q failed: %v", batch.lang, tc.q, err)
			}
			if resp.Language != batch.lang {
				t.Fatalf("[%s] %q expected lang=%s, got %s", batch.lang, tc.q, batch.lang, resp.Language)
			}
			if len(resp.MatchedSchemes) == 0 || resp.MatchedSchemes[0].Slug != tc.wantSlug {
				t.Fatalf("[%s] %q expected scheme %s, got %+v", batch.lang, tc.q, tc.wantSlug, resp.MatchedSchemes)
			}
			if tc.mustNum != "" && !strings.Contains(resp.ReplyLocalized, tc.mustNum) {
				t.Fatalf("[%s] %q dropped factual amount %s: %q", batch.lang, tc.q, tc.mustNum, resp.ReplyLocalized)
			}
			if strings.HasPrefix(resp.ReplyLocalized, "[") {
				t.Fatalf("[%s] %q used synthetic bracket prefix: %q", batch.lang, tc.q, resp.ReplyLocalized)
			}
			if len(resp.MatchedSchemes[0].Citations) == 0 {
				t.Fatalf("[%s] %q returned zero citations", batch.lang, tc.q)
			}
		}
	}
	t.Logf("Verified %d multilingual queries across 10 languages with factual parity & citations!", total)
}
