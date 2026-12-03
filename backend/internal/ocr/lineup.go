package ocr

import "github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"

// DocumentCatalog returns the full Document Vault line-up, making clear which
// documents are core vs optional/scheme-specific ("not mandatory to upload all upfront").
func DocumentCatalog() []models.DocumentLineupItem {
	return []models.DocumentLineupItem{
		{
			DocType:             "aadhaar",
			LabelEn:             "Aadhaar Card",
			LabelHi:             "आधार कार्ड",
			Category:            "core_identity",
			RequirementNoteEn:   "Core identity & e-KYC (auto-masked XXXX-XXXX-1234).",
			RequirementNoteHi:   "मुख्य पहचान और ई-केवाईसी (आधार नंबर सुरक्षित रूप से छिपाया जाता है)।",
			ApplicableSchemes:   []string{"pm-kisan", "ladli-behna", "ayushman-bharat", "pm-mudra", "pm-awas-gramin"},
			IsOptionalByDefault: false,
		},
		{
			DocType:             "bank_passbook",
			LabelEn:             "Bank Passbook / Cancelled Cheque",
			LabelHi:             "बैंक पासबुक / कैंसिल चेक",
			Category:            "core_identity",
			RequirementNoteEn:   "Needed for DBT cash transfer schemes (Account No + IFSC).",
			RequirementNoteHi:   "सीधे खाते में पैसे (DBT) प्राप्त करने के लिए आवश्यक।",
			ApplicableSchemes:   []string{"pm-kisan", "ladli-behna", "pm-mudra", "pm-awas-gramin"},
			IsOptionalByDefault: false,
		},
		{
			DocType:             "income_certificate",
			LabelEn:             "Income Certificate",
			LabelHi:             "आय प्रमाणपत्र",
			Category:            "household_eligibility",
			RequirementNoteEn:   "Upload if applicable (required for Ladli Behna, PMAY-G).",
			RequirementNoteHi:   "यदि लागू हो तो अपलोड करें (लाड़ली बहना और आवास योजना के लिए ज़रूरी)।",
			ApplicableSchemes:   []string{"ladli-behna", "pm-awas-gramin", "ayushman-bharat"},
			IsOptionalByDefault: true,
		},
		{
			DocType:             "caste_certificate",
			LabelEn:             "Caste Certificate (if applicable)",
			LabelHi:             "जाति प्रमाणपत्र (यदि लागू हो)",
			Category:            "household_eligibility",
			RequirementNoteEn:   "Optional unless claiming SC/ST/OBC priority or MSME subsidies.",
			RequirementNoteHi:   "वैकल्पिक — SC/ST/OBC प्राथमिकता या सब्सिडी के लिए आवश्यक।",
			ApplicableSchemes:   []string{"pm-mudra", "ayushman-bharat", "pm-awas-gramin"},
			IsOptionalByDefault: true,
		},
		{
			DocType:             "ration_card",
			LabelEn:             "Ration Card",
			LabelHi:             "राशन कार्ड",
			Category:            "household_eligibility",
			RequirementNoteEn:   "Upload if applicable (required for Ayushman Bharat & PMAY-G).",
			RequirementNoteHi:   "यदि उपलब्ध हो तो अपलोड करें (आयुष्मान और आवास योजना के लिए ज़रूरी)।",
			ApplicableSchemes:   []string{"ayushman-bharat", "pm-awas-gramin"},
			IsOptionalByDefault: true,
		},
		{
			DocType:             "samagra_id",
			LabelEn:             "Samagra ID / Family ID",
			LabelHi:             "समग्र आईडी / परिवार आईडी",
			Category:            "household_eligibility",
			RequirementNoteEn:   "Required for MP Ladli Behna & state family-linked schemes.",
			RequirementNoteHi:   "म.प्र. लाड़ली बहना और परिवार-आधारित योजनाओं के लिए आवश्यक।",
			ApplicableSchemes:   []string{"ladli-behna"},
			IsOptionalByDefault: true,
		},
		{
			DocType:             "land_record",
			LabelEn:             "Land Record (Khatauni / 7-12)",
			LabelHi:             "खतौनी / भूमि रिकॉर्ड",
			Category:            "household_eligibility",
			RequirementNoteEn:   "Upload if you own agricultural land (required for PM-KISAN).",
			RequirementNoteHi:   "यदि कृषि भूमि है तो अपलोड करें (पीएम-किसान के लिए ज़रूरी)।",
			ApplicableSchemes:   []string{"pm-kisan"},
			IsOptionalByDefault: true,
		},
		{
			DocType:             "pan",
			LabelEn:             "PAN Card",
			LabelHi:             "पैन कार्ड",
			Category:            "optional_supporting",
			RequirementNoteEn:   "Upload if applicable (required for PM Mudra business loans).",
			RequirementNoteHi:   "यदि लागू हो तो अपलोड करें (पीएम मुद्रा लोन के लिए आवश्यक)।",
			ApplicableSchemes:   []string{"pm-mudra"},
			IsOptionalByDefault: true,
		},
		{
			DocType:             "domicile_certificate",
			LabelEn:             "Domicile / Residence Certificate",
			LabelHi:             "मूल निवास प्रमाणपत्र",
			Category:            "optional_supporting",
			RequirementNoteEn:   "Optional state residence proof for state-level schemes.",
			RequirementNoteHi:   "राज्य योजनाओं के लिए वैकल्पिक निवास प्रमाण।",
			ApplicableSchemes:   []string{"ladli-behna"},
			IsOptionalByDefault: true,
		},
		{
			DocType:             "marksheet_10",
			LabelEn:             "10th Marksheet",
			LabelHi:             "10वीं मार्कशीट",
			Category:            "optional_supporting",
			RequirementNoteEn:   "DOB proof and pre/post-matric scholarship percentage.",
			RequirementNoteHi:   "जन्म तिथि प्रमाण और छात्रवृत्ति प्रतिशत के लिए।",
			ApplicableSchemes:   []string{},
			IsOptionalByDefault: true,
		},
		{
			DocType:             "marksheet_12",
			LabelEn:             "12th Marksheet",
			LabelHi:             "12वीं मार्कशीट",
			Category:            "optional_supporting",
			RequirementNoteEn:   "Required for higher education & college scholarships.",
			RequirementNoteHi:   "कॉलेज और उच्च शिक्षा छात्रवृत्ति के लिए आवश्यक।",
			ApplicableSchemes:   []string{},
			IsOptionalByDefault: true,
		},
		{
			DocType:             "birth_certificate",
			LabelEn:             "Birth Certificate",
			LabelHi:             "जन्म प्रमाण पत्र",
			Category:            "optional_supporting",
			RequirementNoteEn:   "Age verification when DOB is not on Aadhaar.",
			RequirementNoteHi:   "उम्र और जन्म तिथि सत्यापन के लिए।",
			ApplicableSchemes:   []string{},
			IsOptionalByDefault: true,
		},
		{
			DocType:             "photo",
			LabelEn:             "Passport Size Photo",
			LabelHi:             "पासपोर्ट साइज फोटो",
			Category:            "optional_supporting",
			RequirementNoteEn:   "Optional applicant photograph.",
			RequirementNoteHi:   "वैकल्पिक आवेदक फोटो।",
			ApplicableSchemes:   []string{},
			IsOptionalByDefault: true,
		},
	}
}

// BuildCitizenLineup overlays a citizen's uploaded documents onto the DocumentCatalog.
func BuildCitizenLineup(docs []models.CitizenDocument) []models.DocumentLineupItem {
	byType := make(map[string]models.CitizenDocument)
	for _, d := range docs {
		existing, exists := byType[d.DocType]
		if !exists || (d.IsVerifiedByUser && !existing.IsVerifiedByUser) {
			byType[d.DocType] = d
		}
	}

	catalog := DocumentCatalog()
	for i := range catalog {
		if doc, ok := byType[catalog[i].DocType]; ok {
			cp := doc
			catalog[i].Document = &cp
			if doc.IsVerifiedByUser {
				catalog[i].Status = "verified"
			} else {
				catalog[i].Status = "pending_verify"
			}
		} else {
			catalog[i].Status = "missing"
		}
	}
	return catalog
}
