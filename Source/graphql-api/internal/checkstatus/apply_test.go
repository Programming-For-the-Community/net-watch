package checkstatus

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/model"
	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/statemachine"
)

// ============================================================================
// Implementation order: 2 of 10
// Depends on: statemachine.Step (#1)
// Unblocks:   incident.Decide (#3)
// ============================================================================
//
// checkstatus turns one check result into the new check_status row. It sits
// between the poller and the state machine and owns the columns that
// statemachine.Status doesn't know about: timestamps, latency, last error and
// network.
//
// Suggested API (internal/checkstatus/apply.go):
//
//	// Row mirrors check_status (DB/tables/060_check_status.sql).
//	type Row struct {
//		CheckID           int64
//		Status            statemachine.Status // state + both counters
//		LastCheckedAt     *time.Time
//		LastLatencyMs     *float32
//		LastError         *string
//		LastNetworkID     *int64
//		StateChangedAt    time.Time
//		CurrentIncidentID *int64
//	}
//
//	// Result mirrors one check_results row (DB/tables/070_check_results.sql).
//	type Result struct {
//		NetworkID int64
//		CheckedAt time.Time
//		Success   bool
//		LatencyMs *float32
//		Error     string
//	}
//
//	func New(checkID int64, now time.Time) Row
//	func Apply(r Row, res Result, t statemachine.Thresholds) (Row, statemachine.Event, error)
//
//	// User actions: wrap statemachine.Pause()/Resume and keep the extra
//	// columns consistent.
//	func Pause(r Row, now time.Time) Row
//	func Resume(r Row, now time.Time) (Row, error)
//
// Apply takes its time from res.CheckedAt, not a `now` argument, so results
// are reproducible in tests. Apply never touches CurrentIncidentID: the
// incident package (#3) decides that, and the caller writes both rows in one
// transaction.
//
// Sentinels these tests expect (internal/checkstatus/errors.go):
//
//	var (
//		ErrStaleResult      = errors.New("result is older than the row's last_checked_at")
//		ErrMissingCheckedAt = errors.New("result has no checked_at time")
//	)
//
// Errors from statemachine (bad thresholds, bad stored status, resuming a row
// that isn't paused) are returned wrapped, so errors.Is still matches them.

// ----------- New -----------
// [ ] TestNew_ReturnsResetRow
//
//	Status == statemachine.Reset(), StateChangedAt == now, every last_*
//	column and CurrentIncidentID nil.
func TestNew_ReturnsResetRow(t *testing.T) {
	got := New(testCheckID, at(0))

	assertRow(t, "New(42, at(0))", got, Row{
		CheckID:        testCheckID,
		Status:         statemachine.Reset(),
		StateChangedAt: at(0),
	})
}

