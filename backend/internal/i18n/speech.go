package i18n

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	urlRegex          = regexp.MustCompile(`https?://\S+`)
	markdownHdrRegex  = regexp.MustCompile(`(?m)^#{1,6}\s*`)
	citationMetaRegex = regexp.MustCompile(`\[(?:Chunk|Scheme|Source)[^\]]*\]`)
	jsonBraceRegex    = regexp.MustCompile(`\{[^{}]{0,240}\}`)
	isoDateRegex      = regexp.MustCompile(`\b(19\d{2}|20\d{2})-(\d{2})-(\d{2})\b`)
	rupeeAmountRegex  = regexp.MustCompile(`(?:₹|Rs\.?|INR)\s*([0-9][0-9,]*(?:\.[0-9]+)?)\+?`)
	commaNumberRegex  = regexp.MustCompile(`\b([0-9]{1,3}(?:,[0-9]{2,3})+)\+?`)
	plainBigNumRegex  = regexp.MustCompile(`\b([1-9][0-9]{2,7})\b`)
	bracketTagRegex   = regexp.MustCompile(`^\[[^\]]+\]\s*`)
	maskedAadhaarRe   = regexp.MustCompile(`XXXX-XXXX-(\d{4})`)
	multiSpaceRegex   = regexp.MustCompile(`\s+`)
)

// BuildCleanSpeechText prepares natural, TTS-friendly text in the target language:
// removes raw URLs/markdown/brackets, expands doc_type slugs into spoken names,
// and converts Indian comma numbers & rupee amounts into full spoken cardinal words
// so browser TTS never reads amounts digit-by-digit.
func BuildCleanSpeechText(langCode, raw string) string {
	l := NormalizeLanguage(langCode).Code
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}

	// Strip bracket tags, markdown headers, embedded citation/scheme tags, JSON fragments, and raw URLs.
	s = bracketTagRegex.ReplaceAllString(s, "")
	s = markdownHdrRegex.ReplaceAllString(s, "")
	s = citationMetaRegex.ReplaceAllString(s, "")
	s = jsonBraceRegex.ReplaceAllString(s, "")
	s = urlRegex.ReplaceAllString(s, localizedPortalWord(l))

	// Expand ISO dates (YYYY-MM-DD) into natural spoken date format.
	s = isoDateRegex.ReplaceAllStringFunc(s, func(m string) string {
		parts := strings.Split(m, "-")
		if len(parts) != 3 {
			return m
		}
		monthIdx, err := strconv.Atoi(parts[1])
		dayNum, err2 := strconv.Atoi(parts[2])
		if err != nil || err2 != nil || monthIdx < 1 || monthIdx > 12 {
			return m
		}
		months := []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
		if l == "hi-IN" {
			monthsHi := []string{"जनवरी", "फ़रवरी", "मार्च", "अप्रैल", "मई", "जून", "जुलाई", "अगस्त", "सितंबर", "अक्टूबर", "नवंबर", "दिसंबर"}
			return fmt.Sprintf("%d %s %s", dayNum, monthsHi[monthIdx-1], parts[0])
		}
		return fmt.Sprintf("%d %s %s", dayNum, months[monthIdx-1], parts[0])
	})

	// Pronounce official scheme abbreviations clearly instead of choppy hyphen-splitting.
	abbrevReplacer := strings.NewReplacer(
		"PM-KISAN", spokenPMKisan(l),
		"PM-JAY", spokenPMJay(l),
		"AB-PMJAY", spokenPMJay(l),
		"PMAY-G", "P M Awas Yojana Gramin",
		"PMMVY", "P M Matru Vandana Yojana",
		"PMMY", "P M Mudra Yojana",
		"PMUY", "P M Ujjwala Yojana",
		"MGNREGA", spokenMGNREGA(l),
		"NSAP", "N S A P",
		"e-KYC", "e K Y C",
		"IFSC", "I F S C",
		"DBT", "D B T",
		"LPG", "L P G",
		"BPL", "B P L",
		"SECC-2011", "S E C C 2011",
	)
	s = abbrevReplacer.Replace(s)

	s = maskedAadhaarRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := maskedAadhaarRe.FindStringSubmatch(m)
		if len(sub) == 2 {
			if l == "hi-IN" {
				return "अंतिम अंक " + sub[1]
			}
			return "ending in " + sub[1]
		}
		return m
	})

	// Replace internal doc_type slugs with spoken labels before removing underscores.
	for _, dt := range []string{
		"bank_passbook", "income_certificate", "caste_certificate",
		"land_record", "ration_card", "samagra_id", "domicile_certificate",
		"aadhaar", "pan", "photo",
	} {
		if strings.Contains(s, dt) {
			s = strings.ReplaceAll(s, dt, DocLabelLocalized(l, dt))
		}
	}

	// Expand rupee amounts ("₹6,000", "₹2,50,000", "₹1,20,000") into full spoken words.
	s = rupeeAmountRegex.ReplaceAllStringFunc(s, func(match string) string {
		sub := rupeeAmountRegex.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		cleanNum := strings.ReplaceAll(sub[1], ",", "")
		if intPart, _, hasDot := strings.Cut(cleanNum, "."); hasDot {
			cleanNum = intPart
		}
		n, err := strconv.ParseInt(cleanNum, 10, 64)
		if err != nil {
			return match
		}
		if l == "hi-IN" {
			return numberToHindiIndianWords(n) + " रुपये"
		}
		if l == "en-IN" {
			return numberToEnglishIndianWords(n) + " rupees"
		}
		return formatRegionalRupeeAmount(l, n)
	})

	// Expand other comma-formatted numbers like "2,066+" or "2,50,000".
	s = commaNumberRegex.ReplaceAllStringFunc(s, func(match string) string {
		hasPlus := strings.HasSuffix(match, "+")
		cleanNum := strings.TrimSuffix(strings.ReplaceAll(match, ",", ""), "+")
		n, err := strconv.ParseInt(cleanNum, 10, 64)
		if err != nil {
			return match
		}
		var words string
		if l == "hi-IN" {
			words = numberToHindiIndianWords(n)
			if hasPlus {
				words += " से अधिक"
			}
		} else {
			words = numberToEnglishIndianWords(n)
			if hasPlus {
				words = "over " + words
			}
		}
		return words
	})

	// Convert standalone 3-to-8-digit numbers (excluding 4-digit years like 2024..2030) to spoken words
	// so TTS engines never spell numbers like "6000" or "72000" digit-by-digit.
	s = plainBigNumRegex.ReplaceAllStringFunc(s, func(match string) string {
		n, err := strconv.ParseInt(match, 10, 64)
		if err != nil {
			return match
		}
		// Leave modern calendar years (1950-2035) as natural year digits if <= 4 digits.
		if n >= 1950 && n <= 2035 {
			return match
		}
		if l == "hi-IN" {
			return numberToHindiIndianWords(n)
		}
		return numberToEnglishIndianWords(n)
	})

	replacer := strings.NewReplacer(
		"**", "",
		"*", "",
		"`", "",
		"•", ". ",
		"✔", "",
		"⚠", "",
		"[", "",
		"]", "",
		"|", ", ",
		"—", ", ",
		"(", ", ",
		")", ", ",
		"\n", ". ",
		"/", " ",
		"_", " ",
	)
	s = replacer.Replace(s)
	s = strings.ReplaceAll(s, "..", ".")
	s = multiSpaceRegex.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func localizedPortalWord(l string) string {
	switch l {
	case "hi-IN", "mr-IN":
		return "आधिकारिक पोर्टल"
	case "gu-IN":
		return "અધિકૃત પોર્ટલ"
	case "bn-IN":
		return "সরকারি পোর্টাল"
	case "ta-IN":
		return "அதிகாரப்பூர்வ போர்டல்"
	case "te-IN":
		return "అధికారిక పోర్టల్"
	case "kn-IN":
		return "ಅಧಿಕೃತ ಪೋರ್ಟಲ್"
	case "ml-IN":
		return "ഔദ്യോഗിക പോർട്ടൽ"
	case "pa-IN":
		return "ਅਧਿਕਾਰਤ ਪੋਰਟਲ"
	default:
		return "the official portal"
	}
}

