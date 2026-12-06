import 'package:file_picker/file_picker.dart';
import 'package:flutter/material.dart';
import '../models/api_models.dart';
import '../services/api_client.dart';
import '../theme/app_theme.dart';

class VaultScreen extends StatefulWidget {
  final ApiClient api;
  final CitizenSummary? citizen;
  final String language;
  final VoidCallback onVaultChanged;

  const VaultScreen({
    super.key,
    required this.api,
    required this.citizen,
    required this.language,
    required this.onVaultChanged,
  });

  @override
  State<VaultScreen> createState() => _VaultScreenState();
}

class _VaultScreenState extends State<VaultScreen> {
  List<DocumentLineupItem> _lineup = [];
  bool _loading = false;
  bool _uploading = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _loadLineup();
  }

  @override
  void didUpdateWidget(covariant VaultScreen oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.citizen?.id != widget.citizen?.id) {
      _loadLineup();
    }
  }

  Future<void> _loadLineup() async {
    final cit = widget.citizen;
    if (cit == null) return;
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final items = await widget.api.getDocumentLineup(cit.id);
      if (!mounted) return;
      setState(() => _lineup = items);
    } catch (e) {
      if (!mounted) return;
      setState(() => _error = e.toString().replaceFirst('Exception: ', ''));
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _uploadForType(String docTypeHint) async {
    final cit = widget.citizen;
    if (cit == null) return;
    final files = await FilePicker.pickFiles(
      type: FileType.custom,
      allowedExtensions: ['jpg', 'jpeg', 'png', 'webp', 'pdf', 'txt'],
    );
    if (files.isEmpty) return;
    final file = files.first;
    final bytes = await file.xFile.readAsBytes();
    if (bytes.isEmpty) return;

    setState(() => _uploading = true);
    try {
      await widget.api.uploadDocument(
        citizenId: cit.id,
        fileName: file.name,
        bytes: bytes,
        docTypeHint: docTypeHint,
      );
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('Uploaded & OCR processed: ${file.name}')),
      );
      await _loadLineup();
      widget.onVaultChanged();
    } catch (e) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('Upload failed: ${e.toString().replaceFirst("Exception: ", "")}')),
      );
    } finally {
      if (mounted) setState(() => _uploading = false);
    }
  }

  Future<void> _deleteDoc(String docId) async {
    try {
      await widget.api.deleteDocument(docId);
      await _loadLineup();
      widget.onVaultChanged();
    } catch (e) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('Delete failed: $e')),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final cit = widget.citizen;
    if (cit == null) {
      return const Center(child: Text('Select or create a Citizen profile to manage Document Vault.'));
    }

    return RefreshIndicator(
      onRefresh: _loadLineup,
      child: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 680),
          child: ListView(
            padding: const EdgeInsets.all(20),
            children: [
              const Icon(Icons.folder_outlined, size: 42, color: AppTheme.primaryBlue),
              const SizedBox(height: 8),
              Text(
                widget.language == 'en-IN' ? 'My Document Vault' : 'Mera Document Vault',
                textAlign: TextAlign.center,
                style: Theme.of(context).textTheme.headlineSmall?.copyWith(fontWeight: FontWeight.w800),
              ),
              const SizedBox(height: 4),
              const Text(
                'Upload Once, Use Everywhere',
                textAlign: TextAlign.center,
                style: TextStyle(fontSize: 13.5, color: AppTheme.textSecondary),
              ),
              const SizedBox(height: 18),
              if (cit.validationWarnings.isNotEmpty) ...[
                Card(
                  color: const Color(0xFFFFFBEB),
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(14),
                    side: BorderSide(color: AppTheme.amberWarning.withValues(alpha: 0.4)),
                  ),
                  child: Padding(
                    padding: const EdgeInsets.all(14),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        const Row(
                          children: [
                            Icon(Icons.warning_amber_rounded, color: AppTheme.amberWarning),
                            SizedBox(width: 8),
                            Text('Cross-Document Warnings', style: TextStyle(fontWeight: FontWeight.w700)),
                          ],
                        ),
                        const SizedBox(height: 8),
                        ...cit.validationWarnings.map((w) => Padding(
                              padding: const EdgeInsets.only(bottom: 4),
                              child: Text('• [${w.severity}] ${w.messageEn}', style: const TextStyle(fontSize: 13)),
                            )),
                      ],
                    ),
                  ),
                ),
                const SizedBox(height: 14),
              ],
              if (_error != null)
                Padding(
                  padding: const EdgeInsets.only(bottom: 12),
                  child: Text(_error!, style: const TextStyle(color: AppTheme.crimsonRisk)),
                ),
              if (_loading)
                const Center(child: Padding(padding: EdgeInsets.all(32), child: CircularProgressIndicator()))
              else
                ..._lineup.map((item) => _buildVaultRow(item)),
              const SizedBox(height: 16),
              SizedBox(
                width: double.infinity,
                child: ElevatedButton.icon(
                  onPressed: _uploading ? null : () => _uploadForType('aadhaar'),
                  style: ElevatedButton.styleFrom(
                    backgroundColor: const Color(0xFFEFF6FF),
                    foregroundColor: AppTheme.primaryBlue,
                    padding: const EdgeInsets.symmetric(vertical: 15),
                  ),
                  icon: _uploading
                      ? const SizedBox(width: 16, height: 16, child: CircularProgressIndicator(strokeWidth: 2))
                      : const Icon(Icons.add_rounded),
                  label: Text(
                    _uploading ? 'Processing OCR...' : 'Add Document +',
                    style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 15),
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildVaultRow(DocumentLineupItem item) {
    final doc = item.document;
    return Card(
      margin: const EdgeInsets.only(bottom: 10),
      child: ListTile(
        contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 6),
        leading: Container(
          padding: const EdgeInsets.all(10),
          decoration: BoxDecoration(
            color: const Color(0xFFEFF6FF),
            borderRadius: BorderRadius.circular(12),
          ),
          child: const Icon(Icons.badge_outlined, color: AppTheme.primaryBlue),
        ),
        title: Text(item.labelEn, style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 14.5)),
        subtitle: Text(
          doc != null ? '${doc.fileName} • ${doc.ocrStatus}' : item.labelHi,
          style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary),
        ),
        trailing: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            if (item.uploaded)
              const Icon(Icons.check_rounded, color: AppTheme.emeraldVerified, size: 22)
            else
              TextButton(
                onPressed: _uploading ? null : () => _uploadForType(item.docType),
                child: const Text('Upload'),
              ),
            if (doc != null)
              IconButton(
                onPressed: () => _deleteDoc(doc.id),
                icon: const Icon(Icons.delete_outline, size: 19, color: AppTheme.crimsonRisk),
              ),
          ],
        ),
        onTap: _uploading ? null : () => _uploadForType(item.docType),
      ),
    );
  }
}
