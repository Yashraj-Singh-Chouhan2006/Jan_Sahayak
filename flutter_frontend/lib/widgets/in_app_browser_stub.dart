import 'package:flutter/material.dart';

class InAppBrowserFrame extends StatelessWidget {
  final String url;
  const InAppBrowserFrame({super.key, required this.url});

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Text('In-App Browser: $url'),
    );
  }
}
