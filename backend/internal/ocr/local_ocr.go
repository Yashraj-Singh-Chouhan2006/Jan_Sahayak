package ocr

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	panRegex        = regexp.MustCompile(`\b([A-Z]{5}[0-9]{4}[A-Z])\b`)
	ifscAnyRegex    = regexp.MustCompile(`\b([A-Z]{4}0[A-Z0-9]{6})\b`)
	dobRegex        = regexp.MustCompile(`\b(\d{4}-\d{2}-\d{2}|\d{2}[/-]\d{2}[/-]\d{4})\b`)
	accountRegex    = regexp.MustCompile(`(?i)(?:a/c|acct|account|khata)\s*(?:no|number|#|:)?\s*[:\-]?\s*(\d{9,18})`)
	samagraRegex    = regexp.MustCompile(`(?i)(?:samagra|family\s*id|sssm)\s*(?:id|no|number)?\s*[:\-]?\s*(\d{8,10})`)
	rationRegex     = regexp.MustCompile(`(?i)(?:ration|bpl|aay|phh)\s*(?:card|no|id)?\s*[:\-]?\s*([A-Z0-9\-]{6,20})`)
	khasraRegex     = regexp.MustCompile(`(?i)(?:khasra|survey|plot)\s*(?:no|number)?\s*[:\-]?\s*([0-9]+(?:/[0-9]+)?)`)
	incomeRegex     = regexp.MustCompile(`(?i)(?:annual\s*income|income|aay)\s*[:\-]?\s*(?:rs\.?|inr|₹)?\s*([0-9,]{4,9})`)
	nameRegex       = regexp.MustCompile(`(?im)^(?:name|full\s*name|applicant\s*name|holder\s*name)\s*[:\-]\s*([A-Za-z .]{3,50})$`)
	bankNameRegex   = regexp.MustCompile(`(?im)^(?:bank\s*name|bank)\s*[:\-]\s*([A-Za-z0-9 &.,-]{3,60})$`)
	pdfLiteralRegex = regexp.MustCompile(`\(([^()\\]{2,120})\)`)
)

// ExtractTextLocal extracts real text from text files, PDF text streams, and
// (on Windows) images via Windows.Media.Ocr.OcrEngine when Gemini API is offline.
func ExtractTextLocal(ctx context.Context, filename, mimeType string, data []byte) string {
	lowName := strings.ToLower(filename)
	lowMime := strings.ToLower(mimeType)

	if strings.HasPrefix(lowMime, "text/") || strings.HasSuffix(lowName, ".txt") || strings.HasSuffix(lowName, ".md") || strings.HasSuffix(lowName, ".json") {
		if utf8.Valid(data) {
			return string(data)
		}
	}

	if strings.Contains(lowMime, "pdf") || strings.HasSuffix(lowName, ".pdf") {
		if txt := extractPDFTextStrings(data); txt != "" {
			return txt
		}
	}

	if runtime.GOOS == "windows" && (strings.HasPrefix(lowMime, "image/") || hasImageExt(lowName)) {
		if txt := runWindowsMediaOCR(ctx, filename, data); txt != "" {
			return txt
		}
	}

	return ""
}

