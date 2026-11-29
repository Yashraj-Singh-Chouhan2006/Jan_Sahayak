import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "JanSahayak — Vernacular Voice-to-Form Welfare Copilot",
  description:
    "Pre-uploaded Citizen Document Vault + RAG Eligibility Engine + Zero-Typing Form Autofill & CSC Batch Mode",
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
}
