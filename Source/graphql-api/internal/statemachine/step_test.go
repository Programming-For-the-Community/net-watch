package statemachine

import (
	"testing"

	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/model"
)

// ============================================================================
// Implementation order: 1 of 10  (finish Resume in pause_test.go first)
// Depends on: Next, Classify
// Unblocks:   checkstatus.Apply (#2)
// ============================================================================
//
// Step runs one check result through the state machine and reports what
// happened. The poller makes one call per result instead of calling Next and
// Classify separately (and can't forget to classify).
//
// Suggested API (step.go):
//
//	type Transition struct {
//		Prev  Status
//		Next  Status
//		Event Event
//	}
//
//	func Step(s Status, success bool, t Thresholds) (Transition, error)
//
//	// StateChanged reports whether Prev.State != Next.State.
//	func (tr Transition) StateChanged() bool
//
// Step should be little more than Next followed by Classify. These tests
// check that the two are wired together; they don't re-test either one.

// ----------- Wiring -----------
// [ ] TestStep_PrevIsTheInputStatus
func TestStep_PrevIsTheInputStatus(t *testing.T) {
	s := Status{State: model.StateUp, Failures: 0, Successes: 5}

	tr, err := Step(s, true, defaultThresholds)

	if err != nil {
		t.Fatal(err)
	}

	assertStatus(t, tr.Prev, s)
}

// [ ] TestStep_NextMatchesNext
//
//	table over a handful of (status, success) pairs: tr.Next == Next(...)
func TestStep_NextMatchesNext(t *testing.T) {
	cases := []struct {
		prev    Status
		success bool
	}{
		{Status{State: model.StateUnknown}, true},
		{Status{State: model.StateUnknown}, false},
		{Status{State: model.StateUp, Successes: 5}, true},
		{Status{State: model.StateUp, Successes: 5}, false},
		{Status{State: model.StateDown, Failures: 3}, true},
		{Status{State: model.StateDown, Failures: 3}, false},
	}

	for _, c := range cases {
		tr, err := Step(c.prev, c.success, defaultThresholds)

		if err != nil {
			t.Fatalf("Step(%+v, %v) error = %v, want nil", c.prev, c.success, err)
		}

		expectedNext, expectedErr := Next(c.prev, c.success, defaultThresholds)

		if expectedErr != nil {
			t.Fatalf("Next(%+v, %v) error = %v, want nil", c.prev, c.success, expectedErr)
		}

		assertStatus(t, tr.Next, expectedNext)
	}
}

// [ ] TestStep_EventMatchesClassify
//
//	same table: tr.Event == Classify(tr.Prev, tr.Next)
func TestStep_EventMatchesClassify(t *testing.T) {
	cases := []struct {
		prev    Status
		success bool
	}{
		{Status{State: model.StateUnknown}, true},
		{Status{State: model.StateUnknown}, false},
		{Status{State: model.StateUp, Successes: 5}, true},
		{Status{State: model.StateUp, Successes: 5}, false},
		{Status{State: model.StateDown, Failures: 3}, true},
		{Status{State: model.StateDown, Failures: 3}, false},
	}

	for _, c := range cases {
		tr, err := Step(c.prev, c.success, defaultThresholds)

		if err != nil {
			t.Fatalf("Step(%+v, %v) error = %v, want nil", c.prev, c.success, err)
		}

		expectedEvent, expectedErr := Classify(tr.Prev, tr.Next)

		if expectedErr != nil {
			t.Fatalf("Classify(%+v, %+v) error = %v, want nil", tr.Prev, tr.Next, expectedErr)
		}

		if tr.Event != expectedEvent {
			t.Errorf("Step(%+v, %v).Event = %v, want %v", c.prev, c.success, tr.Event, expectedEvent)
		}
	}
}

// [ ] TestStep_FailureThresholdFromUpReportsWentDown
func TestStep_FailureThresholdFromUpReportsWentDown(t *testing.T) {
	up := Status{State: model.StateUp, Failures: defaultThresholds.Failure - 1, Successes: 0}

	tr, err := Step(up, false, defaultThresholds)

	if err != nil {
		t.Fatalf("Step(%+v, false) error = %v, want nil", up, err)
	}

	assertStatus(t, tr.Next, Status{State: model.StateDown, Failures: defaultThresholds.Failure, Successes: 0})
	if tr.Event != EventWentDown {
		t.Errorf("Step(%+v, false).Event = %v, want %v", up, tr.Event, EventWentDown)
	}
}

// [ ] TestStep_RecoveryThresholdFromDownReportsRecovered
func TestStep_RecoveryThresholdFromDownReportsRecovered(t *testing.T) {
	down := Status{State: model.StateDown, Failures: 0, Successes: defaultThresholds.Recovery - 1}

	tr, err := Step(down, true, defaultThresholds)

	if err != nil {
		t.Fatalf("Step(%+v, true) error = %v, want nil", down, err)
	}

	assertStatus(t, tr.Next, Status{State: model.StateUp, Failures: 0, Successes: defaultThresholds.Recovery})
	if tr.Event != EventRecovered {
		t.Errorf("Step(%+v, true).Event = %v, want %v", down, tr.Event, EventRecovered)
	}
}

// [ ] TestStep_PausedStatusIsUnchangedAndReportsNone
func TestStep_PausedStatusIsUnchangedAndReportsNone(t *testing.T) {
	paused := Status{State: model.StatePaused, Failures: 0, Successes: 0}

	tr, err := Step(paused, true, defaultThresholds)

	if err != nil {
		t.Fatalf("Step(%+v, true) error = %v, want nil", paused, err)
	}

	assertStatus(t, tr.Next, paused)
	if tr.Event != EventNone {
		t.Errorf("Step(%+v, true).Event = %v, want %v", paused, tr.Event, EventNone)
	}
}

// ----------- StateChanged -----------
// checkstatus.Apply (#2) uses StateChanged to decide whether to move
// check_status.state_changed_at, so counter-only changes must be false.
// [ ] TestTransition_StateChangedTrueWhenStateDiffers
// [ ] TestTransition_StateChangedFalseWhenOnlyCountersChange
// [ ] TestTransition_StateChangedTrueForUnknownToUp
//       EventCameUp isn't an incident, but the stored state did change.

// ----------- Errors -----------
// [ ] TestStep_InvalidStatusReturnsErrorAndZeroTransition
// [ ] TestStep_InvalidThresholdsReturnsErrorAndZeroTransition
// [ ] TestStep_ErrorsWrapTheUnderlyingSentinel
//       errors.Is(err, ErrStatusMissingStateField) etc. still works.
//
// Note: Classify can't fail on output that Next produced, so the
// "Classify returned an error" branch in Step can't be reached from a test.
// Wrap and return it anyway, and don't chase coverage for it.
