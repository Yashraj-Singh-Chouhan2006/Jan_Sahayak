import 'package:flutter/material.dart';
import 'l10n/app_strings.dart';
import 'models/api_models.dart';
import 'screens/applications_screen.dart';
import 'screens/chat_screen.dart';
import 'screens/schemes_screen.dart';
import 'screens/vault_screen.dart';
import 'screens/welcome_screen.dart';
import 'services/api_client.dart';
import 'theme/app_theme.dart';
import 'widgets/jansahayak_logo.dart';

void main() {
  runApp(const JanSahayakApp());
}

class JanSahayakApp extends StatelessWidget {
  const JanSahayakApp({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'JanSahayak — Welfare & Service Copilot',
      debugShowCheckedModeBanner: false,
      theme: AppTheme.lightTheme(),
      home: const HomeShell(),
    );
  }
}

class HomeShell extends StatefulWidget {
  const HomeShell({super.key});

  @override
  State<HomeShell> createState() => _HomeShellState();
}

class _HomeShellState extends State<HomeShell> {
  final ApiClient _api = ApiClient();

  int _tabIndex = 0;
  bool _showWelcome = true;
  List<CitizenSummary> _citizens = [];
  CitizenSummary? _activeCitizen;
  List<LanguageSpec> _languages = [];
  String _selectedLang = 'hi-IN';
  AIStatus? _aiStatus;
  bool _loadingBootstrap = true;
  String? _bootstrapError;
  String? _pendingChatPrompt;
  int _appRefreshToken = 0;

  @override
  void initState() {
    super.initState();
    _bootstrap();
  }

