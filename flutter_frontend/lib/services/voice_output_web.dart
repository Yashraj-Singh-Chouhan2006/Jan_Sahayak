import 'dart:js_interop';
import 'dart:js_interop_unsafe';
import 'api_client.dart';

class VoiceOutputController {
  JSObject? _activeAudio;

  bool get isSupported => true;

  void speak(String text, {required String languageCode}) {
    final trimmed = text.trim();
    if (trimmed.isEmpty) return;
    stop();

    final ttsUrl =
        '${ApiClient.baseUrl}/api/v1/voice/tts?lang=${Uri.encodeComponent(languageCode)}&text=${Uri.encodeComponent(trimmed)}';

    try {
      final audioCtor = globalContext.getProperty<JSFunction>('Audio'.toJS);
      final audio = audioCtor.callAsConstructor<JSObject>(ttsUrl.toJS);
      _activeAudio = audio;
      final playRes = audio.callMethod<JSAny?>('play'.toJS);
      if (playRes != null) {
        // Attach catch handler in case browser blocks autoplay; fallback to speechSynthesis.
        final promise = playRes as JSObject;
        if (promise.has('catch')) {
          promise.callMethod(
            'catch'.toJS,
            ((JSAny? _) {
              _speakBrowserFallback(trimmed, languageCode);
            }).toJS,
          );
        }
      }
      return;
    } catch (_) {
      _speakBrowserFallback(trimmed, languageCode);
    }
  }

  void _speakBrowserFallback(String text, String languageCode) {
    if (!globalContext.has('speechSynthesis')) return;
    try {
      final synth = globalContext.getProperty<JSObject>('speechSynthesis'.toJS);
      synth.callMethod('cancel'.toJS);

      final ctor = globalContext.getProperty<JSFunction>('SpeechSynthesisUtterance'.toJS);
      final utt = ctor.callAsConstructor<JSObject>(text.toJS);
      utt.setProperty('lang'.toJS, languageCode.toJS);
      utt.setProperty('rate'.toJS, 0.98.toJS);
      utt.setProperty('pitch'.toJS, 1.02.toJS);
      synth.callMethod('speak'.toJS, utt);
    } catch (_) {}
  }

  void stop() {
    try {
      _activeAudio?.callMethod('pause'.toJS);
      _activeAudio = null;
    } catch (_) {}
    if (globalContext.has('speechSynthesis')) {
      try {
        final synth = globalContext.getProperty<JSObject>('speechSynthesis'.toJS);
        synth.callMethod('cancel'.toJS);
      } catch (_) {}
    }
  }
}
