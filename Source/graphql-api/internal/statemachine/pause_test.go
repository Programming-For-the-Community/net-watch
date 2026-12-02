package statemachine

import (
	"testing"

	"errors"

	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/model"
)

// Pause, Resume and Reset build the status for a user action. Paused is a
// stored state (check_status.state = 'paused'); resuming starts the check
// over from Unknown so stale streaks don't carry across the pause.
//
// API (pause.go):
//
//	func Pause() Status                  // paused, counters at 0
//	func Reset() Status                  // unknown, counters at 0
//	func Resume(s Status) (Status, error)
//
// Pause and Reset don't depend on the previous status, so they take no
// input. Resume does: it must only reset a paused status. Calling Reset() on
// a Down check would silently wipe its state.

// ----------- Pause -----------

func TestPause_ReturnsPausedWithZeroCounters(t *testing.T) {
	assertStatus(t, Pause(), Status{State: model.StatePaused})
}

// ----------- Resume -----------
// [ ] TestResume_PausedStatusBecomesUnknown
func TestResume_PausedStatusBecomesUnknown(t *testing.T) {
	paused := Status{State: model.StatePaused}

	resumed, err := Resume(paused)

	if err != nil {
		t.Fatalf("Resume(%+v) error = %v, want nil", paused, err)
	}

	assertStatus(t, resumed, Status{State: model.StateUnknown})
}

// [ ] TestResume_ResetsCountersToZero
func TestResume_ResetsCountersToZero(t *testing.T) {
	paused := Status{State: model.StatePaused}

	resumed, err := Resume(paused)

	if err != nil {
		t.Fatalf("Resume(%+v) error = %v, want nil", paused, err)
	}

	assertStatus(t, resumed, Status{State: model.StateUnknown, Failures: 0, Successes: 0})
}

// [ ] TestResume_MatchesReset
//
//	Resume(Pause()) == Reset()
func TestResume_MatchesReset(t *testing.T) {
	paused := Status{State: model.StatePaused}

	resumed, err := Resume(paused)

	if err != nil {
		t.Fatalf("Resume(%+v) error = %v, want nil", paused, err)
	}

	assertStatus(t, resumed, Reset())
}

// DECIDE: resuming a status that isn't paused is a no-op or an error.
// If it's a no-op, it must return s unchanged, NOT Reset(); otherwise
// "resume" on a Down check would silently wipe its state.
// [ ] TestResume_UpStatusReturnsError
func TestResume_UpStatusReturnsError(t *testing.T) {
	up := Status{State: model.StateUp, Failures: 0, Successes: 15}

	resumed, err := Resume(up)

	if !errors.Is(err, ErrInvalidResumeState) {
		t.Fatalf("Resume(%+v) error = %v, want %v", up, err, ErrInvalidResumeState)
	}

	assertStatus(t, resumed, up)
}

// [ ] TestResume_DownStatusReturnsError
func TestResume_DownStatusReturnsError(t *testing.T) {
	down := Status{State: model.StateDown, Failures: 15, Successes: 0}

	resumed, err := Resume(down)

	if !errors.Is(err, ErrInvalidResumeState) {
		t.Fatalf("Resume(%+v) error = %v, want %v", down, err, ErrInvalidResumeState)
	}

	assertStatus(t, resumed, down)
}

// [ ] TestResume_UnknownStatusReturnsError
func TestResume_UnknownStatusReturnsError(t *testing.T) {
	unknown := Status{State: model.StateUnknown, Failures: 0, Successes: 0}

	resumed, err := Resume(unknown)

	if !errors.Is(err, ErrInvalidResumeState) {
		t.Fatalf("Resume(%+v) error = %v, want %v", unknown, err, ErrInvalidResumeState)
	}

	assertStatus(t, resumed, unknown)
}

// [ ] TestResume_EmptyStateReturnsError
func TestResume_EmptyStateReturnsError(t *testing.T) {
	s := Status{State: "", Failures: 0, Successes: 15}

	resumed, err := Resume(s)

	if !errors.Is(err, ErrStatusMissingStateField) {
		t.Fatalf("Resume(%+v) error = %v, want %v", s, err, ErrStatusMissingStateField)
	}

	assertStatus(t, resumed, s)
}

// [ ] TestResume_UnrecognisedStateReturnsError
func TestResume_UnrecognisedStateReturnsError(t *testing.T) {
	s := Status{State: "unrecognised", Failures: 0, Successes: 15}

	resumed, err := Resume(s)

	if !errors.Is(err, ErrStatusUnknownState) {
		t.Fatalf("Resume(%+v) error = %v, want %v", s, err, ErrStatusUnknownState)
	}

	assertStatus(t, resumed, s)
}

// [ ] TestResume_NegativeCountersReturnError
func TestResume_NegativeCountersReturnError(t *testing.T) {
	s := Status{State: model.StateUnknown, Failures: 0, Successes: -15}

	resumed, err := Resume(s)

	if !errors.Is(err, ErrStatusSuccessesFieldNegative) {
		t.Fatalf("Resume(%+v) error = %v, want %v", s, err, ErrStatusSuccessesFieldNegative)
	}

	assertStatus(t, resumed, s)
}

// Scenarios that combine Pause/Resume with Next (e.g. a Down check paused,
// resumed, then given a result) are tested where they actually happen: on a
// stored row in internal/checkstatus (see "User actions" in apply_test.go).
// Next's own handling of paused statuses is covered in next_test.go.

// ----------- Open questions for later pieces (not tests here) -----------
// - Pausing while Down with an open incident: see the "Pausing" section in
//   internal/incident/incident_test.go (recommended: resolve it on pause).
// - Should pausing/resuming produce events for notifications or the UI?
//   If so, add EventPaused/EventResumed and return them from the caller
//   that handles the user action, not from Classify.

// ----------- Reset -----------

func TestReset_ReturnsUnknownWithZeroCounters(t *testing.T) {
	assertStatus(t, Reset(), Status{State: model.StateUnknown})
}