// ----------- Apply: updating the row -----------
// Each case gives the whole row Apply should return, so a stub that returns
// Row{} or forgets one column fails with a line per wrong field.
//
// Decided: a success clears last_error. The UI shows last_error next to the
// current state, and the incident row keeps the history (#3).
// Decided: a failure with no latency stores nil rather than keeping the
// previous value. Showing a stale "12 ms" on a device that is down is
// misleading.
// Apply never touches CheckID or CurrentIncidentID (see down_recovers).
// [ ] TestApply_UpdatesRow
func TestApply_UpdatesRow(t *testing.T) {
	withError := upRow()
	withError.LastError = ptr("old error")

	otherNetwork := success(10)
	otherNetwork.NetworkID = 99

	almostDown := upRow()
	almostDown.Status = statemachine.Status{State: model.StateUp, Failures: defaultThresholds.Failure - 1}

	almostUp := downRow()
	almostUp.Status = statemachine.Status{State: model.StateDown, Successes: defaultThresholds.Recovery - 1}

	cases := []struct {
		name      string
		call      string
		row       Row
		res       Result
		want      Row
		wantEvent statemachine.Event
	}{
		{
			name: "success_records_result_and_clears_error",
			call: `Apply(upRow with LastError "old error", success(10) on network 99)`,
			row:  withError,
			res:  otherNetwork,
			want: Row{
				CheckID:        testCheckID,
				Status:         statemachine.Status{State: model.StateUp, Successes: 5},
				LastCheckedAt:  ptr(at(10)),
				LastLatencyMs:  ptr(float32(15)),
				LastNetworkID:  ptr(int64(99)),
				StateChangedAt: withError.StateChangedAt, // counters only: unchanged
			},
			wantEvent: statemachine.EventNone,
		},
		{
			name: "failure_records_error_and_nil_latency",
			call: "Apply(upRow with 12 ms, failure(10) with no latency)",
			row:  upRow(),
			res:  failure(10),
			want: Row{
				CheckID:        testCheckID,
				Status:         statemachine.Status{State: model.StateUp, Failures: 1},
				LastCheckedAt:  ptr(at(10)),
				LastError:      ptr(testError),
				LastNetworkID:  ptr(testNetworkID),
				StateChangedAt: upRow().StateChangedAt, // counters only: unchanged
			},
			wantEvent: statemachine.EventNone,
		},
		{
			name: "failure_with_latency_stores_it",
			call: "Apply(upRow, failure(10) with 900 ms)",
			row:  upRow(),
			res:  Result{NetworkID: testNetworkID, CheckedAt: at(10), Success: false, LatencyMs: ptr(float32(900)), Error: "HTTP 500"},
			want: Row{
				CheckID:        testCheckID,
				Status:         statemachine.Status{State: model.StateUp, Failures: 1},
				LastCheckedAt:  ptr(at(10)),
				LastLatencyMs:  ptr(float32(900)),
				LastError:      ptr("HTTP 500"),
				LastNetworkID:  ptr(testNetworkID),
				StateChangedAt: upRow().StateChangedAt,
			},
			wantEvent: statemachine.EventNone,
		},
		{
			name: "failure_reaching_threshold_sets_state_changed_at",
			call: "Apply(up row one failure from the threshold, failure(10))",
			row:  almostDown,
			res:  failure(10),
			want: Row{
				CheckID:        testCheckID,
				Status:         statemachine.Status{State: model.StateDown, Failures: defaultThresholds.Failure},
				LastCheckedAt:  ptr(at(10)),
				LastError:      ptr(testError),
				LastNetworkID:  ptr(testNetworkID),
				StateChangedAt: at(10),
			},
			wantEvent: statemachine.EventWentDown,
		},
		{
			name: "down_recovers_and_keeps_incident_id",
			call: "Apply(down row in incident 5, one success from recovery, success(10))",
			row:  almostUp,
			res:  success(10),
			want: Row{
				CheckID:           testCheckID,
				Status:            statemachine.Status{State: model.StateUp, Successes: defaultThresholds.Recovery},
				LastCheckedAt:     ptr(at(10)),
				LastLatencyMs:     ptr(float32(15)),
				LastNetworkID:     ptr(testNetworkID),
				StateChangedAt:    at(10),
				CurrentIncidentID: ptr(testIncidentID), // closing it is the caller's job (#3)
			},
			wantEvent: statemachine.EventRecovered,
		},
		{
			name: "result_at_same_time_as_last_checked_at_is_accepted",
			call: "Apply(upRow last checked at(0), failure(0))",
			row:  upRow(),
			res:  failure(0),
			want: Row{
				CheckID:        testCheckID,
				Status:         statemachine.Status{State: model.StateUp, Failures: 1},
				LastCheckedAt:  ptr(at(0)),
				LastError:      ptr(testError),
				LastNetworkID:  ptr(testNetworkID),
				StateChangedAt: upRow().StateChangedAt,
			},
			wantEvent: statemachine.EventNone,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ev := mustApply(t, c.call, c.row, c.res, defaultThresholds)

			assertRow(t, c.call, got, c.want)
			assertEvent(t, c.call, ev, c.wantEvent)
		})
	}
}

