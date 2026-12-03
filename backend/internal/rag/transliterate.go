package rag

import (
	"strings"
	"unicode"
)

// ExpandMultilingualSearchTerms translates common Hindi, regional-language, and
// Devanagari-transliterated English terms (like "ओबीसी", "स्कॉलरशिप") into
// clean English MyScheme search terms, plus phonetic Latin transliterations.
func ExpandMultilingualSearchTerms(text string) string {
	low := strings.ToLower(strings.TrimSpace(text))
	var b strings.Builder
	b.WriteString(text)

	// 1. Direct bilingual & Devanagari loanword vocabulary
	expansions := map[string]string{
		// Categories & Social Groups
		"ओबीसी":     " obc other backward class ",
		"पिछड़ा":    " obc backward class ",
		"एससी":      " sc scheduled caste dalit ",
		"अनुसूचित जाति": " sc scheduled caste ",
		"एसटी":      " st scheduled tribe tribal ",
		"जनजाति":    " st scheduled tribe tribal ",
		"ईडब्ल्यूएस": " ews economically weaker ",
		"अल्पसंख्यक": " minority ",
		"विकलांग":   " disability disabled handicapped divyang ",
		"दिव्यांग":   " disability disabled handicapped divyang ",
		"विधवा":     " widow pension destitution ",
		"बुजुर्ग":   " senior citizen old age pension ",
		"वृद्ध":     " senior citizen old age pension ",
		"महिला":     " woman women mahila girl female ",
		"लड़की":     " girl daughter child ",
		"बेटी":      " girl daughter sukanya ",
		"गरीब":      " bpl poor poverty antodaya ",

		// Education & Scholarships (including Hindi-spelled English words from STT!)
		"स्कॉलरशिप": " scholarship stipend student education ",
		"छात्रवृत्ति": " scholarship stipend student education ",
		"पढ़ाई":     " education student study ",
		"शिक्षा":     " education school college ",
		"कॉलेज":     " college post matric higher education ",
		"मैट्रिक":    " matric pre-matric post-matric ",
		"स्टूडेंट":   " student scholarship ",
		"छात्र":     " student scholarship ",
		"लैपटॉप":    " laptop tablet student ",
		"साइकिल":    " cycle bicycle school student ",

		// Agriculture, Dairy, Fisheries
		"किसान":     " farmer agriculture crop kisan ",
		"kisan":     " farmer agriculture crop kisan ",
		"खेती":      " agriculture farmer crop land ",
		"फसल":      " crop agriculture fasal ",
		"सिंचाई":    " irrigation pump water agriculture ",
		"ट्रैक्टर":   " tractor farm machinery agriculture ",
		"मछली":      " fishery fisheries fisherman matsya ",
		"मत्स्य":     " fishery fisheries matsya ",
		"पशुपालन":   " animal husbandry dairy livestock cattle ",
		"डेयरी":     " dairy milk cattle ",
		"गाय":       " cow cattle dairy ",
		"बकरी":      " goat livestock ",
		"मुर्गी":     " poultry ",

		// Welfare, Health, Housing, Finance
		"पेंशन":     " pension retirement old age widow ",
		"पेंसन":     " pension ",
		"pension":   " pension retirement ",
		"आयुष्मान":  " ayushman pmjay health hospital medical ",
		"हेल्थ":     " health medical hospital ",
		"स्वास्थ्य":  " health medical hospital insurance ",
		"इलाज":      " medical hospital treatment health ",
		"अस्पताल":   " hospital medical treatment health ",
		"बीमा":      " insurance bima cover ",
		"इंश्योरेंस": " insurance bima ",
		"आवास":      " awas house housing rural urban ",
		"घर":        " house housing awas kutcha ",
		"मकान":      " house housing awas ",
		"मुद्रा":     " mudra loan business msme ",
		"लोन":       " loan credit microfinance ",
		"ऋण":       " loan credit ",
		"व्यापार":   " business enterprise msme entrepreneur ",
		"बिजनेस":    " business enterprise msme entrepreneur ",
		"दुकान":     " shop retail business ",
		"सिलाई":     " tailoring sewing machine garment ",
		"विश्वकर्मा": " vishwakarma artisan carpenter blacksmith ",
		"कंप्यूटर":   " computer skill training digital ",
		"ट्रेनिंग":   " training skill development ",
		"रोजगार":    " employment self employment skill ",
		"बेरोजगार":  " unemployed youth allowance ",
		"मजदूर":     " labour worker construction ",
		"श्रमिक":     " labour worker shramik ",
		"राशन":      " ration food security card ",
		"सोलर":      " solar pump rooftop energy ",
		"गैस":       " lpg gas cylinder ujjwala ",
		"उज्ज्वला":  " ujjwala lpg gas ",
		"विवाह":     " marriage wedding kanya ",
		"शादी":      " marriage wedding ",
		"मातृत्व":   " maternity pregnant mother nutrition ",
		"लाड़ली":    " ladli behna woman mp ",
		"लाडली":     " ladli behna woman mp ",
		"सुकन्या":   " sukanya girl child savings ",
		"अटल":      " atal pension ",

		// Regional languages key terms
		"কিষাণ":     " kisan farmer agriculture ",
		"স্কলারশিপ": " scholarship student ",
		"கிசான்":     " kisan farmer agriculture ",
		"உதவித்தொகை": " scholarship ",
		"కిసాన్":     " kisan farmer agriculture ",
		"స్కాలర్‌షిప్": " scholarship ",
		"કિસાન":     " kisan farmer agriculture ",
		"શિષ્યવૃત્તિ": " scholarship ",
		"ಕಿಸಾನ್":     " kisan farmer agriculture ",
		"ವಿದ್ಯಾರ್ಥಿವೇತನ": " scholarship ",
		"ਕਿਸਾਨ":     " kisan farmer agriculture ",
		"ਵਜ਼ੀਫ਼ਾ":    " scholarship ",
		"शिष्यवृत्ती": " scholarship ",
	}

	for k, v := range expansions {
		if strings.Contains(text, k) || strings.Contains(low, k) {
			b.WriteString(v)
		}
	}

	// 2. Phonetic Devanagari -> Latin transliteration ONLY for unmapped proper nouns/scheme names
	// (avoids polluting clean bilingual expansions with noisy spellings like "obisi"/"kolej").
	var extraUnknown []string
	for _, word := range strings.Fields(text) {
		matchedKnown := false
		for k := range expansions {
			if strings.Contains(word, k) || strings.Contains(strings.ToLower(word), k) {
				matchedKnown = true
				break
			}
		}
		if !matchedKnown {
			if lat := TransliterateDevanagari(word); lat != "" && len(lat) >= 3 {
				extraUnknown = append(extraUnknown, lat)
			}
		}
	}
	if len(extraUnknown) > 0 {
		b.WriteByte(' ')
		b.WriteString(strings.Join(extraUnknown, " "))
	}

	return b.String()
}

