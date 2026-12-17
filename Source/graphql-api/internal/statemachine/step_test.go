package statemachine

import (
	"errors"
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
// [ ] TestStep_MatchesNextThenClassify
//
//	table over a handful of (status, success) pairs:
//	tr.Prev == input, tr.Next == Next(...), tr.Event == Classify(tr.Prev, tr.Next)
func TestStep_MatchesNextThenClassify(t *testing.T) {
	cases := []struct {
		name    string
		prev    Status
		success bool
	}{
		{"unknown_success", Status{State: model.StateUnknown}, true},
		{"unknown_failure", Status{State: model.StateUnknown}, false},
		{"up_success", Status{State: model.StateUp, Successes: 5}, true},
		{"up_failure", Status{State: model.StateUp, Successes: 5}, false},
		{"down_success", Status{State: model.StateDown, Failures: 3}, true},
		{"down_failure", Status{State: model.StateDown, Failures: 3}, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tr, err := Step(c.prev, c.success, defaultThresholds)
			if err != nil {
				t.Fatalf("Step(%+v, %v) error = %v, want nil", c.prev, c.success, err)
			}

			assertStatus(t, tr.Prev, c.prev)
			assertStatus(t, tr.Next, mustNext(t, c.prev, c.success, defaultThresholds))

			wantEvent, err := Classify(tr.Prev, tr.Next)
			if err != nil {
				t.Fatalf("Classify(%+v, %+v) error = %v, want nil", tr.Prev, tr.Next, err)
			}
			if tr.Event != wantEvent {
				t.Errorf("Step(%+v, %v).Event = %v, want %v", c.prev, c.success, tr.Event, wantEvent)
			}
		})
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
// [ ] TestTransition_StateChanged
//
//	state differs → true; only counters change → false;
//	Unknown → Up → true (EventCameUp isn't an incident, but the stored state did change).
func TestTransition_StateChanged(t *testing.T) {
	cases := []struct {
		name string
		prev Status
		next Status
		want bool
	}{
		{
			"state_differs",
			Status{State: model.StateUp, Successes: 5},
			Status{State: model.StateDown, Failures: 1},
			true,
		},
		{
			"only_counters_change",
			Status{State: model.StateUp, Successes: 5},
			Status{State: model.StateUp, Failures: 1},
			false,
		},
		{
			"unknown_to_up",
			Status{State: model.StateUnknown},
			Status{State: model.StateUp, Successes: 1},
			true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tr := Transition{Prev: c.prev, Next: c.next}
			if got := tr.StateChanged(); got != c.want {
				t.Errorf("Transition{Prev: %+v, Next: %+v}.StateChanged() = %v, want %v", c.prev, c.next, got, c.want)
			}
		})
	}
}

// ----------- Errors -----------
// [ ] TestStep_InvalidInputReturnsWrappedErrorAndZeroTransition
//
//	invalid status or thresholds → zero Transition, and errors.Is(err, sentinel)
//	still works through Step.
//
// Note: Classify can't fail on output that Next produced, so the
// "Classify returned an error" branch in Step can't be reached from a test.
// Wrap and return it anyway, and don't chase coverage for it.
func TestStep_InvalidInputReturnsWrappedErrorAndZeroTransition(t *testing.T) {
	up := Status{State: model.StateUp, Successes: 5}

	cases := []struct {
		name       string
		status     Status
		thresholds Thresholds
		wantErr    error
	}{
		{"missing_state", Status{State: ""}, defaultThresholds, ErrStatusMissingStateField},
		{"unknown_state", Status{State: "invalid"}, defaultThresholds, ErrStatusUnknownState},
		{"failure_threshold_zero", up, Thresholds{Failure: 0, Recovery: 3}, ErrThresholdsFailureTooLow},
		{"recovery_threshold_zero", up, Thresholds{Failure: 3, Recovery: 0}, ErrThresholdsRecoveryTooLow},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tr, err := Step(c.status, true, c.thresholds)

			if !errors.Is(err, c.wantErr) {
				t.Errorf("Step(%+v, true, %+v) error = %v, want %v", c.status, c.thresholds, err, c.wantErr)
			}
			if tr != (Transition{}) {
				t.Errorf("Step(%+v, true, %+v) = %+v, want zero Transition", c.status, c.thresholds, tr)
			}
		})
	}
}
