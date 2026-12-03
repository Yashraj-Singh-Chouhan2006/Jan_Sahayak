package handler

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/middleware"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	otpTTLSeconds         = 300
	maxOTPVerifyTries     = 5
	maxOTPSendPerPhone5M  = 5
	maxOTPSendPerIP5M     = 15
	otpRateWindow         = 5 * time.Minute
	maxOTPChallenges      = 10000
	sessionTTLSeconds     = 86400 // 24 hours
	firebaseCertsURL      = "https://www.googleapis.com/robot/v1/metadata/x509/securetoken@system.gserviceaccount.com"
)

var nonDigitRe = regexp.MustCompile(`\D+`)

type otpChallenge struct {
	Phone     string
	Role      string
	OTPHash   []byte
	ExpiresAt time.Time
	Attempts  int
}

// AuthHandler serves OTP authentication, optional Firebase Phone Auth token exchange,
// and authenticated session inspection (/api/v1/auth/*).
type AuthHandler struct {
	Store              store.Store
	JWTSecret          string
	CSCOperatorPhones  map[string]bool
	DemoMode           bool
	Env                string
	FirebaseProjectID  string
	FirebaseWebAPIKey  string
	FirebaseAuthDomain string
	FirebaseAppID      string

	mu         sync.Mutex
	challenges map[string]otpChallenge
	sendHits   map[string][]time.Time

	fbMu          sync.RWMutex
	fbCerts       map[string]any
	fbCertsExpiry time.Time
}

// NewAuthHandler constructs an initialized AuthHandler.
func NewAuthHandler(deps Dependencies) *AuthHandler {
	secret := strings.TrimSpace(deps.OTPJWTSecret)
	if secret == "" {
		secret = strings.TrimSpace(deps.JWTSecret)
	}
	if secret == "" && deps.DemoMode {
		secret = ephemeralRouterSecret()
	}
	opAllow := make(map[string]bool, len(deps.CSCOperatorPhones))
	for _, raw := range deps.CSCOperatorPhones {
		if norm, err := normalizeIndianPhone(raw); err == nil {
			opAllow[norm] = true
		} else if trimmed := strings.TrimSpace(raw); trimmed != "" {
			opAllow[trimmed] = true
		}
	}
	return &AuthHandler{
		Store:              deps.Store,
		JWTSecret:          secret,
		CSCOperatorPhones:  opAllow,
		DemoMode:           deps.DemoMode,
		Env:                deps.Env,
		FirebaseProjectID:  deps.FirebaseProjectID,
		FirebaseWebAPIKey:  deps.FirebaseWebAPIKey,
		FirebaseAuthDomain: deps.FirebaseAuthDomain,
		FirebaseAppID:      deps.FirebaseAppID,
		challenges:         make(map[string]otpChallenge),
		sendHits:           make(map[string][]time.Time),
	}
}

// GetConfig handles GET /api/v1/auth/config so the frontend knows whether Firebase
// Phone Auth is enabled or to use JanSahayak Backend OTP.
func (h *AuthHandler) GetConfig(w http.ResponseWriter, r *http.Request) {
	fbEnabled := h.FirebaseProjectID != "" && h.FirebaseWebAPIKey != ""
	modes := []string{"backend_otp"}
	if fbEnabled {
		modes = append([]string{"firebase_phone"}, modes...)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"auth_modes": modes,
		"otp_length": 6,
		"demo_mode":  h.DemoMode,
		"firebase": map[string]any{
			"enabled":    fbEnabled,
			"apiKey":     h.FirebaseWebAPIKey,
			"authDomain": h.FirebaseAuthDomain,
			"projectId":  h.FirebaseProjectID,
			"appId":      h.FirebaseAppID,
		},
		"demo_accounts": []map[string]string{
			{
				"label": "Demo Citizen (Ramesh Patel)",
				"phone": "9826012345",
				"role":  "citizen",
			},
			{
				"label": "Demo CSC Operator (Vikram)",
				"phone": "9999999999",
				"role":  "csc_operator",
			},
		},
	})
}

