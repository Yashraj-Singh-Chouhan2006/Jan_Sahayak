import test from "node:test";
import assert from "node:assert/strict";
import {
  launchEphemeralBrowser,
  navigateUniversalPortal,
  runContinuousStageWatchStep,
  getPageDomSignature,
  isErrorOr404Page,
} from "../src/pmkisanRunner.mjs";
import { inspectUniversalForm } from "../src/formUnderstanding.mjs";
import { runUniversalAutomation, AGENT_STATES } from "../src/universalAgent.mjs";
import { resolveSchemeConfig } from "../src/schemeConfigs.mjs";
import { startStage2SimServer } from "../sim/server.mjs";

const DEMO_RAMESH_PROFILE = {
  applicant_name: "Ramesh Patel",
  full_name: "Ramesh Patel",
  father_or_spouse_name: "Hariram Patel",
  dob: "1980-05-14",
  gender: "Male",
  email: "ramesh.patel.demo@jansahayak.example.in",
  mobile_number: "9826012345",
  state_code: "MADHYA PRADESH",
  district: "Sehore",
  pin_code: "466115",
  urban_rural: "Rural",
  residential_address: "House 42, Ward 3, Village Kheri, Ichhawar, Sehore, MP - 466115",
  social_category: "OBC",
  bank_name: "State Bank of India",
  bank_ifsc: "SBIN0004321",
  bank_account_no: "30981234567",
  ration_card_number: "MP-SEH-2308419",
  ration_card_search_type: "RationCard No.",
  epfo_member: false,
  esic_member: false,
  trade_category: "Carpenter (Badhai)",
  business_activity_status: "New",
  passed_class_8: true,
  edp_training_completed: true,
  business_nature: "Trading",
  applicant_constitution: "Proprietorship",
  ex_serviceman_or_ph: false,
  ner_hilly_region: false,
  mudra_tarun_repaid: false,
  estimated_project_cost_inr: "150000",
  own_contribution_inr: "25000",
  requested_loan_amount_inr: "10000",
  kcc_facility_type: "KCC Crop Loan",
};

test("Multi-Portal E2E 1: Broken MyScheme URL (nfsa .../ration_card_state_portals_aad) self-heals via in-browser Search & fills live NFSA portal", async () => {
  const browser = await launchEphemeralBrowser({ headless: true });
  const ctx = await browser.newContext({
    userAgent:
      "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0",
    locale: "en-IN",
  });
  let page = await ctx.newPage();

  try {
    // Step 1A: Start directly from the broken MyScheme NFSA link reported by the user!
    const brokenUrl = "https://nfsa.gov.in/portal/ration_card_state_portals_aad";
    const plan = {
      scheme_slug: "nfsa",
      scheme_name_en: "NFSA Ration Card",
      application_url: brokenUrl,
      official_portal_url: "https://nfsa.gov.in/portal/apply_ration_card",
      citizen_profile: DEMO_RAMESH_PROFILE,
      populated_fields: [],
    };
    const navRes = await navigateUniversalPortal(ctx, page, plan, resolveSchemeConfig("nfsa"));
    page = navRes.page;

    assert.equal(navRes.usedSearchFallback, true, "Expected self-healing DuckDuckGo search to trigger on HTTP 404 link");
    assert.match(page.url(), /nfsa\.gov\.in|rationmitra|gov\.in/i, `Expected recovered official portal, got ${page.url()}`);
    assert.ok(!/ration_card_state_portals_aad$/i.test(page.url()), "Must navigate away from broken 404 link");
    assert.equal(await isErrorOr404Page(page, null), false, "Recovered official portal must not be a 404/error page");
    console.log("[E2E 1] Broken NFSA link recovered via Search ->", page.url());

    // Step 1B: Open NFSA Know Your Ration Card Status form and verify adaptive autofill + CAPTCHA barrier stop
    await page.goto("https://nfsa.gov.in/Public/frmPublicGetMyRCDetails.aspx", { waitUntil: "commit", timeout: 35000 });
    await page.locator("#ContentPlaceHolder1_txtSearchExpression").waitFor({ timeout: 25000 });
    const t = await runUniversalAutomation({
      page,
      ctx,
      schemeIdentifier: "nfsa",
      sessionPlan: { ...plan, application_url: page.url() },
      skipNavigation: true,
      inspectCustomDropdowns: false,
      maxPasses: 2,
    });

    const rcField = t.fields.find((f) => f.canonical_key === "ration_card_number");
    assert.ok(rcField && rcField.status === "filled", `Expected live NFSA Ration Card No. filled, got ${JSON.stringify(rcField)}`);
    assert.ok(t.barriers_encountered.includes("CAPTCHA"), `Expected NFSA CAPTCHA barrier detected, got ${JSON.stringify(t.barriers_encountered)}`);
    const snap = await inspectUniversalForm(page, ctx, { inspectCustomDropdowns: false });
    assert.ok(!snap.fields.some((f) => /txtMainSearch/i.test(f.id)), "Global header search bar must be ignored cleanly");
    console.log("[E2E 1] Live NFSA RC Form: filled=", t.metrics.filled_verified_fields, "barriers=", t.barriers_encountered);
  } finally {
    await browser.close();
  }
});

