import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright-core";
import { startStage2SimServer } from "../sim/server.mjs";
import { launchEphemeralBrowser, runAssistSession } from "../src/pmkisanRunner.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const EXT_DIR = path.resolve(__dirname, "../../browser-extension");
const ARTIFACT_DIR = process.env.JANSAHAYAK_ARTIFACT_DIR || "";
const FRONTEND_URL = process.env.JANSAHAYAK_FRONTEND_URL || "http://localhost:3000/";

function buildSyntheticStage2Plan(overrides = {}) {
  const fields = [
    {
      internal_field: "state_code",
      value: overrides.state_code ?? "UTTAR PRADESH",
      portal_label_hints: ["State", "--Select State--"],
      verified_dom_selectors: ["#ContentPlaceHolder1_DropDownState"],
      input_type: "select",
      portal_step: "step1_initial_gate",
    },
    {
      internal_field: "district",
      value: overrides.district ?? "Lucknow",
      portal_label_hints: ["District"],
      verified_dom_selectors: [],
      input_type: "select",
      depends_on: "state_code",
      portal_step: "step2_post_otp_form",
    },
    {
      internal_field: "sub_district",
      value: overrides.sub_district ?? "Malihabad",
      portal_label_hints: ["Sub-District", "Tehsil", "Taluk"],
      verified_dom_selectors: [],
      input_type: "select",
      depends_on: "district",
      portal_step: "step2_post_otp_form",
    },
    {
      internal_field: "block",
      value: overrides.block ?? "Malihabad Block",
      portal_label_hints: ["Block"],
      verified_dom_selectors: [],
      input_type: "select",
      depends_on: "sub_district",
      portal_step: "step2_post_otp_form",
    },
    {
      internal_field: "village",
      value: "village" in overrides ? overrides.village : "Kakori",
      portal_label_hints: ["Village"],
      verified_dom_selectors: [],
      input_type: "select",
      depends_on: "block",
      portal_step: "step2_post_otp_form",
    },
    {
      internal_field: "applicant_name",
      value: "applicant_name" in overrides ? overrides.applicant_name : "Ramesh Verma",
      portal_label_hints: ["Applicant Name", "Farmer Name", "Name of Farmer"],
      verified_dom_selectors: [],
      input_type: "text",
      portal_step: "step2_post_otp_form",
    },
    {
      internal_field: "father_or_spouse_name",
      value: overrides.father_or_spouse_name ?? "Mahesh Verma",
      portal_label_hints: ["Father's / Mother's / Spouse's Name", "Father", "Husband Name"],
      verified_dom_selectors: [],
      input_type: "text",
      portal_step: "step2_post_otp_form",
    },
    {
      internal_field: "dob",
      value: "dob" in overrides ? overrides.dob : "1985-06-15",
      portal_label_hints: ["Date of Birth", "DOB", "Birth Date"],
      verified_dom_selectors: [],
      input_type: "date",
      portal_step: "step2_post_otp_form",
    },
    {
      internal_field: "gender",
      value: overrides.gender ?? "Male",
      portal_label_hints: ["Gender"],
      verified_dom_selectors: [],
      input_type: "select",
      portal_step: "step2_post_otp_form",
    },
    {
      internal_field: "caste_category",
      value: overrides.caste_category ?? "OBC",
      portal_label_hints: ["Category", "Caste Category"],
      verified_dom_selectors: [],
      input_type: "select",
      portal_step: "step2_post_otp_form",
    },
    {
      internal_field: "bank_name",
      value: overrides.bank_name ?? "State Bank of India",
      portal_label_hints: ["Bank Name"],
      verified_dom_selectors: [],
      input_type: "select",
      portal_step: "step2_post_otp_form",
    },
    {
      internal_field: "bank_ifsc",
      value: "bank_ifsc" in overrides ? overrides.bank_ifsc : "SBIN0001234",
      portal_label_hints: ["IFSC", "IFSC Code"],
      verified_dom_selectors: [],
      input_type: "text",
      portal_step: "step2_post_otp_form",
    },
    {
      internal_field: "bank_account_no",
      value: overrides.bank_account_no ?? "900011223344",
      portal_label_hints: ["Account Number", "Account No"],
      verified_dom_selectors: [],
      input_type: "text",
      portal_step: "step2_post_otp_form",
    },
    {
      internal_field: "ownership_type",
      value: overrides.ownership_type ?? "Joint",
      portal_label_hints: ["Land Ownership", "Single", "Joint"],
      verified_dom_selectors: [],
      input_type: "radio",
      portal_step: "step2_post_otp_form",
    },
    {
      internal_field: "co_owner_name",
      value: overrides.co_owner_name ?? "Suresh Verma",
      portal_label_hints: ["Co-Owner Name(s)", "Co-Owner Name", "Joint Holder Name"],
      verified_dom_selectors: [],
      input_type: "text",
      depends_on: "ownership_type",
      portal_step: "step2_post_otp_form",
    },
    {
      internal_field: "khasra_number",
      value: overrides.khasra_number ?? "KH-204/3",
      portal_label_hints: ["Survey / Khasra No.", "Survey/Khata No", "Khasra No"],
      verified_dom_selectors: [],
      input_type: "text",
      portal_step: "step2_post_otp_form",
    },
    {
      internal_field: "land_area_hectares",
      value: "land_area_hectares" in overrides ? overrides.land_area_hectares : "1.75",
      portal_label_hints: ["Land Area (Hectares)", "Land Area", "Area"],
      verified_dom_selectors: [],
      input_type: "number",
      portal_step: "step2_post_otp_form",
    },
    {
      internal_field: "portal_self_declaration",
      value: null,
      portal_label_hints: ["Self Declaration", "I hereby declare", "Agree"],
      verified_dom_selectors: [],
      input_type: "human_only",
      human_gate: "CONSENT",
      portal_step: "step3_final_review",
    },
  ];

  return {
    application_id: "app-stage2-sim-test",
    scheme_slug: "pm-kisan",
    integration_method: "browser_assisted",
    official_portal_url: "https://pmkisan.gov.in/",
    application_url: "https://pmkisan.gov.in/RegistrationFormupdated.aspx",
    populated_fields: fields,
    human_required_gates: ["AADHAAR_EKYC", "CAPTCHA", "OTP", "SELF_DECLARATION_CONSENT"],
  };
}

