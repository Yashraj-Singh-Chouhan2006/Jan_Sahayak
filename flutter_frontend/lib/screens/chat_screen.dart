import 'package:flutter/material.dart';
import '../l10n/app_strings.dart';
import '../models/api_models.dart';
import '../services/api_client.dart';
import '../services/voice_input_service.dart';
import '../services/voice_output_service.dart';
import '../theme/app_theme.dart';
import 'portal_assist_sheet.dart';

class ChatMessage {
  final bool isUser;
  final String text;
  final VoiceTurnResponse? response;
  final DateTime timestamp;

  ChatMessage({
    required this.isUser,
    required this.text,
    this.response,
    DateTime? timestamp,
  }) : timestamp = timestamp ?? DateTime.now();
}

class ChatScreen extends StatefulWidget {
  final ApiClient api;
  final CitizenSummary? citizen;
  final String language;
  final String? initialPrompt;
  final VoidCallback onApplicationUpdated;
  final VoidCallback onOpenApplicationsTab;

  const ChatScreen({
    super.key,
    required this.api,
    required this.citizen,
    required this.language,
    this.initialPrompt,
    required this.onApplicationUpdated,
    required this.onOpenApplicationsTab,
  });

  @override
  State<ChatScreen> createState() => _ChatScreenState();
}

class _ChatScreenState extends State<ChatScreen> with SingleTickerProviderStateMixin {
  final TextEditingController _inputCtrl = TextEditingController();
  final ScrollController _scrollCtrl = ScrollController();
  final VoiceInputController _voice = VoiceInputController();
  final VoiceOutputController _tts = VoiceOutputController();
  final List<ChatMessage> _messages = [];
  late final AnimationController _pulseCtrl;

  String? _conversationId;
  bool _sending = false;
  bool _listening = false;
  bool _autoSpeak = true;
  String _liveTranscript = '';

  static const _quickSituations = [
    ('🌾 Fasal kharab / Kisan madad', 'Meri fasal kharab ho gayi hai, mujhe sarkari madad chahiye'),
    ('🏪 Business / Loan chahiye', 'Mujhe apna chhota business shuru karna hai, loan chahiye'),
    ('🏠 Ghar / Awas yojana', 'Mere paas pakka ghar nahi hai, ghar banane ke liye madad chahiye'),
    ('🏥 Ilaj / Health madad', 'Parivar me bimari hai, ilaj ke liye sarkari madad chahiye'),
  ];

