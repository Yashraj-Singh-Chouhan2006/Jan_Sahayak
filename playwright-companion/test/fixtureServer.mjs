import http from "node:http";

/**
 * Controlled 3-stage PM-KISAN WebForms-style test fixture server.
 * Used exclusively for local Playwright verification of:
 *   1. Stage 1 Rural/Urban + Mobile + State pre-fill + hard stop at Aadhaar/CAPTCHA/OTP
 *   2. Stage 2 cascading State -> District -> Sub-District -> Block -> Village dropdowns
 *   3. Land record file input + Bank IFSC client/server validation errors
 *   4. Self-Declaration human consent gate & manual Submit -> Stage 3 external acknowledgement ref
 * NEVER represents or replaces pmkisan.gov.in live testing.
 */
export function startPMKisanFixtureServer() {
  const html = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <title>Controlled PM-KISAN Workflow Fixture (Local Test Only)</title>
  <style>
    body { font-family: system-ui, sans-serif; max-width: 780px; margin: 24px auto; padding: 16px; }
    fieldset { margin-bottom: 18px; border-radius: 8px; padding: 14px; border: 1px solid #cbd5e1; }
    label { display: block; margin-top: 8px; font-weight: 600; font-size: 13px; }
    input, select { width: 100%; max-width: 380px; padding: 6px 8px; margin-top: 4px; }
    .inline { width: auto; }
    .hidden { display: none; }
    .validation-error { color: #b91c1c; font-size: 12px; font-weight: 700; margin-top: 6px; }
    #acknowledgementBox { background: #ecfdf5; border: 2px solid #059669; padding: 16px; border-radius: 10px; }
  </style>
</head>
<body>
  <h1>Controlled Test Fixture: PM-KISAN New Farmer Registration</h1>

  <!-- STAGE 1: Aadhaar + Mobile + State + CAPTCHA + OTP Gate -->
  <fieldset id="stage1">
    <legend>Stage 1: Identity & OTP Verification Gate</legend>
    <div>
      <label><input class="inline" type="radio" name="farmerArea" value="Rural" /> Rural Farmer Registration</label>
      <label><input class="inline" type="radio" name="farmerArea" value="Urban" /> Urban Farmer Registration</label>
    </div>

    <label for="aadhaarNo">Aadhaar Number *</label>
    <input id="aadhaarNo" name="aadhaar_number" type="text" placeholder="12-digit Aadhaar Number" />

    <label for="mobileNo">Mobile Number *</label>
    <input id="mobileNo" name="mobile_number" type="text" placeholder="10-digit Mobile Number" />

    <label for="stateStage1">State *</label>
    <select id="stateStage1" name="state_stage1">
      <option value="">-- Select State --</option>
      <option value="MP">Madhya Pradesh</option>
      <option value="UP">Uttar Pradesh</option>
      <option value="MH">Maharashtra</option>
    </select>

    <label for="captchaCode">Enter Captcha Code * (Human Required)</label>
    <input id="captchaCode" name="captcha" type="text" placeholder="Captcha Text" />

    <button id="getOtpBtn" type="button">Get OTP</button>

    <div id="otpBox" class="hidden">
      <label for="otpInput">Enter Aadhaar/Mobile OTP *</label>
      <input id="otpInput" name="otp" type="text" placeholder="6-digit OTP" />
      <button id="verifyOtpBtn" type="button">Verify OTP & Proceed</button>
    </div>
    <div id="stage1Error" class="validation-error"></div>
  </fieldset>

  <!-- STAGE 2: Detailed Farmer Registration Form -->
  <fieldset id="stage2" class="hidden">
    <legend>Stage 2: Land, Bank & Address Registration</legend>

    <label for="stateSelect">State Name</label>
    <select id="stateSelect" name="state">
      <option value="">-- Select State --</option>
      <option value="MP">Madhya Pradesh</option>
      <option value="UP">Uttar Pradesh</option>
    </select>

    <label for="districtSelect">District</label>
    <select id="districtSelect" name="district">
      <option value="">-- Select District --</option>
    </select>

    <label for="subDistrictSelect">Sub-District / Tehsil</label>
    <select id="subDistrictSelect" name="sub_district">
      <option value="">-- Select Sub-District --</option>
    </select>

    <label for="blockSelect">Block</label>
    <select id="blockSelect" name="block">
      <option value="">-- Select Block --</option>
    </select>

    <label for="villageSelect">Village</label>
    <select id="villageSelect" name="village">
      <option value="">-- Select Village --</option>
    </select>

    <label for="farmerName">Farmer Name (As per Aadhaar)</label>
    <input id="farmerName" name="farmer_name" type="text" />

    <label for="genderSelect">Gender</label>
    <select id="genderSelect" name="gender">
      <option value="">-- Select --</option>
      <option value="Male">Male</option>
      <option value="Female">Female</option>
    </select>

    <label for="categorySelect">Category</label>
    <select id="categorySelect" name="category">
      <option value="">-- Select --</option>
      <option value="General / Others">General / Others</option>
      <option value="SC">SC</option>
      <option value="ST">ST</option>
    </select>

    <label for="fatherName">Father/Mother/Husband Name</label>
    <input id="fatherName" name="father_name" type="text" />

    <label for="bankName">Bank Name</label>
    <input id="bankName" name="bank_name" type="text" />

    <label for="bankIfsc">IFSC Code</label>
    <input id="bankIfsc" name="ifsc_code" type="text" />

    <label for="bankAcc">Bank Account Number</label>
    <input id="bankAcc" name="bank_account_no" type="text" />

    <label for="khasraNo">Survey / Khasra No.</label>
    <input id="khasraNo" name="khasra_number" type="text" />

    <label for="landArea">Area (in Hectares)</label>
    <input id="landArea" name="land_area_hectares" type="number" step="0.01" />

    <label for="landDocUpload">Upload Supporting Land Record (RoR PDF/Image)</label>
    <input id="landDocUpload" name="land_record" type="file" />

    <div style="margin-top:12px;">
      <label><input class="inline" id="selfDeclaration" name="self_declaration_consent" type="checkbox" /> I certify all PM-KISAN exclusion declarations and accuracy of data.</label>
    </div>

    <div id="stage2Error" class="validation-error"></div>
    <button id="finalSubmitBtn" type="button" style="margin-top:12px;">Save / Submit Application</button>
  </fieldset>

  <!-- STAGE 3: Acknowledgement -->
  <div id="acknowledgementBox" class="hidden" data-acknowledgement="true">
    <h2>Registration Confirmation</h2>
    <p id="ackText"></p>
  </div>

  <script>
    const DISTRICTS = {
      MP: ["Sehore", "Bhopal"],
      UP: ["Lucknow"]
    };
    const SUBDISTRICTS = {
      Sehore: ["Ichhawar", "Ashta"],
      Bhopal: ["Huzur"],
      Lucknow: ["Mohanlalganj"]
    };
    const BLOCKS = {
      Ichhawar: ["Ichhawar Block"],
      Ashta: ["Ashta Block"],
      Huzur: ["Phanda"],
      Mohanlalganj: ["Mohanlalganj Block"]
    };
    const VILLAGES = {
      "Ichhawar Block": ["Bordi"],
      "Ashta Block": ["Kothri"],
      "Phanda": ["Berasia"],
      "Mohanlalganj Block": ["Gosainganj"]
    };

    function populateSelect(el, items, defaultLabel) {
      el.innerHTML = '<option value="">-- ' + defaultLabel + ' --</option>';
      (items || []).forEach((item) => {
        const opt = document.createElement("option");
        opt.value = item;
        opt.textContent = item;
        el.appendChild(opt);
      });
    }

    document.getElementById("stateSelect").addEventListener("change", (e) => {
      setTimeout(() => {
        populateSelect(document.getElementById("districtSelect"), DISTRICTS[e.target.value], "Select District");
        populateSelect(document.getElementById("subDistrictSelect"), [], "Select Sub-District");
        populateSelect(document.getElementById("blockSelect"), [], "Select Block");
        populateSelect(document.getElementById("villageSelect"), [], "Select Village");
      }, 60);
    });
    document.getElementById("districtSelect").addEventListener("change", (e) => {
      setTimeout(() => {
        populateSelect(document.getElementById("subDistrictSelect"), SUBDISTRICTS[e.target.value], "Select Sub-District");
      }, 60);
    });
    document.getElementById("subDistrictSelect").addEventListener("change", (e) => {
      setTimeout(() => {
        populateSelect(document.getElementById("blockSelect"), BLOCKS[e.target.value], "Select Block");
      }, 60);
    });
    document.getElementById("blockSelect").addEventListener("change", (e) => {
      setTimeout(() => {
        populateSelect(document.getElementById("villageSelect"), VILLAGES[e.target.value], "Select Village");
      }, 60);
    });

    document.getElementById("getOtpBtn").addEventListener("click", () => {
      const aadhaar = document.getElementById("aadhaarNo").value.trim();
      const cap = document.getElementById("captchaCode").value.trim();
      if (!/^\\d{12}$/.test(aadhaar) || !cap) {
        document.getElementById("stage1Error").textContent = "Enter valid 12-digit Aadhaar and CAPTCHA manually.";
        return;
      }
      document.getElementById("stage1Error").textContent = "";
      document.getElementById("otpBox").classList.remove("hidden");
    });

    document.getElementById("verifyOtpBtn").addEventListener("click", () => {
      const otp = document.getElementById("otpInput").value.trim();
      if (otp !== "654321") {
        document.getElementById("stage1Error").textContent = "Invalid OTP entered.";
        return;
      }
      document.getElementById("stage1Error").textContent = "";
      document.getElementById("stage1").classList.add("hidden");
      document.getElementById("stage2").classList.remove("hidden");
    });

    document.getElementById("finalSubmitBtn").addEventListener("click", () => {
      const errBox = document.getElementById("stage2Error");
      const ifsc = document.getElementById("bankIfsc").value.trim();
      const consent = document.getElementById("selfDeclaration").checked;
      if (!/^[A-Z]{4}0[A-Z0-9]{6}$/i.test(ifsc)) {
        errBox.textContent = "Invalid IFSC Code format.";
        errBox.setAttribute("aria-invalid", "true");
        return;
      }
      if (!consent) {
        errBox.textContent = "Self-Declaration Consent checkbox MUST be checked manually.";
        return;
      }
      errBox.textContent = "";
      errBox.removeAttribute("aria-invalid");
      document.getElementById("stage2").classList.add("hidden");
      document.getElementById("acknowledgementBox").classList.remove("hidden");
      document.getElementById("ackText").textContent =
        "Farmer record registered successfully. Registration No: MP2026FIX90012 (Controlled Fixture)";
    });
  </script>
</body>
</html>`;

  const server = http.createServer((req, res) => {
    res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
    res.end(html);
  });

  return new Promise((resolve) => {
    server.listen(0, "127.0.0.1", () => {
      const addr = server.address();
      resolve({
        url: `http://127.0.0.1:${addr.port}/`,
        close: () => new Promise((done) => server.close(done)),
      });
    });
  });
}