async function launchContextWithUnpackedExtension() {
  const userDataDir = fs.mkdtempSync(path.join(os.tmpdir(), "js-ext-sim-"));
  const channels = process.env.JANSAHAYAK_BROWSER_CHANNEL
    ? [process.env.JANSAHAYAK_BROWSER_CHANNEL, "msedge", "chrome"]
    : ["msedge", "chrome"];
  const commonArgs = [
    "--headless=new",
    "--no-first-run",
    "--no-default-browser-check",
    `--disable-extensions-except=${EXT_DIR}`,
    `--load-extension=${EXT_DIR}`,
  ];

  let lastErr = null;
  for (const channel of channels) {
    try {
      const ctx = await chromium.launchPersistentContext(userDataDir, {
        channel,
        headless: false,
        args: commonArgs,
      });
      if (ctx.serviceWorkers().length === 0) {
        await ctx.waitForEvent("serviceworker", { timeout: 3000 }).catch(() => null);
      }
      if (ctx.serviceWorkers().length === 0) {
        await ctx.close();
        continue;
      }
      return {
        context: ctx,
        cleanup: async () => {
          await ctx.close();
          fs.rmSync(userDataDir, { recursive: true, force: true });
        },
      };
    } catch (err) {
      lastErr = err;
    }
  }
  fs.rmSync(userDataDir, { recursive: true, force: true });
  throw lastErr || new Error("No Chromium/Edge channel loaded the unpacked MV3 extension");
}

async function isFrontendReachable(url) {
  try {
    const res = await fetch(url, { signal: AbortSignal.timeout(1500) });
    return res.ok;
  } catch {
    return false;
  }
}

async function maybeSaveScreenshot(page, filename) {
  if (!ARTIFACT_DIR || !filename) return;
  fs.mkdirSync(ARTIFACT_DIR, { recursive: true });
  await page.screenshot({ path: path.join(ARTIFACT_DIR, filename), fullPage: true });
}