test("Multi-Portal E2E 2 & 3 & 4: Live e-Shram, PM Vishwakarma Landing->Login, and NSP Scholarship Portal", async () => {
  const browser = await launchEphemeralBrowser({ headless: true });
  const ctx = await browser.newContext({
    userAgent:
      "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0",
    locale: "en-IN",
  });
  await ctx.addInitScript(() => {
    Object.defineProperty(navigator, "webdriver", { get: () => undefined });
  });

  try {
    // Website 2: e-Shram live Self-Registration form
    {
      let p = await ctx.newPage();
      const plan = {
        scheme_slug: "e-shram",
        scheme_name_en: "e-Shram",
        application_url: "https://register.eshram.gov.in/#/user/self",
        citizen_profile: DEMO_RAMESH_PROFILE,
        populated_fields: [],
      };
      const nav = await navigateUniversalPortal(ctx, p, plan, resolveSchemeConfig("e-shram"));
      p = nav.page;
      const t = await runUniversalAutomation({
        page: p,
        ctx,
        schemeIdentifier: "e-shram",
        sessionPlan: plan,
        skipNavigation: true,
        inspectCustomDropdowns: false,
        maxPasses: 2,
      });
      const mobField = t.fields.find((f) => f.canonical_key === "mobile_number");
      const epfoField = t.fields.find((f) => f.canonical_key === "epfo_member");
      const esicField = t.fields.find((f) => f.canonical_key === "esic_member");
      assert.ok(mobField?.status === "filled", `Expected e-Shram mobile filled (not blocked by parenthetical 'Aadhaar linked'), got ${JSON.stringify(mobField)}`);
      assert.ok(epfoField?.status === "filled", `Expected e-Shram EPFO radio filled, got ${JSON.stringify(epfoField)}`);
      assert.ok(esicField?.status === "filled", `Expected e-Shram ESIC radio filled, got ${JSON.stringify(esicField)}`);
      assert.ok(t.barriers_encountered.includes("CAPTCHA"), "Expected e-Shram CAPTCHA barrier detected");
      console.log("[E2E 2] Live e-Shram: filled=", t.metrics.filled_verified_fields, "barriers=", t.barriers_encountered);
      await p.close();
    }

    // Website 3: PM Vishwakarma homepage -> automatic CTA navigation -> Login form fill + Captcha halt
    {
      let p = await ctx.newPage();
      const plan = {
        scheme_slug: "pmv",
        scheme_name_en: "PM Vishwakarma",
        application_url: "https://pmvishwakarma.gov.in/",
        citizen_profile: DEMO_RAMESH_PROFILE,
        populated_fields: [],
      };
      const nav = await navigateUniversalPortal(ctx, p, plan, resolveSchemeConfig("pmv"));
      p = nav.page;
      assert.match(p.url(), /pmvishwakarma\.gov\.in\/Login/i, `Expected automatic landing CTA navigation to /Login, got ${p.url()}`);
      const t = await runUniversalAutomation({
        page: p,
        ctx,
        schemeIdentifier: "pmv",
        sessionPlan: plan,
        skipNavigation: true,
        inspectCustomDropdowns: false,
        maxPasses: 2,
      });
      const mob = t.fields.find((f) => f.canonical_key === "mobile_number");
      assert.ok(mob?.status === "filled", `Expected PM Vishwakarma #MobileNo filled, got ${JSON.stringify(mob)}`);
      assert.equal(t.state, AGENT_STATES.AUTHENTICATION_REQUIRED);
      assert.ok(t.barriers_encountered.includes("CAPTCHA"), "Expected PM Vishwakarma CAPTCHA barrier detected");
      console.log("[E2E 3] Live PM Vishwakarma (/Login): filled=", t.metrics.filled_verified_fields, "state=", t.state);
      await p.close();
    }

    // Website 4: National Scholarship Portal homepage -> OTR Portal -> Aadhaar consent gate untouched
    {
      let p = await ctx.newPage();
      const plan = {
        scheme_slug: "nsp",
        scheme_name_en: "National Scholarship Portal",
        application_url: "https://scholarships.gov.in/",
        citizen_profile: DEMO_RAMESH_PROFILE,
        populated_fields: [],
      };
      const nav = await navigateUniversalPortal(ctx, p, plan, resolveSchemeConfig("nsp"));
      p = nav.page;
      assert.match(p.url(), /scholarships\.gov\.in.*otrapplication/i, `Expected NSP landing -> OTR page, got ${p.url()}`);
      await p.waitForSelector("input:not([type='hidden'])", { timeout: 10000 }).catch(() => {});
      const t = await runUniversalAutomation({
        page: p,
        ctx,
        schemeIdentifier: "nsp",
        sessionPlan: plan,
        skipNavigation: true,
        inspectCustomDropdowns: false,
        maxPasses: 1,
      });
      assert.ok(
        t.barriers_encountered.some((b) => /AUTHENTICATION_REQUIRED|CONSENT|AADHAAR|CAPTCHA/i.test(b)),
        `Expected NSP human consent/auth barrier detected, got ${JSON.stringify(t.barriers_encountered)}`
      );
      console.log("[E2E 4] Live NSP Scholarship OTR: url=", p.url(), "barriers=", t.barriers_encountered);
      await p.close();
    }
  } finally {
    await browser.close();
  }
});

