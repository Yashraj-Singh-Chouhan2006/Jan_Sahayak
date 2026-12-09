class ValidationWarning {
  final String code;
  final String severity;
  final String messageEn;
  final String messageHi;
  final List<String> relatedDocs;

  ValidationWarning({
    required this.code,
    required this.severity,
    required this.messageEn,
    required this.messageHi,
    required this.relatedDocs,
  });

  factory ValidationWarning.fromJson(Map<String, dynamic> json) {
    return ValidationWarning(
      code: json['code']?.toString() ?? '',
      severity: json['severity']?.toString() ?? 'LOW',
      messageEn: json['message_en']?.toString() ?? '',
      messageHi: json['message_hi']?.toString() ?? '',
      relatedDocs: (json['related_docs'] as List<dynamic>? ?? [])
          .map((e) => e.toString())
          .toList(),
    );
  }
}

class CitizenSummary {
  final String id;
  final String fullName;
  final String phone;
  final String stateCode;
  final String district;
  final String preferredLanguage;
  final bool consentGiven;
  final Map<String, dynamic> profileData;
  final int documentCount;
  final int verifiedDocCount;
  final List<String> uploadedDocTypes;
  final String highestRiskSeverity;
  final List<ValidationWarning> validationWarnings;

  CitizenSummary({
    required this.id,
    required this.fullName,
    required this.phone,
    required this.stateCode,
    required this.district,
    required this.preferredLanguage,
    required this.consentGiven,
    required this.profileData,
    required this.documentCount,
    required this.verifiedDocCount,
    required this.uploadedDocTypes,
    required this.highestRiskSeverity,
    required this.validationWarnings,
  });

  factory CitizenSummary.fromJson(Map<String, dynamic> json) {
    return CitizenSummary(
      id: json['id']?.toString() ?? '',
      fullName: json['full_name']?.toString() ?? 'Citizen',
      phone: json['phone']?.toString() ?? '',
      stateCode: json['state_code']?.toString() ?? 'ALL',
      district: json['district']?.toString() ?? '',
      preferredLanguage: json['preferred_language']?.toString() ?? 'hi-IN',
      consentGiven: json['consent_given'] == true,
      profileData: (json['profile_data'] as Map<String, dynamic>?) ?? {},
      documentCount: (json['document_count'] as num?)?.toInt() ?? 0,
      verifiedDocCount: (json['verified_doc_count'] as num?)?.toInt() ?? 0,
      uploadedDocTypes: (json['uploaded_doc_types'] as List<dynamic>? ?? [])
          .map((e) => e.toString())
          .toList(),
      highestRiskSeverity: json['highest_risk_severity']?.toString() ?? 'NONE',
      validationWarnings: (json['validation_warnings'] as List<dynamic>? ?? [])
          .whereType<Map<String, dynamic>>()
          .map(ValidationWarning.fromJson)
          .toList(),
    );
  }
}

class CitizenDocument {
  final String id;
  final String citizenId;
  final String docType;
  final String fileName;
  final String mimeType;
  final String ocrStatus;
  final String imageQuality;
  final double confidence;
  final bool verifiedByUser;
  final Map<String, dynamic> extractedData;

  CitizenDocument({
    required this.id,
    required this.citizenId,
    required this.docType,
    required this.fileName,
    required this.mimeType,
    required this.ocrStatus,
    required this.imageQuality,
    required this.confidence,
    required this.verifiedByUser,
    required this.extractedData,
  });

  factory CitizenDocument.fromJson(Map<String, dynamic> json) {
    return CitizenDocument(
      id: json['id']?.toString() ?? '',
      citizenId: json['citizen_id']?.toString() ?? '',
      docType: json['doc_type']?.toString() ?? 'other',
      fileName: json['file_name']?.toString() ?? '',
      mimeType: json['mime_type']?.toString() ?? '',
      ocrStatus: json['ocr_status']?.toString() ?? 'pending',
      imageQuality: json['image_quality']?.toString() ?? 'good',
      confidence: (json['confidence'] as num?)?.toDouble() ?? 0.0,
      verifiedByUser: json['verified_by_user'] == true,
      extractedData: (json['extracted_data'] as Map<String, dynamic>?) ?? {},
    );
  }
}