  @override
  void initState() {
    super.initState();
    _pulseCtrl = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 1100),
    );
  }

  @override
  void dispose() {
    _pulseCtrl.dispose();
    _voice.stopListening();
    _tts.stop();
    _inputCtrl.dispose();
    _scrollCtrl.dispose();
    super.dispose();
  }

  @override
  void didUpdateWidget(covariant ChatScreen oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.citizen?.id != widget.citizen?.id) {
      setState(() {
        _messages.clear();
        _conversationId = null;
      });
    }
    if (widget.initialPrompt != null &&
        widget.initialPrompt!.isNotEmpty &&
        widget.initialPrompt != oldWidget.initialPrompt) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        _sendMessage(widget.initialPrompt!);
      });
    }
  }

  void _toggleMic() {
    _tts.stop();
    if (_listening) {
      _voice.stopListening();
      _pulseCtrl.stop();
      setState(() => _listening = false);
      if (_liveTranscript.trim().isNotEmpty) {
        final t = _liveTranscript.trim();
        _liveTranscript = '';
        _sendMessage(t);
      }
      return;
    }

    setState(() {
      _listening = true;
      _liveTranscript = '';
    });
    _pulseCtrl.repeat(reverse: true);

    _voice.startListening(
      languageCode: widget.language,
      onResult: (text, isFinal) {
        if (!mounted) return;
        setState(() {
          _liveTranscript = text;
          _inputCtrl.text = text;
        });
        if (isFinal && text.trim().isNotEmpty) {
          _voice.stopListening();
          _pulseCtrl.stop();
          setState(() => _listening = false);
          final finalTxt = text.trim();
          _liveTranscript = '';
          _sendMessage(finalTxt);
        }
      },
      onError: (err) {
        if (!mounted) return;
        _pulseCtrl.stop();
        setState(() => _listening = false);
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(err)));
      },
      onDone: () {
        if (!mounted) return;
        _pulseCtrl.stop();
        setState(() => _listening = false);
      },
    );
  }

  Future<void> _sendMessage(String text) async {
    final trimmed = text.trim();
    if (trimmed.isEmpty || _sending) return;
    if (widget.citizen == null) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Please select or create a Citizen profile first.')),
      );
      return;
    }

    setState(() {
      _messages.add(ChatMessage(isUser: true, text: trimmed));
      _sending = true;
    });
    _inputCtrl.clear();
    _scrollToBottom();

    try {
      final resp = await widget.api.sendVoiceTurn(
        citizenId: widget.citizen!.id,
        transcript: trimmed,
        language: widget.language,
        conversationId: _conversationId,
      );
      if (!mounted) return;
      final spoken = resp.speechText.isNotEmpty
          ? resp.speechText
          : (resp.replyLocalized.isNotEmpty ? resp.replyLocalized : resp.replyHi);
      setState(() {
        _conversationId = resp.conversationId;
        _messages.add(ChatMessage(
          isUser: false,
          text: resp.replyLocalized.isNotEmpty ? resp.replyLocalized : resp.replyHi,
          response: resp,
        ));
      });
      if (_autoSpeak) {
        _tts.speak(spoken, languageCode: resp.language);
      }
      if (resp.applicationDraft != null) {
        widget.onApplicationUpdated();
      }
      _scrollToBottom();
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _messages.add(ChatMessage(
          isUser: false,
          text: 'Error: ${e.toString().replaceFirst('Exception: ', '')}',
        ));
      });
      _scrollToBottom();
    } finally {
      if (mounted) {
        setState(() => _sending = false);
      }
    }
  }

  void _scrollToBottom() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (_scrollCtrl.hasClients) {
        _scrollCtrl.animateTo(
          _scrollCtrl.position.maxScrollExtent + 120,
          duration: const Duration(milliseconds: 250),
          curve: Curves.easeOut,
        );
      }
    });
  }

  void _resetChat() {
    setState(() {
      _messages.clear();
      _conversationId = null;
    });
  }

  @override
  Widget build(BuildContext context) {
    final s = AppStrings.of(widget.language);
    return Column(
      children: [
        if (_messages.isNotEmpty)
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
            decoration: const BoxDecoration(
              color: Colors.white,
              border: Border(bottom: BorderSide(color: AppTheme.cardBorder)),
            ),
            child: Row(
              children: [
                const Icon(Icons.auto_awesome, size: 18, color: AppTheme.saffronAccent),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    s.navSahayak,
                    style: Theme.of(context).textTheme.titleSmall?.copyWith(fontWeight: FontWeight.w600),
                  ),
                ),
                IconButton(
                  onPressed: () {
                    setState(() => _autoSpeak = !_autoSpeak);
                    if (!_autoSpeak) _tts.stop();
                  },
                  icon: Icon(
                    _autoSpeak ? Icons.volume_up_rounded : Icons.volume_off_rounded,
                    color: _autoSpeak ? AppTheme.primaryNavy : AppTheme.textSecondary,
                  ),
                  tooltip: _autoSpeak ? 'Auto-Voice ON' : 'Auto-Voice OFF',
                ),
                TextButton.icon(
                  onPressed: _resetChat,
                  icon: const Icon(Icons.refresh, size: 16),
                  label: Text(s.newChatBtn),
                ),
              ],
            ),
          ),
        Expanded(
          child: _messages.isEmpty ? _buildEmptyState(s) : _buildMessageList(s),
        ),
        _buildComposer(s),
      ],
    );
  }

  Widget _buildEmptyState(AppStrings s) {
    return Center(
      child: SingleChildScrollView(
        padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 24),
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 680),
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              // BIG CONCENTRIC BLUE HALO MIC ORB + SOUNDWAVE (Mockup Screen 2)
              AnimatedBuilder(
                animation: _pulseCtrl,
                builder: (context, child) {
                  final scale = _listening ? 1.0 + (_pulseCtrl.value * 0.12) : 1.0;
                  return Column(
                    children: [
                      Stack(
                        alignment: Alignment.center,
                        children: [
                          Transform.scale(
                            scale: scale,
                            child: Container(
                              width: 158,
                              height: 158,
                              decoration: BoxDecoration(
                                shape: BoxShape.circle,
                                color: (_listening ? AppTheme.crimsonRisk : AppTheme.primaryBlue)
                                    .withValues(alpha: 0.08),
                              ),
                            ),
                          ),
                          Transform.scale(
                            scale: _listening ? 1.0 + (_pulseCtrl.value * 0.08) : 1.0,
                            child: Container(
                              width: 126,
                              height: 126,
                              decoration: BoxDecoration(
                                shape: BoxShape.circle,
                                color: (_listening ? AppTheme.crimsonRisk : AppTheme.haloBlue)
                                    .withValues(alpha: _listening ? 0.20 : 0.90),
                              ),
                            ),
                          ),
                          InkWell(
                            onTap: _toggleMic,
                            customBorder: const CircleBorder(),
                            child: Container(
                              width: 92,
                              height: 92,
                              decoration: BoxDecoration(
                                shape: BoxShape.circle,
                                color: _listening ? AppTheme.crimsonRisk : AppTheme.primaryBlue,
                                boxShadow: [
                                  BoxShadow(
                                    color: (_listening ? AppTheme.crimsonRisk : AppTheme.primaryBlue)
                                        .withValues(alpha: 0.32),
                                    blurRadius: 20,
                                    offset: const Offset(0, 8),
                                  ),
                                ],
                              ),
                              child: Icon(
                                _listening ? Icons.stop_rounded : Icons.mic_rounded,
                                color: Colors.white,
                                size: 44,
                              ),
                            ),
                          ),
                        ],
                      ),
                      const SizedBox(height: 14),
                      // Soundwave bars
                      Row(
                        mainAxisAlignment: MainAxisAlignment.center,
                        children: List.generate(11, (i) {
                          final baseH = [8.0, 14.0, 22.0, 14.0, 28.0, 18.0, 28.0, 14.0, 22.0, 14.0, 8.0][i];
                          final animH = _listening
                              ? baseH * (0.65 + 0.65 * ((_pulseCtrl.value + i * 0.15) % 1.0))
                              : baseH;
                          return AnimatedContainer(
                            duration: const Duration(milliseconds: 160),
                            margin: const EdgeInsets.symmetric(horizontal: 2.5),
                            width: 3.5,
                            height: animH,
                            decoration: BoxDecoration(
                              color: _listening ? AppTheme.crimsonRisk : AppTheme.primaryBlue,
                              borderRadius: BorderRadius.circular(4),
                            ),
                          );
                        }),
                      ),
                    ],
                  );
                },
              ),
              const SizedBox(height: 16),
              Text(
                _listening
                    ? s.listeningNow
                    : (widget.language == 'en-IN' ? 'Speak...' : 'Boliye...'),
                textAlign: TextAlign.center,
                style: TextStyle(
                  fontSize: 21,
                  fontWeight: FontWeight.w800,
                  color: _listening ? AppTheme.crimsonRisk : AppTheme.textPrimary,
                ),
              ),
              const SizedBox(height: 6),
              Text(
                widget.language == 'en-IN'
                    ? 'Which government scheme do you need help with?'
                    : 'Aapko kis yojana ke liye madad chahiye?',
                textAlign: TextAlign.center,
                style: const TextStyle(
                  fontSize: 15,
                  color: AppTheme.textSecondary,
                  height: 1.4,
                ),
              ),
              if (_liveTranscript.isNotEmpty) ...[
                const SizedBox(height: 8),
                Container(
                  padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
                  decoration: BoxDecoration(
                    color: Colors.white,
                    borderRadius: BorderRadius.circular(12),
                    border: Border.all(color: AppTheme.cardBorder),
                  ),
                  child: Text(
                    '"$_liveTranscript"',
                    style: const TextStyle(fontStyle: FontStyle.italic, color: AppTheme.textPrimary),
                  ),
                ),
              ],
              const SizedBox(height: 26),
              Wrap(
                spacing: 10,
                runSpacing: 10,
                alignment: WrapAlignment.center,
                children: _quickSituations.map((item) {
                  return ActionChip(
                    avatar: const Icon(Icons.bolt_rounded, size: 16, color: AppTheme.saffronAccent),
                    label: Text(item.$1),
                    backgroundColor: Colors.white,
                    side: const BorderSide(color: AppTheme.cardBorder),
                    padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
                    onPressed: () => _sendMessage(item.$2),
                  );
                }).toList(),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildMessageList(AppStrings s) {
    return ListView.builder(
      controller: _scrollCtrl,
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 16),
      itemCount: _messages.length + (_sending ? 1 : 0),
      itemBuilder: (context, index) {
        if (index == _messages.length) {
          return Align(
            alignment: Alignment.centerLeft,
            child: Container(
              margin: const EdgeInsets.only(top: 8),
              padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
              decoration: BoxDecoration(
                color: Colors.white,
                borderRadius: BorderRadius.circular(16),
                border: Border.all(color: AppTheme.cardBorder),
              ),
              child: const Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  SizedBox(width: 16, height: 16, child: CircularProgressIndicator(strokeWidth: 2)),
                  SizedBox(width: 10),
                  Text('JanSahayak...'),
                ],
              ),
            ),
          );
        }
        final msg = _messages[index];
        return msg.isUser ? _buildUserBubble(msg) : _buildAssistantBubble(msg, s);
      },
    );
  }

  Widget _buildUserBubble(ChatMessage msg) {
    return Align(
      alignment: Alignment.centerRight,
      child: Container(
        constraints: const BoxConstraints(maxWidth: 620),
        margin: const EdgeInsets.only(bottom: 14, left: 48),
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
        decoration: const BoxDecoration(
          color: AppTheme.primaryNavy,
          borderRadius: BorderRadius.only(
            topLeft: Radius.circular(16),
            topRight: Radius.circular(16),
            bottomLeft: Radius.circular(16),
            bottomRight: Radius.circular(4),
          ),
        ),
        child: Text(
          msg.text,
          style: const TextStyle(color: Colors.white, fontSize: 15, height: 1.45),
        ),
      ),
    );
  }

  Widget _buildAssistantBubble(ChatMessage msg, AppStrings s) {
    final resp = msg.response;
    return Align(
      alignment: Alignment.centerLeft,
      child: Container(
        constraints: const BoxConstraints(maxWidth: 740),
        margin: const EdgeInsets.only(bottom: 16, right: 16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Container(
              padding: const EdgeInsets.all(16),
              decoration: BoxDecoration(
                color: Colors.white,
                borderRadius: const BorderRadius.only(
                  topLeft: Radius.circular(4),
                  topRight: Radius.circular(16),
                  bottomLeft: Radius.circular(16),
                  bottomRight: Radius.circular(16),
                ),
                border: Border.all(color: AppTheme.cardBorder),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Container(
                        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
                        decoration: BoxDecoration(
                          color: AppTheme.primaryNavy.withValues(alpha: 0.08),
                          borderRadius: BorderRadius.circular(8),
                        ),
                        child: Text(
                          resp?.intent ?? 'SAHAYAK',
                          style: const TextStyle(
                            fontSize: 11,
                            fontWeight: FontWeight.w700,
                            color: AppTheme.primaryNavy,
                          ),
                        ),
                      ),
                      if (resp != null) ...[
                        const SizedBox(width: 8),
                        Text(
                          resp.languageLabel,
                          style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary),
                        ),
                      ],
                      const Spacer(),
                      IconButton(
                        onPressed: () {
                          final spoken = resp?.speechText.isNotEmpty == true
                              ? resp!.speechText
                              : msg.text;
                          _tts.speak(spoken, languageCode: resp?.language ?? widget.language);
                        },
                        icon: const Icon(Icons.volume_up_rounded, size: 18, color: AppTheme.primaryIndigo),
                        visualDensity: VisualDensity.compact,
                        tooltip: 'Listen',
                      ),
                    ],
                  ),
                  const SizedBox(height: 10),
                  SelectableText(
                    msg.text,
                    style: const TextStyle(fontSize: 15, color: AppTheme.textPrimary, height: 1.5),
                  ),
                ],
              ),
            ),
            if (resp != null && resp.matchedSchemes.isNotEmpty) ...[
              const SizedBox(height: 12),
              Padding(
                padding: const EdgeInsets.only(bottom: 8, left: 4),
                child: Text(
                  widget.language == 'en-IN' ? 'Suggested Schemes for You' : 'Aapke liye sujhavit yojanaen',
                  style: const TextStyle(fontSize: 15, fontWeight: FontWeight.w700, color: AppTheme.textPrimary),
                ),
              ),
              ...resp.matchedSchemes.asMap().entries.map((entry) {
                return _buildSchemeRecommendationCard(entry.key, entry.value, s);
              }),
            ],
            if (resp != null && resp.applicationDraft != null) ...[
              const SizedBox(height: 10),
              _buildInlineDraftCard(resp.applicationDraft!),
            ],
          ],
        ),
      ),
    );
  }

  (IconData, Color) _schemeStyle(MatchedSchemeResult sc) {
    final low = '${sc.slug} ${sc.nameEn}'.toLowerCase();
    if (low.contains('kisan') || low.contains('fasal') || low.contains('agri')) {
      return (Icons.eco_rounded, AppTheme.emeraldVerified);
    }
    if (low.contains('ayushman') || low.contains('health') || low.contains('jay')) {
      return (Icons.local_hospital_rounded, AppTheme.crimsonRisk);
    }
    if (low.contains('awas') || low.contains('housing') || low.contains('ghar')) {
      return (Icons.home_rounded, AppTheme.saffronAccent);
    }
    return (Icons.account_balance_rounded, AppTheme.primaryBlue);
  }

  Widget _buildSchemeRecommendationCard(int idx, MatchedSchemeResult sc, AppStrings s) {
    final isEligible = sc.verdict == 'ELIGIBLE';
    final (iconData, iconColor) = _schemeStyle(sc);
    return Card(
      margin: const EdgeInsets.only(bottom: 10),
      child: InkWell(
        borderRadius: BorderRadius.circular(18),
        onTap: _sending ? null : () => _sendMessage('${idx + 1} me apply kar do'),
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Row(
            children: [
              Container(
                width: 46,
                height: 46,
                decoration: BoxDecoration(
                  shape: BoxShape.circle,
                  color: iconColor.withValues(alpha: 0.14),
                ),
                child: Icon(iconData, color: iconColor, size: 24),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      sc.nameEn,
                      style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 15, color: AppTheme.textPrimary),
                    ),
                    if (sc.benefitSummaryEn.isNotEmpty) ...[
                      const SizedBox(height: 2),
                      Text(
                        sc.benefitSummaryEn,
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(fontSize: 12.5, color: AppTheme.textSecondary),
                      ),
                    ],
                    const SizedBox(height: 6),
                    Container(
                      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 3),
                      decoration: BoxDecoration(
                        color: (isEligible ? AppTheme.emeraldVerified : const Color(0xFF86EFAC))
                            .withValues(alpha: isEligible ? 0.18 : 0.35),
                        borderRadius: BorderRadius.circular(20),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Text(
                            isEligible ? 'Eligible' : 'Likely',
                            style: TextStyle(
                              fontSize: 11.5,
                              fontWeight: FontWeight.w700,
                              color: isEligible ? AppTheme.emeraldVerified : const Color(0xFF15803D),
                            ),
                          ),
                          const SizedBox(width: 4),
                          Icon(
                            Icons.check_rounded,
                            size: 13,
                            color: isEligible ? AppTheme.emeraldVerified : const Color(0xFF15803D),
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
              const SizedBox(width: 8),
              const Icon(Icons.chevron_right_rounded, color: AppTheme.textSecondary),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildInlineDraftCard(Application app) {
    final riskColor = app.riskLevel == 'HIGH'
        ? AppTheme.crimsonRisk
        : (app.riskLevel == 'MEDIUM' ? AppTheme.amberWarning : AppTheme.emeraldVerified);
    return Card(
      color: const Color(0xFFF0FDF4),
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(14),
        side: BorderSide(color: AppTheme.emeraldVerified.withValues(alpha: 0.4)),
      ),
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                const Icon(Icons.check_circle_rounded, color: AppTheme.emeraldVerified, size: 20),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    'Auto-Filled Application Ready: ${app.schemeSlug}',
                    style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 14),
                  ),
                ),
                Chip(
                  label: Text('${app.status.toUpperCase()} • ${app.riskLevel}'),
                  backgroundColor: riskColor.withValues(alpha: 0.12),
                  labelStyle: TextStyle(color: riskColor, fontSize: 11, fontWeight: FontWeight.w700),
                  side: BorderSide.none,
                  visualDensity: VisualDensity.compact,
                ),
              ],
            ),
            const SizedBox(height: 8),
            Text(
              'Filled fields: ${app.formData.keys.take(6).join(", ")}${app.formData.length > 6 ? "..." : ""}',
              style: const TextStyle(fontSize: 12.5, color: AppTheme.textSecondary),
            ),
            const SizedBox(height: 10),
            Wrap(
              spacing: 10,
              runSpacing: 8,
              alignment: WrapAlignment.end,
              children: [
                OutlinedButton.icon(
                  onPressed: widget.onOpenApplicationsTab,
                  icon: const Icon(Icons.assignment_turned_in_rounded, size: 16),
                  label: const Text('Review & PDF'),
                ),
                ElevatedButton.icon(
                  onPressed: () => showPortalAssistDialog(
                    context: context,
                    api: widget.api,
                    application: app,
                    onUpdated: widget.onApplicationUpdated,
                  ),
                  style: ElevatedButton.styleFrom(backgroundColor: AppTheme.saffronAccent),
                  icon: const Icon(Icons.open_in_browser_rounded, size: 17),
                  label: const Text('Open Real Portal & Auto-Fill'),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildComposer(AppStrings s) {
    return Container(
      padding: const EdgeInsets.fromLTRB(12, 10, 12, 12),
      decoration: const BoxDecoration(
        color: Colors.white,
        border: Border(top: BorderSide(color: AppTheme.cardBorder)),
      ),
      child: Row(
        children: [
          Container(
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              color: _listening ? AppTheme.crimsonRisk : AppTheme.saffronAccent,
            ),
            child: IconButton(
              onPressed: _toggleMic,
              icon: Icon(_listening ? Icons.stop_rounded : Icons.mic_rounded, color: Colors.white),
              tooltip: _listening ? s.listeningNow : s.tapMicToSpeak,
            ),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: TextField(
              controller: _inputCtrl,
              textInputAction: TextInputAction.send,
              onSubmitted: _sendMessage,
              decoration: InputDecoration(
                hintText: s.inputHint,
              ),
            ),
          ),
          const SizedBox(width: 8),
          ElevatedButton.icon(
            onPressed: _sending ? null : () => _sendMessage(_inputCtrl.text),
            style: ElevatedButton.styleFrom(
              padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 15),
            ),
            icon: const Icon(Icons.send_rounded, size: 18),
            label: Text(s.sendBtn),
          ),
        ],
      ),
    );
  }
}
