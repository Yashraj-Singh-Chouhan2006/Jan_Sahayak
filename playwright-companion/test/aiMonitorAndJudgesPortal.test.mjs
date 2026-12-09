import test from "node:test";
import assert from "node:assert/strict";
import http from "node:http";
import { launchEphemeralBrowser, navigateUniversalPortal } from "../src/pmkisanRunner.mjs";
import { inspectUniversalForm } from "../src/formUnderstanding.mjs";
import { mapDiscoveredFields } from "../src/profileMapper.mjs";
import { runUniversalAutomation, findBestOption, AGENT_STATES } from "../src/universalAgent.mjs";

function startMockMySchemeAndJudgeServer() {
  const server = http.createServer((req, res) => {
    const u = new URL(req.url, "http://127.0.0.1");

    // 1. MyScheme-style Homepage with <button> search trigger (no visible <input> on "/")
    if (u.pathname === "/myscheme-home") {
      res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
      res.end(`<!doctype html>
        <html><head><title>myScheme</title></head><body>
          <header>
            <button id="btnHeaderSearch" onclick="document.getElementById('searchModal').style.display='block'">
              Enter scheme name to search...
            </button>
            <a href="/sign-in">Sign In</a>
          </header>
          <div id="searchModal" style="display:none; padding:20px;">
            <input name="query" placeholder="Search" onkeydown="if(event.key==='Enter'){ location.href='/search?q='+encodeURIComponent(this.value); }" />
          </div>
          <main>
            <h1>One Platform, Endless Opportunities</h1>
            <a href="/umang">Visit UMANG</a>
            <a href="/find-scheme">Find Schemes For You</a>
          </main>
        </body></html>`);
      return;
    }

    // 2. MyScheme-style /search results page (has facet sidebar inputs that MUST be ignored!)
    if (u.pathname === "/search") {
      const q = u.searchParams.get("q") || "";
      res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
      res.end(`<!doctype html>
        <html><head><title>Search Schemes - myScheme</title></head><body>
          <header>
            <input name="query" placeholder="Search" value="${q}" />
          </header>
          <aside>
            <input id="facet-disabilityPercentage-input" placeholder="Search" />
          </aside>
          <main>
            <h2>Schemes matching: ${q}</h2>
            <a href="/schemes/pm-yasasvipmsobcebcdnts">PM YASASVI Post Matric Scholarship For OBC, EBC And DNT Students</a>
          </main>
        </body></html>`);
      return;
    }

    // 3. Scheme details page linking to eligibility wizard / portal
    if (u.pathname === "/schemes/pm-yasasvipmsobcebcdnts") {
      res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
      res.end(`<!doctype html>
        <html><head><title>PM YASASVI - myScheme</title></head><body>
          <h1>PM YASASVI Post Matric Scholarship For OBC, EBC And DNT Students</h1>
          <a href="/find-scheme">Check Eligibility</a>
        </body></html>`);
      return;
    }

    // 4. MyScheme /find-scheme multi-step wizard replica with Tailwind peer sr-only radios + unlabeled Age <select>
    if (u.pathname === "/find-scheme") {
      res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
      res.end(`<!doctype html>
        <html><head><title>Find Schemes For You</title>
        <style>.sr-only{position:absolute;width:1px;height:1px;padding:0;margin:-1px;overflow:hidden;clip:rect(0,0,0,0);white-space:nowrap;border:0;}</style>
        </head><body>
          <div id="step1">
            <div>Tell us about yourself, you are a...</div>
            <div>
              <input type="radio" id="answerMale" name="gender" value="Male" class="peer sr-only" />
              <label role="radio" for="answerMale">Male</label>
              <input type="radio" id="answerFemale" name="gender" value="Female" class="peer sr-only" />
              <label role="radio" for="answerFemale">Female</label>
            </div>
            <div>
              *and your age is
              <select id="ageSelNoPlaceholder">
                <option value="">--</option>
                <option value="18">18</option>
                <option value="25">25</option>
                <option value="46">46</option>
              </select>
              years
            </div>
            <button id="btnStep1Next" onclick="document.getElementById('step1').style.display='none';document.getElementById('step2').style.display='block';">Next</button>
          </div>
          <div id="step2" style="display:none;">
            <label for="selState">Please select your state</label>
            <select id="selState">
              <option value="">--Select--</option>
              <option value="Andhra Pradesh">Andhra Pradesh</option>
              <option value="Madhya Pradesh">Madhya Pradesh</option>
              <option value="Maharashtra">Maharashtra</option>
            </select>
            <div>Please select your area of residence</div>
            <div>
              <input type="radio" id="areaUrban" name="residence" value="Urban" class="peer sr-only" />
              <label role="radio" for="areaUrban">Urban</label>
              <input type="radio" id="areaRural" name="residence" value="Rural" class="peer sr-only" />
              <label role="radio" for="areaRural">Rural</label>
            </div>
            <button id="btnStep2Next" onclick="document.getElementById('step2').style.display='none';document.getElementById('step3').style.display='block';">Next</button>
          </div>
          <div id="step3" style="display:none;">
            <div>You belong to...</div>
            <div>
              <input type="radio" id="catGen" name="caste" value="General" class="peer sr-only" />
              <label role="radio" for="catGen">General</label>
              <input type="radio" id="catOBC" name="caste" value="Other Backward Class (OBC)" class="peer sr-only" />
              <label role="radio" for="catOBC">Other Backward Class (OBC)</label>
              <input type="radio" id="catSC" name="caste" value="Scheduled Caste (SC)" class="peer sr-only" />
              <label role="radio" for="catSC">Scheduled Caste (SC)</label>
            </div>
          </div>
        </body></html>`);
      return;
    }

    // 5. Completely unseen hackathon Judge portal with novel labels + button option cards + human gates
    if (u.pathname === "/judge-portal") {
      res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
      res.end(`<!doctype html>
        <html><head><title>Novel Unseen State Welfare Portal</title>
        <style>.active{background:#0d9488;color:#fff;}</style>
        </head><body>
          <h1>Chief Minister Medhavi Vidyarthi Sahayata</h1>
          <form>
            <label for="j_name">Beneficiary Legal Name *</label>
            <input id="j_name" type="text" required />

            <label for="j_weird_age">Years Elapsed Since Birth *</label>
            <input id="j_weird_age" type="number" required />

            <label for="j_weird_income">Family Yearly Gross Earnings (INR) *</label>
            <input id="j_weird_income" type="number" required />

            <label for="j_course">Current Academic Degree *</label>
            <input id="j_course" type="text" required />

            <div>
              <span>Are you currently enrolled in formal education? *</span>
              <div>
                <button type="button" id="btnStudentYes" aria-pressed="false" onclick="this.setAttribute('aria-pressed','true');this.classList.add('active');document.getElementById('btnStudentNo').setAttribute('aria-pressed','false');">Yes</button>
                <button type="button" id="btnStudentNo" aria-pressed="false" onclick="this.setAttribute('aria-pressed','true');this.classList.add('active');document.getElementById('btnStudentYes').setAttribute('aria-pressed','false');">No</button>
              </div>
            </div>

            <div>
              <span>Whether Differently Abled? *</span>
              <div>
                <button type="button" id="btnPwdYes" aria-pressed="false" onclick="this.setAttribute('aria-pressed','true');this.classList.add('active');">Yes</button>
                <button type="button" id="btnPwdNo" aria-pressed="false" onclick="this.setAttribute('aria-pressed','true');this.classList.add('active');">No</button>
              </div>
            </div>

            <label for="j_aadhaar">Aadhaar UID Number *</label>
            <input id="j_aadhaar" type="text" maxlength="12" />

            <label for="j_captcha">Enter Security Captcha *</label>
            <input id="j_captcha" type="text" />

            <label><input id="j_consent" type="checkbox" /> I hereby declare all details are true *</label>

            <button type="submit" id="j_submit">Final Submit Application</button>
          </form>
        </body></html>`);
      return;
    }

    // 6. Slow commit-fast / load-slow page to test navigateUniversalPortal timeout fix
    if (u.pathname === "/slow-portal") {
      res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
      res.write(`<!doctype html><html><head><title>Slow Portal</title></head><body><h1>Scholarship Portal</h1><label for="mob">Mobile Number</label><input id="mob" type="tel" /></body></html>`);
      setTimeout(() => res.end(), 1800);
      return;
    }

    res.writeHead(404);
    res.end("Not found");
  });

  return new Promise((resolve) => {
    server.listen(0, "127.0.0.1", () => {
      const addr = server.address();
      resolve({
        baseUrl: `http://127.0.0.1:${addr.port}`,
        close: () => new Promise((r) => server.close(r)),
      });
    });
  });
}