class DocumentLineupItem {
  final String docType;
  final String labelEn;
  final String labelHi;
  final bool required;
  final bool uploaded;
  final bool verified;
  final CitizenDocument? document;

  DocumentLineupItem({
    required this.docType,
    required this.labelEn,
    required this.labelHi,
    required this.required,
    required this.uploaded,
    required this.verified,
    this.document,
  });

  factory DocumentLineupItem.fromJson(Map<String, dynamic> json) {
    return DocumentLineupItem(
      docType: json['doc_type']?.toString() ?? '',
      labelEn: json['label_en']?.toString() ?? '',
      labelHi: json['label_hi']?.toString() ?? '',
      required: json['required'] == true,
      uploaded: json['uploaded'] == true,
      verified: json['verified'] == true,
      document: json['document'] is Map<String, dynamic>
          ? CitizenDocument.fromJson(json['document'] as Map<String, dynamic>)
          : null,
    );
  }
}

class LanguageSpec {
  final String code;
  final String nameEn;
  final String nativeName;
  final String samplePrompt;

  LanguageSpec({
    required this.code,
    required this.nameEn,
    required this.nativeName,
    required this.samplePrompt,
  });

  factory LanguageSpec.fromJson(Map<String, dynamic> json) {
    return LanguageSpec(
      code: json['code']?.toString() ?? 'hi-IN',
      nameEn: json['name_en']?.toString() ?? 'Hindi',
      nativeName: json['native_name']?.toString() ?? 'हिन्दी',
      samplePrompt: json['sample_prompt']?.toString() ?? '',
    );
  }
}

class Scheme {
  final String slug;
  final String nameEn;
  final String nameHi;
  final String category;
  final String stateCode;
  final String benefitSummaryEn;
  final String benefitSummaryHi;
  final List<String> requiredDocs;
  final String officialPortalUrl;

  Scheme({
    required this.slug,
    required this.nameEn,
    required this.nameHi,
    required this.category,
    required this.stateCode,
    required this.benefitSummaryEn,
    required this.benefitSummaryHi,
    required this.requiredDocs,
    required this.officialPortalUrl,
  });

  factory Scheme.fromJson(Map<String, dynamic> json) {
    return Scheme(
      slug: json['slug']?.toString() ?? '',
      nameEn: json['name_en']?.toString() ?? '',
      nameHi: json['name_hi']?.toString() ?? '',
      category: json['category']?.toString() ?? '',
      stateCode: json['state_code']?.toString() ?? 'ALL',
      benefitSummaryEn: json['benefit_summary_en']?.toString() ?? '',
      benefitSummaryHi: json['benefit_summary_hi']?.toString() ?? '',
      requiredDocs: (json['required_docs'] as List<dynamic>? ?? [])
          .map((e) => e.toString())
          .toList(),
      officialPortalUrl: json['official_portal_url']?.toString() ?? '',
    );
  }
}

class MatchedSchemeResult {
  final String slug;
  final String nameEn;
  final String nameHi;
  final String verdict;
  final String benefitSummaryEn;
  final String benefitSummaryHi;
  final List<String> satisfiedDocs;
  final List<String> missingDocs;

  MatchedSchemeResult({
    required this.slug,
    required this.nameEn,
    required this.nameHi,
    required this.verdict,
    required this.benefitSummaryEn,
    required this.benefitSummaryHi,
    required this.satisfiedDocs,
    required this.missingDocs,
  });

  factory MatchedSchemeResult.fromJson(Map<String, dynamic> json) {
    return MatchedSchemeResult(
      slug: json['slug']?.toString() ?? '',
      nameEn: json['name_en']?.toString() ?? '',
      nameHi: json['name_hi']?.toString() ?? '',
      verdict: json['verdict']?.toString() ?? 'NEEDS_INFO',
      benefitSummaryEn: json['benefit_summary_en']?.toString() ?? '',
      benefitSummaryHi: json['benefit_summary_hi']?.toString() ?? '',
      satisfiedDocs: (json['satisfied_docs_from_vault'] as List<dynamic>? ?? [])
          .map((e) => e.toString())
          .toList(),
      missingDocs: (json['missing_docs'] as List<dynamic>? ?? [])
          .map((e) => e.toString())
          .toList(),
    );
  }
}