type sendOTPReq struct {
	Phone string `json:"phone"`
	Role  string `json:"role"`
}

// SendOTP handles POST /api/v1/auth/otp/send.
func (h *AuthHandler) SendOTP(w http.ResponseWriter, r *http.Request) {
	var req sendOTPReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload", err.Error())
		return
	}

	phone, err := normalizeIndianPhone(req.Phone)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PHONE", err.Error(), "")
		return
	}
	role, roleErr := h.validateRequestedLoginRole(req.Role, phone)
	if roleErr != nil {
		writeError(w, http.StatusForbidden, "ROLE_NOT_ALLOWED", roleErr.Error(), "")
		return
	}

	otpCode, err := generate6DigitOTP()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "OTP_GEN_FAILED", "Could not generate OTP", err.Error())
		return
	}

	challengeID := uuid.NewString()
	now := time.Now().UTC()
	hash := sha256.Sum256([]byte(challengeID + ":" + phone + ":" + otpCode))

	clientIP := clientIPKey(r)
	h.mu.Lock()
	if retrySec := h.checkOTPRateLimitLocked("phone:"+phone, maxOTPSendPerPhone5M, now); retrySec > 0 {
		h.mu.Unlock()
		w.Header().Set("Retry-After", strconv.Itoa(retrySec))
		writeError(w, http.StatusTooManyRequests, "OTP_RATE_LIMITED", "Too many OTP requests for this mobile number. Please wait before trying again.", "")
		return
	}
	if clientIP != "" {
		if retrySec := h.checkOTPRateLimitLocked("ip:"+clientIP, maxOTPSendPerIP5M, now); retrySec > 0 {
			h.mu.Unlock()
			w.Header().Set("Retry-After", strconv.Itoa(retrySec))
			writeError(w, http.StatusTooManyRequests, "OTP_RATE_LIMITED", "Too many OTP requests from this network address. Please wait before trying again.", "")
			return
		}
	}
	for id, ch := range h.challenges {
		if now.After(ch.ExpiresAt) {
			delete(h.challenges, id)
		}
	}
	if len(h.challenges) >= maxOTPChallenges {
		h.mu.Unlock()
		writeError(w, http.StatusServiceUnavailable, "OTP_CAPACITY_EXCEEDED", "Temporary OTP verification capacity reached. Please retry shortly.", "")
		return
	}
	h.recordOTPHitLocked("phone:"+phone, now)
	if clientIP != "" {
		h.recordOTPHitLocked("ip:"+clientIP, now)
	}
	h.challenges[challengeID] = otpChallenge{
		Phone:     phone,
		Role:      role,
		OTPHash:   hash[:],
		ExpiresAt: now.Add(otpTTLSeconds * time.Second),
	}
	h.mu.Unlock()

	deliveryChannel := "dev_sandbox"
	resp := map[string]any{
		"challenge_id":       challengeID,
		"phone":              phone,
		"role":               role,
		"otp_length":         6,
		"expires_in_seconds": otpTTLSeconds,
		"delivery_channel":   deliveryChannel,
	}

	if h.DemoMode && h.Env != "production" {
		// Never log raw OTP codes or complete mobile numbers in server logs.
		log.Printf("[AUTH] OTP issued challenge=%s phone=%s role=%s channel=%s", challengeID, maskPhone(phone), role, deliveryChannel)
		resp["dev_otp"] = otpCode
	}

	writeJSON(w, http.StatusOK, resp)
}

type verifyOTPReq struct {
	ChallengeID string `json:"challenge_id"`
	Phone       string `json:"phone"`
	OTP         string `json:"otp"`
	Role        string `json:"role"`
	FullName    string `json:"full_name"`
}

