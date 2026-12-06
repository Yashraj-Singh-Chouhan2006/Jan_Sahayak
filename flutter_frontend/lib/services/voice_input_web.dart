import 'dart:js_interop';
import 'dart:js_interop_unsafe';

class VoiceInputController {
  JSObject? _recognition;

  bool get isSupported {
    final g = globalContext;
    return g.has('SpeechRecognition') || g.has('webkitSpeechRecognition');
  }

  void startListening({
    required String languageCode,
    required void Function(String text, bool isFinal) onResult,
    required void Function(String error) onError,
    required void Function() onDone,
  }) {
    if (!isSupported) {
      onError('Browser does not support Web Speech API. Use Chrome or Edge.');
      onDone();
      return;
    }
    try {
      final ctorName = globalContext.has('SpeechRecognition')
          ? 'SpeechRecognition'
          : 'webkitSpeechRecognition';
      final ctor = globalContext.getProperty<JSFunction>(ctorName.toJS);
      final rec = ctor.callAsConstructor<JSObject>();
      _recognition = rec;

      rec.setProperty('lang'.toJS, languageCode.toJS);
      rec.setProperty('interimResults'.toJS, true.toJS);
      rec.setProperty('continuous'.toJS, false.toJS);
      rec.setProperty('maxAlternatives'.toJS, 1.toJS);

      rec.setProperty(
        'onresult'.toJS,
        ((JSObject event) {
          try {
            final results = event.getProperty<JSObject>('results'.toJS);
            final len = (results.getProperty<JSNumber>('length'.toJS)).toDartInt;
            if (len > 0) {
              final last = results.getProperty<JSObject>((len - 1).toString().toJS);
              final isFinal = (last.getProperty<JSBoolean>('isFinal'.toJS)).toDart;
              final alt0 = last.getProperty<JSObject>('0'.toJS);
              final transcript = (alt0.getProperty<JSString>('transcript'.toJS)).toDart;
              onResult(transcript, isFinal);
            }
          } catch (_) {}
        }).toJS,
      );

      rec.setProperty(
        'onerror'.toJS,
        ((JSObject event) {
          final err = event.getProperty<JSString?>('error'.toJS)?.toDart ?? 'mic_error';
          onError('Mic error: $err');
        }).toJS,
      );

      rec.setProperty(
        'onend'.toJS,
        (() {
          onDone();
        }).toJS,
      );

      rec.callMethod('start'.toJS);
    } catch (e) {
      onError('Could not start microphone: $e');
      onDone();
    }
  }

  void stopListening() {
    try {
      _recognition?.callMethod('stop'.toJS);
    } catch (_) {}
  }
}