// [ ] TestApply_FirstResultOnNewRow
//
//	A row from New has LastCheckedAt == nil, so there is nothing for the
//	result to be stale against. The first result for every new check takes
//	this path. A panic is reported as a failure instead of aborting the run.
func TestApply_FirstResultOnNewRow(t *testing.T) {
	const call = "Apply(New(42, at(0)), success(10))"
	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("%s panicked: %v (is LastCheckedAt read before checking it for nil?)", call, p)
		}
	}()

	got, ev := mustApply(t, call, New(testCheckID, at(0)), success(10), defaultThresholds)

	assertRow(t, call, got, Row{
		CheckID:        testCheckID,
		Status:         statemachine.Status{State: model.StateUnknown, Successes: 1},
		LastCheckedAt:  ptr(at(10)),
		LastLatencyMs:  ptr(float32(15)),
		LastNetworkID:  ptr(testNetworkID),
		StateChangedAt: at(0),
	})
	assertEvent(t, call, ev, statemachine.EventNone)
}

// [ ] TestApply_MatchesStep
//
//	Status == Step(...).Next and the event == Step(...).Event across every
//	state, so Apply can't drift from the state machine.
func TestApply_MatchesStep(t *testing.T) {
	cases := []struct {
		name   string
		status statemachine.Status
		res    Result
	}{
		{"unknown_success", statemachine.Status{State: model.StateUnknown}, success(10)},
		{"unknown_failure", statemachine.Status{State: model.StateUnknown}, failure(10)},
		{"up_success", statemachine.Status{State: model.StateUp, Successes: 4}, success(10)},
		{"up_failure_below_threshold", statemachine.Status{State: model.StateUp}, failure(10)},
		{"up_failure_reaches_threshold", statemachine.Status{State: model.StateUp, Failures: 2}, failure(10)},
		{"down_failure", statemachine.Status{State: model.StateDown, Failures: 9}, failure(10)},
		{"down_success_reaches_threshold", statemachine.Status{State: model.StateDown, Successes: 1}, success(10)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := upRow()
			r.Status = c.status
			call := fmt.Sprintf("Apply(row with Status %+v, success=%v)", c.status, c.res.Success)

			want, err := statemachine.Step(c.status, c.res.Success, defaultThresholds)
			if err != nil {
				t.Fatalf("setup: Step(%+v, %v) error = %v, want nil", c.status, c.res.Success, err)
			}

			got, ev := mustApply(t, call, r, c.res, defaultThresholds)

			if got.Status != want.Next {
				t.Errorf("%s: Status = %+v, want %+v (what Step returns)", call, got.Status, want.Next)
			}
			assertEvent(t, call, ev, want.Event)
		})
	}
}

// ----------- Apply: paused checks -----------
// get_due_checks never returns a paused check, but a result can still
// arrive if a worker was already running when the user paused it.
// Decided: return the row unchanged with EventNone, so a paused check looks
// frozen in the UI.
// [ ] TestApply_PausedRowIgnoresResult
func TestApply_PausedRowIgnoresResult(t *testing.T) {
	for _, res := range []Result{success(10), failure(10)} {
		call := fmt.Sprintf("Apply(pausedRow, success=%v at(10))", res.Success)

		got, ev := mustApply(t, call, pausedRow(), res, defaultThresholds)

		assertRow(t, call, got, pausedRow())
		assertEvent(t, call, ev, statemachine.EventNone)
	}
}

