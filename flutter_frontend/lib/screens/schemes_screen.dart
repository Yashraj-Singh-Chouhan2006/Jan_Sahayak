import 'package:flutter/material.dart';
import '../l10n/app_strings.dart';
import '../models/api_models.dart';
import '../services/api_client.dart';
import '../theme/app_theme.dart';

class SchemesScreen extends StatefulWidget {
  final ApiClient api;
  final String language;
  final void Function(Scheme scheme) onAskAIForScheme;

  const SchemesScreen({
    super.key,
    required this.api,
    required this.language,
    required this.onAskAIForScheme,
  });

  @override
  State<SchemesScreen> createState() => _SchemesScreenState();
}

class _SchemesScreenState extends State<SchemesScreen> {
  final TextEditingController _searchCtrl = TextEditingController();
  List<Scheme> _schemes = [];
  bool _loading = true;
  String _selectedCategory = '';
  String? _error;

  static const _categories = [
    ('', 'All'),
    ('agriculture', 'Agriculture'),
    ('health', 'Health'),
    ('housing', 'Housing'),
    ('women_welfare', 'Women & Child'),
    ('msme', 'Business / MSME'),
    ('education', 'Education'),
  ];

  @override
  void initState() {
    super.initState();
    _loadSchemes();
  }

  Future<void> _loadSchemes() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final list = await widget.api.listSchemes(
        query: _searchCtrl.text.trim(),
        category: _selectedCategory,
      );
      if (!mounted) return;
      setState(() => _schemes = list);
    } catch (e) {
      if (!mounted) return;
      setState(() => _error = e.toString().replaceFirst('Exception: ', ''));
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        Container(
          padding: const EdgeInsets.all(16),
          color: Colors.white,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Expanded(
                    child: TextField(
                      controller: _searchCtrl,
                      onSubmitted: (_) => _loadSchemes(),
                      decoration: InputDecoration(
                        hintText: AppStrings.of(widget.language).searchSchemesHint,
                        prefixIcon: const Icon(Icons.search_rounded),
                        suffixIcon: _searchCtrl.text.isNotEmpty
                            ? IconButton(
                                icon: const Icon(Icons.clear),
                                onPressed: () {
                                  _searchCtrl.clear();
                                  _loadSchemes();
                                },
                              )
                            : null,
                      ),
                    ),
                  ),
                  const SizedBox(width: 10),
                  ElevatedButton(
                    onPressed: _loadSchemes,
                    child: const Text('Search'),
                  ),
                ],
              ),
              const SizedBox(height: 12),
              SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: Row(
                  children: _categories.map((cat) {
                    final selected = _selectedCategory == cat.$1;
                    return Padding(
                      padding: const EdgeInsets.only(right: 8),
                      child: ChoiceChip(
                        label: Text(cat.$2),
                        selected: selected,
                        onSelected: (_) {
                          setState(() => _selectedCategory = cat.$1);
                          _loadSchemes();
                        },
                      ),
                    );
                  }).toList(),
                ),
              ),
            ],
          ),
        ),
        const Divider(height: 1, color: AppTheme.cardBorder),
        Expanded(
          child: _loading
              ? const Center(child: CircularProgressIndicator())
              : _error != null
                  ? Center(child: Text(_error!, style: const TextStyle(color: AppTheme.crimsonRisk)))
                  : _schemes.isEmpty
                      ? const Center(child: Text('No matching schemes found.'))
                      : ListView.separated(
                          padding: const EdgeInsets.all(20),
                          itemCount: _schemes.length > 60 ? 60 : _schemes.length,
                          separatorBuilder: (_, _) => const SizedBox(height: 12),
                          itemBuilder: (context, idx) => _buildSchemeCard(_schemes[idx]),
                        ),
        ),
      ],
    );
  }

  Widget _buildSchemeCard(Scheme sc) {
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        sc.nameEn,
                        style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w700),
                      ),
                      if (sc.nameHi.isNotEmpty && sc.nameHi != sc.nameEn)
                        Text(
                          sc.nameHi,
                          style: const TextStyle(fontSize: 13, color: AppTheme.textSecondary),
                        ),
                    ],
                  ),
                ),
                Chip(
                  label: Text('${sc.stateCode} • ${sc.category.isEmpty ? "welfare" : sc.category}'),
                  visualDensity: VisualDensity.compact,
                ),
              ],
            ),
            const SizedBox(height: 8),
            Text(
              sc.benefitSummaryEn.isNotEmpty ? sc.benefitSummaryEn : sc.benefitSummaryHi,
              style: const TextStyle(fontSize: 13.5, color: AppTheme.textSecondary, height: 1.45),
            ),
            const SizedBox(height: 12),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              crossAxisAlignment: WrapCrossAlignment.center,
              alignment: WrapAlignment.spaceBetween,
              children: [
                Wrap(
                  spacing: 6,
                  runSpacing: 6,
                  children: sc.requiredDocs
                      .take(4)
                      .map((d) => Container(
                            padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
                            decoration: BoxDecoration(
                              color: AppTheme.canvasBg,
                              borderRadius: BorderRadius.circular(8),
                              border: Border.all(color: AppTheme.cardBorder),
                            ),
                            child: Text(d, style: const TextStyle(fontSize: 11.5)),
                          ))
                      .toList(),
                ),
                ElevatedButton.icon(
                  onPressed: () => widget.onAskAIForScheme(sc),
                  style: ElevatedButton.styleFrom(backgroundColor: AppTheme.saffronAccent),
                  icon: const Icon(Icons.auto_awesome, size: 16),
                  label: const Text('Ask AI & Apply'),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}