// VerifyOTP handles POST /api/v1/auth/otp/verify and returns a signed Bearer JWT + citizen profile.
func (h *AuthHandler) VerifyOTP(w http.ResponseWriter, r *http.Request) {
	var req verifyOTPReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload", err.Error())
		return
	}

	phone, err := normalizeIndianPhone(req.Phone)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PHONE", err.Error(), "")
		return
	}
	otp := strings.TrimSpace(req.OTP)
	if len(otp) < 4 || strings.TrimSpace(req.ChallengeID) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_OTP", "challenge_id and 6-digit otp are required", "")
		return
	}

	now := time.Now().UTC()
	h.mu.Lock()
	ch, exists := h.challenges[req.ChallengeID]
	if !exists {
		h.mu.Unlock()
		writeError(w, http.StatusUnauthorized, "OTP_EXPIRED_OR_INVALID", "OTP challenge not found or already used. Request a new OTP.", "")
		return
	}
	if now.After(ch.ExpiresAt) {
		delete(h.challenges, req.ChallengeID)
		h.mu.Unlock()
		writeError(w, http.StatusUnauthorized, "OTP_EXPIRED", "OTP has expired. Please request a new OTP.", "")
		return
	}
	if ch.Phone != phone {
		h.mu.Unlock()
		writeError(w, http.StatusUnauthorized, "PHONE_MISMATCH", "Mobile number does not match the OTP challenge.", "")
		return
	}
	if ch.Attempts >= maxOTPVerifyTries {
		delete(h.challenges, req.ChallengeID)
		h.mu.Unlock()
		writeError(w, http.StatusTooManyRequests, "OTP_MAX_ATTEMPTS", "Too many incorrect attempts. Please request a new OTP.", "")
		return
	}

	candidateHash := sha256.Sum256([]byte(req.ChallengeID + ":" + phone + ":" + otp))
	if subtle.ConstantTimeCompare(ch.OTPHash, candidateHash[:]) != 1 {
		ch.Attempts++
		h.challenges[req.ChallengeID] = ch
		remaining := maxOTPVerifyTries - ch.Attempts
		h.mu.Unlock()
		writeError(w, http.StatusUnauthorized, "INVALID_OTP", fmt.Sprintf("Incorrect OTP (%d attempts remaining)", remaining), "")
		return
	}
	role := ch.Role
	delete(h.challenges, req.ChallengeID)
	h.mu.Unlock()

	if rawRole := strings.TrimSpace(strings.ToLower(req.Role)); rawRole != "" {
		if rawRole == "admin" {
			writeError(w, http.StatusForbidden, "ROLE_NOT_ALLOWED", "Admin login is never self-assigned via OTP", "")
			return
		}
		if normalizeLoginRole(rawRole) != role {
			writeError(w, http.StatusForbidden, "ROLE_MISMATCH", "Requested role does not match the OTP challenge role", "")
			return
		}
	}

	h.issueAuthSessionResponse(w, r, phone, role, strings.TrimSpace(req.FullName), "jansahayak_otp")
}

type firebaseLoginReq struct {
	IDToken  string `json:"id_token"`
	Role     string `json:"role"`
	FullName string `json:"full_name"`
}

// VerifyFirebase handles POST /api/v1/auth/firebase to verify a Firebase Phone Auth RS256 ID token
// against Google's official public x509 certificates and exchange it for a JanSahayak session JWT.
func (h *AuthHandler) VerifyFirebase(w http.ResponseWriter, r *http.Request) {
	if h.FirebaseProjectID == "" {
		writeError(w, http.StatusNotImplemented, "FIREBASE_NOT_CONFIGURED", "FIREBASE_PROJECT_ID is not configured on backend; use /api/v1/auth/otp/send", "")
		return
	}

	var req firebaseLoginReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload", err.Error())
		return
	}
	if strings.TrimSpace(req.IDToken) == "" {
		writeError(w, http.StatusBadRequest, "TOKEN_REQUIRED", "Firebase id_token is required", "")
		return
	}

	phoneRaw, err := h.verifyFirebaseIDToken(r.Context(), strings.TrimSpace(req.IDToken))
	if err != nil {
		writeError(w, http.StatusUnauthorized, "INVALID_FIREBASE_TOKEN", "Could not verify Firebase ID token", err.Error())
		return
	}
	phone, err := normalizeIndianPhone(phoneRaw)
	if err != nil {
		phone = phoneRaw
	}

	fbRole, roleErr := h.validateRequestedLoginRole(req.Role, phone)
	if roleErr != nil {
		writeError(w, http.StatusForbidden, "ROLE_NOT_ALLOWED", roleErr.Error(), "")
		return
	}
	h.issueAuthSessionResponse(w, r, phone, fbRole, strings.TrimSpace(req.FullName), "firebase_phone")
}