// ParseOCRTextFields extracts structured Indian document fields from OCR text
// and masks any 12-digit Aadhaar numbers immediately.
func ParseOCRTextFields(rawText, filename, docTypeHint string) (detectedType string, fields map[string]any, conf map[string]float64) {
	fields = map[string]any{}
	conf = map[string]float64{}

	cleanText := MaskAadhaarString(rawText)
	lowAll := strings.ToLower(filename + "\n" + docTypeHint + "\n" + cleanText)

	hintAliases := map[string]string{
		"caste": "caste_certificate", "income": "income_certificate", "ration": "ration_card",
		"samagra": "samagra_id", "passbook": "bank_passbook", "land": "land_record",
		"domicile": "domicile_certificate", "marksheet10": "marksheet_10",
		"marksheet12": "marksheet_12", "birth": "birth_certificate",
	}
	detectedType = strings.TrimSpace(strings.ToLower(docTypeHint))
	if mapped, ok := hintAliases[detectedType]; ok {
		detectedType = mapped
	}
	if detectedType == "" || detectedType == "auto" {
		switch {
		case strings.Contains(lowAll, "samagra") || strings.Contains(lowAll, "sssm"):
			detectedType = "samagra_id"
		case strings.Contains(lowAll, "caste") || strings.Contains(lowAll, "jati") || strings.Contains(lowAll, "obc") || strings.Contains(lowAll, "scheduled"):
			detectedType = "caste_certificate"
		case strings.Contains(lowAll, "ration") || strings.Contains(lowAll, "antyodaya") || strings.Contains(lowAll, "phh"):
			detectedType = "ration_card"
		case strings.Contains(lowAll, "aadhaar") || strings.Contains(lowAll, "adhar") || strings.Contains(lowAll, "uidai"):
			detectedType = "aadhaar"
		case strings.Contains(lowAll, "passbook") || strings.Contains(lowAll, "ifsc") || strings.Contains(lowAll, "bank"):
			detectedType = "bank_passbook"
		case strings.Contains(lowAll, "income") || strings.Contains(lowAll, "tahsildar") || strings.Contains(lowAll, "aay"):
			detectedType = "income_certificate"
		case strings.Contains(lowAll, "khatauni") || strings.Contains(lowAll, "khasra") || strings.Contains(lowAll, "7-12") || strings.Contains(lowAll, "land"):
			detectedType = "land_record"
		case strings.Contains(lowAll, "income tax department") || strings.Contains(lowAll, "permanent account") || panRegex.MatchString(strings.ToUpper(cleanText)):
			detectedType = "pan"
		case strings.Contains(lowAll, "domicile") || strings.Contains(lowAll, "niwas"):
			detectedType = "domicile_certificate"
		case strings.Contains(lowAll, "12th") || strings.Contains(lowAll, "class xii") || strings.Contains(lowAll, "senior secondary"):
			detectedType = "marksheet_12"
		case strings.Contains(lowAll, "10th") || strings.Contains(lowAll, "class x") || strings.Contains(lowAll, "high school") || strings.Contains(lowAll, "marksheet"):
			detectedType = "marksheet_10"
		case strings.Contains(lowAll, "birth certificate") || strings.Contains(lowAll, "janam"):
			detectedType = "birth_certificate"
		default:
			detectedType = "other"
		}
	}

	if m := nameRegex.FindStringSubmatch(cleanText); len(m) == 2 {
		fields["full_name"] = strings.TrimSpace(m[1])
		conf["full_name"] = 0.94
	}
	if m := aadhaar12DigitRegex.FindStringSubmatch(rawText); len(m) == 4 {
		fields["masked_id_number"] = "XXXX-XXXX-" + m[3]
		conf["masked_id_number"] = 0.97
	}
	if m := panRegex.FindStringSubmatch(strings.ToUpper(cleanText)); len(m) == 2 {
		fields["pan_number"] = m[1]
		conf["pan_number"] = 0.96
	}
	if m := bankNameRegex.FindStringSubmatch(cleanText); len(m) == 2 {
		fields["bank_name"] = strings.TrimSpace(m[1])
		conf["bank_name"] = 0.92
	}
	if m := ifscAnyRegex.FindStringSubmatch(strings.ToUpper(cleanText)); len(m) == 2 {
		ifsc := m[1]
		fields["ifsc_code"] = ifsc
		conf["ifsc_code"] = 0.96
		if _, hasBank := fields["bank_name"]; !hasBank {
			if bank := inferBankFromIFSCOrText(ifsc, lowAll); bank != "" {
				fields["bank_name"] = bank
				conf["bank_name"] = 0.93
			}
		}
	} else if detectedType == "bank_passbook" {
		if _, hasBank := fields["bank_name"]; !hasBank {
			if bank := inferBankFromIFSCOrText("", lowAll); bank != "" {
				fields["bank_name"] = bank
				conf["bank_name"] = 0.90
			}
		}
	}
	if m := accountRegex.FindStringSubmatch(cleanText); len(m) == 2 {
		fields["account_number"] = m[1]
		conf["account_number"] = 0.92
	}
	if m := samagraRegex.FindStringSubmatch(cleanText); len(m) == 2 {
		fields["samagra_id"] = m[1]
		conf["samagra_id"] = 0.94
	}
	if m := rationRegex.FindStringSubmatch(cleanText); len(m) == 2 {
		fields["ration_card_number"] = strings.ToUpper(m[1])
		conf["ration_card_number"] = 0.92
	}
	if m := khasraRegex.FindStringSubmatch(cleanText); len(m) == 2 {
		fields["khasra_number"] = m[1]
		conf["khasra_number"] = 0.91
	}
	if m := incomeRegex.FindStringSubmatch(cleanText); len(m) == 2 {
		numStr := strings.ReplaceAll(m[1], ",", "")
		if n, err := strconv.Atoi(numStr); err == nil {
			fields["annual_income_inr"] = n
			conf["annual_income_inr"] = 0.92
		}
	}
	if m := dobRegex.FindStringSubmatch(cleanText); len(m) == 2 {
		fields["dob"] = normalizeDate(m[1])
		conf["dob"] = 0.90
	}
	for _, cat := range []string{"OBC", "SC", "ST", "General", "EWS"} {
		if regexp.MustCompile(`\b` + cat + `\b`).MatchString(strings.ToUpper(cleanText)) {
			fields["caste_category"] = cat
			conf["caste_category"] = 0.93
			break
		}
	}
	if strings.Contains(lowAll, "female") || strings.Contains(lowAll, "mahila") {
		fields["gender"] = "Female"
		conf["gender"] = 0.90
	} else if strings.Contains(lowAll, "male") {
		fields["gender"] = "Male"
		conf["gender"] = 0.90
	}

	if detectedType == "marksheet_10" || detectedType == "marksheet_12" {
		pctRe := regexp.MustCompile(`(?i)(\d{2,3}(?:\.\d{1,2})?)\s*%`)
		if m := pctRe.FindStringSubmatch(cleanText); len(m) == 2 {
			if detectedType == "marksheet_10" {
				fields["marks_10_pct"] = m[1]
				conf["marks_10_pct"] = 0.91
			} else {
				fields["marks_12_pct"] = m[1]
				conf["marks_12_pct"] = 0.91
			}
		}
	}

	preview := strings.TrimSpace(cleanText)
	if len(preview) > 280 {
		preview = preview[:280] + "..."
	}
	if preview != "" {
		fields["ocr_raw_text_preview"] = preview
	}

	return detectedType, fields, conf
}