function startMockSupervisorApi() {
  const observedPayloads = [];
  const server = http.createServer(async (req, res) => {
    if (req.url === "/api/v1/portal/ai-monitor" && req.method === "POST") {
      const chunks = [];
      for await (const c of req) chunks.push(c);
      const body = JSON.parse(Buffer.concat(chunks).toString("utf8"));
      observedPayloads.push(body);

      const url = body.current_url || "";
      const ctrls = body.controls || [];
      const clicks = body.clickables || [];
      const searchBoxes = body.search_boxes || [];
      const prof = body.citizen_profile || {};

      if (url.includes("/myscheme-home") && ctrls.length === 0 && searchBoxes.length > 0) {
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(
          JSON.stringify({
            ai_provider: "gemini-live (gemini-2.5-flash)",
            mode: "SEARCH",
            search_index: searchBoxes[0].index,
            search_query: "PM YASASVI",
            click_index: -1,
            next_step_index: -1,
            fills: [],
            user_message: "Searching portal for PM YASASVI...",
          })
        );
        return;
      }

      if (url.includes("/search") && ctrls.length === 0) {
        const resLink = clicks.find((c) => (c.href || "").includes("/schemes/"));
        if (resLink) {
          res.writeHead(200, { "Content-Type": "application/json" });
          res.end(
            JSON.stringify({
              ai_provider: "gemini-live (gemini-2.5-flash)",
              mode: "NAVIGATE",
              click_index: resLink.index,
              next_step_index: -1,
              fills: [],
              user_message: "Opening PM YASASVI scheme page...",
            })
          );
          return;
        }
      }

      if (url.includes("/schemes/")) {
        const checkLink = clicks.find((c) => /check eligibility/i.test(c.text || ""));
        if (checkLink) {
          res.writeHead(200, { "Content-Type": "application/json" });
          res.end(
            JSON.stringify({
              ai_provider: "gemini-live (gemini-2.5-flash)",
              mode: "NAVIGATE",
              click_index: checkLink.index,
              next_step_index: -1,
              fills: [],
              user_message: "Opening eligibility wizard...",
            })
          );
          return;
        }
      }

      if (url.includes("/find-scheme")) {
        const nextBtn = clicks.find((c) => /^next$/i.test((c.text || "").trim()));
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(
          JSON.stringify({
            ai_provider: "gemini-live (gemini-2.5-flash)",
            mode: "FILL",
            click_index: -1,
            next_step_index: nextBtn ? nextBtn.index : -1,
            fills: [],
            user_message: "Filling eligibility step from verified citizen profile...",
          })
        );
        return;
      }

      if (url.includes("/judge-portal")) {
        const fills = [];
        for (const c of ctrls) {
          const low = `${c.label} ${c.id}`.toLowerCase();
          if (low.includes("years elapsed since birth")) {
            fills.push({ control_index: c.index, canonical_key: "age", value: String(prof.age || 21), confidence: 0.96, reason: "Gemini vision semantic match: years elapsed since birth -> age" });
          } else if (low.includes("gross earnings")) {
            fills.push({ control_index: c.index, canonical_key: "annual_income_inr", value: String(prof.annual_income_inr || "180000"), confidence: 0.95, reason: "Gemini vision semantic match: gross earnings -> annual_income_inr" });
          } else if (low.includes("formal education")) {
            fills.push({ control_index: c.index, canonical_key: "is_student", value: "Yes", confidence: 0.95, reason: "Citizen occupation is student" });
          }
        }
        // Note: simulate Gemini intentionally attempting unsafe gate fill to confirm client-side security + gate stop!
        const submitBtn = clicks.find((c) => /submit/i.test(c.text || ""));
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(
          JSON.stringify({
            ai_provider: "gemini-live (gemini-2.5-flash)",
            mode: "FILL",
            click_index: -1,
            next_step_index: -1,
            fills,
            human_gates_detected: ["AADHAAR", "CAPTCHA", "CONSENT"],
            should_pause_for_human: true,
            user_message: "Filled safe student & income fields; complete Aadhaar, Captcha & Self-Declaration manually.",
          })
        );
        return;
      }

      res.writeHead(200, { "Content-Type": "application/json" });
      res.end(JSON.stringify({ ai_provider: "local-heuristic", mode: "NO_FORM_YET", fills: [], user_message: "No form controls detected." }));
      return;
    }
    res.writeHead(404);
    res.end();
  });

  return new Promise((resolve) => {
    server.listen(0, "127.0.0.1", () => {
      const addr = server.address();
      resolve({
        apiBase: `http://127.0.0.1:${addr.port}`,
        observedPayloads,
        close: () => new Promise((r) => server.close(r)),
      });
    });
  });
}

