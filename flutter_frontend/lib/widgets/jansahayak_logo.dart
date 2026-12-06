import 'package:flutter/material.dart';

class JanSahayakLogo extends StatelessWidget {
  final double size;
  final bool showText;
  final bool vertical;

  const JanSahayakLogo({
    super.key,
    this.size = 36,
    this.showText = true,
    this.vertical = false,
  });

  @override
  Widget build(BuildContext context) {
    if (vertical) {
      return Image.asset(
        'assets/images/jansahayak_logo.jpg',
        height: size * 1.9,
        fit: BoxFit.contain,
      );
    }
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        ClipRRect(
          borderRadius: BorderRadius.circular(8),
          child: Image.asset(
            'assets/images/jansahayak_logo.jpg',
            height: size * 1.25,
            fit: BoxFit.contain,
          ),
        ),
      ],
    );
  }
}

class ParliamentTricolorBanner extends StatelessWidget {
  const ParliamentTricolorBanner({super.key});

  @override
  Widget build(BuildContext context) {
    return CustomPaint(
      size: const Size(double.infinity, 130),
      painter: _ParliamentBannerPainter(),
    );
  }
}

class _ParliamentBannerPainter extends CustomPainter {
  @override
  void paint(Canvas canvas, Size size) {
    final w = size.width;
    final h = size.height;

    final bldg = Paint()..color = const Color(0xFFE2E8F0);
    final baseW = w * 0.56;
    final left = (w - baseW) / 2;
    canvas.drawRect(Rect.fromLTWH(left, h * 0.44, baseW, h * 0.38), bldg);
    canvas.drawArc(
      Rect.fromCenter(center: Offset(w / 2, h * 0.44), width: baseW * 0.42, height: h * 0.46),
      3.14159,
      3.14159,
      true,
      bldg,
    );
    canvas.drawRect(Rect.fromLTWH(w / 2 - 2, h * 0.10, 4, h * 0.14), bldg);

    final pillarPaint = Paint()..color = Colors.white.withValues(alpha: 0.75);
    for (int i = 0; i < 9; i++) {
      final px = left + (baseW / 10) * (i + 1) - 3;
      canvas.drawRect(Rect.fromLTWH(px, h * 0.52, 6, h * 0.24), pillarPaint);
    }

    final saffron = Paint()
      ..color = const Color(0xFFFF9933).withValues(alpha: 0.85)
      ..style = PaintingStyle.stroke
      ..strokeWidth = 8;
    final whiteBand = Paint()
      ..color = Colors.white
      ..style = PaintingStyle.stroke
      ..strokeWidth = 7;
    final green = Paint()
      ..color = const Color(0xFF138808).withValues(alpha: 0.85)
      ..style = PaintingStyle.stroke
      ..strokeWidth = 8;

    Path wave(double yOff) => Path()
      ..moveTo(0, h * yOff)
      ..quadraticBezierTo(w * 0.28, h * (yOff - 0.10), w * 0.52, h * yOff)
      ..quadraticBezierTo(w * 0.76, h * (yOff + 0.10), w, h * (yOff - 0.04));

    canvas.drawPath(wave(0.80), saffron);
    canvas.drawPath(wave(0.86), whiteBand);
    canvas.drawPath(wave(0.92), green);
  }

  @override
  bool shouldRepaint(covariant CustomPainter oldDelegate) => false;
}