func extractPDFTextStrings(data []byte) string {
	// Extract readable ASCII PDF text objects without external C dependencies.
	matches := pdfLiteralRegex.FindAllSubmatch(data, -1)
	if len(matches) == 0 {
		return ""
	}
	var parts []string
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		txt := strings.TrimSpace(string(m[1]))
		if len(txt) >= 2 && isPrintableASCII(txt) {
			parts = append(parts, txt)
		}
	}
	return strings.Join(parts, " ")
}

func runWindowsMediaOCR(ctx context.Context, filename string, data []byte) string {
	ext := filepath.Ext(filename)
	if ext == "" {
		ext = ".png"
	}
	tmpFile, err := os.CreateTemp("", "jansahayak-ocr-*"+ext)
	if err != nil {
		return ""
	}
	tmpPath := tmpFile.Name()
	_, writeErr := tmpFile.Write(data)
	_ = tmpFile.Close()
	defer os.Remove(tmpPath)
	if writeErr != nil {
		return ""
	}

	ocrCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	// PowerShell WinRT bridge invoking Windows.Media.Ocr.OcrEngine directly on the image file.
	escapedPath := strings.ReplaceAll(tmpPath, `'`, `''`)
	psScript := fmt.Sprintf(`
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$null = [Windows.Storage.StorageFile, Windows.Storage, ContentType=WindowsRuntime]
$null = [Windows.Graphics.Imaging.BitmapDecoder, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
$null = [Windows.Media.Ocr.OcrEngine, Windows.Foundation, ContentType=WindowsRuntime]
$asTaskGeneric = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation`+"`"+`1' })[0]
function Await($WinRtTask, $ResultType) {
    $asTask = $asTaskGeneric.MakeGenericMethod($ResultType)
    $netTask = $asTask.Invoke($null, @($WinRtTask))
    $netTask.Wait(-1) | Out-Null
    $netTask.Result
}
$file = Await ([Windows.Storage.StorageFile]::GetFileFromPathAsync('%s')) ([Windows.Storage.StorageFile])
$stream = Await ($file.OpenAsync([Windows.Storage.FileAccessMode]::Read)) ([Windows.Storage.Streams.IRandomAccessStream])
$decoder = Await ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($stream)) ([Windows.Graphics.Imaging.BitmapDecoder])
$bitmap = Await ($decoder.GetSoftwareBitmapAsync()) ([Windows.Graphics.Imaging.SoftwareBitmap])
$engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromUserProfileLanguages()
if ($null -eq $engine) { $engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromLanguage([Windows.Globalization.Language]::new('en-US')) }
$res = Await ($engine.RecognizeAsync($bitmap)) ([Windows.Media.Ocr.OcrResult])
Write-Output $res.Text
`, escapedPath)

	cmd := exec.CommandContext(ocrCtx, "powershell", "-NoProfile", "-NonInteractive", "-Command", psScript)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return ""
	}
	return strings.TrimSpace(out.String())
}