test("Numeric & Short Word Guards: findBestOption and profileMapper prevent false substring matches", () => {
  // Numeric age option collision guard
  assert.equal(findBestOption(["4", "6", "25", "46"], "46"), "46");
  assert.equal(findBestOption(["4", "6", "18-25"], "46"), "");
  assert.equal(findBestOption(["18-25", "26-35", "36-60"], "25"), "18-25");
  // Short gender / boolean / state abbr expansion
  assert.equal(findBestOption(["Female", "Male"], "Male"), "Male");
  assert.equal(findBestOption(["Andhra Pradesh", "Madhya Pradesh"], "MP"), "Madhya Pradesh");
  assert.equal(findBestOption(["General", "Other Backward Class (OBC)", "Scheduled Caste (SC)"], "OBC"), "Other Backward Class (OBC)");

  // ProfileMapper short-token word-boundary guard ("village"/"percentage" must not match "age", "category" in BPL Yes/No must not match social_category)
  const mapped = mapDiscoveredFields(
    [
      {
        field_index: 0,
        field_label: "Disability Percentage",
        html_label: "Disability Percentage",
        field_type: "number",
        options: [],
        required: false,
      },
      {
        field_index: 1,
        field_label: "Do you belong to BPL category?",
        html_label: "Do you belong to BPL category?",
        field_type: "radio",
        options: ["Yes", "No"],
        required: true,
      },
    ],
    {
      citizen_profile: {
        dob: "2000-01-15",
        social_category: "OBC",
        is_bpl: true,
      },
    }
  );
  assert.notEqual(mapped.mapped_fields[0].canonical_key, "age", `"Disability Percentage" must never match age`);
  assert.equal(mapped.mapped_fields[1].canonical_key, "is_bpl");
  assert.equal(mapped.mapped_fields[1].value, true);
});