class FollowUpQuestion {
  final String fieldKey;
  final String questionHi;
  final String questionEn;
  final String questionLocalized;
  final String answerType;

  FollowUpQuestion({
    required this.fieldKey,
    required this.questionHi,
    required this.questionEn,
    required this.questionLocalized,
    required this.answerType,
  });

  factory FollowUpQuestion.fromJson(Map<String, dynamic> json) {
    return FollowUpQuestion(
      fieldKey: json['field_key']?.toString() ?? '',
      questionHi: json['question_hi']?.toString() ?? '',
      questionEn: json['question_en']?.toString() ?? '',
      questionLocalized: json['question_localized']?.toString() ?? '',
      answerType: json['answer_type']?.toString() ?? 'string',
    );
  }
}

class Application {
  final String id;
  final String citizenId;
  final String schemeSlug;
  final String status;
  final String riskLevel;
  final String trackingRef;
  final String disclaimer;
  final Map<String, dynamic> formData;
  final List<String> missingRequiredFields;
  final List<ValidationWarning> riskFlags;
  final String? updatedAt;

  Application({
    required this.id,
    required this.citizenId,
    required this.schemeSlug,
    required this.status,
    required this.riskLevel,
    required this.trackingRef,
    required this.disclaimer,
    required this.formData,
    required this.missingRequiredFields,
    required this.riskFlags,
    this.updatedAt,
  });

  factory Application.fromJson(Map<String, dynamic> json) {
    return Application(
      id: json['id']?.toString() ?? '',
      citizenId: json['citizen_id']?.toString() ?? '',
      schemeSlug: json['scheme_slug']?.toString() ?? '',
      status: json['status']?.toString() ?? 'draft',
      riskLevel: json['risk_level']?.toString() ?? 'LOW',
      trackingRef: json['tracking_ref']?.toString() ?? '',
      disclaimer: json['disclaimer']?.toString() ?? '',
      formData: (json['form_data'] as Map<String, dynamic>?) ?? {},
      missingRequiredFields: (json['missing_required_fields'] as List<dynamic>? ?? [])
          .map((e) => e.toString())
          .toList(),
      riskFlags: (json['risk_flags'] as List<dynamic>? ?? [])
          .whereType<Map<String, dynamic>>()
          .map(ValidationWarning.fromJson)
          .toList(),
      updatedAt: json['updated_at']?.toString(),
    );
  }
}

class VoiceTurnResponse {
  final String conversationId;
  final String language;
  final String languageLabel;
  final String intent;
  final String replyLocalized;
  final String replyHi;
  final String replyEn;
  final String speechText;
  final List<MatchedSchemeResult> matchedSchemes;
  final List<FollowUpQuestion> followUpQuestions;
  final Application? applicationDraft;

  VoiceTurnResponse({
    required this.conversationId,
    required this.language,
    required this.languageLabel,
    required this.intent,
    required this.replyLocalized,
    required this.replyHi,
    required this.replyEn,
    required this.speechText,
    required this.matchedSchemes,
    required this.followUpQuestions,
    this.applicationDraft,
  });

