package i18n

import (
	"fmt"
	"strings"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
)

// SupportedLanguages lists all 11 Indian regional & national languages supported by JanSahayak.
func SupportedLanguages() []models.LanguageSpec {
	return []models.LanguageSpec{
		{Code: "hi-IN", NameEn: "Hindi", NativeName: "हिन्दी", SpeechLocale: "hi-IN", SamplePrompt: "PM-KISAN ke liye apply kar do"},
		{Code: "en-IN", NameEn: "English (India)", NativeName: "English", SpeechLocale: "en-IN", SamplePrompt: "Apply for PM-KISAN using my uploaded documents"},
		{Code: "mr-IN", NameEn: "Marathi", NativeName: "मराठी", SpeechLocale: "mr-IN", SamplePrompt: "मला पीएम-किसान योजनेसाठी अर्ज करायचा आहे"},
		{Code: "bn-IN", NameEn: "Bengali", NativeName: "বাংলা", SpeechLocale: "bn-IN", SamplePrompt: "আমি পিএম-কিষাণ প্রকল্পের জন্য আবেদন করতে চাই"},
		{Code: "ta-IN", NameEn: "Tamil", NativeName: "தமிழ்", SpeechLocale: "ta-IN", SamplePrompt: "நான் பிஎம்-கிசான் திட்டத்திற்கு விண்ணப்பிக்க விரும்புகிறேன்"},
		{Code: "te-IN", NameEn: "Telugu", NativeName: "తెలుగు", SpeechLocale: "te-IN", SamplePrompt: "నేను పీఎం-కిసాన్ పథకానికి దరఖాస్తు చేయాలనుకుంటున్నాను"},
		{Code: "gu-IN", NameEn: "Gujarati", NativeName: "ગુજરાતી", SpeechLocale: "gu-IN", SamplePrompt: "મારે પીએમ-કિસાન યોજના માટે અરજી કરવી છે"},
		{Code: "kn-IN", NameEn: "Kannada", NativeName: "ಕನ್ನಡ", SpeechLocale: "kn-IN", SamplePrompt: "ನಾನು ಪಿಎಂ-ಕಿಸಾನ್ ಯೋಜನೆಗೆ ಅರ್ಜಿ ಸಲ್ಲಿಸಬೇಕು"},
		{Code: "pa-IN", NameEn: "Punjabi", NativeName: "ਪੰਜਾਬੀ", SpeechLocale: "pa-IN", SamplePrompt: "ਮੈਂ ਪੀਐਮ-ਕਿਸਾਨ ਯੋਜਨਾ ਲਈ ਅਪਲਾਈ ਕਰਨਾ ਚਾਹੁੰਦਾ ਹਾਂ"},
		{Code: "ml-IN", NameEn: "Malayalam", NativeName: "മലയാളം", SpeechLocale: "ml-IN", SamplePrompt: "എനിക്ക് പിഎം-കിസാൻ പദ്ധതിയിൽ അപേക്ഷിക്കണം"},
		{Code: "or-IN", NameEn: "Odia", NativeName: "ଓଡ଼ିଆ", SpeechLocale: "or-IN", SamplePrompt: "ମୁଁ ପିଏମ-କିସାନ ଯୋଜନା ପାଇଁ ଆବେଦନ କରିବାକୁ ଚାହୁଁଛି"},
	}
}

// NormalizeLanguage resolves short codes ("mr", "ta", "hi") to full BCP-47 locales.
func NormalizeLanguage(code string) models.LanguageSpec {
	c := strings.TrimSpace(strings.ToLower(code))
	langs := SupportedLanguages()
	for _, l := range langs {
		if strings.ToLower(l.Code) == c || strings.Split(strings.ToLower(l.Code), "-")[0] == c {
			return l
		}
	}
	return langs[0] // default hi-IN
}