// ----------- Apply: ordering and validation -----------
// The worker pool can finish checks out of order.
// Decided: an older result returns ErrStaleResult, so the caller can drop it
// and log it.
// [ ] TestApply_InvalidInputReturnsErrorAndUnchangedRow
//
//	stale result, zero CheckedAt, invalid thresholds, and an invalid stored
//	status (e.g. counters edited by hand in the DB) all return the input row
//	unchanged, EventNone, and an error matching the sentinel.
func TestApply_InvalidInputReturnsErrorAndUnchangedRow(t *testing.T) {
	badCounters := upRow()
	badCounters.Status = statemachine.Status{State: model.StateUp, Failures: 1, Successes: 1}

	cases := []struct {
		name       string
		call       string
		row        Row
		res        Result
		thresholds statemachine.Thresholds
		wantErr    error
	}{
		{"stale_result", "Apply(upRow last checked at(0), success(-1))",
			upRow(), success(-1), defaultThresholds, ErrStaleResult},
		{"zero_checked_at", "Apply(New row, result with zero CheckedAt)",
			New(testCheckID, at(0)), Result{NetworkID: testNetworkID, Success: true}, defaultThresholds, ErrMissingCheckedAt},
		{"invalid_thresholds", "Apply(upRow, success(10), Failure threshold 0)",
			upRow(), success(10), statemachine.Thresholds{Failure: 0, Recovery: 2}, statemachine.ErrThresholdsFailureTooLow},
		{"invalid_stored_status", "Apply(row with both counters set, success(10))",
			badCounters, success(10), defaultThresholds, statemachine.ErrInvalidFailuresAndSuccessesCounts},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ev, err := Apply(c.row, c.res, c.thresholds)

			if !errors.Is(err, c.wantErr) {
				t.Errorf("%s: error = %v, want an error wrapping %q", c.call, err, c.wantErr)
			}
			assertRow(t, c.call, got, c.row)
			assertEvent(t, c.call, ev, statemachine.EventNone)
		})
	}
}

// ----------- User actions: Pause / Resume -----------
// [ ] TestPause_PausesRowAndKeepsLastFields
//
//	Status == statemachine.Pause(), StateChangedAt == now. last_* still
//	describe the last real result, and CurrentIncidentID is kept: the caller
//	resolves the incident with incident.OnPause (#3) and clears it.
func TestPause_PausesRowAndKeepsLastFields(t *testing.T) {
	want := downRow()
	want.Status = statemachine.Pause()
	want.StateChangedAt = at(100)

	got := Pause(downRow(), at(100))

	assertRow(t, "Pause(downRow, at(100))", got, want)
}

// [ ] TestPause_AlreadyPausedRowIsUnchanged
//
//	pausing twice must not move StateChangedAt (or anything else)
func TestPause_AlreadyPausedRowIsUnchanged(t *testing.T) {
	got := Pause(pausedRow(), at(100))

	assertRow(t, "Pause(pausedRow paused at(-30), at(100))", got, pausedRow())
}

// [ ] TestResume_PausedRowBecomesResetWithStateChangedAtNow
//
//	Status == statemachine.Reset(), StateChangedAt == now, last_* kept.
func TestResume_PausedRowBecomesResetWithStateChangedAtNow(t *testing.T) {
	const call = "Resume(pausedRow, at(200))"
	want := pausedRow()
	want.Status = statemachine.Reset()
	want.StateChangedAt = at(200)

	got, err := Resume(pausedRow(), at(200))
	if err != nil {
		t.Fatalf("%s: error = %v, want nil", call, err)
	}

	assertRow(t, call, got, want)
}

// [ ] TestResume_NotPausedRowReturnsErrInvalidResumeStateAndUnchangedRow
func TestResume_NotPausedRowReturnsErrInvalidResumeStateAndUnchangedRow(t *testing.T) {
	const call = "Resume(upRow, at(200))"

	got, err := Resume(upRow(), at(200))

	if !errors.Is(err, statemachine.ErrInvalidResumeState) {
		t.Errorf("%s: error = %v, want an error wrapping %q", call, err, statemachine.ErrInvalidResumeState)
	}
	assertRow(t, call, got, upRow())
}

// ----------- Sequences -----------
// These run several calls in a row. Setup steps use requireState, so if Pause
// or Resume is broken the test stops once and says so, instead of failing
// every later step for the wrong reason.