test("Real Chrome Extension: detection, zero-paste localhost handoff, Stage 2 cascade, conditional field, edit protection, missing fields & session expire", async () => {
  const sim = await startStage2SimServer(0);
  const { context, cleanup } = await launchContextWithUnpackedExtension();
  const tmpDocDir = fs.mkdtempSync(path.join(os.tmpdir(), "js-sim-docs-"));

  try {
    const plan = buildSyntheticStage2Plan();
    const feUp = await isFrontendReachable(FRONTEND_URL);

    // 1. Extension auto-detection + localhost handoff (prefers live localhost:3000 if running, else local origin handoff check)
    const originPage = await context.newPage();
    if (feUp) {
      await originPage.goto(FRONTEND_URL, { waitUntil: "domcontentloaded" });
      await originPage.waitForTimeout(300);

      // Verify frontend UI detected live extension bridge.js announcement
      const bodyTxt = await originPage.locator("body").innerText();
      // Select PM-KISAN in portal assistant card or verify bridge response via probe message
      const probeResult = await originPage.evaluate(async (p) => {
        return new Promise((resolve) => {
          let readySeen = false;
          const onMsg = (ev) => {
            if (ev.data?.type === "JANSAHAYAK_EXTENSION_READY") readySeen = true;
            if (ev.data?.type === "JANSAHAYAK_HANDOFF_ACK") {
              window.removeEventListener("message", onMsg);
              resolve({ readySeen, ack: ev.data });
            }
          };
          window.addEventListener("message", onMsg);
          window.postMessage({ type: "JANSAHAYAK_PROBE_EXTENSION" }, window.location.origin);
          window.postMessage({ type: "JANSAHAYAK_HANDOFF_PLAN", plan: p }, window.location.origin);
          setTimeout(() => {
            window.removeEventListener("message", onMsg);
            resolve({ readySeen, ack: null });
          }, 2500);
        });
      }, plan);

      assert.equal(probeResult.readySeen, true, "Real extension bridge.js should announce JANSAHAYAK_EXTENSION_READY on localhost:3000");
      assert.equal(probeResult.ack?.ok, true, "Extension background SW should acknowledge JANSAHAYAK_HANDOFF_PLAN in RAM");
      assert.ok(bodyTxt.includes("Chrome Extension Detected") || probeResult.readySeen);
    } else {
      // Even without :3000 running, verify MV3 service worker directly stores sanitized RAM plan
      let [sw] = context.serviceWorkers();
      if (!sw) sw = await context.waitForEvent("serviceworker");
      await sw.evaluate(async (p) => {
        await chrome.storage.session.set({ jansahayak_active_portal_plan: p });
      }, plan);
    }

    // 2. Open Stage 2 Local Simulation Page -> Extension auto-attaches & reads RAM plan without JSON copy-paste
    const simPage = await context.newPage();
    await simPage.goto(sim.localhostUrl, { waitUntil: "domcontentloaded" });
    await simPage.waitForSelector("#jansahayak-copilot-widget", { timeout: 6000 });

    const widgetText = await simPage.locator("#jansahayak-copilot-widget").innerText();
    assert.match(widgetText, /LOCAL SIMULATION/i);
    assert.match(widgetText, /Stage 2/i);
    assert.equal(await simPage.getAttribute("html", "data-jansahayak-ext"), "0.3.0");

    // 3. Authorize & Fill -> Full Stage 2 Autofill + 4-level Location Cascade + Conditional Joint Co-Owner
    await simPage.click("#js-cp-fill");
    await simPage.waitForFunction(
      () => document.querySelector("#sim_village")?.value === "Kakori",
      null,
      { timeout: 6000 }
    );

    assert.equal(await simPage.inputValue("#sim_state"), "UTTAR PRADESH");
    assert.equal(await simPage.inputValue("#sim_district"), "Lucknow");
    assert.equal(await simPage.inputValue("#sim_subdistrict"), "Malihabad");
    assert.equal(await simPage.inputValue("#sim_block"), "Malihabad Block");
    assert.equal(await simPage.inputValue("#sim_village"), "Kakori");
    assert.equal(await simPage.inputValue("#sim_farmer_name"), "Ramesh Verma");
    assert.equal(await simPage.inputValue("#sim_father_name"), "Mahesh Verma");
    assert.equal(await simPage.inputValue("#sim_dob"), "1985-06-15");
    assert.equal(await simPage.inputValue("#sim_gender"), "Male");
    assert.equal(await simPage.inputValue("#sim_category"), "OBC");
    assert.equal(await simPage.inputValue("#sim_bank_name"), "State Bank of India");
    assert.equal(await simPage.inputValue("#sim_ifsc"), "SBIN0001234");
    assert.equal(await simPage.inputValue("#sim_account_no"), "900011223344");
    assert.equal(await simPage.isChecked("#sim_ownership_joint"), true);
    assert.equal(await simPage.isVisible("#conditionalCoOwnerGroup"), true);
    assert.equal(await simPage.inputValue("#sim_co_owner"), "Suresh Verma");
    assert.equal(await simPage.inputValue("#sim_khasra_no"), "KH-204/3");
    assert.equal(await simPage.inputValue("#sim_land_area"), "1.75");
    assert.equal(await simPage.isChecked("#chkFinalSelfDeclaration"), false, "Self-declaration gate must remain unchecked!");

    // 4. Protect manually edited fields unless overwrite checkbox is explicitly enabled
    await simPage.locator("#sim_farmer_name").fill("Manual User Override Name");
    await simPage.click("#js-cp-fill");
    await simPage.waitForTimeout(400);
    assert.equal(
      await simPage.inputValue("#sim_farmer_name"),
      "Manual User Override Name",
      "Extension MUST NOT overwrite user-edited input without explicit authorization"
    );
    assert.match(await simPage.locator("#js-cp-status").innerText(), /Preserved manual edits:.*applicant_name/i);

    await simPage.check("#js-cp-overwrite");
    await simPage.click("#js-cp-fill");
    await simPage.waitForFunction(
      () => document.querySelector("#sim_farmer_name")?.value === "Ramesh Verma",
      null,
      { timeout: 3000 }
    );
    await simPage.uncheck("#js-cp-overwrite");

    // 5. Document Upload Validation (reject wrong type, reject >500KB, accept valid PNG)
    const badTxtPath = path.join(tmpDocDir, "notes.txt");
    const bigPdfPath = path.join(tmpDocDir, "oversize.pdf");
    const goodPngPath = path.join(tmpDocDir, "khatoni.png");
    fs.writeFileSync(badTxtPath, "not a land document", "utf8");
    fs.writeFileSync(bigPdfPath, Buffer.alloc(520 * 1024, 65));
    fs.writeFileSync(goodPngPath, Buffer.from("89504e470d0a1a0a0000000d49484452", "hex"));

    await simPage.setInputFiles("#sim_land_doc", badTxtPath);
    assert.match(await simPage.locator("#landDocStatus").innerText(), /Rejected: Invalid document file type/i);

    await simPage.setInputFiles("#sim_land_doc", bigPdfPath);
    assert.match(await simPage.locator("#landDocStatus").innerText(), /Rejected: .*exceeds maximum allowed size of 500 KB/i);

    await simPage.setInputFiles("#sim_land_doc", goodPngPath);
    assert.match(await simPage.locator("#landDocStatus").innerText(), /Uploaded & Validated: khatoni\.png/i);

    await maybeSaveScreenshot(simPage, "stage2_sim_populated.png");

    // 6. Final Review, manual consent enforcement & simulated acknowledgement SIMULATED-REF-...
    // Try submitting BEFORE checking manual declaration -> must be blocked
    await simPage.click("#btnSimSubmit");
    assert.match(await simPage.locator("#ContentPlaceHolder1_lblErrormsg").innerText(), /Manual Citizen Consent Required/i);
    assert.equal(await simPage.isVisible("#acknowledgementBox"), false);

    // Citizen checks self-declaration manually & confirms submit
    await simPage.check("#chkFinalSelfDeclaration");
    await simPage.click("#btnSimSubmit");
    await simPage.waitForSelector("#acknowledgementBox:not(.hidden)", { timeout: 3000 });
    const ackRef = await simPage.locator("#simAckRef").innerText();
    assert.match(ackRef, /^SIMULATED-REF-2026-\d{6}$/);
    assert.match(await simPage.locator("#acknowledgementBox").innerText(), /LOCAL SIMULATION ONLY/i);

    await maybeSaveScreenshot(simPage, "stage2_sim_confirmed.png");

    // 7. Missing information & Session expiration scenario inside real extension page
    const expPage = await context.newPage();
    await expPage.goto(sim.localhostUrl, { waitUntil: "domcontentloaded" });
    await expPage.waitForSelector("#jansahayak-copilot-widget", { timeout: 6000 });

    // Trigger session expire via UI button & confirm extension blocks autofill cleanly
    await expPage.click("#btnTriggerSessionExpire");
    await expPage.waitForSelector('[data-session-expired="true"]', { timeout: 3000 });
    await expPage.click("#js-cp-fill");
    await expPage.waitForTimeout(300);
    assert.match(await expPage.locator("#js-cp-status").innerText(), /SESSION_EXPIRED/i);
    assert.equal(await expPage.inputValue("#sim_farmer_name"), "", "No fields should populate after session expires");

    await maybeSaveScreenshot(expPage, "stage2_sim_session_expired.png");

    // Clean ephemeral portal/app cookies check (exclude Edge's background msn/bing NTP telemetry)
    const portalCookies = await context.cookies([sim.url, sim.localhostUrl, FRONTEND_URL]);
    assert.equal(portalCookies.length, 0, "Zero portal or localhost cookies should be persisted");
  } finally {
    await cleanup();
    await sim.close();
    fs.rmSync(tmpDocDir, { recursive: true, force: true });
  }
});

