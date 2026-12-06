import 'package:flutter_test/flutter_test.dart';
import 'package:jansahayak_app/main.dart';

void main() {
  testWidgets('App builds smoke test', (WidgetTester tester) async {
    await tester.pumpWidget(const JanSahayakApp());
    expect(find.text('JanSahayak'), findsOneWidget);
  });
}
