import 'dart:async';
import 'dart:convert';
import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../models/api_models.dart';
import '../services/api_client.dart';
import '../services/portal_launcher.dart';
import '../theme/app_theme.dart';

Future<void> showPortalAssistDialog({
  required BuildContext context,
  required ApiClient api,
  required Application application,
  VoidCallback? onUpdated,
}) {
  return showDialog<void>(
    context: context,
    builder: (ctx) {
      final sz = MediaQuery.of(ctx).size;
      return Dialog(
        insetPadding: EdgeInsets.zero,
        shape: const RoundedRectangleBorder(borderRadius: BorderRadius.zero),
        child: SizedBox(
          width: sz.width,
          height: sz.height,
          child: _PortalAssistView(
            api: api,
            application: application,
            onUpdated: onUpdated,
          ),
        ),
      );
    },
  );
}

class _PortalAssistView extends StatefulWidget {
  final ApiClient api;
  final Application application;
  final VoidCallback? onUpdated;

  const _PortalAssistView({
    required this.api,
    required this.application,
    this.onUpdated,
  });

  @override
  State<_PortalAssistView> createState() => _PortalAssistViewState();
}

class _PortalAssistViewState extends State<_PortalAssistView> {
  PortalSessionPlan? _plan;
  String _portalUrl = '';
  String _portalName = '';
  bool _loading = true;
  bool _launchingLive = false;
  bool _liveLaunched = false;
  String? _warningNote;
  bool _confirming = false;
  Timer? _frameTimer;
  int _frameTick = 0;
  int _mobileSubTab = 0; // 0 = Live Browser, 1 = Auto-Filled Fields

  final _refCtrl = TextEditingController();
  final _ackCtrl = TextEditingController();

  @override
  void initState() {
    super.initState();
    _prepare();
  }

  @override
  void dispose() {
    _frameTimer?.cancel();
    _refCtrl.dispose();
    _ackCtrl.dispose();
    super.dispose();
  }

  Future<void> _prepare() async {
    setState(() {
      _loading = true;
      _warningNote = null;
    });
    try {
      final plan = await widget.api.preparePortalSession(widget.application.id);
      if (!mounted) return;
      final url = plan.applicationUrl.isNotEmpty ? plan.applicationUrl : plan.officialPortalUrl;
      setState(() {
        _plan = plan;
        _portalUrl = url;
        _portalName = plan.schemeSlug;
        _loading = false;
      });
    } catch (e) {
      try {
        final entry = await widget.api.getPortalRegistryEntry(widget.application.schemeSlug);
        if (!mounted) return;
        final url = (entry['application_url']?.toString().isNotEmpty == true)
            ? entry['application_url'].toString()
            : (entry['official_portal_url']?.toString() ?? 'https://www.myscheme.gov.in');
        setState(() {
          _portalUrl = url;
          _portalName = entry['portal_name']?.toString() ?? widget.application.schemeSlug;
          _warningNote = e.toString().replaceFirst('Exception: ', '');
          _loading = false;
        });
      } catch (_) {
        if (!mounted) return;
        setState(() {
          _portalUrl = 'https://www.myscheme.gov.in';
          _portalName = widget.application.schemeSlug;
          _warningNote = e.toString().replaceFirst('Exception: ', '');
          _loading = false;
        });
      }
    }
  }