// Me handles GET /api/v1/auth/me (authenticated) and returns active user claims + citizens.
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}

	citizens, err := h.Store.ListCitizens(r.Context(), claims)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	if citizens == nil {
		citizens = []models.CitizenSummary{}
	}

	var primary *models.CitizenSummary
	if len(citizens) > 0 {
		for i := range citizens {
			if claims.Phone != "" && citizens[i].Phone == claims.Phone {
				cp := citizens[i]
				primary = &cp
				break
			}
		}
		if primary == nil {
			cp := citizens[0]
			primary = &cp
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"user":     claims,
		"citizen":  primary,
		"citizens": citizens,
	})
}

// Logout handles POST /api/v1/auth/logout.
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"logged_out": true})
}

func (h *AuthHandler) issueAuthSessionResponse(w http.ResponseWriter, r *http.Request, phone, role, fullName, provider string) {
	if h.JWTSecret == "" {
		writeError(w, http.StatusInternalServerError, "JWT_SECRET_MISSING", "Server signing secret is not configured", "")
		return
	}

	userClaims, primary, citizens, err := h.resolveOrCreateUserAndCitizen(r.Context(), phone, role, fullName)
	if err != nil {
		handleStoreErr(w, err)
		return
	}

	now := time.Now().UTC()
	jwtClaims := jwt.MapClaims{
		"sub":   userClaims.UserID,
		"phone": userClaims.Phone,
		"email": userClaims.Email,
		"app_metadata": map[string]any{
			"role":     userClaims.Role,
			"provider": provider,
		},
		"iat": now.Unix(),
		"exp": now.Add(sessionTTLSeconds * time.Second).Unix(),
	}
	if primary != nil {
		jwtClaims["citizen_id"] = primary.ID
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwtClaims)
	signed, err := token.SignedString([]byte(h.JWTSecret))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "TOKEN_SIGN_FAILED", "Failed to sign session token", err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  signed,
		"token_type":    "Bearer",
		"expires_in":    sessionTTLSeconds,
		"auth_provider": provider,
		"user":          userClaims,
		"citizen":       primary,
		"citizens":      citizens,
	})
}

