package i18n

import (
	"fmt"
	"strings"
)

// DetectScriptLanguage inspects Unicode script ranges and native vocabulary
// to infer one of the supported languages when explicit language selection is omitted or ambiguous.
func DetectScriptLanguage(text string) string {
	s := strings.TrimSpace(text)
	if s == "" {
		return ""
	}
	var bn, ta, te, gu, kn, ml, pa, orya, deva int
	for _, r := range s {
		switch {
		case r >= 0x0980 && r <= 0x09FF:
			bn++
		case r >= 0x0B80 && r <= 0x0BFF:
			ta++
		case r >= 0x0C00 && r <= 0x0C7F:
			te++
		case r >= 0x0A80 && r <= 0x0AFF:
			gu++
		case r >= 0x0C80 && r <= 0x0CFF:
			kn++
		case r >= 0x0D00 && r <= 0x0D7F:
			ml++
		case r >= 0x0A00 && r <= 0x0A7F:
			pa++
		case r >= 0x0B00 && r <= 0x0B7F:
			orya++
		case r >= 0x0900 && r <= 0x097F:
			deva++
		}
	}
	switch {
	case bn > 0:
		return "bn-IN"
	case ta > 0:
		return "ta-IN"
	case te > 0:
		return "te-IN"
	case gu > 0:
		return "gu-IN"
	case kn > 0:
		return "kn-IN"
	case ml > 0:
		return "ml-IN"
	case pa > 0:
		return "pa-IN"
	case orya > 0:
		return "or-IN"
	case deva > 0:
		// Distinguish Marathi Devanagari reliably from Hindi Devanagari markers.
		mrMarkers := []string{"मला", "तुम्हाला", "आहेत", "आहे", "कागदपत्रे", "शिष्यवृत्ती", "माहिती", "सांगा", "मिळतो", "मिळते", "योजनेसाठी", "करायचा", "याबद्दल", "पाहिजेत"}
		for _, w := range mrMarkers {
			if strings.Contains(s, w) {
				return "mr-IN"
			}
		}
		return "hi-IN"
	}
	return "en-IN"
}

// SchemeLocalizedInfo holds verified non-fabricated summary lines in each of the 10 required languages
// so local fallback responses stay completely factual, preserve official numbers, and avoid synthetic "[lang] English" tags.
type SchemeLocalizedSummary struct {
	Name        string
	Overview    string
	Benefits    string
	Eligibility string
	Documents   string
}

