import 'dart:js_interop';
import 'dart:js_interop_unsafe';
import 'package:flutter/material.dart';

class InAppBrowserFrame extends StatelessWidget {
  final String url;
  const InAppBrowserFrame({super.key, required this.url});

  @override
  Widget build(BuildContext context) {
    return HtmlElementView.fromTagName(
      key: ValueKey(url),
      tagName: 'iframe',
      onElementCreated: (Object element) {
        final el = element as JSObject;
        el.setProperty('src'.toJS, url.toJS);
        el.setProperty('allow'.toJS, 'clipboard-read; clipboard-write'.toJS);
        final style = el.getProperty<JSObject>('style'.toJS);
        style.setProperty('border'.toJS, '0'.toJS);
        style.setProperty('width'.toJS, '100%'.toJS);
        style.setProperty('height'.toJS, '100%'.toJS);
        style.setProperty('backgroundColor'.toJS, '#ffffff'.toJS);
      },
    );
  }
}