  Future<void> _bootstrap() async {
    setState(() {
      _loadingBootstrap = true;
      _bootstrapError = null;
    });
    try {
      final results = await Future.wait([
        _api.listCitizens(),
        _api.getLanguages(),
        _api.getAIStatus(),
      ]);
      if (!mounted) return;
      final citizens = results[0] as List<CitizenSummary>;
      final langs = results[1] as List<LanguageSpec>;
      final ai = results[2] as AIStatus;

      setState(() {
        _citizens = citizens;
        if (_activeCitizen != null) {
          _activeCitizen = citizens.firstWhere(
            (c) => c.id == _activeCitizen!.id,
            orElse: () => citizens.isNotEmpty ? citizens.first : _activeCitizen!,
          );
        } else if (citizens.isNotEmpty) {
          _activeCitizen = citizens.first;
        }
        _languages = langs;
        _aiStatus = ai;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() => _bootstrapError = e.toString().replaceFirst('Exception: ', ''));
    } finally {
      if (mounted) setState(() => _loadingBootstrap = false);
    }
  }

  Future<void> _showNewCitizenDialog() async {
    final nameCtrl = TextEditingController();
    final phoneCtrl = TextEditingController();
    final stateCtrl = TextEditingController(text: 'MP');
    final distCtrl = TextEditingController();

    final created = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('New Citizen Profile'),
        content: SizedBox(
          width: 380,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              TextField(controller: nameCtrl, decoration: const InputDecoration(labelText: 'Full Name')),
              const SizedBox(height: 10),
              TextField(controller: phoneCtrl, decoration: const InputDecoration(labelText: '10-Digit Phone')),
              const SizedBox(height: 10),
              TextField(controller: stateCtrl, decoration: const InputDecoration(labelText: 'State Code (e.g. MP, UP, MH)')),
              const SizedBox(height: 10),
              TextField(controller: distCtrl, decoration: const InputDecoration(labelText: 'District')),
            ],
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          ElevatedButton(
            onPressed: () async {
              if (nameCtrl.text.trim().isEmpty) return;
              try {
                final c = await _api.createCitizen(
                  fullName: nameCtrl.text.trim(),
                  phone: phoneCtrl.text.trim().isEmpty ? '9999900001' : phoneCtrl.text.trim(),
                  stateCode: stateCtrl.text.trim().isEmpty ? 'ALL' : stateCtrl.text.trim().toUpperCase(),
                  district: distCtrl.text.trim().isEmpty ? 'Bhopal' : distCtrl.text.trim(),
                  preferredLanguage: _selectedLang,
                );
                if (!ctx.mounted) return;
                setState(() => _activeCitizen = c);
                Navigator.pop(ctx, true);
              } catch (e) {
                if (!ctx.mounted) return;
                ScaffoldMessenger.of(ctx).showSnackBar(SnackBar(content: Text('Error: $e')));
              }
            },
            child: const Text('Create'),
          ),
        ],
      ),
    );
    if (created == true) {
      await _bootstrap();
    }
  }

  Future<void> _showGeminiConfigDialog() async {
    final keyCtrl = TextEditingController();
    await showDialog<void>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Configure Live Gemini AI'),
        content: SizedBox(
          width: 400,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'Current provider: ${_aiStatus?.providerName ?? "local-hybrid-rag"}',
                style: const TextStyle(fontSize: 13, color: AppTheme.textSecondary),
              ),
              const SizedBox(height: 12),
              TextField(
                controller: keyCtrl,
                obscureText: true,
                decoration: const InputDecoration(
                  labelText: 'Gemini API Key (AIza...)',
                  hintText: 'Optional: leave empty for local RAG mode',
                ),
              ),
            ],
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Close')),
          ElevatedButton(
            onPressed: () async {
              final key = keyCtrl.text.trim();
              if (key.isEmpty) return;
              final messenger = ScaffoldMessenger.of(context);
              final nav = Navigator.of(ctx);
              try {
                final st = await _api.configureGemini(key);
                if (!mounted) return;
                setState(() => _aiStatus = st);
                nav.pop();
                messenger.showSnackBar(
                  SnackBar(content: Text('AI switched to: ${st.providerName}')),
                );
              } catch (e) {
                messenger.showSnackBar(SnackBar(content: Text('Failed: $e')));
              }
            },
            child: const Text('Activate Gemini'),
          ),
        ],
      ),
    );
  }

  void _showMobileAccountSheet() {
    showModalBottomSheet<void>(
      context: context,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(20)),
      ),
      builder: (ctx) => Padding(
        padding: const EdgeInsets.all(20),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const Text('Citizen & AI Settings', style: TextStyle(fontSize: 17, fontWeight: FontWeight.w700)),
            const SizedBox(height: 14),
            if (_citizens.isNotEmpty)
              DropdownButtonFormField<String>(
                initialValue: _activeCitizen?.id,
                decoration: const InputDecoration(labelText: 'Active Citizen'),
                items: _citizens
                    .map((c) => DropdownMenuItem(
                          value: c.id,
                          child: Text('${c.fullName} (${c.stateCode})'),
                        ))
                    .toList(),
                onChanged: (val) {
                  if (val == null) return;
                  setState(() {
                    _activeCitizen = _citizens.firstWhere((c) => c.id == val);
                  });
                  Navigator.pop(ctx);
                },
              ),
            const SizedBox(height: 12),
            Row(
              children: [
                Expanded(
                  child: OutlinedButton.icon(
                    onPressed: () {
                      Navigator.pop(ctx);
                      _showNewCitizenDialog();
                    },
                    icon: const Icon(Icons.person_add_alt_1_rounded),
                    label: const Text('New Citizen'),
                  ),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: ElevatedButton.icon(
                    onPressed: () {
                      Navigator.pop(ctx);
                      _showGeminiConfigDialog();
                    },
                    icon: const Icon(Icons.auto_awesome),
                    label: Text(_aiStatus?.isGenerative == true ? 'Live Gemini' : 'Set Gemini Key'),
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    if (_showWelcome) {
      return WelcomeScreen(
        language: _selectedLang,
        onGetStarted: () => setState(() => _showWelcome = false),
      );
    }

    final width = MediaQuery.of(context).size.width;
    final isWide = width >= 880;
    final isCompactHeader = width < 720;
    final s = AppStrings.of(_selectedLang);

    return Scaffold(
      appBar: PreferredSize(
        preferredSize: const Size.fromHeight(62),
        child: Container(
          decoration: const BoxDecoration(
            color: Colors.white,
            border: Border(bottom: BorderSide(color: AppTheme.cardBorder)),
          ),
          padding: const EdgeInsets.symmetric(horizontal: 14),
          child: Row(
            children: [
              const JanSahayakLogo(size: 32),
              const Spacer(),
              if (!isCompactHeader && _citizens.isNotEmpty) ...[
                Container(
                  padding: const EdgeInsets.symmetric(horizontal: 10),
                  decoration: BoxDecoration(
                    color: AppTheme.canvasBg,
                    borderRadius: BorderRadius.circular(10),
                    border: Border.all(color: AppTheme.cardBorder),
                  ),
                  child: DropdownButtonHideUnderline(
                    child: DropdownButton<String>(
                      value: _activeCitizen?.id,
                      items: _citizens
                          .map((c) => DropdownMenuItem(
                                value: c.id,
                                child: Text('${c.fullName} (${c.stateCode})', style: const TextStyle(fontSize: 13)),
                              ))
                          .toList(),
                      onChanged: (val) {
                        if (val == null) return;
                        setState(() {
                          _activeCitizen = _citizens.firstWhere((c) => c.id == val);
                        });
                      },
                    ),
                  ),
                ),
                const SizedBox(width: 6),
                IconButton(
                  onPressed: _showNewCitizenDialog,
                  icon: const Icon(Icons.person_add_alt_1_rounded),
                  tooltip: 'Add Citizen Profile',
                ),
              ],
              if (_languages.isNotEmpty) ...[
                const SizedBox(width: 6),
                Container(
                  padding: const EdgeInsets.symmetric(horizontal: 8),
                  decoration: BoxDecoration(
                    color: AppTheme.canvasBg,
                    borderRadius: BorderRadius.circular(10),
                    border: Border.all(color: AppTheme.cardBorder),
                  ),
                  child: DropdownButtonHideUnderline(
                    child: DropdownButton<String>(
                      value: _selectedLang,
                      items: _languages
                          .map((l) => DropdownMenuItem(
                                value: l.code,
                                child: Text(l.nativeName, style: const TextStyle(fontSize: 12.5)),
                              ))
                          .toList(),
                      onChanged: (val) {
                        if (val != null) setState(() => _selectedLang = val);
                      },
                    ),
                  ),
                ),
              ],
              const SizedBox(width: 6),
              if (isCompactHeader)
                IconButton(
                  onPressed: _showMobileAccountSheet,
                  icon: const Icon(Icons.tune_rounded),
                  tooltip: 'Citizen & AI Settings',
                )
              else
                ActionChip(
                  avatar: Icon(
                    _aiStatus?.isGenerative == true ? Icons.auto_awesome : Icons.memory_rounded,
                    size: 16,
                    color: _aiStatus?.isGenerative == true ? AppTheme.emeraldVerified : AppTheme.saffronAccent,
                  ),
                  label: Text(
                    _aiStatus?.isGenerative == true
                        ? (_aiStatus?.providerKind == 'groq' ? 'Live Groq' : 'Live Gemini')
                        : 'Local RAG',
                    style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w600),
                  ),
                  onPressed: _showGeminiConfigDialog,
                ),
            ],
          ),
        ),
      ),
      body: _loadingBootstrap
          ? const Center(child: CircularProgressIndicator())
          : _bootstrapError != null
              ? Center(
                  child: Padding(
                    padding: const EdgeInsets.all(24),
                    child: Column(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        const Icon(Icons.cloud_off_rounded, size: 48, color: AppTheme.crimsonRisk),
                        const SizedBox(height: 12),
                        Text('Backend se connect nahi ho paya:\n$_bootstrapError', textAlign: TextAlign.center),
                        const SizedBox(height: 16),
                        ElevatedButton.icon(
                          onPressed: _bootstrap,
                          icon: const Icon(Icons.refresh),
                          label: const Text('Retry Connection'),
                        ),
                      ],
                    ),
                  ),
                )
              : Row(
                  children: [
                    if (isWide)
                      NavigationRail(
                        selectedIndex: _tabIndex,
                        onDestinationSelected: (i) => setState(() => _tabIndex = i),
                        labelType: NavigationRailLabelType.all,
                        backgroundColor: Colors.white,
                        destinations: [
                          NavigationRailDestination(
                            icon: const Icon(Icons.home_outlined),
                            selectedIcon: const Icon(Icons.home_rounded),
                            label: Text(_selectedLang == 'en-IN' ? 'Home' : s.navSahayak),
                          ),
                          NavigationRailDestination(
                            icon: const Icon(Icons.list_alt_outlined),
                            selectedIcon: const Icon(Icons.list_alt_rounded),
                            label: Text(s.navSchemes),
                          ),
                          NavigationRailDestination(
                            icon: const Icon(Icons.folder_shared_outlined),
                            selectedIcon: const Icon(Icons.folder_shared_rounded),
                            label: Text(s.navVault),
                          ),
                          NavigationRailDestination(
                            icon: const Icon(Icons.assignment_turned_in_outlined),
                            selectedIcon: const Icon(Icons.assignment_turned_in_rounded),
                            label: Text(_selectedLang == 'en-IN' ? 'Apply' : s.navApps),
                          ),
                        ],
                      ),
                    if (isWide) const VerticalDivider(width: 1, color: AppTheme.cardBorder),
                    Expanded(
                      child: IndexedStack(
                        index: _tabIndex,
                        children: [
                          ChatScreen(
                            api: _api,
                            citizen: _activeCitizen,
                            language: _selectedLang,
                            initialPrompt: _pendingChatPrompt,
                            onApplicationUpdated: () => setState(() => _appRefreshToken++),
                            onOpenApplicationsTab: () => setState(() => _tabIndex = 3),
                          ),
                          SchemesScreen(
                            api: _api,
                            language: _selectedLang,
                            onAskAIForScheme: (scheme) {
                              setState(() {
                                _pendingChatPrompt = '${scheme.nameEn} ke liye apply kar do';
                                _tabIndex = 0;
                              });
                            },
                          ),
                          VaultScreen(
                            api: _api,
                            citizen: _activeCitizen,
                            language: _selectedLang,
                            onVaultChanged: _bootstrap,
                          ),
                          ApplicationsScreen(
                            api: _api,
                            citizen: _activeCitizen,
                            language: _selectedLang,
                            refreshToken: _appRefreshToken,
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
      bottomNavigationBar: isWide
          ? null
          : NavigationBar(
              selectedIndex: _tabIndex,
              onDestinationSelected: (i) => setState(() => _tabIndex = i),
              destinations: [
                NavigationDestination(
                  icon: const Icon(Icons.home_outlined),
                  selectedIcon: const Icon(Icons.home_rounded),
                  label: _selectedLang == 'en-IN' ? 'Home' : s.navSahayak,
                ),
                NavigationDestination(
                  icon: const Icon(Icons.list_alt_outlined),
                  selectedIcon: const Icon(Icons.list_alt_rounded),
                  label: s.navSchemes,
                ),
                NavigationDestination(
                  icon: const Icon(Icons.folder_shared_outlined),
                  selectedIcon: const Icon(Icons.folder_shared_rounded),
                  label: s.navVault,
                ),
                NavigationDestination(
                  icon: const Icon(Icons.assignment_turned_in_outlined),
                  selectedIcon: const Icon(Icons.assignment_turned_in_rounded),
                  label: _selectedLang == 'en-IN' ? 'Apply' : s.navApps,
                ),
              ],
            ),
    );
  }
}
