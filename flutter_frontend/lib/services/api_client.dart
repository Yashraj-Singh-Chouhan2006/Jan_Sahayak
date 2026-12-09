import 'dart:convert';
import 'dart:typed_data';
import 'package:http/http.dart' as http;
import '../models/api_models.dart';

class ApiClient {
  static const String baseUrl = String.fromEnvironment(
    'API_BASE_URL',
    defaultValue: 'http://127.0.0.1:8080',
  );

  String demoRole;
  String authToken;

  ApiClient({this.demoRole = 'citizen', this.authToken = ''});

  Map<String, String> _headers({bool jsonContent = true}) {
    final headers = <String, String>{};
    if (authToken.isNotEmpty) {
      headers['Authorization'] = 'Bearer $authToken';
    } else {
      headers['X-Demo-Role'] = demoRole;
    }
    if (jsonContent) {
      headers['Content-Type'] = 'application/json';
    }
    return headers;
  }

  Future<dynamic> _get(String path) async {
    try {
      final res = await http
          .get(Uri.parse('$baseUrl$path'), headers: _headers(jsonContent: false))
          .timeout(const Duration(seconds: 25));
      return _handleResponse(res);
    } catch (e) {
      throw _wrapNetworkError(e);
    }
  }

  Future<dynamic> _post(String path, Map<String, dynamic> body) async {
    try {
      final res = await http
          .post(
            Uri.parse('$baseUrl$path'),
            headers: _headers(),
            body: jsonEncode(body),
          )
          .timeout(const Duration(seconds: 35));
      return _handleResponse(res);
    } catch (e) {
      throw _wrapNetworkError(e);
    }
  }

  Future<dynamic> _patch(String path, Map<String, dynamic> body) async {
    try {
      final res = await http
          .patch(
            Uri.parse('$baseUrl$path'),
            headers: _headers(),
            body: jsonEncode(body),
          )
          .timeout(const Duration(seconds: 25));
      return _handleResponse(res);
    } catch (e) {
      throw _wrapNetworkError(e);
    }
  }

  Future<dynamic> _delete(String path) async {
    try {
      final res = await http
          .delete(Uri.parse('$baseUrl$path'), headers: _headers(jsonContent: false))
          .timeout(const Duration(seconds: 25));
      return _handleResponse(res);
    } catch (e) {
      throw _wrapNetworkError(e);
    }
  }

  Exception _wrapNetworkError(Object e) {
    final msg = e.toString();
    if (msg.contains('TimeoutException')) {
      return Exception('Request to JanSahayak API ($baseUrl) timed out. Check if the Go backend is running and responsive.');
    }
    if (msg.contains('ClientException') || msg.contains('SocketException') || msg.contains('Failed to fetch') || msg.contains('Connection refused')) {
      return Exception('Cannot reach JanSahayak API at $baseUrl. Start the Go backend on port 8080.');
    }
    return e is Exception ? e : Exception(msg);
  }

  dynamic _handleResponse(http.Response res) {
    if (res.statusCode >= 200 && res.statusCode < 300) {
      if (res.body.isEmpty) return {};
      return jsonDecode(res.body);
    }
    String message = 'HTTP ${res.statusCode}';
    try {
      final body = jsonDecode(res.body);
      if (body is Map && body['error'] is Map) {
        final err = body['error'] as Map;
        message = '${err['code'] ?? 'ERROR'}: ${err['message'] ?? res.body}';
      }
    } catch (_) {}
    throw Exception(message);
  }

  Future<AIStatus> getAIStatus() async {
    final data = await _get('/api/v1/system/ai');
    return AIStatus.fromJson(data as Map<String, dynamic>);
  }

  Future<AIStatus> configureGemini(String apiKey, {String model = 'gemini-2.5-flash'}) async {
    final data = await _post('/api/v1/system/ai', {
      'gemini_api_key': apiKey,
      'model': model,
    });
    return AIStatus.fromJson(data as Map<String, dynamic>);
  }

  Future<List<LanguageSpec>> getLanguages() async {
    final data = await _get('/api/v1/languages') as Map<String, dynamic>;
    final list = data['languages'] as List<dynamic>? ?? [];
    return list.whereType<Map<String, dynamic>>().map(LanguageSpec.fromJson).toList();
  }