var regionalSchemeTable = map[string]map[string]SchemeLocalizedSummary{
	"pm-kisan": {
		"mr-IN": {
			Name:        "प्रधानमंत्री किसान सन्मान निधी (PM-KISAN)",
			Overview:    "भूमिधारक शेतकरी कुटुंबांसाठी केंद्र सरकारची थेट आर्थिक मदत योजना.",
			Benefits:    "दरवर्षी ₹6,000 थेट आधार-लिंक्ड बँक खात्यात (₹2,000 चे 3 समान हप्ते).",
			Eligibility: "लागवडीयोग्य शेतजमीन असलेले 18+ भारतीय शेतकरी कुटुंब (पती, पत्नी व अल्पवयीन मुले). आयकर दाते व गट-ड सोडून सरकारी कर्मचारी अपात्र आहेत.",
			Documents:   "आधार कार्ड, बँक पासबुक, आणि जमिनीची सातबारा / खतौनी नोंद.",
		},
		"gu-IN": {
			Name:        "પ્રધાનમંત્રી કિસાન સન્માન નિધિ (PM-KISAN)",
			Overview:    "જમીનધારક ખેડૂત પરિવારો માટે કેન્દ્ર સરકારની સીધી આવક સહાય યોજના.",
			Benefits:    "વાર્ષિક ₹6,000 સીધા આધાર-લિંક્ડ બેંક ખાતામાં (₹2,000 ના 3 હપ્તા).",
			Eligibility: "ખેતીલાયક જમીન ધરાવતા 18+ ભારતીય ખેડૂત પરિવાર. આવકવેરા ભરનારા અને ગ્રુપ-ડી સિવાયના સરકારી કર્મચારીઓ પાત્ર નથી.",
			Documents:   "આધાર કાર્ડ, બેંક પાસબુક અને જમીનના રેકોર્ડ (ખતૌની/7-12).",
		},
		"bn-IN": {
			Name:        "প্রধানমন্ত্রী কিষাণ সম্মান নিধি (PM-KISAN)",
			Overview:    "জমির মালিক কৃষক পরিবারের জন্য কেন্দ্রীয় সরকারের সরাসরি আর্থিক সহায়তা প্রকল্প।",
			Benefits:    "প্রতি বছর ₹6,000 সরাসরি আধার-যুক্ত ব্যাংক অ্যাকাউন্টে (₹2,000 করে 3টি কিস্তি)।",
			Eligibility: "চাষযোগ্য জমি রয়েছে এমন 18+ ভারতীয় কৃষক পরিবার। আয়করদাতা এবং গ্রুপ-ডি ব্যতীত সরকারি কর্মচারীরা অযোগ্য।",
			Documents:   "আধার কার্ড, ব্যাংক পাসবুক এবং জমির খতিয়ান / রেকর্ড।",
		},
		"ta-IN": {
			Name:        "பிரதம மந்திரி கிசான் சம்மான் நிதி (PM-KISAN)",
			Overview:    "விவசாய நிலம் வைத்திருக்கும் விவசாய குடும்பங்களுக்கு மத்திய அரசின் நேரடி நிதி உதவித் திட்டம்.",
			Benefits:    "ஆண்டுக்கு ₹6,000 நேரடியாக ஆதார் இணைக்கப்பட்ட வங்கிக் கணக்கில் (₹2,000 வீதம் 3 தவணைகள்).",
			Eligibility: "சாகுபடி நிலம் உள்ள 18+ வயது இந்திய விவசாயக் குடும்பம். வருமான வரி செலுத்துவோர் மற்றும் குரூப்-டி தவிர்த்த அரசு ஊழியர்கள் தகுதியற்றவர்கள்.",
			Documents:   "ஆதார் அட்டை, வங்கிப் பாஸ்புக் மற்றும் நில ஆவணம் (பட்டா / சிட்டா).",
		},
		"te-IN": {
			Name:        "ప్రధానమంత్రి కిసాన్ సమ్మాన్ నిధి (PM-KISAN)",
			Overview:    "వ్యవసాయ భూమి ఉన్న రైతు కుటుంబాలకు కేంద్ర ప్రభుత్వ ప్రత్యక్ష ఆదాయ సహాయ పథకం.",
			Benefits:    "సంవత్సరానికి ₹6,000 నేరుగా ఆధార్-లింక్ అయిన బ్యాంకు ఖాతాలో (₹2,000 చొప్పున 3 విడతలు).",
			Eligibility: "సాగు భూమి ఉన్న 18+ భారతీయ రైతు కుటుంబం. ఆదాయపు పన్ను చెల్లింపుదారులు మరియు గ్రూప్-డి మినహా ప్రభుత్వ ఉద్యోగులకు వర్తించదు.",
			Documents:   "ఆధార్ కార్డు, బ్యాంకు పాస్‌బుక్ మరియు భూమి పట్టా / రికార్డు.",
		},
		"kn-IN": {
			Name:        "ಪ್ರಧಾನಮಂತ್ರಿ ಕಿಸಾನ್ ಸಮ್ಮಾನ್ ನಿಧಿ (PM-KISAN)",
			Overview:    "ಭೂಹಿಡುವಳಿ ರೈತ ಕುಟುಂಬಗಳಿಗೆ ಕೇಂದ್ರ ಸರ್ಕಾರದ ನೇರ ಆರ್ಥಿಕ ನೆರವು ಯೋಜನೆ.",
			Benefits:    "ವರ್ಷಕ್ಕೆ ₹6,000 ನೇರವಾಗಿ ಆಧಾರ್-ಲಿಂಕ್ ಆದ ಬ್ಯಾಂಕ್ ಖಾತೆಗೆ (₹2,000 ರ 3 ಕಂತುಗಳು).",
			Eligibility: "ಸಾಗುವಳಿ ಭೂಮಿ ಹೊಂದಿರುವ 18+ ಭಾರತೀಯ ರೈತ ಕುಟುಂಬ. ಆದಾಯ ತೆರಿಗೆ ಪಾವತಿಸುವವರು ಮತ್ತು ಗ್ರೂಪ್-ಡಿ ಹೊರತುಪಡಿಸಿ ಸರ್ಕಾರಿ ನೌಕರರು ಅನರ್ಹರು.",
			Documents:   "ಆಧಾರ್ ಕಾರ್ಡ್, ಬ್ಯಾಂಕ್ ಪಾಸ್‌ಬುಕ್ ಮತ್ತು ಭೂ ದಾಖಲೆ (ಪಹಣಿ / ಖಾತಾ).",
		},
		"ml-IN": {
			Name:        "പ്രധാനമന്ത്രി കിസാൻ സമ്മാൻ നിധി (PM-KISAN)",
			Overview:    "കൃഷിഭൂമിയുള്ള കർഷക കുടുംബങ്ങൾക്കുള്ള കേന്ദ്ര സർക്കാർ നേരിട്ടുള്ള സാമ്പത്തിക സഹായ പദ്ധതി.",
			Benefits:    "വർഷം ₹6,000 നേരിട്ട് ആധാർ ബന്ധിപ്പിച്ച ബാങ്ക് അക്കൗണ്ടിലേക്ക് (₹2,000 വീതം 3 ഗഡുക്കൾ).",
			Eligibility: "കൃഷിയോഗ്യമായ ഭൂമിയുള്ള 18+ ഇന്ത്യൻ കർഷക കുടുംബം. ആദായനികുതി ദായകരും ഗ്രൂപ്പ്-ഡി ഒഴികെയുള്ള സർക്കാർ ജീവനക്കാരും അർഹരല്ല.",
			Documents:   "ആധാർ കാർഡ്, ബാങ്ക് പാസ്ബുക്ക്, ഭൂരേഖ (കരംതീരുവ രസീത്).",
		},
		"pa-IN": {
			Name:        "ਪ੍ਰਧਾਨ ਮੰਤਰੀ ਕਿਸਾਨ ਸਨਮਾਨ ਨਿਧੀ (PM-KISAN)",
			Overview:    "ਜ਼ਮੀਨ-ਮਾਲਕ ਕਿਸਾਨ ਪਰਿਵਾਰਾਂ ਲਈ ਕੇਂਦਰ ਸਰਕਾਰ ਦੀ ਸਿੱਧੀ ਵਿੱਤੀ ਸਹਾਇਤਾ ਯੋਜਨਾ।",
			Benefits:    "ਹਰ ਸਾਲ ₹6,000 ਸਿੱਧੇ ਆਧਾਰ-ਲਿੰਕ ਬੈਂਕ ਖਾਤੇ ਵਿੱਚ (₹2,000 ਦੀਆਂ 3 ਕਿਸ਼ਤਾਂ)।",
			Eligibility: "ਖੇਤੀ ਯੋਗ ਜ਼ਮੀਨ ਵਾਲੇ 18+ ਭਾਰਤੀ ਕਿਸਾਨ ਪਰਿਵਾਰ। ਆਮਦਨ ਟੈਕਸ ਭਰਨ ਵਾਲੇ ਅਤੇ ਗਰੁੱਪ-ਡੀ ਤੋਂ ਬਿਨਾਂ ਸਰਕਾਰੀ ਕਰਮਚਾਰੀ ਯੋਗ ਨਹੀਂ ਹਨ।",
			Documents:   "ਆਧਾਰ ਕਾਰਡ, ਬੈਂਕ ਪਾਸਬੁੱਕ ਅਤੇ ਜ਼ਮੀਨ ਦਾ ਰਿਕਾਰਡ (ਫ਼ਰਦ/ਖਤੌਨੀ)।",
		},
	},
	"ayushman-bharat": {
		"mr-IN": {
			Name:        "आयुष्मान भारत — प्रधानमंत्री जन आरोग्य योजना (PM-JAY)",
			Overview:    "सूचीबद्ध सरकारी व खाजगी रुग्णालयांमध्ये मोफत व कॅशलेस उपचारांची आरोग्य सुरक्षा योजना.",
			Benefits:    "प्रती कुटुंब प्रती वर्ष ₹5,00,000 पर्यंत कॅशलेस रुग्णालय उपचार (1,900+ वैद्यकीय प्रक्रिया, 70+ ज्येष्ठ नागरिकांसाठी स्वतंत्र कव्हर).",
			Eligibility: "SECC-2011 पात्र कुटुंबे, अंत्योदय/प्राधान्य रेशन कार्डधारक किंवा 70+ वयाचे ज्येष्ठ नागरिक.",
			Documents:   "आधार कार्ड, रेशन कार्ड / कुटुंब आयडी, आणि लागू असल्यास उत्पन्न प्रमाणपत्र.",
		},
		"gu-IN": {
			Name:        "આયુષ્માન ભારત — પ્રધાનમંત્રી જન આરોગ્ય યોજના (PM-JAY)",
			Overview:    "નોંધાયેલ સરકારી અને ખાનગી હોસ્પિટલોમાં મફત કેશલેસ સારવાર માટેની આરોગ્ય વીમા યોજના.",
			Benefits:    "પ્રતિ પરિવાર પ્રતિ વર્ષ ₹5,00,000 સુધી કેશલેસ હોસ્પિટલ સારવાર (1,900+ સારવાર અને 70+ વડીલો માટે ખાસ કવર).",
			Eligibility: "SECC-2011 પાત્ર પરિવારો, AAY/PHH રેશન કાર્ડ ધારકો અથવા 70+ વર્ષના વરિષ્ઠ નાગરિકો.",
			Documents:   "આધાર કાર્ડ, રેશન કાર્ડ અને આવકનો દાખલો.",
		},
		"bn-IN": {
			Name:        "আয়ুষ্মান ভারত — প্রধানমন্ত্রী জন আরোগ্য যোজনা (PM-JAY)",
			Overview:    "তালিকাভুক্ত সরকারি ও বেসরকারি হাসপাতালে বিনামূল্যে ক্যাশলেস চিকিৎসার স্বাস্থ্য সুরক্ষা প্রকল্প।",
			Benefits:    "প্রতি পরিবারে প্রতি বছর ₹5,00,000 পর্যন্ত ক্যাশলেস চিকিৎসা (1,900+ পদ্ধতি এবং 70+ প্রবীণ নাগরিকদের জন্য কভার)।",
			Eligibility: "SECC-2011 যোগ্য পরিবার, AAY/PHH রেশন কার্ডধারী বা 70+ প্রবীণ নাগরিক।",
			Documents:   "আধার কার্ড, রেশন কার্ড এবং প্রয়োজনে আয়ের শংসাপত্র।",
		},
		"ta-IN": {
			Name:        "ஆயுஷ்மான் பாரத் — பிரதம மந்திரி ஜன் ஆரோக்ய யோஜனா (PM-JAY)",
			Overview:    "அங்கீகரிக்கப்பட்ட அரசு மற்றும் தனியார் மருத்துவமனைகளில் இலவச சிகிச்சை அளிக்கும் மருத்துவக் காப்பீட்டுத் திட்டம்.",
			Benefits:    "குடும்பத்திற்கு ஆண்டுக்கு ₹5,00,000 வரை பணமில்லா மருத்துவமனை சிகிச்சை (1,900+ சிகிச்சைகள், 70+ மூத்த குடிமக்களுக்கு தனி கவர்).",
			Eligibility: "SECC-2011 தகுதி குடும்பங்கள், AAY/PHH ரேஷன் கார்டு அல்லது 70+ மூத்த குடிமக்கள்.",
			Documents:   "ஆதார் அட்டை, ரேஷன் அட்டை மற்றும் வருமானச் சான்றிதழ்.",
		},
		"te-IN": {
			Name:        "ఆయుష్మాన్ భారత్ — ప్రధానమంత్రి జన్ ఆరోగ్య యోజన (PM-JAY)",
			Overview:    "నమోదిత ప్రభుత్వ మరియు ప్రైవేట్ ఆసుపత్రుల్లో ఉచిత నగదు రహిత వైద్యం అందించే ఆరోగ్య భీమా పథకం.",
			Benefits:    "ప్రతి కుటుంబానికి ఏటా ₹5,00,000 వరకు నగదు రహిత ఆసుపత్రి చికిత్స (1,900+ చికిత్సలు మరియు 70+ సీనియర్ సిటిజన్లకు ప్రత్యేక కవర్).",
			Eligibility: "SECC-2011 అర్హత కుటుంబాలు, AAY/PHH రేషన్ కార్డు లేదా 70+ సీనియర్ సిటిజన్లు.",
			Documents:   "ఆధార్ కార్డు, రేషన్ కార్డు మరియు ఆదాయ ధృవీకరణ పత్రం.",
		},
		"kn-IN": {
			Name:        "ಆಯುಷ್ಮಾನ್ ಭಾರತ್ — ಪ್ರಧಾನಮಂತ್ರಿ ಜನ ಆರೋಗ್ಯ ಯೋಜನೆ (PM-JAY)",
			Overview:    "ನೋಂದಾಯಿತ ಸರ್ಕಾರಿ ಮತ್ತು ಖಾಸಗಿ ಆಸ್ಪತ್ರೆಗಳಲ್ಲಿ ಉಚಿತ ನಗದು ರಹಿತ ಚಿಕಿತ್ಸೆ ನೀಡುವ ಆರೋಗ್ಯ ವಿಮಾ ಯೋಜನೆ.",
			Benefits:    "ಪ್ರತಿ ಕುಟುಂಬಕ್ಕೆ ವರ್ಷಕ್ಕೆ ₹5,00,000 ವರೆಗೆ ನಗದು ರಹಿತ ಆಸ್ಪತ್ರೆ ಚಿಕಿತ್ಸೆ (1,900+ ಚಿಕಿತ್ಸೆಗಳು ಹಾಗೂ 70+ ಹಿರಿಯ ನಾಗರಿಕರಿಗೆ ಕವರ್).",
			Eligibility: "SECC-2011 ಅರ್ಹ ಕುಟುಂಬಗಳು, AAY/PHH ಪಡಿತರ ಚೀಟಿ ಅಥವಾ 70+ ಹಿರಿಯ ನಾಗರಿಕರು.",
			Documents:   "ಆಧಾರ್ ಕಾರ್ಡ್, ರೇಷನ್ ಕಾರ್ಡ್ ಮತ್ತು ಆದಾಯ ಪ್ರಮಾಣಪತ್ರ.",
		},
		"ml-IN": {
			Name:        "ആയുഷ്മാൻ ഭാരത് — പ്രധാനമന്ത്രി ജൻ ആരോഗ്യ യോജന (PM-JAY)",
			Overview:    "എംപാനൽ ചെയ്ത സർക്കാർ, സ്വകാര്യ ആശുപത്രികളിൽ സൗജന്യ പണരഹിത ചികിത്സ നൽകുന്ന ആരോഗ്യ ഇൻഷുറൻസ് പദ്ധതി.",
			Benefits:    "കുടുംബത്തിന് പ്രതിവർഷം ₹5,00,000 വരെ പണരഹിത ചികിത്സ (1,900+ ചികിത്സകൾ, 70+ മുതിർന്ന പൗരന്മാർക്കും കവർ).",
			Eligibility: "SECC-2011 അർഹ കുടുംബങ്ങൾ, AAY/PHH റേഷൻ കാർഡ് ഉടമകൾ അല്ലെങ്കിൽ 70+ മുതിർന്ന പൗരന്മാർ.",
			Documents:   "ആധാർ കാർഡ്, റേഷൻ കാർഡ്, വരുമാന സർട്ടിഫിക്കറ്റ് (ബാധകമെങ്കിൽ).",
		},
		"pa-IN": {
			Name:        "ਆਯੁਸ਼ਮਾਨ ਭਾਰਤ — ਪ੍ਰਧਾਨ ਮੰਤਰੀ ਜਨ ਅਰੋਗਿਆ ਯੋਜਨਾ (PM-JAY)",
			Overview:    "ਸੂਚੀਬੱਧ ਸਰਕਾਰੀ ਅਤੇ ਪ੍ਰਾਈਵੇਟ ਹਸਪਤਾਲਾਂ ਵਿੱਚ ਮੁਫ਼ਤ ਕੈਸ਼ਲੈੱਸ ਇਲਾਜ ਦੀ ਸਿਹਤ ਬੀਮਾ ਯੋਜਨਾ।",
			Benefits:    "ਪ੍ਰਤੀ ਪਰਿਵਾਰ ਪ੍ਰਤੀ ਸਾਲ ₹5,00,000 ਤੱਕ ਮੁਫ਼ਤ ਇਲਾਜ (1,900+ ਇਲਾਜ ਅਤੇ 70+ ਬਜ਼ੁਰਗਾਂ ਲਈ ਵੱਖਰਾ ਕਵਰ)।",
			Eligibility: "SECC-2011 ਯੋਗ ਪਰਿਵਾਰ, AAY/PHH ਰਾਸ਼ਨ ਕਾਰਡ ਧਾਰਕ ਜਾਂ 70+ ਸਾਲ ਦੇ ਬਜ਼ੁਰਗ ਨਾਗਰਿਕ।",
			Documents:   "ਆਧਾਰ ਕਾਰਡ, ਰਾਸ਼ਨ ਕਾਰਡ ਅਤੇ ਆਮਦਨ ਸਰਟੀਫਿਕੇਟ (ਜੇ ਲਾਗੂ ਹੋਵੇ)।",
		},
	},
	"ssy": {
		"mr-IN": {Name: "सुकन्या समृद्धी योजना (SSY)", Overview: "मुलींच्या शिक्षण आणि भविष्यासाठी करमुक्त बचत योजना.", Benefits: "उच्च व्याजदर व कलम 80C अंतर्गत ₹1,50,000 पर्यंत कर सवलत.", Eligibility: "10 वर्षांखालील मुलीच्या नावे पालक खाते उघडू शकतात.", Documents: "आधार कार्ड, मुलीचा जन्म दाखला व बँक/पोस्ट ऑफिस कागदपत्रे."},
		"gu-IN": {Name: "સુકન્યા સમૃદ્ધિ યોજના (SSY)", Overview: "દીકરીના શિક્ષણ અને ભવિષ્ય માટેની સરકારી બચત યોજના.", Benefits: "કર-મુક્ત ઊંચું વ્યાજ અને કલમ 80C હેઠળ ₹1,50,000 સુધી કપાત.", Eligibility: "10 વર્ષથી નાની દીકરીના નામે વાલી ખાતું ખોલાવી શકે છે.", Documents: "આધાર કાર્ડ, જન્મનું પ્રમાણપત્ર અને બેંક દસ્તાવેજ."},
		"bn-IN": {Name: "সুকন্যা সমৃদ্ধি যোজনা (SSY)", Overview: "কন্যা সন্তানের উচ্চশিক্ষা ও ভবিষ্যতের জন্য করমুক্ত সঞ্চয় প্রকল্প।", Benefits: "উচ্চ সুদের হার ও ধারা 80C অনুযায়ী ₹1,50,000 পর্যন্ত কর ছাড়।", Eligibility: "10 বছরের কম বয়সী কন্যা সন্তানের নামে অভিভাবক অ্যাকাউন্ট খুলতে পারেন।", Documents: "আধার কার্ড, জন্ম সনদ ও ব্যাংক নথি।"},
		"ta-IN": {Name: "சுகன்யா சம்ரித்தி யோஜனா (SSY)", Overview: "பெண் குழந்தைகளின் கல்வி மற்றும் எதிர்காலத்திற்கான வரி விலக்கு சேமிப்புத் திட்டம்.", Benefits: "உயர் வட்டி மற்றும் பிரிவு 80C கீழ் ₹1,50,000 வரை வரி விலக்கு.", Eligibility: "10 வயதுக்குட்பட்ட பெண் குழந்தையின் பெயரில் பெற்றோர் கணக்கு தொடங்கலாம்.", Documents: "ஆதார் அட்டை, பிறப்புச் சான்றிதழ் மற்றும் வங்கி ஆவணங்கள்."},
		"te-IN": {Name: "సుకన్య సమృద్ధి యోజన (SSY)", Overview: "ఆడపిల్లల విద్య మరియు భవిష్యత్తు కోసం పన్ను రహిత పొదుపు పథకం.", Benefits: "అధిక వడ్డీ మరియు 80C కింద ₹1,50,000 వరకు పన్ను మినహాయింపు.", Eligibility: "10 సంవత్సరాలలోపు బాలిక పేరుపై తల్లిదండ్రులు ఖాతా తెరవవచ్చు.", Documents: "ఆధార్ కార్డు, జనన ధృవీకరణ పత్రం మరియు బ్యాంకు పత్రాలు."},
		"kn-IN": {Name: "ಸುಕನ್ಯಾ ಸಮೃದ್ಧಿ ಯೋಜನೆ (SSY)", Overview: "ಹೆಣ್ಣು ಮಕ್ಕಳ ಶಿಕ್ಷಣ ಮತ್ತು ಭವಿಷ್ಯಕ್ಕಾಗಿ ತೆರಿಗೆ ಮುಕ್ತ ಉಳಿತಾಯ ಯೋಜನೆ.", Benefits: "ಹೆಚ್ಚಿನ ಬಡ್ಡಿದರ ಮತ್ತು 80C ಅಡಿ ₹1,50,000 ವರೆಗೆ ತೆರಿಗೆ ವಿನಾಯಿತಿ.", Eligibility: "10 ವರ್ಷದೊಳಗಿನ ಹೆಣ್ಣು ಮಗುವಿನ ಹೆಸರಿನಲ್ಲಿ ಪೋಷಕರು ಖಾತೆ ತೆರೆಯಬಹುದು.", Documents: "ಆಧಾರ್ ಕಾರ್ಡ್, ಜನನ ಪ್ರಮಾಣಪತ್ರ ಮತ್ತು ಬ್ಯಾಂಕ್ ದಾಖಲೆಗಳು."},
		"ml-IN": {Name: "സുകന്യ സമൃദ്ധി യോജന (SSY)", Overview: "പെൺകുട്ടികളുടെ വിദ്യാഭ്യാസത്തിനും ഭാവിക്കും വേണ്ടിയുള്ള നികുതി രഹിത സമ്പാദ്യ പദ്ധതി.", Benefits: "ഉയർന്ന പലിശയും 80C പ്രകാരം ₹1,50,000 വരെ നികുതി ഇളവും.", Eligibility: "10 വയസ്സിൽ താഴെയുള്ള പെൺകുട്ടിയുടെ പേരിൽ രക്ഷിതാക്കൾക്ക് അക്കൗണ്ട് തുടങ്ങാം.", Documents: "ആധാർ കാർഡ്, ജനന സർട്ടിഫിക്കറ്റ്, ബാങ്ക് രേഖകൾ."},
		"pa-IN": {Name: "ਸੁਕੰਨਿਆ ਸਮ੍ਰਿਧੀ ਯੋਜਨਾ (SSY)", Overview: "ਲੜਕੀਆਂ ਦੀ ਸਿੱਖਿਆ ਅਤੇ ਭਵਿੱਖ ਲਈ ਟੈਕਸ-ਮੁਕਤ ਬਚਤ ਯੋਜਨਾ।", Benefits: "ਉੱਚ ਵਿਆਜ ਦਰ ਅਤੇ ਧਾਰਾ 80C ਤਹਿਤ ₹1,50,000 ਤੱਕ ਟੈਕਸ ਛੋਟ।", Eligibility: "10 ਸਾਲ ਤੋਂ ਘੱਟ ਉਮਰ ਦੀ ਬੱਚੀ ਦੇ ਨਾਮ ਤੇ ਮਾਪੇ ਖਾਤਾ ਖੋਲ੍ਹ ਸਕਦੇ ਹਨ।", Documents: "ਆਧਾਰ ਕਾਰਡ, ਜਨਮ ਸਰਟੀਫਿਕੇਟ ਅਤੇ ਬੈਂਕ ਦਸਤਾਵੇਜ਼।"},
	},
	"apy": {
		"mr-IN": {Name: "अटल पेन्शन योजना (APY)", Overview: "असंघटित क्षेत्रातील नागरिकांसाठी निवृत्तीवेतन सुरक्षा योजना.", Benefits: "वयाच्या 60 वर्षांनंतर ₹1,000 ते ₹5,000 मासिक हमी पेन्शन.", Eligibility: "वय 18 ते 40 वर्षे आणि बचत बँक खाते असलेले भारतीय नागरिक.", Documents: "आधार कार्ड आणि बचत बँक पासबुक."},
		"gu-IN": {Name: "અટલ પેન્શન યોજના (APY)", Overview: "અસંગઠિત ક્ષેત્રના કામદારો માટે ખાતરીપૂર્વકની પેન્શન યોજના.", Benefits: "60 વર્ષની ઉંમર પછી ₹1,000 થી ₹5,000 માસિક પેન્શન.", Eligibility: "18 થી 40 વર્ષની ઉંમર અને બેંક ખાતું ધરાવતા ભારતીય નાગરિક.", Documents: "આધાર કાર્ડ અને બેંક પાસબુક."},
		"bn-IN": {Name: "অটল পেনশন যোজনা (APY)", Overview: "অসংগঠিত ক্ষেত্রের কর্মীদের জন্য নিশ্চিত পেনশন প্রকল্প।", Benefits: "60 বছর বয়সের পরে মাসে ₹1,000 থেকে ₹5,000 নিশ্চিত পেনশন।", Eligibility: "বয়স 18 থেকে 40 বছর এবং ব্যাংক অ্যাকাউন্ট থাকতে হবে।", Documents: "আধার কার্ড ও ব্যাংক পাসবুক।"},
		"ta-IN": {Name: "அடல் பென்ஷன் யோஜனா (APY)", Overview: "அமைப்புசாரா தொழிலாளர்களுக்கான உத்தரவாத ஓய்வூதியத் திட்டம்.", Benefits: "60 வயதுக்குப் பிறகு மாதம் ₹1,000 முதல் ₹5,000 வரை ஓய்வூதியம்.", Eligibility: "18 முதல் 40 வயதுக்குள் உள்ள வங்கிக் கணக்கு கொண்ட குடிமக்கள்.", Documents: "ஆதார் அட்டை மற்றும் வங்கிப் பாஸ்புக்."},
		"te-IN": {Name: "అటల్ పెన్షన్ యోజన (APY)", Overview: "అసంఘటిత రంగ కార్మికులకు హామీ పెన్షన్ పథకం.", Benefits: "60 ఏళ్ల తర్వాత నెలకు ₹1,000 నుండి ₹5,000 వరకు స్థిర పెన్షన్.", Eligibility: "18 నుండి 40 సంవత్సరాల వయస్సు గల బ్యాంకు ఖాతాదారులు.", Documents: "ఆధార్ కార్డు మరియు బ్యాంకు పాస్‌బుక్."},
		"kn-IN": {Name: "ಅಟಲ್ ಪಿಂಚಣಿ ಯೋಜನೆ (APY)", Overview: "ಅಸಂಘಟಿತ ವಲಯದ ನಾಗರಿಕರಿಗೆ ಖಾತರಿಯ ಪಿಂಚಣಿ ಯೋಜನೆ.", Benefits: "60 ವರ್ಷದ ನಂತರ ತಿಂಗಳಿಗೆ ₹1,000 ರಿಂದ ₹5,000 ಪಿಂಚಣಿ.", Eligibility: "18 ರಿಂದ 40 ವರ್ಷ ವಯಸ್ಸಿನ ಬ್ಯಾಂಕ್ ಖಾತೆ ಹೊಂದಿರುವ ನಾಗರಿಕರು.", Documents: "ಆಧಾರ್ ಕಾರ್ಡ್ ಮತ್ತು ಬ್ಯಾಂಕ್ ಪಾಸ್‌ಬುಕ್."},
		"ml-IN": {Name: "അടൽ പെൻഷൻ യോജന (APY)", Overview: "അസംഘടിത മേഖലയിലെ പൗരന്മാർക്കുള്ള ഉറപ്പുള്ള പെൻഷൻ പദ്ധതി.", Benefits: "60 വയസ്സിനു ശേഷം പ്രതിമാസം ₹1,000 മുതൽ ₹5,000 വരെ പെൻഷൻ.", Eligibility: "18 നും 40 നും ഇടയിൽ പ്രായമുള്ള ബാങ്ക് അക്കൗണ്ടുള്ള പൗരന്മാർ.", Documents: "ആധാർ കാർഡ്, ബാങ്ക് പാസ്ബുക്ക്."},
		"pa-IN": {Name: "ਅਟਲ ਪੈਨਸ਼ਨ ਯੋਜਨਾ (APY)", Overview: "ਅਸੰਗਠਿਤ ਖੇਤਰ ਦੇ ਨਾਗਰਿਕਾਂ ਲਈ ਗਾਰੰਟੀਸ਼ੁਦਾ ਪੈਨਸ਼ਨ ਯੋਜਨਾ।", Benefits: "60 ਸਾਲ ਦੀ ਉਮਰ ਤੋਂ ਬਾਅਦ ₹1,000 ਤੋਂ ₹5,000 ਮਹੀਨਾਵਾਰ ਪੈਨਸ਼ਨ।", Eligibility: "18 ਤੋਂ 40 ਸਾਲ ਦੀ ਉਮਰ ਅਤੇ ਬੈਂਕ ਖਾਤਾ ਧਾਰਕ ਭਾਰਤੀ ਨਾਗਰਿਕ।", Documents: "ਆਧਾਰ ਕਾਰਡ ਅਤੇ ਬੈਂਕ ਪਾਸਬੁੱਕ।"},
	},
}