// DocLabelLocalized returns a vernacular label for a Document Vault doc_type.
func DocLabelLocalized(langCode, docType string) string {
	l := NormalizeLanguage(langCode).Code
	hiMap := map[string]string{
		"aadhaar":              "आधार कार्ड",
		"bank_passbook":        "बैंक पासबुक",
		"pan":                  "पैन कार्ड",
		"income_certificate":   "आय प्रमाणपत्र",
		"caste_certificate":    "जाति प्रमाणपत्र",
		"land_record":          "खतौनी / भूमि रिकॉर्ड",
		"ration_card":          "राशन कार्ड",
		"samagra_id":           "समग्र आईडी",
		"domicile_certificate": "निवास प्रमाणपत्र",
		"photo":                "पासपोर्ट फोटो",
	}
	enMap := map[string]string{
		"aadhaar":              "Aadhaar Card",
		"bank_passbook":        "Bank Passbook",
		"pan":                  "PAN Card",
		"income_certificate":   "Income Certificate",
		"caste_certificate":    "Caste Certificate",
		"land_record":          "Land Record (Khatauni / 7-12)",
		"ration_card":          "Ration Card",
		"samagra_id":           "Samagra ID / Family ID",
		"domicile_certificate": "Domicile Certificate",
		"photo":                "Passport Photo",
	}
	mrMap := map[string]string{
		"aadhaar":              "आधार कार्ड",
		"bank_passbook":        "बँक पासबुक",
		"pan":                  "पॅन कार्ड",
		"income_certificate":   "उत्पन्नाचा दाखला",
		"caste_certificate":    "जातीचा दाखला",
		"land_record":          "सातबारा (7/12) उतारा",
		"ration_card":          "रेशन कार्ड",
		"samagra_id":           "समग्र आयडी",
		"domicile_certificate": "रहिवासी दाखला",
		"photo":                "पासपोर्ट फोटो",
	}
	langTables := map[string]map[string]string{
		"hi-IN": hiMap,
		"en-IN": enMap,
		"mr-IN": mrMap,
		"gu-IN": {
			"aadhaar": "આધાર કાર્ડ", "bank_passbook": "બેંક પાસબુક", "pan": "પાન કાર્ડ",
			"income_certificate": "આવકનો દાખલો", "caste_certificate": "જાતિનો દાખલો",
			"land_record": "જમીન રેકોર્ડ (7/12)", "ration_card": "રેશન કાર્ડ", "photo": "પાસપોર્ટ ફોટો",
		},
		"bn-IN": {
			"aadhaar": "আধার কার্ড", "bank_passbook": "ব্যাংক পাসবুক", "pan": "প্যান কার্ড",
			"income_certificate": "আয়ের শংসাপত্র", "caste_certificate": "জাতিগত শংসাপত্র",
			"land_record": "জমির খতিয়ান", "ration_card": "রেশন কার্ড", "photo": "পাসপোর্ট ছবি",
		},
		"ta-IN": {
			"aadhaar": "ஆதார் அட்டை", "bank_passbook": "வங்கிப் பாஸ்புக்", "pan": "பான் கார்டு",
			"income_certificate": "வருமானச் சான்றிதழ்", "caste_certificate": "சாதிச் சான்றிதழ்",
			"land_record": "நில ஆவணம் (பட்டா)", "ration_card": "ரேஷன் அட்டை", "photo": "பாஸ்போர்ட் புகைப்படம்",
		},
		"te-IN": {
			"aadhaar": "ఆధార్ కార్డు", "bank_passbook": "బ్యాంకు పాస్‌బుక్", "pan": "పాన్ కార్డు",
			"income_certificate": "ఆదాయ ధృవీకరణ పత్రం", "caste_certificate": "కుల ధృవీకరణ పత్రం",
			"land_record": "భూమి పత్రం (పట్టా)", "ration_card": "రేషన్ కార్డు", "photo": "పాస్‌పోర్ట్ ఫోటో",
		},
		"kn-IN": {
			"aadhaar": "ಆಧಾರ್ ಕಾರ್ಡ್", "bank_passbook": "ಬ್ಯಾಂಕ್ ಪಾಸ್‌ಬುಕ್", "pan": "ಪ್ಯಾನ್ ಕಾರ್ಡ್",
			"income_certificate": "ಆದಾಯ ಪ್ರಮಾಣಪತ್ರ", "caste_certificate": "ಜಾತಿ ಪ್ರಮಾಣಪತ್ರ",
			"land_record": "ಭೂ ದಾಖಲೆ (ಪಹಣಿ)", "ration_card": "ರೇಷನ್ ಕಾರ್ಡ್", "photo": "ಪಾಸ್‌ಪೋರ್ಟ್ ಫೋಟೋ",
		},
		"pa-IN": {
			"aadhaar": "ਆਧਾਰ ਕਾਰਡ", "bank_passbook": "ਬੈਂਕ ਪਾਸਬੁੱਕ", "pan": "ਪੈਨ ਕਾਰਡ",
			"income_certificate": "ਆਮਦਨ ਸਰਟੀਫਿਕੇਟ", "caste_certificate": "ਜਾਤੀ ਸਰਟੀਫਿਕੇਟ",
			"land_record": "ਜ਼ਮੀਨ ਰਿਕਾਰਡ (ਫ਼ਰਦ)", "ration_card": "ਰਾਸ਼ਨ ਕਾਰਡ", "photo": "ਪਾਸਪੋਰਟ ਫੋਟੋ",
		},
		"ml-IN": {
			"aadhaar": "ആധാർ കാർഡ്", "bank_passbook": "ബാങ്ക് പാസ്ബുക്ക്", "pan": "പാൻ കാർഡ്",
			"income_certificate": "വരുമാന സർട്ടിഫിക്കറ്റ്", "caste_certificate": "ജാതി സർട്ടിഫിക്കറ്റ്",
			"land_record": "ഭൂരേഖ", "ration_card": "റേഷൻ കാർഡ്", "photo": "പാസ്‌പോർട്ട് ഫോട്ടോ",
		},
	}
	if tbl, ok := langTables[l]; ok {
		if v, ok2 := tbl[docType]; ok2 {
			return v
		}
	}
	if en, ok := enMap[docType]; ok {
		return en
	}
	return docType
}