  Future<List<CitizenSummary>> listCitizens() async {
    final data = await _get('/api/v1/citizens') as Map<String, dynamic>;
    final list = data['citizens'] as List<dynamic>? ?? [];
    return list.whereType<Map<String, dynamic>>().map(CitizenSummary.fromJson).toList();
  }

  Future<CitizenSummary> createCitizen({
    required String fullName,
    required String phone,
    required String stateCode,
    required String district,
    String preferredLanguage = 'hi-IN',
  }) async {
    final data = await _post('/api/v1/citizens', {
      'full_name': fullName,
      'phone': phone,
      'state_code': stateCode,
      'district': district,
      'preferred_language': preferredLanguage,
      'consent_given': true,
    }) as Map<String, dynamic>;
    return CitizenSummary.fromJson(data['citizen'] as Map<String, dynamic>);
  }

  Future<List<DocumentLineupItem>> getDocumentLineup(String citizenId) async {
    final data = await _get('/api/v1/citizens/$citizenId/lineup') as Map<String, dynamic>;
    final list = data['lineup'] as List<dynamic>? ?? [];
    return list.whereType<Map<String, dynamic>>().map(DocumentLineupItem.fromJson).toList();
  }

  Future<CitizenDocument> uploadDocument({
    required String citizenId,
    required String fileName,
    required Uint8List bytes,
    required String docTypeHint,
    bool autoVerify = true,
  }) async {
    final req = http.MultipartRequest(
      'POST',
      Uri.parse('$baseUrl/api/v1/citizens/$citizenId/documents'),
    );
    req.headers.addAll(_headers(jsonContent: false));
    req.fields['doc_type_hint'] = docTypeHint;
    req.fields['auto_verify'] = autoVerify.toString();
    req.files.add(http.MultipartFile.fromBytes('file', bytes, filename: fileName));

    final streamed = await req.send().timeout(const Duration(seconds: 45));
    final res = await http.Response.fromStream(streamed);
    final data = _handleResponse(res) as Map<String, dynamic>;
    return CitizenDocument.fromJson(data['document'] as Map<String, dynamic>);
  }

  Future<void> verifyDocument(String docId) async {
    await _patch('/api/v1/documents/$docId/verify', {'verified': true});
  }

  Future<void> deleteDocument(String docId) async {
    await _delete('/api/v1/documents/$docId');
  }

  Future<VoiceTurnResponse> sendVoiceTurn({
    required String citizenId,
    required String transcript,
    required String language,
    String? conversationId,
    Map<String, dynamic>? answers,
  }) async {
    final payload = <String, dynamic>{
      'citizen_id': citizenId,
      'transcript': transcript,
      'language': language,
    };
    if (conversationId != null && conversationId.isNotEmpty) {
      payload['conversation_id'] = conversationId;
    }
    if (answers != null && answers.isNotEmpty) {
      payload['answers'] = answers;
    }
    final data = await _post('/api/v1/voice/turn', payload) as Map<String, dynamic>;
    return VoiceTurnResponse.fromJson(data);
  }

  Future<List<Scheme>> listSchemes({String query = '', String state = '', String category = ''}) async {
    final params = <String, String>{};
    if (query.isNotEmpty) params['q'] = query;
    if (state.isNotEmpty && state != 'ALL') params['state'] = state;
    if (category.isNotEmpty) params['category'] = category;
    final uri = Uri.parse('$baseUrl/api/v1/schemes').replace(queryParameters: params.isEmpty ? null : params);
    final res = await http.get(uri, headers: _headers(jsonContent: false)).timeout(const Duration(seconds: 25));
    final data = _handleResponse(res) as Map<String, dynamic>;
    final list = data['schemes'] as List<dynamic>? ?? [];
    return list.whereType<Map<String, dynamic>>().map(Scheme.fromJson).toList();
  }

  Future<List<Application>> listApplications({String citizenId = ''}) async {
    final query = citizenId.isNotEmpty ? '?citizen_id=$citizenId' : '';
    final data = await _get('/api/v1/applications$query') as Map<String, dynamic>;
    final list = data['applications'] as List<dynamic>? ?? [];
    return list.whereType<Map<String, dynamic>>().map(Application.fromJson).toList();
  }