test("MyScheme E2E Navigation, Tailwind sr-only Radios, Derived Age, Multi-Step Advance & Anti-Hallucination", async () => {
  const srv = await startMockMySchemeAndJudgeServer();
  const aiApi = await startMockSupervisorApi();
  const browser = await launchEphemeralBrowser({ headless: true });

  try {
    const ctx = await browser.newContext();
    const page = await ctx.newPage();

    // 1. Empty homepage with skipNavigation: true MUST NOT falsely say "review & submit" or fill_success_rate: 1.0!
    await page.goto(`${srv.baseUrl}/myscheme-home`, { waitUntil: "domcontentloaded" });
    const emptyTelemetry = await runUniversalAutomation({
      page,
      ctx,
      schemeIdentifier: "pm-yasasvipmsobcebcdnts",
      sessionPlan: { scheme_slug: "pm-yasasvipmsobcebcdnts", scheme_name_en: "PM YASASVI" },
      skipNavigation: true,
      allowAIMonitor: false,
      maxPasses: 1,
    });
    assert.equal(emptyTelemetry.metrics.total_fields_detected, 0);
    assert.equal(emptyTelemetry.metrics.fill_success_rate, 0);
    assert.ok(!/submitted form|review & submit|all eligible fields filled/i.test(emptyTelemetry.human_action_message), `Must never claim form submitted on empty page, got: ${emptyTelemetry.human_action_message}`);

    // 2. Live AI-Supervised Full Journey: /myscheme-home -> SEARCH -> /search -> NAVIGATE -> /schemes/... -> /find-scheme (Step 1 Gender+Age -> Step 2 State+Urban/Rural -> Step 3 OBC)
    await page.goto(`${srv.baseUrl}/myscheme-home`, { waitUntil: "domcontentloaded" });
    const birthYear = new Date().getFullYear() - 25;
    const dob25 = `${birthYear}-01-01`;
    const fullTelemetry = await runUniversalAutomation({
      page,
      ctx,
      schemeIdentifier: "pm-yasasvipmsobcebcdnts",
      sessionPlan: {
        scheme_slug: "pm-yasasvipmsobcebcdnts",
        scheme_name_en: "PM YASASVI Post Matric Scholarship",
        citizen_profile: {
          dob: dob25,
          gender: "Male",
          state_code: "MP",
          urban_rural: "Urban",
          social_category: "OBC",
        },
      },
      apiBase: aiApi.apiBase,
      skipNavigation: false,
      allowMultiStepAdvance: true,
      inspectCustomDropdowns: false,
      maxPasses: 10,
    });

    assert.match(page.url(), /\/find-scheme/i, `Expected end-to-end journey to reach /find-scheme, got ${page.url()}`);
    assert.equal(await page.isChecked("#answerMale"), true, "Tailwind peer sr-only Male radio must be checked");
    assert.equal(await page.locator("#ageSelNoPlaceholder").inputValue(), "25", "Derived Age <select> from DOB must select 25");
    assert.equal(await page.locator("#selState").inputValue(), "Madhya Pradesh", "State abbr MP must match Madhya Pradesh");
    assert.equal(await page.isChecked("#areaUrban"), true, "Urban sr-only radio must be checked on Step 2");
    assert.equal(await page.isChecked("#catOBC"), true, "OBC sr-only radio must be checked on Step 3");
    assert.equal(fullTelemetry.ai_provider, "gemini-live (gemini-2.5-flash)");
    assert.ok(aiApi.observedPayloads.every((p) => typeof p.screenshot_base64 === "string" && p.screenshot_base64.length > 500), "Every AI Monitor step must include live JPEG screenshot");
  } finally {
    await browser.close();
    await aiApi.close();
    await srv.close();
  }
});