func (h *AuthHandler) resolveOrCreateUserAndCitizen(ctx context.Context, phone, role, fullName string) (models.UserClaims, *models.CitizenSummary, []models.CitizenSummary, error) {
	if role == "csc_operator" {
		userID := uuid.NewSHA1(uuid.NameSpaceURL, []byte("jansahayak:operator:"+phone)).String()
		if h.DemoMode && phone == "+919999999999" {
			userID = middleware.DemoOperatorUserID
		}
		claims := models.UserClaims{
			UserID: userID,
			Role:   "csc_operator",
			Phone:  phone,
			Email:  fmt.Sprintf("operator.%s@jansahayak.local", strings.TrimPrefix(phone, "+91")),
		}
		citizens, err := h.Store.ListCitizens(ctx, claims)
		if err != nil {
			return claims, nil, nil, err
		}
		var primary *models.CitizenSummary
		if len(citizens) > 0 {
			cp := citizens[0]
			primary = &cp
		}
		return claims, primary, citizens, nil
	}

	// Citizen role: resolve Ramesh demo phone OR look up existing citizen by phone OR create new persistent citizen.
	var userID string
	if h.DemoMode && phone == "+919826012345" {
		userID = middleware.DemoCitizenUserID
	} else {
		userID = uuid.NewSHA1(uuid.NameSpaceURL, []byte("jansahayak:citizen:"+phone)).String()
	}

	existing, err := h.Store.GetCitizenByPhone(ctx, phone)
	if err == nil && existing != nil {
		// Strictly never adopt an unrelated owner's ManagedByUserID (e.g., a CSC operator managing many citizens).
		isOwnRecord := existing.ManagedByUserID == userID
		isDemoRamesh := h.DemoMode && userID == middleware.DemoCitizenUserID && existing.ID == store.DemoRameshCitizenID
		if isOwnRecord || isDemoRamesh {
			claims := models.UserClaims{
				UserID: userID,
				Role:   "citizen",
				Phone:  phone,
				Email:  fmt.Sprintf("citizen.%s@jansahayak.local", strings.TrimPrefix(phone, "+91")),
			}
			cp := *existing
			return claims, &cp, []models.CitizenSummary{cp}, nil
		}
	}

	displayName := strings.TrimSpace(fullName)
	if displayName == "" {
		last4 := phone
		if len(last4) >= 4 {
			last4 = last4[len(last4)-4:]
		}
		displayName = "नागरिक " + last4
	}
	now := time.Now().UTC()
	newCitizen := &models.Citizen{
		ManagedByUserID: userID,
		FullName:        displayName,
		Phone:           phone,
		StateCode:       "MP",
		District:        "",
		PreferredLang:   "hi-IN",
		ConsentGiven:    true,
		ConsentAt:       &now,
		ProfileData: map[string]any{
			"full_name":  displayName,
			"phone":      phone,
			"state_code": "MP",
		},
		ProfileProvenance: map[string]models.ProvenanceEntry{},
	}
	claims := models.UserClaims{
		UserID: userID,
		Role:   "citizen",
		Phone:  phone,
		Email:  fmt.Sprintf("citizen.%s@jansahayak.local", strings.TrimPrefix(phone, "+91")),
	}
	if err := h.Store.CreateCitizen(ctx, claims, newCitizen); err != nil {
		return models.UserClaims{}, nil, nil, err
	}
	summary, err := h.Store.GetCitizen(ctx, claims, newCitizen.ID)
	if err != nil {
		fallback := models.CitizenSummary{
			Citizen:             *newCitizen,
			UploadedDocTypes:    []string{},
			ValidationWarnings:  []models.ValidationWarning{},
			HighestRiskSeverity: "LOW",
		}
		return claims, &fallback, []models.CitizenSummary{fallback}, nil
	}
	return claims, summary, []models.CitizenSummary{*summary}, nil
}

func (h *AuthHandler) verifyFirebaseIDToken(ctx context.Context, idToken string) (string, error) {
	certs, err := h.getFirebasePublicKeys(ctx)
	if err != nil {
		return "", err
	}

	parsed, err := jwt.Parse(idToken, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, fmt.Errorf("unexpected Firebase signing alg: %v", token.Header["alg"])
		}
		kid, _ := token.Header["kid"].(string)
		pub, ok := certs[kid]
		if !ok {
			return nil, errors.New("unknown Firebase key id")
		}
		return pub, nil
	}, jwt.WithAudience(h.FirebaseProjectID), jwt.WithIssuer("https://securetoken.google.com/"+h.FirebaseProjectID))
	if err != nil || !parsed.Valid {
		return "", fmt.Errorf("firebase verification failed: %w", err)
	}

	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		return "", errors.New("invalid Firebase token claims")
	}
	sub, _ := claims["sub"].(string)
	if strings.TrimSpace(sub) == "" {
		return "", errors.New("Firebase token missing sub")
	}
	phone, _ := claims["phone_number"].(string)
	if strings.TrimSpace(phone) == "" {
		return "", errors.New("Firebase token missing verified phone_number")
	}
	return phone, nil
}