  Future<Application> autofillApplication({
    required String citizenId,
    required String schemeSlug,
    String? conversationId,
  }) async {
    final data = await _post('/api/v1/applications/autofill', {
      'citizen_id': citizenId,
      'scheme_slug': schemeSlug,
      if (conversationId != null && conversationId.isNotEmpty) 'conversation_id': conversationId,
    }) as Map<String, dynamic>;
    return Application.fromJson(data['application'] as Map<String, dynamic>);
  }

  Future<Application> submitApplication(String appId) async {
    final data = await _post('/api/v1/applications/$appId/submit', {
      'acknowledge_warnings': true,
    }) as Map<String, dynamic>;
    return Application.fromJson(data['application'] as Map<String, dynamic>);
  }

  String pdfUrl(String appId) => '$baseUrl/api/v1/applications/$appId/pdf';

  Future<Map<String, dynamic>> getPortalRegistryEntry(String schemeSlug) async {
    final data = await _get('/api/v1/portal-registry/$schemeSlug') as Map<String, dynamic>;
    return (data['entry'] as Map<String, dynamic>?) ?? {};
  }

  Future<PortalSessionPlan> preparePortalSession(
    String appId, {
    bool acknowledgeMediumRisks = true,
  }) async {
    final data = await _post('/api/v1/applications/$appId/portal-session/prepare', {
      'portal_consent': true,
      'acknowledge_medium_risks': acknowledgeMediumRisks,
    }) as Map<String, dynamic>;
    return PortalSessionPlan.fromJson(data['session_plan'] as Map<String, dynamic>);
  }

  Future<Application> updateApplicationFormData(String appId, Map<String, dynamic> formData) async {
    final data = await _patch('/api/v1/applications/$appId', {
      'form_data': formData,
    }) as Map<String, dynamic>;
    return Application.fromJson(data['application'] as Map<String, dynamic>);
  }

  Future<LiveAgentTelemetry> getPortalSessionStatus(String appId) async {
    final data = await _get('/api/v1/applications/$appId/portal-session/status') as Map<String, dynamic>;
    return LiveAgentTelemetry.fromJson(data);
  }

  Future<Map<String, dynamic>> launchPortalBrowser(
    String appId, {
    bool portalConsent = true,
    bool acknowledgeMediumRisks = true,
  }) async {
    final data = await _post('/api/v1/applications/$appId/portal-session/launch', {
      'portal_consent': portalConsent,
      'acknowledge_medium_risks': acknowledgeMediumRisks,
    }) as Map<String, dynamic>;
    return data;
  }

  Future<void> controlPortalBrowser(
    String appId, {
    required String type,
    double deltaY = 0,
    double x = 0,
    double y = 0,
    String text = '',
    String key = '',
  }) async {
    await _post('/api/v1/applications/$appId/portal-session/control', {
      'type': type,
      if (type == 'scroll') 'delta_y': deltaY,
      if (type == 'click') ...{'x': x, 'y': y},
      if (type == 'text') 'text': text,
      if (type == 'key') 'key': key,
    });
  }

  Future<void> controlLiveSession(String appId, Map<String, dynamic> event) async {
    await _post('/api/v1/applications/$appId/portal-session/control', event);
  }

  Future<void> sendPortalControl(
    String appId, {
    required String type,
    double deltaY = 0,
    double x = 0,
    double y = 0,
    String text = '',
    String key = '',
  }) async {
    await _post('/api/v1/applications/$appId/portal-session/control', {
      'type': type,
      'delta_y': deltaY,
      'x': x,
      'y': y,
      if (text.isNotEmpty) 'text': text,
      if (key.isNotEmpty) 'key': key,
    });
  }

  Future<Application> confirmPortalSubmission({
    required String appId,
    required String externalRef,
    required String portalName,
    required String portalUrl,
    required String acknowledgementText,
  }) async {
    final data = await _post('/api/v1/applications/$appId/portal-session/confirm', {
      'final_review_approved': true,
      'external_ref': externalRef,
      'portal_name': portalName,
      'portal_url': portalUrl,
      'acknowledgement_text': acknowledgementText,
      'status_verification_source': 'official_portal_acknowledgement',
    }) as Map<String, dynamic>;
    return Application.fromJson(data['application'] as Map<String, dynamic>);
  }
}