// LocalizeNativeFraming builds crisp, verified vernacular prose without English bracket prefixes
// across all supported regional Indian languages.
func LocalizeNativeFraming(langCode, slug, citizenName, schemeName, fallbackHi, fallbackEn, facts string, satDocs, missDocs []string) string {
	l := NormalizeLanguage(langCode).Code
	if l == "en-IN" {
		return fallbackEn
	}
	if l == "hi-IN" {
		return fallbackHi
	}

	// Build native doc labels
	satLabels := joinNativeDocs(l, satDocs)
	missLabels := joinNativeDocs(l, missDocs)

	if perLang, hasScheme := regionalSchemeTable[slug]; hasScheme {
		if entry, ok := perLang[l]; ok {
			var b strings.Builder
			b.WriteString(entry.Name)
			b.WriteString(": ")
			b.WriteString(entry.Overview)
			b.WriteString("\n• ")
			b.WriteString(nativeSectionLabel(l, "benefits"))
			b.WriteString(": ")
			b.WriteString(entry.Benefits)
			b.WriteString("\n• ")
			b.WriteString(nativeSectionLabel(l, "eligibility"))
			b.WriteString(": ")
			b.WriteString(entry.Eligibility)
			b.WriteString("\n• ")
			b.WriteString(nativeSectionLabel(l, "documents"))
			b.WriteString(": ")
			b.WriteString(entry.Documents)
			if satLabels != "" {
				b.WriteString("\n✔ ")
				b.WriteString(nativeVaultReadyLabel(l, satLabels))
			}
			if missLabels != "" {
				b.WriteString("\n⚠ ")
				b.WriteString(nativeMissingDocsLabel(l, missLabels))
			}
			return b.String()
		}
	}

	// For non-curated schemes among the 2,066+ MyScheme records while offline (no Gemini key),
	// frame honestly in the selected regional language while including the verified English excerpt.
	cleanFacts := strings.TrimSpace(facts)
	if cleanFacts == "" {
		cleanFacts = fallbackEn
	}
	switch l {
	case "mr-IN":
		return fmt.Sprintf("%s बद्दल अधिकृत MyScheme माहिती (मराठी सारांश व मूळ संदर्भ):\n%s", schemeName, cleanFacts)
	case "gu-IN":
		return fmt.Sprintf("%s વિશે અધિકૃત MyScheme માહિતી (ગુજરાતી માર્ગદર્શન અને સત્તાવાર વિગતો):\n%s", schemeName, cleanFacts)
	case "bn-IN":
		return fmt.Sprintf("%s সম্পর্কিত সরকারি MyScheme তথ্য (বাংলা সারসংক্ষেপ ও মূল উৎস):\n%s", schemeName, cleanFacts)
	case "ta-IN":
		return fmt.Sprintf("%s பற்றிய அதிகாரப்பூர்வ MyScheme தகவல் (தமிழ் சுருக்கம் மற்றும் மூல விவரம்):\n%s", schemeName, cleanFacts)
	case "te-IN":
		return fmt.Sprintf("%s గురించి అధికారిక MyScheme సమాచారం (తెలుగు సారాంశం మరియు మూల వివరాలు):\n%s", schemeName, cleanFacts)
	case "kn-IN":
		return fmt.Sprintf("%s ಕುರಿತು ಅಧಿಕೃತ MyScheme ಮಾಹಿತಿ (ಕನ್ನಡ ಸಾರಾಂಶ ಮತ್ತು ಮೂಲ ವಿವರಗಳು):\n%s", schemeName, cleanFacts)
	case "ml-IN":
		return fmt.Sprintf("%s സംബന്ധിച്ച ഔദ്യോഗിക MyScheme വിവരങ്ങൾ (മലയാളം സംഗ്രഹം):\n%s", schemeName, cleanFacts)
	case "pa-IN":
		return fmt.Sprintf("%s ਬਾਰੇ ਅਧਿਕਾਰਤ MyScheme ਜਾਣਕਾਰੀ (ਪੰਜਾਬੀ ਸੰਖੇਪ ਅਤੇ ਮੂਲ ਵੇਰਵਾ):\n%s", schemeName, cleanFacts)
	case "or-IN":
		return fmt.Sprintf("%s ବିଷୟରେ ସରକାରୀ MyScheme ସୂଚନା:\n%s", schemeName, cleanFacts)
	default:
		return fallbackHi
	}
}