  factory VoiceTurnResponse.fromJson(Map<String, dynamic> json) {
    return VoiceTurnResponse(
      conversationId: json['conversation_id']?.toString() ?? '',
      language: json['language']?.toString() ?? 'hi-IN',
      languageLabel: json['language_label']?.toString() ?? 'हिन्दी',
      intent: json['intent']?.toString() ?? 'DISCOVER',
      replyLocalized: json['reply_localized']?.toString() ?? '',
      replyHi: json['reply_hi']?.toString() ?? '',
      replyEn: json['reply_en']?.toString() ?? '',
      speechText: json['speech_text']?.toString() ?? '',
      matchedSchemes: (json['matched_schemes'] as List<dynamic>? ?? [])
          .whereType<Map<String, dynamic>>()
          .map(MatchedSchemeResult.fromJson)
          .toList(),
      followUpQuestions: (json['follow_up_questions'] as List<dynamic>? ?? [])
          .whereType<Map<String, dynamic>>()
          .map(FollowUpQuestion.fromJson)
          .toList(),
      applicationDraft: json['application_draft'] is Map<String, dynamic>
          ? Application.fromJson(json['application_draft'] as Map<String, dynamic>)
          : null,
    );
  }
}

class AIStatus {
  final bool isGenerative;
  final String providerName;
  final String providerKind;
  final bool canConfigureInUi;

  AIStatus({
    required this.isGenerative,
    required this.providerName,
    required this.providerKind,
    required this.canConfigureInUi,
  });

  factory AIStatus.fromJson(Map<String, dynamic> json) {
    return AIStatus(
      isGenerative: json['is_generative'] == true,
      providerName: json['provider_name']?.toString() ?? 'local-hybrid-rag',
      providerKind: json['provider_kind']?.toString() ?? 'local_fallback',
      canConfigureInUi: json['can_configure_in_ui'] == true,
    );
  }
}

class MappedPortalField {
  final String internalField;
  final dynamic value;
  final List<String> portalLabelHints;
  final String inputType;
  final String portalStep;
  final String source;
  final String sourceType;
  final bool verified;
  final double confidence;

  MappedPortalField({
    required this.internalField,
    this.value,
    required this.portalLabelHints,
    required this.inputType,
    required this.portalStep,
    this.source = '',
    this.sourceType = '',
    this.verified = false,
    this.confidence = 0,
  });

  factory MappedPortalField.fromJson(Map<String, dynamic> json) {
    return MappedPortalField(
      internalField: json['internal_field']?.toString() ?? '',
      value: json['value'],
      portalLabelHints: (json['portal_label_hints'] as List<dynamic>? ?? [])
          .map((e) => e.toString())
          .toList(),
      inputType: json['input_type']?.toString() ?? 'text',
      portalStep: json['portal_step']?.toString() ?? '',
      source: json['source']?.toString() ?? '',
      sourceType: json['source_type']?.toString() ?? '',
      verified: json['verified'] == true,
      confidence: (json['confidence'] is num) ? (json['confidence'] as num).toDouble() : 0,
    );
  }
}

class PortalSessionPlan {
  final String applicationId;
  final String schemeSlug;
  final String portalFamily;
  final String integrationMethod;
  final String officialPortalUrl;
  final String applicationUrl;
  final String portalState;
  final List<String> missingFields;
  final List<MappedPortalField> populatedFields;
  final List<String> humanRequiredGates;
  final List<String> humanInterventionSteps;
  final String privacyNotice;

  PortalSessionPlan({
    required this.applicationId,
    required this.schemeSlug,
    this.portalFamily = '',
    required this.integrationMethod,
    required this.officialPortalUrl,
    required this.applicationUrl,
    required this.portalState,
    this.missingFields = const [],
    required this.populatedFields,
    required this.humanRequiredGates,
    required this.humanInterventionSteps,
    required this.privacyNotice,
  });

  factory PortalSessionPlan.fromJson(Map<String, dynamic> json) {
    final val = json['validation'] is Map<String, dynamic> ? json['validation'] as Map<String, dynamic> : const {};
    return PortalSessionPlan(
      applicationId: json['application_id']?.toString() ?? '',
      schemeSlug: json['scheme_slug']?.toString() ?? '',
      portalFamily: json['portal_family']?.toString() ?? '',
      integrationMethod: json['integration_method']?.toString() ?? '',
      officialPortalUrl: json['official_portal_url']?.toString() ?? '',
      applicationUrl: json['application_url']?.toString() ?? '',
      portalState: json['portal_state']?.toString() ?? '',
      missingFields: (val['missing_fields'] as List<dynamic>? ?? [])
          .map((e) => e.toString())
          .toList(),
      populatedFields: (json['populated_fields'] as List<dynamic>? ?? [])
          .whereType<Map<String, dynamic>>()
          .map(MappedPortalField.fromJson)
          .toList(),
      humanRequiredGates: (json['human_required_gates'] as List<dynamic>? ?? [])
          .map((e) => e.toString())
          .toList(),
      humanInterventionSteps: (json['human_intervention_steps'] as List<dynamic>? ?? [])
          .map((e) => e.toString())
          .toList(),
      privacyNotice: json['privacy_notice']?.toString() ?? '',
    );
  }
}