  Future<void> _launchLiveAutoApply() async {
    if (_launchingLive) return;
    setState(() => _launchingLive = true);
    try {
      final res = await widget.api.launchPortalBrowser(widget.application.id);
      if (!mounted) return;
      setState(() {
        _liveLaunched = res['launched'] == true;
        if (res['portal_url'] is String && (res['portal_url'] as String).isNotEmpty) {
          _portalUrl = res['portal_url'] as String;
        }
      });
      _frameTimer?.cancel();
      _frameTimer = Timer.periodic(const Duration(milliseconds: 240), (_) {
        if (mounted) setState(() => _frameTick++);
      });
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(
          content: Text('Live Chrome/Edge Auto-Fill launched! Complete OTP/CAPTCHA & Submit in browser.'),
        ),
      );
    } catch (e) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('Live launch failed: ${e.toString().replaceFirst("Exception: ", "")}')),
      );
    } finally {
      if (mounted) setState(() => _launchingLive = false);
    }
  }

  void _copyText(String label, String value) {
    Clipboard.setData(ClipboardData(text: value));
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text('Copied $label'), duration: const Duration(seconds: 1)),
    );
  }

  Future<void> _confirmSubmit() async {
    if (_refCtrl.text.trim().length < 5) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Enter official portal Reference / Acknowledgement ID (min 5 chars).')),
      );
      return;
    }
    setState(() => _confirming = true);
    try {
      await widget.api.confirmPortalSubmission(
        appId: widget.application.id,
        externalRef: _refCtrl.text.trim(),
        portalName: _portalName.isNotEmpty ? _portalName : widget.application.schemeSlug,
        portalUrl: _portalUrl,
        acknowledgementText: _ackCtrl.text.trim().isEmpty
            ? 'Submitted on official portal'
            : _ackCtrl.text.trim(),
      );
      if (!mounted) return;
      widget.onUpdated?.call();
      Navigator.pop(context);
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Official portal submission recorded!')),
      );
    } catch (e) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('Confirm failed: ${e.toString().replaceFirst("Exception: ", "")}')),
      );
    } finally {
      if (mounted) setState(() => _confirming = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final fields = _plan?.populatedFields ??
        widget.application.formData.entries
            .map((e) => MappedPortalField(
                  internalField: e.key,
                  value: e.value,
                  portalLabelHints: [e.key],
                  inputType: 'text',
                  portalStep: 'Application Form',
                ))
            .toList();
    final isWide = MediaQuery.of(context).size.width >= 820;

    return Column(
      children: [
        Container(
          padding: EdgeInsets.fromLTRB(isWide ? 18 : 12, 10, 8, 10),
          decoration: const BoxDecoration(
            color: AppTheme.primaryNavy,
          ),
          child: Row(
            children: [
              const Icon(Icons.public_rounded, color: Colors.white, size: 20),
              const SizedBox(width: 8),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      isWide ? 'In-App Official Portal Browser & Live Auto-Apply' : 'In-App Live Browser',
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(color: Colors.white, fontWeight: FontWeight.w700, fontSize: 15),
                    ),
                    Text(
                      widget.application.schemeSlug.toUpperCase(),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(color: Colors.white.withValues(alpha: 0.8), fontSize: 11),
                    ),
                  ],
                ),
              ),
              ElevatedButton.icon(
                onPressed: _launchingLive ? null : _launchLiveAutoApply,
                style: ElevatedButton.styleFrom(
                  backgroundColor: _liveLaunched ? AppTheme.emeraldVerified : AppTheme.saffronAccent,
                  padding: EdgeInsets.symmetric(horizontal: isWide ? 14 : 10, vertical: 9),
                ),
                icon: _launchingLive
                    ? const SizedBox(
                        width: 14,
                        height: 14,
                        child: CircularProgressIndicator(strokeWidth: 2, color: Colors.white),
                      )
                    : const Icon(Icons.bolt_rounded, size: 16),
                label: Text(
                  isWide
                      ? (_liveLaunched ? 'Live Chrome Active' : 'Launch Live Auto-Fill')
                      : (_liveLaunched ? 'Live' : 'Auto-Fill'),
                  style: const TextStyle(fontSize: 12.5),
                ),
              ),
              const SizedBox(width: 4),
              IconButton(
                onPressed: () => Navigator.pop(context),
                icon: const Icon(Icons.close, color: Colors.white),
                visualDensity: VisualDensity.compact,
              ),
            ],
          ),
        ),
        if (!isWide)
          Container(
            color: Colors.white,
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
            child: Row(
              children: [
                Expanded(
                  child: ChoiceChip(
                    label: const Center(child: Text('Live Browser')),
                    selected: _mobileSubTab == 0,
                    onSelected: (_) => setState(() => _mobileSubTab = 0),
                  ),
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: ChoiceChip(
                    label: Center(child: Text('Fields (${fields.length})')),
                    selected: _mobileSubTab == 1,
                    onSelected: (_) => setState(() => _mobileSubTab = 1),
                  ),
                ),
              ],
            ),
          ),
        Expanded(
          child: _loading
              ? const Center(child: CircularProgressIndicator())
              : isWide
                  ? Row(
                      children: [
                        Expanded(flex: 78, child: _buildInAppBrowserPane()),
                        const VerticalDivider(width: 1, color: AppTheme.cardBorder),
                        Expanded(flex: 22, child: _buildAutofillSidebar(fields)),
                      ],
                    )
                  : (_mobileSubTab == 0 ? _buildInAppBrowserPane() : _buildAutofillSidebar(fields)),
        ),
      ],
    );
  }

  Widget _buildInAppBrowserPane() {
    final steps = [
      ('1. Open Chrome Browser', 'Launches a clean, private Chrome window directly on your screen.'),
      ('2. Live Search & Typing', 'Opens MyScheme / Web Search and types "${widget.application.schemeSlug.toUpperCase()}" live.'),
      ('3. Click Working Portal Link', 'Automatically clicks the 1st working official link (retries 2nd/3rd if 404).'),
      ('4. Live Auto-Fill & Human Gate', 'Fills safe fields live and pauses at OTP / CAPTCHA / Final Submit.'),
    ];
    return Container(
      color: AppTheme.canvasBg,
      padding: const EdgeInsets.all(10),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
            decoration: BoxDecoration(
              color: Colors.white,
              borderRadius: BorderRadius.circular(10),
              border: Border.all(color: AppTheme.cardBorder),
            ),
            child: Row(
              children: [
                const Icon(Icons.lock_outline_rounded, size: 16, color: AppTheme.emeraldVerified),
                const SizedBox(width: 8),
                Expanded(
                  child: SelectableText(
                    _portalUrl,
                    maxLines: 1,
                    style: const TextStyle(fontSize: 12.5, color: AppTheme.primaryIndigo, fontWeight: FontWeight.w600),
                  ),
                ),
                IconButton(
                  onPressed: () => openExternalPortalUrl(_portalUrl),
                  icon: const Icon(Icons.open_in_new_rounded, size: 17),
                  visualDensity: VisualDensity.compact,
                  tooltip: 'Open URL in Tab',
                ),
              ],
            ),
          ),
          const SizedBox(height: 8),
          if (_liveLaunched)
            Expanded(
              child: ClipRRect(
                borderRadius: BorderRadius.circular(12),
                child: Container(
                  width: double.infinity,
                  decoration: BoxDecoration(
                    color: Colors.black,
                    border: Border.all(color: AppTheme.cardBorder),
                    borderRadius: BorderRadius.circular(12),
                  ),
                  child: LayoutBuilder(
                    builder: (context, constraints) {
                      return Stack(
                        children: [
                          Listener(
                            onPointerSignal: (event) {
                              if (event is PointerScrollEvent) {
                                widget.api.sendPortalControl(
                                  widget.application.id,
                                  type: 'scroll',
                                  deltaY: event.scrollDelta.dy * 1.4,
                                );
                              }
                            },
                            child: GestureDetector(
                              onTapDown: (details) {
                                final w = constraints.maxWidth;
                                final h = constraints.maxHeight;
                                if (w <= 0 || h <= 0) return;
                                // Map rendered image box (1280x800 aspect = 1.6) to Playwright 1280x800 viewport.
                                const targetAspect = 1280.0 / 800.0;
                                final boxAspect = w / h;
                                double renderW = w;
                                double renderH = h;
                                double offsetX = 0;
                                double offsetY = 0;
                                if (boxAspect > targetAspect) {
                                  renderW = h * targetAspect;
                                  offsetX = (w - renderW) / 2;
                                } else {
                                  renderH = w / targetAspect;
                                  offsetY = (h - renderH) / 2;
                                }
                                final relX = (details.localPosition.dx - offsetX) / renderW;
                                final relY = (details.localPosition.dy - offsetY) / renderH;
                                if (relX >= 0 && relX <= 1 && relY >= 0 && relY <= 1) {
                                  widget.api.sendPortalControl(
                                    widget.application.id,
                                    type: 'click',
                                    x: relX * 1280.0,
                                    y: relY * 800.0,
                                  );
                                }
                              },
                              child: SizedBox.expand(
                                child: Image.network(
                                  '${ApiClient.baseUrl}/api/v1/applications/${widget.application.id}/portal-session/frame?t=$_frameTick',
                                  gaplessPlayback: true,
                                  fit: BoxFit.contain,
                                  errorBuilder: (_, _, _) => const Center(
                                    child: Column(
                                      mainAxisSize: MainAxisSize.min,
                                      children: [
                                        CircularProgressIndicator(color: Colors.white),
                                        SizedBox(height: 10),
                                        Text(
                                          'Starting In-App Live Browser...',
                                          style: TextStyle(color: Colors.white70, fontSize: 13),
                                        ),
                                      ],
                                    ),
                                  ),
                                ),
                              ),
                            ),
                          ),
                          Positioned(
                            left: 12,
                            bottom: 12,
                            child: Container(
                              decoration: BoxDecoration(
                                color: AppTheme.primaryNavy.withValues(alpha: 0.9),
                                borderRadius: BorderRadius.circular(12),
                                border: Border.all(color: Colors.white24),
                              ),
                              child: Row(
                                mainAxisSize: MainAxisSize.min,
                                children: [
                                  IconButton(
                                    onPressed: () => widget.api.sendPortalControl(
                                      widget.application.id,
                                      type: 'scroll',
                                      deltaY: -360,
                                    ),
                                    icon: const Icon(Icons.arrow_upward_rounded, color: Colors.white, size: 18),
                                    tooltip: 'Scroll Up',
                                  ),
                                  IconButton(
                                    onPressed: () => widget.api.sendPortalControl(
                                      widget.application.id,
                                      type: 'scroll',
                                      deltaY: 360,
                                    ),
                                    icon: const Icon(Icons.arrow_downward_rounded, color: Colors.white, size: 18),
                                    tooltip: 'Scroll Down',
                                  ),
                                ],
                              ),
                            ),
                          ),
                        ],
                      );
                    },
                  ),
                ),
              ),
            )
          else
            Expanded(
              child: Card(
                child: Padding(
                  padding: const EdgeInsets.all(20),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Container(
                            padding: const EdgeInsets.all(10),
                            decoration: BoxDecoration(
                              color: AppTheme.primaryNavy.withValues(alpha: 0.1),
                              borderRadius: BorderRadius.circular(12),
                            ),
                            child: const Icon(Icons.smart_toy_rounded, color: AppTheme.primaryNavy, size: 26),
                          ),
                          const SizedBox(width: 12),
                          const Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  'Ready for Live Chrome Auto-Apply',
                                  style: TextStyle(fontSize: 16, fontWeight: FontWeight.w700),
                                ),
                                SizedBox(height: 2),
                                Text(
                                  'Click below to watch the live browser search, click, and auto-fill right here.',
                                  style: TextStyle(fontSize: 12.5, color: AppTheme.textSecondary),
                                ),
                              ],
                            ),
                          ),
                        ],
                      ),
                      const SizedBox(height: 18),
                      Expanded(
                        child: ListView.separated(
                          itemCount: steps.length,
                          separatorBuilder: (_, _) => const SizedBox(height: 10),
                          itemBuilder: (ctx, i) => Row(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              const Icon(Icons.radio_button_checked, size: 18, color: AppTheme.saffronAccent),
                              const SizedBox(width: 10),
                              Expanded(
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Text(steps[i].$1, style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 13.5)),
                                    Text(steps[i].$2, style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
                                  ],
                                ),
                              ),
                            ],
                          ),
                        ),
                      ),
                      const SizedBox(height: 12),
                      SizedBox(
                        width: double.infinity,
                        child: ElevatedButton.icon(
                          onPressed: _launchingLive ? null : _launchLiveAutoApply,
                          style: ElevatedButton.styleFrom(
                            backgroundColor: AppTheme.saffronAccent,
                            padding: const EdgeInsets.symmetric(vertical: 14),
                          ),
                          icon: const Icon(Icons.open_in_browser_rounded),
                          label: const Text('Launch Live Chrome Auto-Fill'),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }

  Widget _buildAutofillSidebar(List<MappedPortalField> fields) {
    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        if (_warningNote != null)
          Container(
            margin: const EdgeInsets.only(bottom: 10),
            padding: const EdgeInsets.all(10),
            decoration: BoxDecoration(
              color: const Color(0xFFFFFBEB),
              borderRadius: BorderRadius.circular(10),
              border: Border.all(color: AppTheme.amberWarning.withValues(alpha: 0.4)),
            ),
            child: Text(_warningNote!, style: const TextStyle(fontSize: 12, color: AppTheme.amberWarning)),
          ),
        Row(
          children: [
            const Expanded(
              child: Text('Auto-Filled Fields', style: TextStyle(fontWeight: FontWeight.w700, fontSize: 14)),
            ),
            TextButton.icon(
              onPressed: () {
                final payload = jsonEncode({
                  'application_id': widget.application.id,
                  'scheme_slug': widget.application.schemeSlug,
                  'portal_url': _portalUrl,
                  'fields': {for (final f in fields) f.internalField: f.value},
                });
                _copyText('Autofill JSON', payload);
              },
              icon: const Icon(Icons.copy_all_rounded, size: 15),
              label: const Text('Copy JSON'),
            ),
          ],
        ),
        const SizedBox(height: 6),
        ...fields.map((f) {
          final valStr = '${f.value ?? ""}';
          return Container(
            margin: const EdgeInsets.only(bottom: 6),
            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
            decoration: BoxDecoration(
              color: Colors.white,
              borderRadius: BorderRadius.circular(10),
              border: Border.all(color: AppTheme.cardBorder),
            ),
            child: Row(
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        f.portalLabelHints.isNotEmpty ? f.portalLabelHints.first : f.internalField,
                        style: const TextStyle(fontSize: 11, color: AppTheme.textSecondary),
                      ),
                      Text(
                        valStr.isEmpty ? '-' : valStr,
                        style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 13),
                      ),
                    ],
                  ),
                ),
                IconButton(
                  onPressed: valStr.isEmpty ? null : () => _copyText(f.internalField, valStr),
                  icon: const Icon(Icons.copy_rounded, size: 16),
                  visualDensity: VisualDensity.compact,
                ),
              ],
            ),
          );
        }),
        const SizedBox(height: 12),
        const Text('Confirm Official Submission', style: TextStyle(fontWeight: FontWeight.w700, fontSize: 14)),
        const SizedBox(height: 6),
        TextField(
          controller: _refCtrl,
          decoration: const InputDecoration(
            labelText: 'Reference / Ack No.',
            hintText: 'e.g. PMK-2026-849201',
          ),
        ),
        const SizedBox(height: 8),
        TextField(
          controller: _ackCtrl,
          decoration: const InputDecoration(labelText: 'Note (Optional)'),
        ),
        const SizedBox(height: 10),
        SizedBox(
          width: double.infinity,
          child: ElevatedButton.icon(
            onPressed: _confirming ? null : _confirmSubmit,
            style: ElevatedButton.styleFrom(backgroundColor: AppTheme.emeraldVerified),
            icon: const Icon(Icons.verified_rounded, size: 17),
            label: Text(_confirming ? 'Saving...' : 'Confirm Submission'),
          ),
        ),
      ],
    );
  }
}