// TransliterateDevanagari converts Devanagari script tokens into approximate Latin
// words so transliterated queries ("मत्स्य", "सुकन्या", "स्कॉलरशिप") match English corpus words.
func TransliterateDevanagari(input string) string {
	var hasDevanagari bool
	for _, r := range input {
		if r >= 0x0900 && r <= 0x097F {
			hasDevanagari = true
			break
		}
	}
	if !hasDevanagari {
		return ""
	}

	// Normalize decomposed nukta characters to base letters before single-rune mapping.
	nuktaReplacer := strings.NewReplacer(
		"क़", "क", "ख़", "ख", "ग़", "ग", "ज़", "ज", "फ़", "फ", "ड़", "ड", "ढ़", "ढ",
	)
	input = nuktaReplacer.Replace(input)

	consonants := map[rune]string{
		'क': "k", 'ख': "kh", 'ग': "g", 'घ': "gh", 'ङ': "n",
		'च': "ch", 'छ': "chh", 'ज': "j", 'झ': "jh", 'ञ': "n",
		'ट': "t", 'ठ': "th", 'ड': "d", 'ढ': "dh", 'ण': "n",
		'त': "t", 'थ': "th", 'द': "d", 'ध': "dh", 'न': "n",
		'प': "p", 'फ': "ph", 'ब': "b", 'भ': "bh", 'म': "m",
		'य': "y", 'र': "r", 'ल': "l", 'व': "v", 'श': "sh",
		'ष': "sh", 'स': "s", 'ह': "h",
	}
	vowels := map[rune]string{
		'अ': "a", 'आ': "a", 'इ': "i", 'ई': "i", 'उ': "u", 'ऊ': "u",
		'ए': "e", 'ऐ': "ai", 'ओ': "o", 'औ': "au", 'ऋ': "ri", 'ऑ': "o",
	}
	matras := map[rune]string{
		'ा': "a", 'ि': "i", 'ी': "i", 'ु': "u", 'ू': "u",
		'े': "e", 'ै': "ai", 'ो': "o", 'ौ': "au", 'ृ': "ri", 'ॉ': "o",
	}

	runes := []rune(input)
	var out strings.Builder
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if v, ok := vowels[r]; ok {
			out.WriteString(v)
			continue
		}
		if c, ok := consonants[r]; ok {
			out.WriteString(c)
			// Check next rune for halant (virama) or vowel matra.
			if i+1 < len(runes) {
				next := runes[i+1]
				if next == '्' {
					i++ // skip inherent 'a'
					continue
				}
				if m, isMatra := matras[next]; isMatra {
					out.WriteString(m)
					i++
					continue
				}
			}
			// Inherent schwa if not at end of word.
			if i+1 < len(runes) && runes[i+1] >= 0x0900 && runes[i+1] <= 0x097F && !unicode.IsSpace(runes[i+1]) {
				out.WriteByte('a')
			}
			continue
		}
		switch r {
		case 'ं', 'ँ':
			out.WriteByte('n')
		case 'ः':
			out.WriteByte('h')
		case ' ':
			out.WriteByte(' ')
		default:
			if r < 128 {
				out.WriteRune(unicode.ToLower(r))
			}
		}
	}
	return strings.Join(strings.Fields(out.String()), " ")
}