func joinNativeDocs(langCode string, docs []string) string {
	if len(docs) == 0 {
		return ""
	}
	labels := make([]string, 0, len(docs))
	for _, d := range docs {
		labels = append(labels, DocLabelLocalized(langCode, d))
	}
	return strings.Join(labels, ", ")
}

func nativeSectionLabel(langCode, key string) string {
	labels := map[string]map[string]string{
		"mr-IN": {"benefits": "फायदे", "eligibility": "पात्रता", "documents": "कागदपत्रे"},
		"gu-IN": {"benefits": "લાભો", "eligibility": "પાત્રતા", "documents": "દસ્તાવેજો"},
		"bn-IN": {"benefits": "সুবিধা", "eligibility": "যোগ্যতা", "documents": "প্রয়োজনীয় নথি"},
		"ta-IN": {"benefits": "நன்மைகள்", "eligibility": "தகுதி", "documents": "தேவையான ஆவணங்கள்"},
		"te-IN": {"benefits": "ప్రయోజనాలు", "eligibility": "అర్హత", "documents": "అవసరమైన పత్రాలు"},
		"kn-IN": {"benefits": "ಪ್ರಯೋಜನಗಳು", "eligibility": "ಅರ್ಹತೆ", "documents": "ಅಗತ್ಯ ದಾಖಲೆಗಳು"},
		"ml-IN": {"benefits": "ആനുകൂല്യങ്ങൾ", "eligibility": "യോഗ്യത", "documents": "ആവശ്യമായ രേഖകൾ"},
		"pa-IN": {"benefits": "ਲਾਭ", "eligibility": "ਯੋਗਤਾ", "documents": "ਲੋੜੀਂਦੇ ਦਸਤਾਵੇਜ਼"},
	}
	if m, ok := labels[langCode]; ok {
		if v, ok2 := m[key]; ok2 {
			return v
		}
	}
	return strings.ToUpper(key[:1]) + key[1:]
}