test("Stage 2 Playwright Runner: missing info, invalid IFSC/land area, session expiration & simulated submission classification", async () => {
  const sim = await startStage2SimServer(0);
  const browser = await launchEphemeralBrowser({ headless: true });

  try {
    // 1. Missing info plan -> portal displays Missing Required Information warning and blocks final submit
    {
      const ctx = await browser.newContext({ acceptDownloads: false });
      const page = await ctx.newPage();
      const missingPlan = buildSyntheticStage2Plan({
        dob: "",
        bank_ifsc: "",
        village: "",
        ownership_type: "Single",
      });

      const res = await runAssistSession({
        page,
        sessionPlan: missingPlan,
        targetUrl: sim.url,
        onFinalHumanReview: async () => ({ approved: false }),
      });

      const missingTxt = await page.locator("#missingFieldsWarning").innerText();
      assert.match(missingTxt, /Date of Birth/);
      assert.match(missingTxt, /IFSC Code/);
      assert.match(missingTxt, /Village/);
      assert.equal(res.portalState, "AWAITING_USER_ACTION");
      await ctx.close();
    }

    // 2. Invalid field inputs (bad IFSC + negative area) -> portal raises aria-invalid & validation errors -> runner returns FAILED
    {
      const ctx = await browser.newContext({ acceptDownloads: false });
      const page = await ctx.newPage();
      const invalidPlan = buildSyntheticStage2Plan({
        bank_ifsc: "BAD-IFSC",
        land_area_hectares: "-3.5",
        ownership_type: "Single",
      });

      const res = await runAssistSession({
        page,
        sessionPlan: invalidPlan,
        targetUrl: sim.url,
        onFinalHumanReview: async () => ({ approved: true }),
      });

      assert.equal(res.portalState, "FAILED");
      assert.ok(res.validationErrors.some((m) => /IFSC/i.test(m)));
      assert.ok(res.validationErrors.some((m) => /Land Area/i.test(m)));
      assert.equal(await page.getAttribute("#sim_ifsc", "aria-invalid"), "true");
      await ctx.close();
    }

    // 3. Session expired pre-start -> runner exits cleanly with SESSION_EXPIRED
    {
      const ctx = await browser.newContext({ acceptDownloads: false });
      const page = await ctx.newPage();
      const res = await runAssistSession({
        page,
        sessionPlan: buildSyntheticStage2Plan(),
        targetUrl: `${sim.url}?expired=1`,
      });
      assert.equal(res.portalState, "SESSION_EXPIRED");
      assert.ok(res.validationErrors.some((m) => /SESSION_EXPIRED/i.test(m)));
      await ctx.close();
    }

    // 4. Valid end-to-end runner + manual check + doc upload -> SIMULATED_SUBMITTED (NOT official_portal_acknowledgement)
    {
      const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), "js-runner-sim-"));
      const validPdf = path.join(tmpDir, "khatoni_valid.pdf");
      fs.writeFileSync(validPdf, "%PDF-1.4\n%Synthetic simulated land record\n", "utf8");

      const ctx = await browser.newContext({ acceptDownloads: false });
      const page = await ctx.newPage();
      const res = await runAssistSession({
        page,
        sessionPlan: buildSyntheticStage2Plan({ ownership_type: "Joint", co_owner_name: "Meena Verma" }),
        targetUrl: sim.url,
        fileUploads: { land: validPdf },
        onFinalHumanReview: async ({ page: p }) => {
          // Verify self-declaration stayed unchecked until human explicitly acts
          assert.equal(await p.isChecked("#chkFinalSelfDeclaration"), false);
          return { approved: true };
        },
        onAfterHumanSubmit: async ({ page: p }) => {
          await p.check("#chkFinalSelfDeclaration");
          await p.click("#btnSimSubmit");
          await p.waitForSelector("#acknowledgementBox:not(.hidden)", { timeout: 3000 });
        },
      });

      assert.equal(res.portalState, "SIMULATED_SUBMITTED");
      assert.equal(res.statusVerificationSource, "local_simulation_acknowledgement");
      assert.match(res.externalRef, /^SIMULATED-REF-2026-\d{6}$/);
      assert.equal(res.uploadedDocuments[0]?.filename, "khatoni_valid.pdf");
      assert.equal((await ctx.cookies()).length, 0);

      await ctx.close();
      fs.rmSync(tmpDir, { recursive: true, force: true });
    }
  } finally {
    await browser.close();
    await sim.close();
  }
});