func (h *AuthHandler) getFirebasePublicKeys(ctx context.Context) (map[string]any, error) {
	h.fbMu.RLock()
	if len(h.fbCerts) > 0 && time.Now().UTC().Before(h.fbCertsExpiry) {
		cached := h.fbCerts
		h.fbMu.RUnlock()
		return cached, nil
	}
	h.fbMu.RUnlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, firebaseCertsURL, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var raw map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}

	parsed := make(map[string]any, len(raw))
	for kid, pemStr := range raw {
		block, _ := pem.Decode([]byte(pemStr))
		if block == nil {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			continue
		}
		parsed[kid] = cert.PublicKey
	}
	if len(parsed) == 0 {
		return nil, errors.New("no valid Firebase certificates parsed")
	}

	ttl := 1 * time.Hour
	if cc := resp.Header.Get("Cache-Control"); strings.Contains(cc, "max-age=") {
		for _, part := range strings.Split(cc, ",") {
			part = strings.TrimSpace(part)
			if strings.HasPrefix(part, "max-age=") {
				if sec, err := strconv.Atoi(strings.TrimPrefix(part, "max-age=")); err == nil && sec > 0 {
					ttl = time.Duration(sec) * time.Second
				}
			}
		}
	}

	h.fbMu.Lock()
	h.fbCerts = parsed
	h.fbCertsExpiry = time.Now().UTC().Add(ttl)
	h.fbMu.Unlock()
	return parsed, nil
}

func normalizeIndianPhone(raw string) (string, error) {
	digits := nonDigitRe.ReplaceAllString(strings.TrimSpace(raw), "")
	if len(digits) == 12 && strings.HasPrefix(digits, "91") {
		digits = digits[2:]
	} else if len(digits) == 11 && strings.HasPrefix(digits, "0") {
		digits = digits[1:]
	}
	if len(digits) != 10 {
		return "", errors.New("please enter a valid 10-digit Indian mobile number")
	}
	if digits[0] < '6' || digits[0] > '9' {
		return "", errors.New("mobile number must start with 6, 7, 8, or 9")
	}
	return "+91" + digits, nil
}

func (h *AuthHandler) validateRequestedLoginRole(raw, normalizedPhone string) (string, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "admin" || trimmed == "superadmin" {
		return "", errors.New("admin role cannot be requested through citizen/operator login")
	}
	role := normalizeLoginRole(trimmed)
	if role == "csc_operator" && (!h.DemoMode || strings.EqualFold(h.Env, "production")) {
		if !h.CSCOperatorPhones[normalizedPhone] {
			return "", errors.New("phone number is not authorized for csc_operator login")
		}
	}
	return role, nil
}

func normalizeLoginRole(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "csc_operator", "operator", "csc":
		return "csc_operator"
	default:
		return "citizen"
	}
}

func generate6DigitOTP() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", 100000+n.Int64()), nil
}

func hashTokenPreview(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:4])
}

func maskPhone(phone string) string {
	trimmed := strings.TrimSpace(phone)
	if len(trimmed) <= 4 {
		return "****"
	}
	return strings.Repeat("*", len(trimmed)-4) + trimmed[len(trimmed)-4:]
}

func clientIPKey(r *http.Request) string {
	if fwd := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); fwd != "" {
		if idx := strings.IndexByte(fwd, ','); idx > 0 {
			fwd = fwd[:idx]
		}
		if trimmed := strings.TrimSpace(fwd); trimmed != "" {
			return trimmed
		}
	}
	addr := strings.TrimSpace(r.RemoteAddr)
	if colon := strings.LastIndexByte(addr, ':'); colon > 0 {
		return addr[:colon]
	}
	return addr
}

func (h *AuthHandler) checkOTPRateLimitLocked(key string, maxHits int, now time.Time) int {
	hits := h.sendHits[key]
	cutoff := now.Add(-otpRateWindow)
	var recent []time.Time
	for _, ts := range hits {
		if ts.After(cutoff) {
			recent = append(recent, ts)
		}
	}
	h.sendHits[key] = recent
	if len(recent) >= maxHits {
		wait := int(recent[0].Add(otpRateWindow).Sub(now).Seconds())
		if wait < 1 {
			wait = 1
		}
		return wait
	}
	return 0
}

func (h *AuthHandler) recordOTPHitLocked(key string, now time.Time) {
	h.sendHits[key] = append(h.sendHits[key], now)
}

func ephemeralRouterSecret() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return uuid.NewString() + uuid.NewString()
	}
	return hex.EncodeToString(buf)
}