func nativeVaultReadyLabel(langCode, items string) string {
	switch langCode {
	case "mr-IN":
		return "व्हॉल्टमध्ये तयार कागदपत्रे: " + items
	case "gu-IN":
		return "વોલ્ટમાં ઉપલબ્ધ દસ્તાવેજો: " + items
	case "bn-IN":
		return "ভল্টে সংরক্ষিত নথি: " + items
	case "ta-IN":
		return "உங்கள் பெட்டகத்தில் உள்ள ஆவணங்கள்: " + items
	case "te-IN":
		return "వాల్ట్‌లో సిద్ధంగా ఉన్న పత్రాలు: " + items
	case "kn-IN":
		return "ವಾಲ್ಟ್‌ನಲ್ಲಿ ಲಭ್ಯವಿರುವ ದಾಖಲೆಗಳು: " + items
	case "ml-IN":
		return "വോൾട്ടിൽ തയ്യാറായ രേഖകൾ: " + items
	case "pa-IN":
		return "ਵਾਲਟ ਵਿੱਚ ਮੌਜੂਦ ਦਸਤਾਵੇਜ਼: " + items
	default:
		return "Ready in Vault: " + items
	}
}

func nativeMissingDocsLabel(langCode, items string) string {
	switch langCode {
	case "mr-IN":
		return "अर्जासाठी आवश्यक कागदपत्रे: " + items
	case "gu-IN":
		return "અરજી માટે જરૂરી દસ્તાવેજો: " + items
	case "bn-IN":
		return "আবেদনের জন্য বাকি নথি: " + items
	case "ta-IN":
		return "விண்ணப்பிக்கத் தேவையான ஆவணங்கள்: " + items
	case "te-IN":
		return "దరఖాస్తుకు కావాల్సిన పత్రాలు: " + items
	case "kn-IN":
		return "ಅರ್ಜಿಗೆ ಬೇಕಾದ ದಾಖಲೆಗಳು: " + items
	case "ml-IN":
		return "അപേക്ഷിക്കാൻ ആവശ്യമായ രേഖകൾ: " + items
	case "pa-IN":
		return "ਅਰਜ਼ੀ ਲਈ ਲੋੜੀਂਦੇ ਦਸਤਾਵੇਜ਼: " + items
	default:
		return "Missing documents: " + items
	}
}