// LocalizeMissingDocsMessage generates a clear prompt in the citizen's language telling them
// which required documents are missing and asking them to upload them right in chat.
func LocalizeMissingDocsMessage(langCode, citizenName, schemeName string, satisfied, missing []string) string {
	l := NormalizeLanguage(langCode).Code
	satStr := strings.Join(satisfied, ", ")
	if satStr == "" {
		satStr = "none"
	}
	missLabels := make([]string, 0, len(missing))
	for _, m := range missing {
		missLabels = append(missLabels, DocLabelLocalized(l, m))
	}
	missStr := strings.Join(missLabels, ", ")

	switch l {
	case "en-IN":
		return fmt.Sprintf("Hi %s, your Vault already has [%s] for %s. However, this scheme also requires: %s. Please upload the missing document(s) using the upload button below so I can finish auto-filling your form.", citizenName, satStr, schemeName, missStr)
	case "mr-IN":
		return fmt.Sprintf("नमस्कार %s जी, तुमच्या व्हॉल्टमध्ये [%s] आधीच उपलब्ध आहेत. पण %s साठी %s आवश्यक आहे — कृपया खाली दिलेल्या बटणावरून ते अपलोड करा जेणेकरून मी फॉर्म पूर्ण भरेन.", citizenName, satStr, schemeName, missStr)
	case "bn-IN":
		return fmt.Sprintf("নমস্কার %s, আপনার ভল্টে [%s] আগেই সংরক্ষিত আছে। তবে %s-এর জন্য %s প্রয়োজন — অনুগ্রহ করে নিচের আপলোড বাটন ব্যবহার করে নথিটি আপলোড করুন।", citizenName, satStr, schemeName, missStr)
	case "ta-IN":
		return fmt.Sprintf("வணக்கம் %s, உங்கள் பெட்டகத்தில் [%s] ஏற்கனவே உள்ளது. ஆனால் %s திட்டத்திற்கு %s தேவைப்படுகிறது — கீழே உள்ள பதிவேற்ற பொத்தானை அழுத்தி அதைப் பதிவேற்றவும்.", citizenName, satStr, schemeName, missStr)
	case "te-IN":
		return fmt.Sprintf("నమస్కారం %s గారు, మీ వాల్ట్‌లో [%s] ఇప్పటికే ఉన్నాయి. కానీ %s కోసం %s అవసరం — దయచేసి క్రింది అప్‌లోడ్ బటన్ ద్వారా పత్రాన్ని అప్‌లోడ్ చేయండి.", citizenName, satStr, schemeName, missStr)
	case "gu-IN":
		return fmt.Sprintf("નમસ્તે %s, તમારા વોલ્ટમાં [%s] પહેલેથી જ ઉપલબ્ધ છે. પરંતુ %s માટે %s જરૂરી છે — કૃપા કરીને નીચેના અપલોડ બટનથી દસ્તાવેજ અપલોડ કરો.", citizenName, satStr, schemeName, missStr)
	case "kn-IN":
		return fmt.Sprintf("ನಮಸ್ಕಾರ %s, ನಿಮ್ಮ ವಾಲ್ಟ್‌ನಲ್ಲಿ [%s] ಈಗಾಗಲೇ ಇವೆ. ಆದರೆ %s ಯೋಜನೆಗೆ %s ಅಗತ್ಯವಿದೆ — ದಯವಿಟ್ಟು ಕೆಳಗಿನ ಅಪ್‌ಲೋಡ್ ಬಟನ್ ಬಳಸಿ ಅದನ್ನು ಅಪ್‌ಲೋಡ್ ಮಾಡಿ.", citizenName, satStr, schemeName, missStr)
	case "pa-IN":
		return fmt.Sprintf("ਸਤ ਸ੍ਰੀ ਅਕਾਲ %s ਜੀ, ਤੁਹਾਡੇ ਵਾਲਟ ਵਿੱਚ [%s] ਪਹਿਲਾਂ ਹੀ ਮੌਜੂਦ ਹਨ। ਪਰ %s ਲਈ %s ਦੀ ਲੋੜ ਹੈ — ਕਿਰਪਾ ਕਰਕੇ ਹੇਠਾਂ ਦਿੱਤੇ ਅਪਲੋਡ ਬਟਨ ਨਾਲ ਦਸਤਾਵੇਜ਼ ਅਪਲੋਡ ਕਰੋ।", citizenName, satStr, schemeName, missStr)
	case "ml-IN":
		return fmt.Sprintf("നമസ്കാരം %s, നിങ്ങളുടെ വോൾട്ടിൽ [%s] ഇതിനകം ഉണ്ട്. എന്നാൽ %s പദ്ധതിക്കായി %s ആവശ്യമാണ് — ദയവായി താഴെയുള്ള അപ്‌ലോഡ് ബട്ടൺ വഴി അത് അപ്‌ലോഡ് ചെയ്യുക.", citizenName, satStr, schemeName, missStr)
	case "or-IN":
		return fmt.Sprintf("ନମସ୍କାର %s, ଆପଣଙ୍କ ଭଲ୍ଟରେ [%s] ପୂର୍ବରୁ ଅଛି। କିନ୍ତୁ %s ପାଇଁ %s ଆବଶ୍ୟକ — ଦୟାକରି ତଳେ ଥିବା ଅପଲୋଡ୍ ବଟନ୍ ବ୍ୟବହାର କରି ଅପଲୋଡ୍ କରନ୍ତୁ।", citizenName, satStr, schemeName, missStr)
	default: // hi-IN
		return fmt.Sprintf("जी %s जी, आपके वॉल्ट में [%s] पहले से मौजूद हैं, लेकिन %s के फॉर्म के लिए %s भी ज़रूरी है। कृपया नीचे दिए गए अपलोड विकल्प से इसे अपलोड करें ताकि मैं फॉर्म पूरा भर सकूँ।", citizenName, satStr, schemeName, missStr)
	}
}