func spokenPMKisan(l string) string {
	switch l {
	case "hi-IN", "mr-IN":
		return "पीएम किसान"
	default:
		return "P M Kisan"
	}
}

func spokenPMJay(l string) string {
	switch l {
	case "hi-IN", "mr-IN":
		return "आयुष्मान भारत"
	default:
		return "P M Jay"
	}
}

func spokenMGNREGA(l string) string {
	switch l {
	case "hi-IN", "mr-IN":
		return "मनरेगा"
	default:
		return "M G Narega"
	}
}

func formatRegionalRupeeAmount(l string, n int64) string {
	rupeeUnit := map[string]string{
		"mr-IN": "रुपये",
		"gu-IN": "રૂપિયા",
		"bn-IN": "টাকা",
		"ta-IN": "ரூபாய்",
		"te-IN": "రూపాయలు",
		"kn-IN": "ರೂಪಾಯಿ",
		"ml-IN": "രൂപ",
		"pa-IN": "ਰੁਪਏ",
	}[l]
	if rupeeUnit == "" {
		return numberToEnglishIndianWords(n) + " rupees"
	}
	if n >= 100000 && n%100000 == 0 {
		lakhWord := map[string]string{
			"mr-IN": "लाख", "gu-IN": "લાખ", "bn-IN": "লক্ষ",
			"ta-IN": "லட்சம்", "te-IN": "లక్షల", "kn-IN": "ಲಕ್ಷ",
			"ml-IN": "ലക്ഷം", "pa-IN": "ਲੱਖ",
		}[l]
		return fmt.Sprintf("%d %s %s", n/100000, lakhWord, rupeeUnit)
	}
	return fmt.Sprintf("%d %s", n, rupeeUnit)
}

