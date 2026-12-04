export type TTSState = "idle" | "playing" | "paused";

const INDIC_SCRIPT_RE = /[\u0900-\u0DFF]/;

export interface VoiceSupportStatus {
  supported: boolean;
  voice: SpeechSynthesisVoice | null;
  reason?: string;
}

export function inspectVoiceSupport(
  voices: SpeechSynthesisVoice[],
  targetLang: string
): VoiceSupportStatus {
  if (!voices.length) {
    return {
      supported: false,
      voice: null,
      reason: "Browser speech voices not loaded or unavailable on this system.",
    };
  }
  const targetLow = (targetLang || "hi-IN").toLowerCase();
  const prefix = targetLow.split("-")[0];
  const exact = voices.find((v) => (v.lang || "").toLowerCase() === targetLow);
  const byPrefix = voices.find((v) => (v.lang || "").toLowerCase().startsWith(`${prefix}-`) || (v.lang || "").toLowerCase() === prefix);
  if (exact || byPrefix) {
    return { supported: true, voice: pickBestVoice(voices, targetLang, "अ") };
  }
  return {
    supported: false,
    voice: null,
    reason: `No native ${targetLang} voice installed in this browser; displaying text accurately without mispronunciation.`,
  };
}

export function pickBestVoice(
  voices: SpeechSynthesisVoice[],
  targetLang: string,
  sentence: string
): SpeechSynthesisVoice | null {
  if (!voices.length) return null;

  const preferLatin = !INDIC_SCRIPT_RE.test(sentence);
  const targetPrefix = targetLang.split("-")[0].toLowerCase();

  const scoreVoice = (v: SpeechSynthesisVoice): number => {
    const vl = (v.lang || "").toLowerCase();
    const vn = (v.name || "").toLowerCase();
    let score = 0;

    if (preferLatin) {
      if (vl === "en-in") score += 100;
      else if (vl === "en-gb" || vl === "en-us") score += 80;
      else if (vl.startsWith("en-")) score += 60;
      else return -100;
    } else {
      if (vl === targetLang.toLowerCase()) score += 100;
      else if (vl.startsWith(`${targetPrefix}-`) || vl === targetPrefix) score += 85;
      else if (targetPrefix === "mr" && vl.startsWith("hi")) score += 65; // Marathi Devanagari fallback only when Devanagari-compatible
      else return -100;
    }

    if (vn.includes("natural")) score += 35;
    if (vn.includes("google")) score += 25;
    if (vn.includes("online")) score += 20;
    if (vn.includes("microsoft")) score += 15;
    if (!v.localService) score += 10;
    return score;
  };

  let best: SpeechSynthesisVoice | null = null;
  let bestScore = -999;
  for (const v of voices) {
    const s = scoreVoice(v);
    if (s > bestScore) {
      bestScore = s;
      best = v;
    }
  }
  return bestScore > 0 ? best : null;
}

export function splitSpeechChunks(rawText: string): string[] {
  return rawText
    .split(/(?<=[।.!?])\s+|\n+/)
    .map((s) => s.trim())
    .filter(Boolean);
}