// LocalizeGeneralReply translates/adapts the reply into the user's selected regional language
// when running in local fallback mode without a live Gemini key.
func LocalizeGeneralReply(langCode, replyHi, replyEn string) string {
	l := NormalizeLanguage(langCode).Code
	switch l {
	case "en-IN":
		return replyEn
	case "hi-IN":
		return replyHi
	case "mr-IN":
		return LocalizeNativeFraming(l, "", "", "सरकारी योजना", replyHi, replyEn, replyHi, nil, nil)
	default:
		subjectMap := map[string]string{
			"gu-IN": "સરકારી યોજના",
			"bn-IN": "সরকারি প্রকল্প",
			"ta-IN": "அரசு திட்டம்",
			"te-IN": "ప్రభుత్వ పథకం",
			"kn-IN": "ಸರ್ಕಾರಿ ಯೋಜನೆ",
			"ml-IN": "സർക്കാർ പദ്ധതി",
			"pa-IN": "ਸਰਕਾਰੀ ਯੋਜਨਾ",
			"or-IN": "ସରକାରୀ ଯୋଜନା",
		}
		subj := subjectMap[l]
		if subj == "" {
			subj = "Government Scheme"
		}
		return LocalizeNativeFraming(l, "", "", subj, replyHi, replyEn, replyEn, nil, nil)
	}
}
