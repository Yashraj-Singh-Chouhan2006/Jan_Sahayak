import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../l10n/app_strings.dart';
import '../models/api_models.dart';
import '../services/api_client.dart';
import '../theme/app_theme.dart';
import 'portal_assist_sheet.dart';

class ApplicationsScreen extends StatefulWidget {
  final ApiClient api;
  final CitizenSummary? citizen;
  final String language;
  final int refreshToken;

  const ApplicationsScreen({
    super.key,
    required this.api,
    required this.citizen,
    required this.language,
    required this.refreshToken,
  });

  @override
  State<ApplicationsScreen> createState() => _ApplicationsScreenState();
}

class _ApplicationsScreenState extends State<ApplicationsScreen> {
  List<Application> _apps = [];
  bool _loading = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _loadApps();
  }

  @override
  void didUpdateWidget(covariant ApplicationsScreen oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.citizen?.id != widget.citizen?.id ||
        oldWidget.refreshToken != widget.refreshToken) {
      _loadApps();
    }
  }

  Future<void> _loadApps() async {
    final cit = widget.citizen;
    if (cit == null) return;
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final list = await widget.api.listApplications(citizenId: cit.id);
      if (!mounted) return;
      setState(() => _apps = list);
    } catch (e) {
      if (!mounted) return;
      setState(() => _error = e.toString().replaceFirst('Exception: ', ''));
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _submitApp(Application app) async {
    try {
      final updated = await widget.api.submitApplication(app.id);
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('Application packet ready! Ref: ${updated.trackingRef}')),
      );
      _loadApps();
    } catch (e) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('Submit blocked: ${e.toString().replaceFirst("Exception: ", "")}')),
      );
    }
  }

  void _showPdfDialog(Application app) {
    final url = widget.api.pdfUrl(app.id);
    showDialog(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Application PDF Packet'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text('Scheme: ${app.schemeSlug}'),
            if (app.trackingRef.isNotEmpty) Text('Tracking Ref: ${app.trackingRef}'),
            const SizedBox(height: 12),
            const Text('PDF Endpoint URL:', style: TextStyle(fontWeight: FontWeight.w600)),
            const SizedBox(height: 6),
            SelectableText(url, style: const TextStyle(color: AppTheme.primaryIndigo, fontSize: 13)),
          ],
        ),
        actions: [
          TextButton(
            onPressed: () {
              Clipboard.setData(ClipboardData(text: url));
              Navigator.pop(ctx);
              ScaffoldMessenger.of(context).showSnackBar(
                const SnackBar(content: Text('PDF URL copied to clipboard!')),
              );
            },
            child: const Text('Copy URL'),
          ),
          ElevatedButton(
            onPressed: () => Navigator.pop(ctx),
            child: const Text('Close'),
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    if (widget.citizen == null) {
      return const Center(child: Text('Select a Citizen profile to view applications.'));
    }

    return RefreshIndicator(
      onRefresh: _loadApps,
      child: ListView(
        padding: const EdgeInsets.all(20),
        children: [
          Row(
            children: [
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      AppStrings.of(widget.language).appsTitle,
                      style: Theme.of(context).textTheme.headlineSmall?.copyWith(fontWeight: FontWeight.w700),
                    ),
                    const SizedBox(height: 4),
                    Text(
                      'Review auto-filled fields, verify risk warnings, submit local packet, and download printable PDF.',
                      style: Theme.of(context).textTheme.bodyMedium?.copyWith(color: AppTheme.textSecondary),
                    ),
                  ],
                ),
              ),
              IconButton(
                onPressed: _loadApps,
                icon: const Icon(Icons.refresh_rounded),
                tooltip: 'Refresh applications',
              ),
            ],
          ),
          const SizedBox(height: 16),
          Card(
            child: Padding(
              padding: const EdgeInsets.all(14),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  const Row(
                    children: [
                      Icon(Icons.account_balance_rounded, color: AppTheme.primaryNavy, size: 18),
                      SizedBox(width: 8),
                      Text(
                        'Multi-Portal Adaptive Co-Pilot (JanSamarth, e-Shram, NFSA, PMV, NSP)',
                        style: TextStyle(fontWeight: FontWeight.w700, fontSize: 14),
                      ),
                    ],
                  ),
                  const SizedBox(height: 6),
                  const Text(
                    'Select a government scheme to map your verified profile, auto-discover working portal links, fill forms across stages, and stop safely at OTP/CAPTCHA/Submit.',
                    style: TextStyle(fontSize: 12, color: AppTheme.textSecondary),
                  ),
                  const SizedBox(height: 10),
                  Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    children: [
                      for (final s in const [
                        ('pm-mudra', 'PMMY MUDRA Loan'),
                        ('pm-svanidhi', 'PM SVANidhi (Street Vendors)'),
                        ('pmegp', 'PMEGP Business'),
                        ('kcc', 'KCC (Kisan Credit Card)'),
                        ('aif', 'Agri Infrastructure Fund'),
                        ('startup-india', 'Startup / Stand-Up'),
                        ('e-shram', 'e-Shram Worker Portal'),
                        ('nfsa', 'NFSA Ration Card'),
                        ('pmv', 'PM Vishwakarma'),
                        ('nsp', 'NSP Scholarship'),
                        ('pm-kisan', 'PM-KISAN'),
                      ])
                        ActionChip(
                          avatar: const Icon(Icons.bolt_rounded, size: 16, color: AppTheme.saffronAccent),
                          label: Text(s.$2, style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 12.5)),
                          onPressed: _loading ? null : () async {
                            final cit = widget.citizen;
                            if (cit == null) return;
                            final messenger = ScaffoldMessenger.of(context);
                            setState(() => _loading = true);
                            try {
                              final app = await widget.api.autofillApplication(
                                citizenId: cit.id,
                                schemeSlug: s.$1,
                              );
                              if (!mounted) return;
                              await _loadApps();
                              if (!mounted) return;
                              await showPortalAssistDialog(
                                context: this.context,
                                api: widget.api,
                                application: app,
                                onUpdated: _loadApps,
                              );
                            } catch (e) {
                              if (!mounted) return;
                              messenger.showSnackBar(
                                SnackBar(content: Text('Could not start ${s.$2}: $e')),
                              );
                            } finally {
                              if (mounted) setState(() => _loading = false);
                            }
                          },
                        ),
                    ],
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 12),
          if (_error != null)
            Text(_error!, style: const TextStyle(color: AppTheme.crimsonRisk)),
          if (_loading)
            const Center(child: Padding(padding: EdgeInsets.all(32), child: CircularProgressIndicator()))
          else if (_apps.isEmpty)
            const Card(
              child: Padding(
                padding: EdgeInsets.all(28),
                child: Column(
                  children: [
                    Icon(Icons.assignment_outlined, size: 42, color: AppTheme.textSecondary),
                    SizedBox(height: 10),
                    Text(
                      'No applications yet',
                      style: TextStyle(fontSize: 16, fontWeight: FontWeight.w600),
                    ),
                    SizedBox(height: 4),
                    Text(
                      'AI Sahayak me apni samasya batayein aur pasand ki scheme select karke Auto-Apply karein.',
                      style: TextStyle(color: AppTheme.textSecondary),
                      textAlign: TextAlign.center,
                    ),
                  ],
                ),
              ),
            )
          else
            ..._apps.map(_buildAppCard),
        ],
      ),
    );
  }

  Widget _buildAppCard(Application app) {
    final riskColor = app.riskLevel == 'HIGH'
        ? AppTheme.crimsonRisk
        : (app.riskLevel == 'MEDIUM' ? AppTheme.amberWarning : AppTheme.emeraldVerified);
    final isSubmitted = app.status == 'submitted';

    Widget stepRow(bool done, String numLabel, String title) {
      return Padding(
        padding: const EdgeInsets.symmetric(vertical: 8),
        child: Row(
          children: [
            Container(
              width: 28,
              height: 28,
              decoration: BoxDecoration(
                shape: BoxShape.circle,
                color: done ? AppTheme.emeraldVerified : AppTheme.primaryBlue,
              ),
              child: Center(
                child: done
                    ? const Icon(Icons.check_rounded, color: Colors.white, size: 17)
                    : Text(numLabel, style: const TextStyle(color: Colors.white, fontWeight: FontWeight.w700, fontSize: 13)),
              ),
            ),
            const SizedBox(width: 14),
            Text(title, style: const TextStyle(fontSize: 15, fontWeight: FontWeight.w600, color: AppTheme.textPrimary)),
          ],
        ),
      );
    }

    return Card(
      margin: const EdgeInsets.only(bottom: 16),
      child: Padding(
        padding: const EdgeInsets.all(20),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Container(
                  width: 44,
                  height: 44,
                  decoration: BoxDecoration(
                    shape: BoxShape.circle,
                    color: AppTheme.emeraldVerified.withValues(alpha: 0.14),
                  ),
                  child: const Icon(Icons.eco_rounded, color: AppTheme.emeraldVerified, size: 24),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Text(
                    '${app.schemeSlug.toUpperCase()} Application',
                    style: const TextStyle(fontSize: 18, fontWeight: FontWeight.w800),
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
            if (app.trackingRef.isNotEmpty) ...[
              const SizedBox(height: 8),
              Text('Tracking Ref: ${app.trackingRef}',
                  style: const TextStyle(fontWeight: FontWeight.w600, color: AppTheme.primaryBlue)),
            ],
            const SizedBox(height: 14),
            // 4-Step Application Checklist (Mockup Screen 5)
            stepRow(true, '1', 'Eligibility Verified'),
            stepRow(app.formData.isNotEmpty, '2', 'Form Auto-Filled'),
            stepRow(app.missingRequiredFields.isEmpty, '3', 'Documents Attached'),
            stepRow(isSubmitted, '4', 'Apply on Official Portal'),
            if (app.missingRequiredFields.isNotEmpty) ...[
              const SizedBox(height: 6),
              Text(
                'Missing fields: ${app.missingRequiredFields.join(", ")}',
                style: const TextStyle(fontSize: 12.5, color: AppTheme.amberWarning),
              ),
            ],
            const SizedBox(height: 16),
            SizedBox(
              width: double.infinity,
              child: ElevatedButton(
                onPressed: () => showPortalAssistDialog(
                  context: context,
                  api: widget.api,
                  application: app,
                  onUpdated: _loadApps,
                ),
                style: ElevatedButton.styleFrom(
                  backgroundColor: AppTheme.primaryBlue,
                  padding: const EdgeInsets.symmetric(vertical: 15),
                ),
                child: const Row(
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    Text('Proceed to Apply', style: TextStyle(fontSize: 15.5, fontWeight: FontWeight.w700)),
                    SizedBox(width: 8),
                    Icon(Icons.arrow_forward_rounded, size: 18),
                  ],
                ),
              ),
            ),
            const SizedBox(height: 10),
            Row(
              mainAxisAlignment: MainAxisAlignment.end,
              children: [
                OutlinedButton.icon(
                  onPressed: () => _showPdfDialog(app),
                  icon: const Icon(Icons.picture_as_pdf_outlined, size: 16),
                  label: const Text('PDF Packet'),
                ),
                if (!isSubmitted) ...[
                  const SizedBox(width: 10),
                  OutlinedButton.icon(
                    onPressed: () => _submitApp(app),
                    icon: const Icon(Icons.check_circle_outline, size: 16),
                    label: const Text('Save Local Packet'),
                  ),
                ],
              ],
            ),
          ],
        ),
      ),
    );
  }
}