class LiveFieldTelemetry {
  final String fieldLabel;
  final String fieldType;
  final String domain;
  final String canonicalKey;
  final String source;
  final double confidence;
  final dynamic value;
  final dynamic actualValue;
  final String status;
  final String displayStatus;
  final String errorReason;

  LiveFieldTelemetry({
    required this.fieldLabel,
    required this.fieldType,
    required this.domain,
    required this.canonicalKey,
    required this.source,
    required this.confidence,
    this.value,
    this.actualValue,
    required this.status,
    required this.displayStatus,
    this.errorReason = '',
  });

  factory LiveFieldTelemetry.fromJson(Map<String, dynamic> json) {
    return LiveFieldTelemetry(
      fieldLabel: json['field_label']?.toString() ?? '',
      fieldType: json['field_type']?.toString() ?? 'text',
      domain: json['domain']?.toString() ?? '',
      canonicalKey: json['canonical_key']?.toString() ?? '',
      source: json['source']?.toString() ?? '',
      confidence: (json['confidence'] is num) ? (json['confidence'] as num).toDouble() : 0,
      value: json['value'],
      actualValue: json['actual_value'],
      status: json['status']?.toString() ?? '',
      displayStatus: json['display_status']?.toString() ?? '',
      errorReason: json['error_reason']?.toString() ?? '',
    );
  }
}

class LiveAgentTelemetry {
  final String state;
  final bool pending;
  final String schemeName;
  final String portalUrl;
  final String aiProvider;
  final String humanActionMessage;
  final List<String> missingFields;
  final List<String> barriersEncountered;
  final List<String> validationErrors;
  final List<LiveFieldTelemetry> fields;
  final int totalDetected;
  final int filledVerified;

  LiveAgentTelemetry({
    required this.state,
    required this.pending,
    this.schemeName = '',
    this.portalUrl = '',
    this.aiProvider = '',
    this.humanActionMessage = '',
    this.missingFields = const [],
    this.barriersEncountered = const [],
    this.validationErrors = const [],
    this.fields = const [],
    this.totalDetected = 0,
    this.filledVerified = 0,
  });

  factory LiveAgentTelemetry.fromJson(Map<String, dynamic> json) {
    final metrics = json['metrics'] is Map<String, dynamic> ? json['metrics'] as Map<String, dynamic> : const {};
    return LiveAgentTelemetry(
      state: json['state']?.toString() ?? 'DISCOVERING',
      pending: json['pending'] == true,
      schemeName: json['scheme_name']?.toString() ?? '',
      portalUrl: json['portal_url']?.toString() ?? '',
      aiProvider: json['ai_provider']?.toString() ?? '',
      humanActionMessage: json['human_action_message']?.toString() ?? '',
      missingFields: (json['missing_fields'] as List<dynamic>? ?? []).map((e) => e.toString()).toList(),
      barriersEncountered: (json['barriers_encountered'] as List<dynamic>? ?? []).map((e) => e.toString()).toList(),
      validationErrors: (json['validation_errors'] as List<dynamic>? ?? []).map((e) => e.toString()).toList(),
      fields: (json['fields'] as List<dynamic>? ?? [])
          .whereType<Map<String, dynamic>>()
          .map(LiveFieldTelemetry.fromJson)
          .toList(),
      totalDetected: (metrics['total_fields_detected'] as num?)?.toInt() ?? 0,
      filledVerified: (metrics['filled_verified_fields'] as num?)?.toInt() ?? 0,
    );
  }
}
