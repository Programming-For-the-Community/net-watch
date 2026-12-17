package checkstatus

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/model"
	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/statemachine"
)

var (
	defaultThresholds = statemachine.Thresholds{Failure: 3, Recovery: 2}

	// t0 is the reference time for every test; at(n) is n seconds after it.
	t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
)

const (
	testCheckID    int64 = 42
	testNetworkID  int64 = 7
	testIncidentID int64 = 5
	testError            = "connection refused"
)

// at returns the time sec seconds after t0, so tests can use a readable,
// fixed timeline instead of time.Now().
func at(sec int) time.Time { return t0.Add(time.Duration(sec) * time.Second) }

// ptr returns a pointer to a copy of v. Go has no &12 or &at(0), so this is
// how a test fills a pointer field in a struct literal.
func ptr[T any](v T) *T { return &v }

// ----------- Fixtures -----------
// Each returns a fresh row with every column it can have filled in, so a
// stub that returns Row{} never matches by accident.

// upRow: healthy, last checked at at(0) with 12 ms, state set an hour ago.
func upRow() Row {
	return Row{
		CheckID:        testCheckID,
		Status:         statemachine.Status{State: model.StateUp, Successes: 4},
		LastCheckedAt:  ptr(at(0)),
		LastLatencyMs:  ptr(float32(12)),
		LastNetworkID:  ptr(testNetworkID),
		StateChangedAt: t0.Add(-time.Hour),
	}
}

// downRow: in an open incident, last checked at at(0) with a timeout.
func downRow() Row {
	return Row{
		CheckID:           testCheckID,
		Status:            statemachine.Status{State: model.StateDown, Failures: 9},
		LastCheckedAt:     ptr(at(0)),
		LastError:         ptr("timeout"),
		LastNetworkID:     ptr(testNetworkID),
		StateChangedAt:    t0.Add(-time.Hour),
		CurrentIncidentID: ptr(testIncidentID),
	}
}

// pausedRow: paused at at(-30), built by hand so tests of Apply and Resume
// don't depend on Pause being implemented.
func pausedRow() Row {
	r := upRow()
	r.Status = statemachine.Pause()
	r.StateChangedAt = at(-30)
	return r
}

func success(sec int) Result {
	return Result{NetworkID: testNetworkID, CheckedAt: at(sec), Success: true, LatencyMs: ptr(float32(15))}
}

func failure(sec int) Result {
	return Result{NetworkID: testNetworkID, CheckedAt: at(sec), Success: false, Error: testError}
}

// ----------- Assertions -----------
// Every assertion takes `call`, a short description of what was called
// (e.g. "Apply(upRow, failure(10))"), so a failure says where it came from.

// mustApply calls Apply and stops the test if it returns an error.
func mustApply(t *testing.T, call string, r Row, res Result, th statemachine.Thresholds) (Row, statemachine.Event) {
	t.Helper()
	got, ev, err := Apply(r, res, th)
	if err != nil {
		t.Fatalf("%s: error = %v, want nil", call, err)
	}
	return got, ev
}

// assertRow reports each field where got differs from want, one per line:
//
//	Apply(upRow, success(10)) returned the wrong row:
//	    LastError:     got "old error", want nil
//	    LastLatencyMs: got nil, want 15
func assertRow(t *testing.T, call string, got, want Row) {
	t.Helper()
	if diff := diffRows(got, want); diff != "" {
		t.Errorf("%s returned the wrong row:\n%s", call, diff)
	}
}

func assertEvent(t *testing.T, call string, got, want statemachine.Event) {
	t.Helper()
	if got != want {
		t.Errorf("%s: event = %v, want %v", call, got, want)
	}
}

// requireState stops the test when a setup step didn't produce the state the
// rest of the test relies on, so it fails once with the real cause instead of
// many times with misleading ones.
func requireState(t *testing.T, step string, r Row, want model.CheckState) {
	t.Helper()
	if r.Status.State != want {
		t.Fatalf("setup: %s left State = %q, want %q (fix the tests for that function first)", step, r.Status.State, want)
	}
}

// diffRows returns one "Field: got X, want Y" line per differing field, or ""
// if the rows match. Pointers are compared by the value they point to.
func diffRows(got, want Row) string {
	var b strings.Builder
	field := func(name, g, w string) {
		if g != w {
			fmt.Fprintf(&b, "    %-18s got %s, want %s\n", name+":", g, w)
		}
	}
	field("CheckID", fmt.Sprint(got.CheckID), fmt.Sprint(want.CheckID))
	field("Status", fmt.Sprintf("%+v", got.Status), fmt.Sprintf("%+v", want.Status))
	field("LastCheckedAt", show(got.LastCheckedAt), show(want.LastCheckedAt))
	field("LastLatencyMs", show(got.LastLatencyMs), show(want.LastLatencyMs))
	field("LastError", show(got.LastError), show(want.LastError))
	field("LastNetworkID", show(got.LastNetworkID), show(want.LastNetworkID))
	field("StateChangedAt", showTime(got.StateChangedAt), showTime(want.StateChangedAt))
	field("CurrentIncidentID", show(got.CurrentIncidentID), show(want.CurrentIncidentID))
	return strings.TrimRight(b.String(), "\n")
}

// show formats a pointer field as "nil" or its value; strings are quoted and
// times are shown relative to t0.
func show[T any](p *T) string {
	if p == nil {
		return "nil"
	}
	switch v := any(*p).(type) {
	case string:
		return fmt.Sprintf("%q", v)
	case time.Time:
		return showTime(v)
	default:
		return fmt.Sprint(v)
	}
}

// showTime prints a time as an offset from t0 (e.g. "at(10)"), which matches
// how the tests build times; the zero time is called out explicitly.
func showTime(tm time.Time) string {
	if tm.IsZero() {
		return "zero time"
	}
	d := tm.Sub(t0)
	if d%time.Second == 0 && d > -24*time.Hour && d < 24*time.Hour {
		return fmt.Sprintf("at(%d)", int(d/time.Second))
	}
	return tm.String()
}
