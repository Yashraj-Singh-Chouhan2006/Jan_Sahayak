import type { FirebasePublicConfig } from "@/types/api";

interface FirebaseCompatAuth {
  RecaptchaVerifier: new (
    containerOrId: string | HTMLElement,
    params: { size?: "invisible" | "normal" }
  ) => unknown;
  signInWithPhoneNumber: (
    phoneNumber: string,
    verifier: unknown
  ) => Promise<FirebaseConfirmationResult>;
}

export interface FirebaseConfirmationResult {
  confirm: (otp: string) => Promise<{
    user: { getIdToken: () => Promise<string> } | null;
  }>;
}

interface FirebaseGlobal {
  apps: unknown[];
  initializeApp: (config: Record<string, string | undefined>) => void;
  auth: () => FirebaseCompatAuth;
}

function loadScript(src: string): Promise<void> {
  return new Promise((resolve, reject) => {
    if (document.querySelector(`script[src="${src}"]`)) {
      resolve();
      return;
    }
    const script = document.createElement("script");
    script.src = src;
    script.async = true;
    script.onload = () => resolve();
    script.onerror = () => reject(new Error(`Failed to load ${src}`));
    document.head.appendChild(script);
  });
}

let cachedAuth: FirebaseCompatAuth | null = null;
let recaptchaVerifier: unknown = null;

async function ensureFirebaseAuth(config: FirebasePublicConfig): Promise<FirebaseCompatAuth> {
  if (!config.enabled || !config.apiKey || !config.projectId) {
    throw new Error("Firebase Phone Auth is not configured");
  }
  if (cachedAuth) return cachedAuth;

  await loadScript("https://www.gstatic.com/firebasejs/10.14.1/firebase-app-compat.js");
  await loadScript("https://www.gstatic.com/firebasejs/10.14.1/firebase-auth-compat.js");

  const fb = (window as unknown as { firebase?: FirebaseGlobal }).firebase;
  if (!fb) {
    throw new Error("Firebase SDK failed to initialize in browser");
  }
  if (!fb.apps || fb.apps.length === 0) {
    fb.initializeApp({
      apiKey: config.apiKey,
      authDomain: config.authDomain,
      projectId: config.projectId,
      appId: config.appId,
    });
  }
  cachedAuth = fb.auth();
  return cachedAuth;
}

export async function sendFirebasePhoneOTP(
  config: FirebasePublicConfig,
  phoneE164: string,
  recaptchaContainerId: string
): Promise<FirebaseConfirmationResult> {
  const auth = await ensureFirebaseAuth(config);
  const fbCtor = (window as unknown as {
    firebase: {
      auth: {
        RecaptchaVerifier: new (
          id: string,
          opts: { size: "invisible" }
        ) => unknown;
      };
    };
  }).firebase.auth.RecaptchaVerifier;

  if (!recaptchaVerifier) {
    recaptchaVerifier = new fbCtor(recaptchaContainerId, { size: "invisible" });
  }
  return auth.signInWithPhoneNumber(phoneE164, recaptchaVerifier);
}
