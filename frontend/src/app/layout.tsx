import type { Metadata, Viewport } from "next";
import { Noto_Sans_Devanagari, Plus_Jakarta_Sans } from "next/font/google";
import "./globals.css";

const plusJakarta = Plus_Jakarta_Sans({
  subsets: ["latin"],
  weight: ["400", "500", "600", "700", "800"],
  variable: "--font-sans",
});

const notoDevanagari = Noto_Sans_Devanagari({
  subsets: ["devanagari"],
  weight: ["400", "500", "600", "700", "800"],
  variable: "--font-devanagari",
});

export const metadata: Metadata = {
  title: "JanSahayak — ग्रामीण सहायता • आसान • तेज़",
  description:
    "Vernacular Voice-to-Form Welfare & Service Copilot — बोलकर बताइए, योजनाएं पाइए और फॉर्म भरिए।",
};

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  maximumScale: 1,
  themeColor: "#FDF8EE",
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="hi" className={`${plusJakarta.variable} ${notoDevanagari.variable}`}>
      <body>{children}</body>
    </html>
  );
}