// [ ] TestApply_FullOutageMovesStateChangedAtExactlyTwice
//
//	Up → (failures) → Down → (successes) → Up; StateChangedAt equals
//	the CheckedAt of the tripping failure, then the tripping success
func TestApply_FullOutageMovesStateChangedAtExactlyTwice(t *testing.T) {
	start := upRow().StateChangedAt

	// Failure: 3, Recovery: 2 → the 3rd failure trips at(3), the 2nd success at(6).
	steps := []struct {
		res                Result
		wantStatus         statemachine.Status
		wantEvent          statemachine.Event
		wantStateChangedAt time.Time
	}{
		{failure(1), statemachine.Status{State: model.StateUp, Failures: 1}, statemachine.EventNone, start},
		{failure(2), statemachine.Status{State: model.StateUp, Failures: 2}, statemachine.EventNone, start},
		{failure(3), statemachine.Status{State: model.StateDown, Failures: 3}, statemachine.EventWentDown, at(3)},
		{failure(4), statemachine.Status{State: model.StateDown, Failures: 4}, statemachine.EventNone, at(3)},
		{success(5), statemachine.Status{State: model.StateDown, Successes: 1}, statemachine.EventNone, at(3)},
		{success(6), statemachine.Status{State: model.StateUp, Successes: 2}, statemachine.EventRecovered, at(6)},
		{success(7), statemachine.Status{State: model.StateUp, Successes: 3}, statemachine.EventNone, at(6)},
	}

	r := upRow()
	for i, s := range steps {
		kind := "failure"
		if s.res.Success {
			kind = "success"
		}
		call := fmt.Sprintf("step %d: Apply(..., %s(%d))", i+1, kind, i+1)

		var ev statemachine.Event
		r, ev = mustApply(t, call, r, s.res, defaultThresholds)

		if r.Status != s.wantStatus {
			t.Errorf("%s: Status = %+v, want %+v", call, r.Status, s.wantStatus)
		}
		assertEvent(t, call, ev, s.wantEvent)
		if !r.StateChangedAt.Equal(s.wantStateChangedAt) {
			t.Errorf("%s: StateChangedAt = %s, want %s", call, showTime(r.StateChangedAt), showTime(s.wantStateChangedAt))
		}
	}
}

// [ ] TestApply_ResultsWhilePausedLeaveRowUnchanged
//
//	Down row → Pause → Apply several results (both kinds) → row equals
//	the paused row
func TestApply_ResultsWhilePausedLeaveRowUnchanged(t *testing.T) {
	paused := Pause(downRow(), at(10))
	requireState(t, "Pause(downRow, at(10))", paused, model.StatePaused)

	r := paused
	for i, res := range []Result{success(11), success(12), failure(13), success(14)} {
		call := fmt.Sprintf("result %d: Apply(paused row, success=%v at(%d))", i+1, res.Success, 11+i)

		var ev statemachine.Event
		r, ev = mustApply(t, call, r, res, defaultThresholds)

		assertRow(t, call, r, paused)
		assertEvent(t, call, ev, statemachine.EventNone)
	}
}

// [ ] TestApply_AfterResumeStartsFromScratch
//
//	Down{Failures: 9} row → Pause → Resume → Apply(success) with
//	Recovery: 2 → Unknown{Successes: 1}, not Up, and EventNone (not
//	EventRecovered)
func TestApply_AfterResumeStartsFromScratch(t *testing.T) {
	r := Pause(downRow(), at(10))
	requireState(t, "Pause(downRow, at(10))", r, model.StatePaused)

	r, err := Resume(r, at(20))
	if err != nil {
		t.Fatalf("setup: Resume(paused row, at(20)) error = %v, want nil", err)
	}
	requireState(t, "Resume(paused row, at(20))", r, model.StateUnknown)

	const call = "Apply(resumed row, success(30))"
	got, ev := mustApply(t, call, r, success(30), defaultThresholds)

	want := statemachine.Status{State: model.StateUnknown, Successes: 1}
	if got.Status != want {
		t.Errorf("%s: Status = %+v, want %+v (the old Down streak must not count)", call, got.Status, want)
	}
	assertEvent(t, call, ev, statemachine.EventNone)
}