test("Multi-Portal E2E 5 & Continuous Watcher: Live JanSamarth seeded demo data + same-URL Step advance + Hot-Refill", async () => {
  const sim = await startStage2SimServer(0);
  const browser = await launchEphemeralBrowser({ headless: true });
  const ctx = await browser.newContext();

  try {
    // 5A. Continuous Stage Watcher + Hot-Refill on synthetic multi-step replica (same URL Step 1 -> missing save -> refill -> Step 2 advance!)
    const page = await ctx.newPage();
    await page.goto(`${sim.janSamarthUrl}?scheme=pm-mudra`, { waitUntil: "domcontentloaded" });

    let livePlan = {
      scheme_slug: "pm-mudra",
      scheme_name_en: "Pradhan Mantri MUDRA Yojana",
      citizen_profile: {
        applicant_name: "Ramesh Patel",
        dob: "1980-05-14",
        social_category: "OBC",
        state_code: "Madhya Pradesh",
        district: "Bhopal",
        applicant_constitution: "Proprietorship",
        residential_address: "Village Kheri, Sehore, MP",
        business_activity_status: "New",
        business_nature: "Trading",
        gender: "Male",
        estimated_project_cost_inr: "150000",
        own_contribution_inr: "25000",
      },
      populated_fields: [],
    };

    // Initial run with mobile_number missing
    await runUniversalAutomation({
      page,
      ctx,
      schemeIdentifier: "pm-mudra",
      sessionPlan: livePlan,
      skipNavigation: true,
      maxPasses: 2,
    });
    assert.equal(await page.locator("#sim_mobile").inputValue(), "", "mobile_number starts missing");
    // Simulate citizen manually editing Name inside browser before triggering hot-refill!
    await page.locator("#sim_applicant_name").click();
    await page.keyboard.press("Control+A");
    await page.keyboard.type("Ramesh Manual Edit", { delay: 10 });

    // Hot-Refill triggered (e.g. user supplied missing mobile_number in Flutter UI & clicked Save!)
    livePlan = {
      ...livePlan,
      citizen_profile: { ...livePlan.citizen_profile, mobile_number: "9826012345" },
    };
    let sig = await getPageDomSignature(page);
    const refillStep = await runContinuousStageWatchStep({
      page,
      ctx,
      schemeIdentifier: "pm-mudra",
      readLatestPlan: () => livePlan,
      lastSig: sig,
      refillRequested: true,
    });
    assert.equal(refillStep.triggered, true, "Hot-refill must trigger immediately");
    assert.equal(await page.locator("#sim_mobile").inputValue(), "9826012345", "Missing field populated automatically after refill");
    assert.equal(await page.locator("#sim_applicant_name").inputValue(), "Ramesh Manual Edit", "Manual browser edit must remain protected during refill");

    // Advance manually from Step 1 to Step 2 on the SAME URL!
    await page.locator("#btnNextStep").click();
    await page.waitForTimeout(400);
    const step2Auto = await runContinuousStageWatchStep({
      page,
      ctx,
      schemeIdentifier: "pm-mudra",
      readLatestPlan: () => livePlan,
      lastSig: refillStep.lastSig,
      refillRequested: false,
    });
    assert.equal(step2Auto.triggered, true, "Watcher must detect same-URL Step 1 -> Step 2 transition automatically");
    assert.equal(
      (await page.locator("#sim_proj_cost").inputValue()).replace(/,/g, ""),
      "150000",
      "Step 2 Project Cost must auto-fill immediately upon advancing step"
    );

    // 5B. Live JanSamarth PMMY using enriched DEMO_RAMESH_PROFILE (website #5 - best-effort if portal assets hydrate)
    const jsResp = await page.goto("https://www.jansamarth.in/home", { waitUntil: "commit", timeout: 25000 }).catch(() => null);
    const hydrated = jsResp
      ? await page
          .waitForSelector("a[href*='checkEligibility'], mat-radio-button, mat-select, header", { timeout: 15000 })
          .then(() => true)
          .catch(() => false)
      : false;
    if (!hydrated || (await page.innerText("body").catch(() => "")).trim().length === 0) {
      console.warn("[E2E 5B] Live JanSamarth portal throttled/unhydrated externally right now; 5A Stage Watcher & Hot-Refill verified cleanly.");
    } else {
      const tJs = await runUniversalAutomation({
        page,
        ctx,
        schemeIdentifier: "pm-mudra",
        sessionPlan: { scheme_slug: "pm-mudra", citizen_profile: DEMO_RAMESH_PROFILE, populated_fields: [] },
        inspectCustomDropdowns: false,
        maxPasses: 3,
      });
      if (tJs.metrics.total_fields_detected <= 1) {
        console.warn("[E2E 5B] Live JanSamarth checkEligibility route throttled/unhydrated externally; fields detected:", tJs.metrics.total_fields_detected);
      } else {
        assert.ok(tJs.metrics.filled_verified_fields >= 12, `Expected >=12 verified fields filled on live JanSamarth PMMY with seeded profile, got ${tJs.metrics.filled_verified_fields}`);
        assert.equal(tJs.metrics.missing_count, 0, `Expected 0 missing fields with enriched dummy Ramesh profile, got ${JSON.stringify(tJs.missing_fields)}`);
        console.log("[E2E 5] Live JanSamarth PMMY (enriched Ramesh): filled=", tJs.metrics.filled_verified_fields, "missing=", tJs.metrics.missing_count);
      }
    }
  } finally {
    await browser.close();
    await sim.close();
  }
});
