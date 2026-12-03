package portal

import (
	"errors"
	"fmt"
	"strings"
)

// Canonical JanSahayak application portal states (strictly distinct from local PDF packet prep).
const (
	StateDraft                 = "DRAFT"
	StateReadyToApply          = "READY_TO_APPLY"
	StatePortalOpened          = "PORTAL_OPENED"
	StateAwaitingUserAction    = "AWAITING_USER_ACTION"
	StateReadyForFinalReview   = "READY_FOR_FINAL_REVIEW"
	StateSubmitted             = "SUBMITTED"
	StatePendingVerification   = "PENDING_VERIFICATION"
	StateApproved              = "APPROVED"
	StateRejected              = "REJECTED"
	StateFailed                = "FAILED"
)

var (
	ErrInvalidTransition    = errors.New("invalid portal application state transition")
	ErrOfficialEvidenceReq  = errors.New("official government acknowledgement evidence is required before marking SUBMITTED")
	ErrPortalConsentReq     = errors.New("explicit citizen consent is required before preparing external portal session")
	ErrOfficialAPINotAvail  = errors.New("no authorized public government submission API is available for this scheme")
)

var validTransitions = map[string]map[string]bool{
	"": {
		StateDraft:        true,
		StateReadyToApply: true,
	},
	StateDraft: {
		StateDraft:        true,
		StateReadyToApply: true,
		StateFailed:       true,
	},
	StateReadyToApply: {
		StateDraft:               true,
		StateReadyToApply:        true,
		StatePortalOpened:        true,
		StateFailed:              true,
	},
	StatePortalOpened: {
		StateReadyToApply:        true, // failure/reset recovery
		StateAwaitingUserAction:  true,
		StateReadyForFinalReview: true,
		StateFailed:              true,
	},
	StateAwaitingUserAction: {
		StateReadyToApply:        true,
		StatePortalOpened:        true,
		StateAwaitingUserAction:  true,
		StateReadyForFinalReview: true,
		StateFailed:              true,
	},
	StateReadyForFinalReview: {
		StateAwaitingUserAction:  true,
		StateReadyForFinalReview: true,
		StateSubmitted:           true,
		StateFailed:              true,
	},
	StateSubmitted: {
		StatePendingVerification: true,
		StateApproved:            true,
		StateRejected:            true,
	},
	StatePendingVerification: {
		StateApproved: true,
		StateRejected: true,
		StateFailed:   true,
	},
	StateFailed: {
		StateReadyToApply: true,
		StatePortalOpened: true,
	},
}

// CanTransition verifies whether transitioning between two portal states is valid.
func CanTransition(fromState, toState string) error {
	from := strings.ToUpper(strings.TrimSpace(fromState))
	to := strings.ToUpper(strings.TrimSpace(toState))
	if to == "" {
		return fmt.Errorf("%w: target state cannot be empty", ErrInvalidTransition)
	}
	allowed, ok := validTransitions[from]
	if !ok || !allowed[to] {
		return fmt.Errorf("%w: %q -> %q", ErrInvalidTransition, from, to)
	}
	return nil
}

// IsValidPortalState reports whether s is one of the 10 canonical workflow states.
func IsValidPortalState(s string) bool {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case StateDraft, StateReadyToApply, StatePortalOpened, StateAwaitingUserAction,
		StateReadyForFinalReview, StateSubmitted, StatePendingVerification,
		StateApproved, StateRejected, StateFailed:
		return true
	default:
		return false
	}
}