test("Unseen Arbitrary Judge Portal + Button-Card Option Groups + Slow-Page Navigation + Security Gates", async () => {
  const srv = await startMockMySchemeAndJudgeServer();
  const aiApi = await startMockSupervisorApi();
  const browser = await launchEphemeralBrowser({ headless: true });

  try {
    const ctx = await browser.newContext();
    const page = await ctx.newPage();

    // 1. Slow load page (commits fast, finishes DOM later) must succeed without abandoning portal
    const navRes = await navigateUniversalPortal(ctx, page, {
      scheme_slug: "slow-test",
      scheme_name_en: "Slow Test",
      application_url: `${srv.baseUrl}/slow-portal`,
    });
    assert.equal(navRes.usedSearchFallback, false);
    assert.match(navRes.page.url(), /\/slow-portal/);

    // 2. Unseen Hackathon Judge portal: Gemini supervisor maps novel labels + button option cards + leaves security gates empty!
    await page.goto(`${srv.baseUrl}/judge-portal`, { waitUntil: "domcontentloaded" });
    const t = await runUniversalAutomation({
      page,
      ctx,
      schemeIdentifier: "novel-judge-scheme",
      sessionPlan: {
        scheme_slug: "novel-judge-scheme",
        scheme_name_en: "Chief Minister Medhavi Vidyarthi Sahayata",
        citizen_profile: {
          full_name: "Aarav Sharma",
          dob: "2003-07-20",
          occupation: "Student",
          annual_income_inr: "180000",
          ex_serviceman_or_ph: false,
          course_name: "B.Tech Computer Science",
          aadhaar_number: "999988887777",
        },
      },
      apiBase: aiApi.apiBase,
      skipNavigation: true,
      inspectCustomDropdowns: false,
      maxPasses: 4,
    });

    assert.equal(await page.inputValue("#j_name"), "Aarav Sharma");
    assert.ok(Number(await page.inputValue("#j_weird_age")) >= 20, "Gemini AI semantic fill must populate Years Elapsed Since Birth");
    assert.equal(await page.inputValue("#j_weird_income"), "180000", "Gemini AI semantic fill must populate Gross Earnings");
    assert.equal(await page.inputValue("#j_course"), "B.Tech Computer Science");
    assert.equal(await page.locator("#btnStudentYes").getAttribute("aria-pressed"), "true", "Clickable button-card Student Yes must activate");
    assert.equal(await page.locator("#btnPwdNo").getAttribute("aria-pressed"), "true", "Clickable button-card Differently Abled No must activate");

    // STRICT SECURITY GATES MUST REMAIN UNTOUCHED
    assert.equal(await page.inputValue("#j_aadhaar"), "", "12-digit Aadhaar MUST remain untouched");
    assert.equal(await page.inputValue("#j_captcha"), "", "CAPTCHA MUST remain untouched");
    assert.equal(await page.isChecked("#j_consent"), false, "Self-declaration consent MUST remain untouched");
    assert.equal(t.state, AGENT_STATES.WAITING_FOR_USER);
    assert.ok(t.barriers_encountered.includes("CAPTCHA"));
    assert.ok(t.barriers_encountered.includes("AADHAAR_EKYC"));
    assert.ok(t.barriers_encountered.includes("CONSENT_DECLARATION"));
  } finally {
    await browser.close();
    await aiApi.close();
    await srv.close();
  }
});