func hasImageExt(name string) bool {
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".bmp", ".tif", ".tiff"} {
		if strings.HasSuffix(name, ext) {
			return true
		}
	}
	return false
}

func isPrintableASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 32 || s[i] > 126 {
			return false
		}
	}
	return true
}

func normalizeDate(raw string) string {
	if strings.Contains(raw, "-") && len(raw) == 10 && raw[4] == '-' {
		return raw
	}
	sep := "/"
	if strings.Contains(raw, "-") {
		sep = "-"
	}
	parts := strings.Split(raw, sep)
	if len(parts) == 3 && len(parts[2]) == 4 {
		return fmt.Sprintf("%s-%s-%s", parts[2], parts[1], parts[0])
	}
	return raw
}

func inferBankFromIFSCOrText(ifsc, lowAll string) string {
	if len(ifsc) >= 4 {
		ifscBanks := map[string]string{
			"SBIN": "State Bank of India",
			"PUNB": "Punjab National Bank",
			"HDFC": "HDFC Bank",
			"ICIC": "ICICI Bank",
			"BARB": "Bank of Baroda",
			"CNRB": "Canara Bank",
			"UBIN": "Union Bank of India",
			"BKID": "Bank of India",
			"MAHB": "Bank of Maharashtra",
			"IDIB": "Indian Bank",
		}
		if b, ok := ifscBanks[ifsc[:4]]; ok {
			return b
		}
	}
	switch {
	case strings.Contains(lowAll, "state bank of india") || strings.Contains(lowAll, "sbi"):
		return "State Bank of India"
	case strings.Contains(lowAll, "punjab national"):
		return "Punjab National Bank"
	case strings.Contains(lowAll, "bank of baroda"):
		return "Bank of Baroda"
	case strings.Contains(lowAll, "hdfc"):
		return "HDFC Bank"
	case strings.Contains(lowAll, "icici"):
		return "ICICI Bank"
	default:
		return ""
	}
}