func numberToEnglishIndianWords(n int64) string {
	if n == 0 {
		return "zero"
	}
	if n < 0 {
		return "minus " + numberToEnglishIndianWords(-n)
	}

	var parts []string
	if n >= 10000000 {
		crores := n / 10000000
		parts = append(parts, belowThousandEnglish(crores)+" crore")
		n %= 10000000
	}
	if n >= 100000 {
		lakhs := n / 100000
		parts = append(parts, belowThousandEnglish(lakhs)+" lakh")
		n %= 100000
	}
	if n >= 1000 {
		thousands := n / 1000
		parts = append(parts, belowThousandEnglish(thousands)+" thousand")
		n %= 1000
	}
	if n > 0 {
		parts = append(parts, belowThousandEnglish(n))
	}
	return strings.Join(parts, " ")
}

func belowThousandEnglish(n int64) string {
	ones := []string{
		"", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine",
		"ten", "eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen",
	}
	tens := []string{"", "", "twenty", "thirty", "forty", "fifty", "sixty", "seventy", "eighty", "ninety"}

	var parts []string
	if n >= 100 {
		parts = append(parts, ones[n/100]+" hundred")
		n %= 100
	}
	if n >= 20 {
		t := tens[n/10]
		if n%10 > 0 {
			t += " " + ones[n%10]
		}
		parts = append(parts, t)
	} else if n > 0 {
		parts = append(parts, ones[n])
	}
	return strings.Join(parts, " ")
}

func numberToHindiIndianWords(n int64) string {
	if n == 0 {
		return "शून्य"
	}
	if n < 0 {
		return numberToHindiIndianWords(-n)
	}

	var parts []string
	if n >= 10000000 {
		c := n / 10000000
		parts = append(parts, belowHundredHindi(c)+" करोड़")
		n %= 10000000
	}
	if n >= 100000 {
		l := n / 100000
		parts = append(parts, belowHundredHindi(l)+" लाख")
		n %= 100000
	}
	if n >= 1000 {
		k := n / 1000
		parts = append(parts, belowHundredHindi(k)+" हजार")
		n %= 1000
	}
	if n >= 100 {
		h := n / 100
		parts = append(parts, belowHundredHindi(h)+" सौ")
		n %= 100
	}
	if n > 0 {
		parts = append(parts, belowHundredHindi(n))
	}
	return strings.Join(parts, " ")
}

func belowHundredHindi(n int64) string {
	words := []string{
		"", "एक", "दो", "तीन", "चार", "पाँच", "छह", "सात", "आठ", "नौ",
		"दस", "ग्यारह", "बारह", "तेरह", "चौदह", "पंद्रह", "सोलह", "सत्रह", "अठारह", "उन्नीस",
		"बीस", "इक्कीस", "बाईस", "तेईस", "चौबीस", "पच्चीस", "छब्बीस", "सत्ताईस", "अट्ठाईस", "उनतीस",
		"तीस", "इकतीस", "बत्तीस", "तैंतीस", "चौंतीस", "पैंतीस", "छत्तीस", "सैंतीस", "अड़तीस", "उनतालीस",
		"चालीस", "इकतालीस", "बयालीस", "तैंतालीस", "चवालीस", "पैंतालीस", "छियालीस", "सैंतालीस", "अड़तालीस", "उनचास",
		"पचास", "इक्यावन", "बावन", "तिरपन", "चौवन", "पचपन", "छप्पन", "सत्तावन", "अट्ठावन", "उनसठ",
		"साठ", "इकसठ", "बासठ", "तिरसठ", "चौंसठ", "पैंसठ", "छियासठ", "सड़सठ", "अड़सठ", "उनहत्तर",
		"सत्तर", "इकहत्तर", "बहत्तर", "तिहत्तर", "चौहत्तर", "पचहत्तर", "छिहत्तर", "सतहत्तर", "अठहत्तर", "उनासी",
		"अस्सी", "इक्यासी", "बयासी", "तिरासी", "चौरासी", "पचासी", "छियासी", "सत्तासी", "अट्ठासी", "नवासी",
		"नब्बे", "इक्यानबे", "बानबे", "तिरानबे", "चौरानबे", "पचानबे", "छियानबे", "सत्तानबे", "अट्ठानबे", "निन्यानबे",
	}
	if n >= 0 && int(n) < len(words) {
		return words[n]
	}
	return fmt.Sprintf("%d", n)
}
