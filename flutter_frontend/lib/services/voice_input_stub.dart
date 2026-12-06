class VoiceInputController {
  bool get isSupported => false;

  void startListening({
    required String languageCode,
    required void Function(String text, bool isFinal) onResult,
    required void Function(String error) onError,
    required void Function() onDone,
  }) {
    onError('Voice microphone is supported in Chrome / Edge browser.');
    onDone();
  }

  void stopListening() {}
}
