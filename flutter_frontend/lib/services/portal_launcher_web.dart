import 'dart:js_interop';
import 'dart:js_interop_unsafe';

bool openExternalPortalUrl(String url) {
  if (url.trim().isEmpty) return false;
  try {
    globalContext.callMethod('open'.toJS, url.toJS, '_blank'.toJS);
    return true;
  } catch (_) {
    return false;
  }
}
