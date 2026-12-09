/**
 * Reusable Multi-Scheme Portal Configuration Registry.
 * Combines verified portal entry routes, workflow stages, domain aliases,
 * conditional dependencies, and non-bypassable human verification barriers.
 * Zero scheme-specific imperative click scripts live here.
 */

export const HUMAN_BARRIER_TYPES = {
  CAPTCHA: "CAPTCHA",
  MOBILE_OTP: "MOBILE_OTP",
  EMAIL_OTP: "EMAIL_OTP",
  AADHAAR_EKYC: "AADHAAR_EKYC",
  PAN_VERIFICATION: "PAN_VERIFICATION",
  ESIGN: "E_SIGNATURE",
  CONSENT: "CONSENT_DECLARATION",
  FINAL_SUBMIT: "FINAL_SUBMIT",
  LOGIN_REQUIRED: "LOGIN_REQUIRED",
};

export const SCHEME_CONFIGS = {
  "pm-mudra": {
    schemeId: "pm-mudra",
    aliases: ["pmmy", "mudra", "pradhan mantri mudra yojana", "pradhan mantri mudra yojna", "shishu", "kishore", "tarun"],
    portalFamily: "jansamarth",
    schemeNameEn: "Pradhan Mantri MUDRA Yojana (PMMY)",
    officialPortalUrl: "https://www.jansamarth.in/home",
    catalogUrl: "https://www.jansamarth.in/government-of-india-schemes",
    simPath: "/jansamarth-sim.html?scheme=pm-mudra",
    navigationEntry: {
      schemePageUrl: "https://www.jansamarth.in/business-loan-pradhan-mantri-mudra-yojana-scheme",
      homeCardKeywords: ["Business Activity Loan", "Pradhan Mantri MUDRA", "MUDRA"],
      eligibilityBranchRadio: "Pradhan Mantri MUDRA Yojna",
    },
    eligibilityStages: ["category_selection", "scheme_branch_radio", "eligibility_assessment", "auth_gate", "bank_application"],
    knownFormSections: ["Business Activity Type", "Entrepreneur Qualifications", "Applicant Demographics", "Financial Project Cost"],
    requiredInformation: [
      "business_activity_status",
      "passed_class_8",
      "edp_training_completed",
      "business_nature",
      "gender",
      "social_category",
      "ex_serviceman_or_ph",
      "ner_hilly_region",
      "mudra_tarun_repaid",
      "urban_rural",
      "applicant_constitution",
      "estimated_project_cost_inr",
      "own_contribution_inr",
    ],
    conditionalDependencies: [
      { parentField: "scheme_branch", triggerValue: "Pradhan Mantri MUDRA Yojna", reveals: "PMMY eligibility questions" },
      { parentField: "applicant_constitution", triggerValue: "Non-Individual", reveals: "registration/incorporation details" },
    ],
    verificationBarriers: [HUMAN_BARRIER_TYPES.CAPTCHA, HUMAN_BARRIER_TYPES.MOBILE_OTP, HUMAN_BARRIER_TYPES.LOGIN_REQUIRED, HUMAN_BARRIER_TYPES.PAN_VERIFICATION, HUMAN_BARRIER_TYPES.AADHAAR_EKYC, HUMAN_BARRIER_TYPES.CONSENT, HUMAN_BARRIER_TYPES.FINAL_SUBMIT],
    fieldAliases: {
      scheme_branch: ["select a suitable option which help us to guide better scheme"],
      business_activity_status: ["type of business activity you are doing", "proposed to do", "business activity"],
      passed_class_8: ["passed class 8", "8th pass", "class 8"],
      edp_training_completed: ["undergone edp training", "edp training"],
      business_nature: ["nature of your business", "nature of business"],
      gender: ["select your gender", "what is your gender", "choose your gender", "gender"],
      social_category: ["select your social category", "social category", "caste category"],
      ex_serviceman_or_ph: ["ex-serviceman", "physically handicapped", "divyang"],
      ner_hilly_region: ["north east region", "hilly areas", "tribal areas", "uttarakhand", "himachal"],
      mudra_tarun_repaid: ["tarun", "mudra scheme", "successfully repaid previous loans"],
      urban_rural: ["select your location", "urban rural", "rural", "urban"],
      applicant_constitution: ["type of applicant/beneficiary", "select constitution", "constitution of business"],
      estimated_project_cost_inr: ["estimated project cost", "project cost", "cost of project"],
      own_contribution_inr: ["invest from your own source", "own contribution", "promoter contribution"],
    },
  },

  "pm-svanidhi": {
    schemeId: "pm-svanidhi",
    aliases: ["svanidhi", "pm svanidhi", "street vendor", "loan for street vendors", "vendor loan"],
    portalFamily: "jansamarth",
    schemeNameEn: "PM SVANidhi (PM Street Vendor's AtmaNirbhar Nidhi)",
    officialPortalUrl: "https://www.jansamarth.in/home",
    catalogUrl: "https://www.jansamarth.in/government-of-india-schemes",
    simPath: "/jansamarth-sim.html?scheme=pm-svanidhi",
    navigationEntry: {
      schemePageUrl: "https://www.jansamarth.in/prime-minister-svanidhi-scheme",
      homeCardKeywords: ["Business Activity Loan", "Street Vendor", "SVANidhi"],
      eligibilityBranchRadio: "Loan for Street Vendors",
    },
    eligibilityStages: ["category_selection", "scheme_branch_radio", "eligibility_assessment", "auth_gate", "vending_certificate_kyc"],
    knownFormSections: ["Vendor Eligibility", "Demographics", "Working Capital Loan Requirement"],
    requiredInformation: ["social_category", "gender", "requested_loan_amount_inr"],
    conditionalDependencies: [
      { parentField: "scheme_branch", triggerValue: "Loan for Street Vendors", reveals: "Street Vendor social category, gender, and loan amount" },
    ],
    verificationBarriers: [HUMAN_BARRIER_TYPES.CAPTCHA, HUMAN_BARRIER_TYPES.MOBILE_OTP, HUMAN_BARRIER_TYPES.AADHAAR_EKYC, HUMAN_BARRIER_TYPES.CONSENT, HUMAN_BARRIER_TYPES.FINAL_SUBMIT],
    fieldAliases: {
      scheme_branch: ["select a suitable option which help us to guide better scheme"],
      social_category: ["social category", "can we know your social category"],
      gender: ["what is your gender", "select your gender", "gender"],
      requested_loan_amount_inr: ["required loan", "loan amount", "working capital", "amount", "inr"],
      vendor_certificate_number: ["certificate of vending", "cov", "lor", "vending id"],
    },
  },

  "pmegp": {
    schemeId: "pmegp",
    aliases: ["pmegp", "prime minister employment generation programme", "kvic", "other business loan"],
    portalFamily: "jansamarth",
    schemeNameEn: "Prime Minister's Employment Generation Programme (PMEGP)",
    officialPortalUrl: "https://www.jansamarth.in/home",
    catalogUrl: "https://www.jansamarth.in/government-of-india-schemes",
    simPath: "/jansamarth-sim.html?scheme=pmegp",
    navigationEntry: {
      schemePageUrl: "https://www.jansamarth.in/prime-minister-employment-generation-program-scheme",
      homeCardKeywords: ["Business Activity Loan", "Other Business Loan", "PMEGP"],
      eligibilityBranchRadio: "Other Business Loan",
    },
    eligibilityStages: ["category_selection", "scheme_branch_radio", "eligibility_assessment", "auth_gate", "enterprise_dpr_upload"],
    knownFormSections: ["Enterprise Classification", "Applicant Profile", "Project Cost & Subsidy"],
    requiredInformation: [
      "business_activity_status",
      "passed_class_8",
      "edp_training_completed",
      "business_nature",
      "gender",
      "social_category",
      "urban_rural",
      "applicant_constitution",
      "estimated_project_cost_inr",
      "own_contribution_inr",
    ],
    conditionalDependencies: [
      { parentField: "scheme_branch", triggerValue: "Other Business Loan", reveals: "PMEGP/Business Activity fields" },
    ],
    verificationBarriers: [HUMAN_BARRIER_TYPES.CAPTCHA, HUMAN_BARRIER_TYPES.MOBILE_OTP, HUMAN_BARRIER_TYPES.AADHAAR_EKYC, HUMAN_BARRIER_TYPES.CONSENT, HUMAN_BARRIER_TYPES.FINAL_SUBMIT],
    fieldAliases: {
      scheme_branch: ["select a suitable option"],
      business_activity_status: ["type of business activity"],
      passed_class_8: ["passed class 8"],
      edp_training_completed: ["undergone edp training"],
      business_nature: ["nature of your business"],
      gender: ["select your gender"],
      social_category: ["select your social category"],
      urban_rural: ["select your location", "urban", "rural"],
      applicant_constitution: ["type of applicant", "select constitution"],
      estimated_project_cost_inr: ["estimated project cost"],
      own_contribution_inr: ["invest from your own source"],
    },
  },

  "kcc": {
    schemeId: "kcc",
    aliases: ["kcc", "kisan credit card", "agri loan", "kcc crop loan", "kcc fisheries", "agriculture loan"],
    portalFamily: "jansamarth",
    schemeNameEn: "Agri Loan - Kisan Credit Card (KCC)",
    officialPortalUrl: "https://www.jansamarth.in/home",
    catalogUrl: "https://www.jansamarth.in/government-of-india-schemes",
    simPath: "/jansamarth-sim.html?scheme=kcc",
    navigationEntry: {
      schemePageUrl: "https://www.jansamarth.in/kisan-credit-card-scheme",
      homeCardKeywords: ["Agri Loan - Kisan Credit Card", "Kisan Credit Card", "KCC"],
      eligibilityBranchRadio: "KCC Crop Loan",
    },
    eligibilityStages: ["category_selection", "kcc_type_selection", "location_hierarchy", "auth_gate", "land_bank_application"],
    knownFormSections: ["KCC Facility Type", "State & District Location", "Landholding & Crop Profile"],
    requiredInformation: ["kcc_facility_type", "state_code", "district"],
    conditionalDependencies: [
      { parentField: "kcc_facility_type", triggerValue: "KCC Crop Loan", reveals: "State & District dropdowns" },
      { parentField: "state_code", triggerValue: "*", reveals: "District dropdown options" },
    ],
    verificationBarriers: [HUMAN_BARRIER_TYPES.CAPTCHA, HUMAN_BARRIER_TYPES.MOBILE_OTP, HUMAN_BARRIER_TYPES.AADHAAR_EKYC, HUMAN_BARRIER_TYPES.CONSENT, HUMAN_BARRIER_TYPES.FINAL_SUBMIT],
    fieldAliases: {
      scheme_branch: ["select a suitable option which help us to guide better scheme", "select a suitable option"],
      kcc_facility_type: ["kcc crop loan", "kcc fisheries", "type of kcc"],
      state_code: ["state", "select state"],
      district: ["district", "select district"],
      khasra_number: ["khasra", "survey number", "land record"],
      land_area_hectares: ["land area", "hectares", "acres"],
    },
  },

  "aif": {
    schemeId: "aif",
    aliases: ["aif", "agriculture infrastructure fund", "agri infrastructure loan", "agri infra"],
    portalFamily: "jansamarth",
    schemeNameEn: "Agriculture Infrastructure Fund (AIF)",
    officialPortalUrl: "https://www.jansamarth.in/home",
    catalogUrl: "https://www.jansamarth.in/government-of-india-schemes",
    simPath: "/jansamarth-sim.html?scheme=aif",
    navigationEntry: {
      schemePageUrl: "https://www.jansamarth.in/agriculture-infrastructure-fund-scheme",
      homeCardKeywords: ["Agri Infrastructure Loan", "Agri Infrastructure"],
      eligibilityBranchRadio: "",
    },
    eligibilityStages: ["category_selection", "eligibility_assessment", "auth_gate", "project_application"],
    knownFormSections: ["Business Constitution", "Demographics", "Special Region Check", "Infrastructure Purpose", "Project Investment"],
    requiredInformation: ["applicant_constitution", "gender", "social_category", "ner_hilly_region", "aif_purpose", "estimated_project_cost_inr", "own_contribution_inr"],
    conditionalDependencies: [
      { parentField: "applicant_constitution", triggerValue: "Individual", reveals: "Individual AIF project fields" },
    ],
    verificationBarriers: [HUMAN_BARRIER_TYPES.CAPTCHA, HUMAN_BARRIER_TYPES.MOBILE_OTP, HUMAN_BARRIER_TYPES.AADHAAR_EKYC, HUMAN_BARRIER_TYPES.CONSENT, HUMAN_BARRIER_TYPES.FINAL_SUBMIT],
    fieldAliases: {
      applicant_constitution: ["select constitution of business", "constitution"],
      gender: ["choose your gender", "gender"],
      social_category: ["select your social category"],
      ner_hilly_region: ["located in the northeast region", "hilly areas", "tribal areas"],
      aif_purpose: ["choose the purpose for your loan", "purpose for your loan", "storage infrastructure"],
      estimated_project_cost_inr: ["estimated project cost", "project cost"],
      own_contribution_inr: ["invest from your own source", "own contribution"],
    },
  },

  "startup-india": {
    schemeId: "startup-india",
    aliases: ["startup", "startup india", "loan for startups", "stand up india", "seed fund"],
    portalFamily: "jansamarth",
    schemeNameEn: "Startup / Stand-Up Business Credit Scheme",
    officialPortalUrl: "https://www.jansamarth.in/home",
    catalogUrl: "https://www.jansamarth.in/government-of-india-schemes",
    simPath: "/jansamarth-sim.html?scheme=startup-india",
    navigationEntry: {
      schemePageUrl: "https://www.jansamarth.in/business-loan-startup-scheme",
      homeCardKeywords: ["Business Activity Loan", "Startup"],
      eligibilityBranchRadio: "Loan for Startups",
    },
    eligibilityStages: ["category_selection", "scheme_branch_radio", "entity_assessment", "auth_gate", "dpiit_bank_application"],
    knownFormSections: ["Entity Type", "Incorporation & Split Check", "Funding Purpose & Financial Outlay"],
    requiredInformation: ["startup_entity_type", "incorporation_date", "is_split_reconstruction", "startup_funding_purpose", "estimated_project_cost_inr", "own_contribution_inr"],
    conditionalDependencies: [
      { parentField: "scheme_branch", triggerValue: "Loan for Startups", reveals: "Entity type, Incorporation Date, Split check, Purpose" },
    ],
    verificationBarriers: [HUMAN_BARRIER_TYPES.CAPTCHA, HUMAN_BARRIER_TYPES.MOBILE_OTP, HUMAN_BARRIER_TYPES.PAN_VERIFICATION, HUMAN_BARRIER_TYPES.CONSENT, HUMAN_BARRIER_TYPES.FINAL_SUBMIT],
    fieldAliases: {
      scheme_branch: ["select a suitable option"],
      startup_entity_type: ["type of applicant", "private limited company", "registered partnership", "llp"],
      incorporation_date: ["date of incorporation", "enter your date of incorporation"],
      is_split_reconstruction: ["splitting up or reconstruction"],
      startup_funding_purpose: ["purpose", "prototype", "raw materials", "marketing", "licenses"],
      estimated_project_cost_inr: ["estimated project cost", "project cost"],
      own_contribution_inr: ["own source", "own contribution"],
    },
  },

  "pm-kisan": {
    schemeId: "pm-kisan",
    aliases: ["pm-kisan", "pm kisan", "pmkisan", "kisan samman nidhi"],
    portalFamily: "pmkisan",
    schemeNameEn: "Pradhan Mantri Kisan Samman Nidhi (PM-KISAN)",
    officialPortalUrl: "https://pmkisan.gov.in/",
    catalogUrl: "https://pmkisan.gov.in/RegistrationFormupdated.aspx",
    simPath: "/pmkisan-stage2-sim.html",
    navigationEntry: {
      homeCardKeywords: ["New Farmer Registration", "Farmer Corner"],
      eligibilityBranchRadio: "",
    },
    eligibilityStages: ["stage1_initial_gate", "otp_aadhaar_gate", "stage2_post_otp_form", "final_review"],
    knownFormSections: ["Location Details", "Farmer Personal Details", "Bank Account Details", "Land Holding Details"],
    requiredInformation: ["mobile_number", "state_code", "district", "applicant_name", "father_or_spouse_name", "dob", "gender", "caste_category", "bank_name", "bank_ifsc", "bank_account_no", "khasra_number", "land_area_hectares"],
    conditionalDependencies: [
      { parentField: "state_code", triggerValue: "*", reveals: "district" },
      { parentField: "district", triggerValue: "*", reveals: "sub_district" },
      { parentField: "sub_district", triggerValue: "*", reveals: "block" },
      { parentField: "block", triggerValue: "*", reveals: "village" },
      { parentField: "ownership_type", triggerValue: "Joint", reveals: "co_owner_name" },
    ],
    verificationBarriers: [HUMAN_BARRIER_TYPES.CAPTCHA, HUMAN_BARRIER_TYPES.AADHAAR_EKYC, HUMAN_BARRIER_TYPES.MOBILE_OTP, HUMAN_BARRIER_TYPES.CONSENT, HUMAN_BARRIER_TYPES.FINAL_SUBMIT],
    fieldAliases: {
      mobile_number: ["enter mobile no", "mobile no", "mobile number"],
      state_code: ["state", "select state"],
      district: ["district"],
      sub_district: ["sub-district", "tehsil", "taluk"],
      block: ["block"],
      village: ["village"],
      applicant_name: ["applicant name", "farmer name", "name of farmer"],
      father_or_spouse_name: ["father", "mother", "spouse"],
      dob: ["date of birth", "dob", "birth date"],
      gender: ["gender"],
      caste_category: ["category", "caste"],
      bank_name: ["bank name"],
      bank_ifsc: ["ifsc", "ifsc code"],
      bank_account_no: ["account number", "bank account"],
      khasra_number: ["khasra", "survey"],
      land_area_hectares: ["land area", "hectare"],
      ownership_type: ["ownership", "single", "joint"],
      co_owner_name: ["co-owner", "joint holder"],
    },
  },

  "e-shram": {
    schemeId: "e-shram",
    aliases: ["e-shram", "eshram", "nduw", "unorganised worker", "shramik card"],
    portalFamily: "universal",
    schemeNameEn: "e-Shram Unorganised Worker Registration (NDUW)",
    officialPortalUrl: "https://register.eshram.gov.in/#/user/self",
    catalogUrl: "https://eshram.gov.in/",
    navigationEntry: {
      schemePageUrl: "https://register.eshram.gov.in/#/user/self",
      homeCardKeywords: ["Register on eShram", "Self Registration"],
      landingCtas: ["Register on eShram", "Self Registration"],
    },
    eligibilityStages: ["self_registration_gate", "aadhaar_otp_ekyc", "personal_bank_skill_form"],
    knownFormSections: ["Aadhaar-Linked Mobile & Statutory Check", "EPFO / ESIC Membership"],
    requiredInformation: ["mobile_number", "epfo_member", "esic_member"],
    conditionalDependencies: [],
    verificationBarriers: [HUMAN_BARRIER_TYPES.CAPTCHA, HUMAN_BARRIER_TYPES.MOBILE_OTP, HUMAN_BARRIER_TYPES.AADHAAR_EKYC, HUMAN_BARRIER_TYPES.FINAL_SUBMIT],
    fieldAliases: {
      mobile_number: ["enter mobile number", "aadhaar linked mobile", "mobile number"],
      epfo_member: ["epfo", "employees provident fund", "member of epfo"],
      esic_member: ["esic", "employees state insurance", "member of esic"],
    },
  },

  "nfsa": {
    schemeId: "nfsa",
    aliases: ["nfsa", "ration card", "ration-card", "onorc", "one nation one ration card", "food security"],
    portalFamily: "universal",
    schemeNameEn: "NFSA Ration Card Portal",
    officialPortalUrl: "https://nfsa.gov.in/portal/apply_ration_card",
    catalogUrl: "https://nfsa.gov.in/Public/frmPublicGetMyRCDetails.aspx",
    navigationEntry: {
      schemePageUrl: "https://nfsa.gov.in/Public/frmPublicGetMyRCDetails.aspx",
      homeCardKeywords: ["Ration Card Details", "Common Registration Facility", "Apply for ration card"],
      landingCtas: ["Ration Card Details", "Know Your Ration Card Status", "Common Registration Facility"],
    },
    eligibilityStages: ["rc_search_or_crf_login", "captcha_otp_gate", "state_ration_portal"],
    knownFormSections: ["Search Criteria", "Ration Card Lookup / Public Login"],
    requiredInformation: ["ration_card_search_type", "ration_card_number"],
    conditionalDependencies: [],
    verificationBarriers: [HUMAN_BARRIER_TYPES.CAPTCHA, HUMAN_BARRIER_TYPES.MOBILE_OTP, HUMAN_BARRIER_TYPES.AADHAAR_EKYC, HUMAN_BARRIER_TYPES.FINAL_SUBMIT],
    fieldAliases: {
      ration_card_search_type: ["search type", "ddlsearchtype", "search by"],
      ration_card_number: ["ration card no", "rationcard no", "enter ration card", "search expression"],
    },
  },

  "pmv": {
    schemeId: "pmv",
    aliases: ["pmv", "pm-vishwakarma", "pm vishwakarma", "vishwakarma"],
    portalFamily: "universal",
    schemeNameEn: "PM Vishwakarma Artisan Scheme",
    officialPortalUrl: "https://pmvishwakarma.gov.in/",
    catalogUrl: "https://pmvishwakarma.gov.in/Login",
    navigationEntry: {
      schemePageUrl: "https://pmvishwakarma.gov.in/Login",
      homeCardKeywords: ["Applicant/ Beneficiary Login", "How to Register", "Login"],
      landingCtas: ["Applicant/ Beneficiary Login", "Login"],
    },
    eligibilityStages: ["beneficiary_login", "mobile_otp_aadhaar_ekyc", "artisan_registration_form"],
    knownFormSections: ["Beneficiary Login", "Artisan Trade & Bank Details"],
    requiredInformation: ["mobile_number", "trade_category"],
    conditionalDependencies: [],
    verificationBarriers: [HUMAN_BARRIER_TYPES.CAPTCHA, HUMAN_BARRIER_TYPES.MOBILE_OTP, HUMAN_BARRIER_TYPES.AADHAAR_EKYC, HUMAN_BARRIER_TYPES.FINAL_SUBMIT],
    fieldAliases: {
      mobile_number: ["mobile number", "please enter mobile no", "mobileno"],
      trade_category: ["trade", "artisan trade"],
    },
  },

  "nsp": {
    schemeId: "nsp",
    aliases: ["nsp", "national scholarship", "national-scholarship", "csspostmsossi", "post-matric scholarship", "scholarship"],
    portalFamily: "universal",
    schemeNameEn: "National Scholarship Portal (NSP)",
    officialPortalUrl: "https://scholarships.gov.in/",
    catalogUrl: "https://scholarships.gov.in/otrapplication/#/login-page",
    navigationEntry: {
      schemePageUrl: "https://scholarships.gov.in/otrapplication/#/login-page",
      homeCardKeywords: ["Apply now", "Register yourself", "Login"],
      landingCtas: ["Apply now", "Register yourself", "I have OTR", "Login"],
    },
    eligibilityStages: ["otr_portal", "aadhaar_consent_captcha_gate", "scholarship_application_form"],
    knownFormSections: ["One Time Registration (OTR) / Login", "Student & Academic Details"],
    requiredInformation: ["otr_id", "applicant_name"],
    conditionalDependencies: [],
    verificationBarriers: [HUMAN_BARRIER_TYPES.CONSENT, HUMAN_BARRIER_TYPES.CAPTCHA, HUMAN_BARRIER_TYPES.MOBILE_OTP, HUMAN_BARRIER_TYPES.FINAL_SUBMIT],
    fieldAliases: {
      otr_id: ["otr", "one time registration", "otr id", "application id"],
    },
  },
};

export function resolveSchemeConfig(schemeSlugOrName = "") {
  const low = String(schemeSlugOrName || "").toLowerCase().trim();
  if (!low) return null;
  if (SCHEME_CONFIGS[low]) return SCHEME_CONFIGS[low];
  for (const cfg of Object.values(SCHEME_CONFIGS)) {
    if (cfg.aliases.some((a) => low === a || low.includes(a))) {
      return cfg;
    }
  }
  return null;
}

export function listSupportedSchemeConfigs() {
  return Object.values(SCHEME_CONFIGS);
}
