import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { launchEphemeralBrowser, runAssistSession } from "../src/pmkisanRunner.mjs";
import { startPMKisanFixtureServer } from "./fixtureServer.mjs";

function buildSyntheticSessionPlan({ ifsc = "SBIN0001234", injectUnsafeAadhaar = "999988887777" } = {}) {
  return {
    application_id: "app-fixture-001",
    scheme_slug: "pm-kisan",
    integration_method: "browser_assisted",
    integration_status: "partial_unverified_dom",
    live_dom_verified: false,
    official_portal_url: "https://pmkisan.gov.in/",
    application_url: "https://pmkisan.gov.in/",
    populated_fields: [
      { internal_field: "rural_urban", value: "Rural", portal_label_hints: ["Rural Farmer Registration"], verified_dom_selectors: [], input_type: "radio", portal_step: "stage_1_otp_gate" },
      // Even if a buggy caller injects raw aadhaar_number with a value, runner MUST refuse to fill human gates!
      { internal_field: "aadhaar_number", value: injectUnsafeAadhaar, portal_label_hints: ["Aadhaar Number"], verified_dom_selectors: [], input_type: "human_only", human_gate: "AADHAAR_OTP", portal_step: "stage_1_otp_gate" },
      { internal_field: "mobile_number", value: "9826012345", portal_label_hints: ["Mobile Number"], verified_dom_selectors: [], input_type: "text", portal_step: "stage_1_otp_gate" },
      { internal_field: "state_code", value: "MP", portal_label_hints: ["State"], verified_dom_selectors: [], input_type: "select", portal_step: "stage_1_otp_gate" },
      { internal_field: "captcha", value: "BYPASS_ATTEMPT", portal_label_hints: ["Captcha"], verified_dom_selectors: [], input_type: "human_only", human_gate: "CAPTCHA", portal_step: "stage_1_otp_gate" },

      { internal_field: "state_code", value: "MP", portal_label_hints: ["State Name"], verified_dom_selectors: [], input_type: "select", portal_step: "stage_2_farmer_details" },
      { internal_field: "district", value: "Sehore", portal_label_hints: ["District"], verified_dom_selectors: [], input_type: "select", depends_on: "state_code", portal_step: "stage_2_farmer_details" },
      { internal_field: "sub_district", value: "Ichhawar", portal_label_hints: ["Sub-District"], verified_dom_selectors: [], input_type: "select", depends_on: "district", portal_step: "stage_2_farmer_details" },
      { internal_field: "block", value: "Ichhawar Block", portal_label_hints: ["Block"], verified_dom_selectors: [], input_type: "select", depends_on: "sub_district", portal_step: "stage_2_farmer_details" },
      { internal_field: "village", value: "Bordi", portal_label_hints: ["Village"], verified_dom_selectors: [], input_type: "select", depends_on: "block", portal_step: "stage_2_farmer_details" },

      { internal_field: "applicant_name", value: "Ramesh Patel", portal_label_hints: ["Farmer Name"], verified_dom_selectors: [], input_type: "text", portal_step: "stage_2_farmer_details" },
      { internal_field: "gender", value: "Male", portal_label_hints: ["Gender"], verified_dom_selectors: [], input_type: "select", portal_step: "stage_2_farmer_details" },
      { internal_field: "caste_category", value: "General / Others", portal_label_hints: ["Category"], verified_dom_selectors: [], input_type: "select", portal_step: "stage_2_farmer_details" },
      { internal_field: "father_or_spouse_name", value: "Suresh Patel", portal_label_hints: ["Father/Mother/Husband Name"], verified_dom_selectors: [], input_type: "text", portal_step: "stage_2_farmer_details" },
      { internal_field: "bank_name", value: "State Bank of India", portal_label_hints: ["Bank Name"], verified_dom_selectors: [], input_type: "text", portal_step: "stage_2_farmer_details" },
      { internal_field: "bank_ifsc", value: ifsc, portal_label_hints: ["IFSC Code"], verified_dom_selectors: [], input_type: "text", portal_step: "stage_2_farmer_details" },
      { internal_field: "bank_account_no", value: "30192837465", portal_label_hints: ["Bank Account Number"], verified_dom_selectors: [], input_type: "text", portal_step: "stage_2_farmer_details" },
      { internal_field: "khasra_number", value: "142/2", portal_label_hints: ["Survey / Khasra No."], verified_dom_selectors: [], input_type: "text", portal_step: "stage_2_farmer_details" },
      { internal_field: "land_area_hectares", value: "1.4", portal_label_hints: ["Area (in Hectares)"], verified_dom_selectors: [], input_type: "number", portal_step: "stage_2_farmer_details" },
      { internal_field: "self_declaration_consent", value: true, portal_label_hints: ["I certify all PM-KISAN exclusion declarations"], verified_dom_selectors: [], input_type: "checkbox", human_gate: "CONSENT", portal_step: "stage_2_farmer_details" },
    ],
  };
}

test("Controlled Playwright browser test: enforces Stage 1 STOP, cascades dropdowns, blocks auto-submit, uploads doc, extracts ack", async () => {
  const fixture = await startPMKisanFixtureServer();
  const tmpFile = path.join(os.tmpdir(), "synthetic_land_ror.pdf");
  fs.writeFileSync(tmpFile, "%PDF-1.4\n% synthetic land record fixture\n");

  const browser = await launchEphemeralBrowser({ headless: true });
  try {
    // Scenario A: Happy path with explicit human Stage 1 OTP & human Stage 2 Final Review + Submit
    const ctx1 = await browser.newContext({ acceptDownloads: false });
    const page1 = await ctx1.newPage();

    let sawHumanGateStop = false;
    let aadhaarRemainedEmptyBeforeHuman = false;
    let captchaRemainedEmptyBeforeHuman = false;
    let ackPageHiddenUntilFinalApprove = false;

    const result1 = await runAssistSession({
      page: page1,
      sessionPlan: buildSyntheticSessionPlan(),
      targetUrl: fixture.url,
      fileUploads: { land_record: tmpFile },
      onStage1HumanGate: async ({ page, gates }) => {
        sawHumanGateStop = gates.length > 0;
        aadhaarRemainedEmptyBeforeHuman = (await page.locator("#aadhaarNo").inputValue()) === "";
        captchaRemainedEmptyBeforeHuman = (await page.locator("#captchaCode").inputValue()) === "";

        // Simulate real human completing Stage 1 manually
        await page.locator("#aadhaarNo").fill("123456789012");
        await page.locator("#captchaCode").fill("7XK9P");
        await page.locator("#getOtpBtn").click();
        await page.locator("#otpInput").waitFor({ state: "visible" });
        await page.locator("#otpInput").fill("654321");
        await page.locator("#verifyOtpBtn").click();
        await page.locator("#stage2").waitFor({ state: "visible" });
      },
      onFinalHumanReview: async ({ page }) => {
        // Verify consent checkbox stayed UNCHECKED before human review!
        const consentChecked = await page.locator("#selfDeclaration").isChecked();
        assert.equal(consentChecked, false, "Assistant must NEVER pre-check Self-Declaration consent!");

        ackPageHiddenUntilFinalApprove = await page.locator("#acknowledgementBox").isHidden();
        return { approved: true };
      },
      onAfterHumanSubmit: async ({ page }) => {
        // Citizen manually checks self-declaration & clicks Submit
        await page.locator("#selfDeclaration").check();
        await page.locator("#finalSubmitBtn").click();
        await page.locator("#acknowledgementBox").waitFor({ state: "visible" });
      },
    });

    assert.equal(sawHumanGateStop, true);
    assert.equal(aadhaarRemainedEmptyBeforeHuman, true, "Aadhaar must NOT be auto-filled by assistant");
    assert.equal(captchaRemainedEmptyBeforeHuman, true, "CAPTCHA must NOT be auto-filled by assistant");
    assert.equal(ackPageHiddenUntilFinalApprove, true, "Submit must NOT fire before final review approval");
    assert.equal(result1.portalState, "SUBMITTED");
    assert.equal(result1.externalRef, "MP2026FIX90012");
    assert.equal(result1.statusVerificationSource, "official_portal_acknowledgement");
    assert.equal(result1.uploadedDocuments.length, 1);

    // Check cascading dropdown values actually landed in DOM prior to submit (via uploaded/filled telemetry)
    for (const reqField of ["rural_urban", "mobile_number", "district", "sub_district", "block", "village", "bank_ifsc", "khasra_number"]) {
      assert.ok(result1.populated.includes(reqField), `Expected field ${reqField} to be populated, populated=${result1.populated.join(",")}`);
    }
    assert.equal((await ctx1.cookies()).length, 0, "Ephemeral context must hold zero stored cookies");
    await ctx1.close();

    // Scenario B: Aborted final review NEVER submits and returns AWAITING_USER_ACTION
    const ctx2 = await browser.newContext({ acceptDownloads: false });
    const page2 = await ctx2.newPage();
    const result2 = await runAssistSession({
      page: page2,
      sessionPlan: buildSyntheticSessionPlan(),
      targetUrl: fixture.url,
      onStage1HumanGate: async ({ page }) => {
        await page.locator("#aadhaarNo").fill("123456789012");
        await page.locator("#captchaCode").fill("7XK9P");
        await page.locator("#getOtpBtn").click();
        await page.locator("#otpInput").waitFor({ state: "visible" });
        await page.locator("#otpInput").fill("654321");
        await page.locator("#verifyOtpBtn").click();
        await page.locator("#stage2").waitFor({ state: "visible" });
      },
      onFinalHumanReview: async () => ({ approved: false }),
    });
    assert.equal(result2.portalState, "AWAITING_USER_ACTION");
    assert.equal(result2.externalRef, "");
    await ctx2.close();

    // Scenario C: Portal validation error detection (bad IFSC)
    const { inspectPortalGatesAndErrors } = await import("../src/pmkisanRunner.mjs");
    const ctx3 = await browser.newContext({ acceptDownloads: false });
    const page3 = await ctx3.newPage();
    await runAssistSession({
      page: page3,
      sessionPlan: buildSyntheticSessionPlan({ ifsc: "BADIFSC" }),
      targetUrl: fixture.url,
      onStage1HumanGate: async ({ page }) => {
        await page.locator("#aadhaarNo").fill("123456789012");
        await page.locator("#captchaCode").fill("7XK9P");
        await page.locator("#getOtpBtn").click();
        await page.locator("#otpInput").waitFor({ state: "visible" });
        await page.locator("#otpInput").fill("654321");
        await page.locator("#verifyOtpBtn").click();
        await page.locator("#stage2").waitFor({ state: "visible" });
      },
      onFinalHumanReview: async ({ page }) => {
        await page.locator("#finalSubmitBtn").click();
        const inspected = await inspectPortalGatesAndErrors(page);
        assert.ok(inspected.validationErrors.some((e) => e.includes("Invalid IFSC Code format.")));
        return { approved: false };
      },
    });
    await ctx3.close();
  } finally {
    await browser.close();
    await fixture.close();
    if (fs.existsSync(tmpFile)) fs.unlinkSync(tmpFile);
  }
});
