package incident

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/checkstatus"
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
	otherNetworkID int64 = 99
	testIncidentID int64 = 5
	testError            = "connection refused"
	firstError           = "timeout"
	testNotes            = "router rebooted by hand"
)

// at returns the time sec seconds after t0.
func at(sec int) time.Time { return t0.Add(time.Duration(sec) * time.Second) }

// ptr returns a pointer to a copy of v.
func ptr[T any](v T) *T { return &v }

// ----------- Fixtures -----------
// Each returns a fresh value with every field filled in, so a stub that
// returns a zero Incident never matches by accident.

// openIncident: open since at(0) after 3 timeouts, with a note on it.
func openIncident() *Incident {
	return &Incident{
		ID:           testIncidentID,
		CheckID:      testCheckID,
		NetworkID:    testNetworkID,
		StartedAt:    at(0),
		FailureCount: 3,
		FirstError:   firstError,
		LastError:    firstError,
		Notes:        testNotes,
	}
}

func down(failures, successes int) statemachine.Status {
	return statemachine.Status{State: model.StateDown, Failures: failures, Successes: successes}
}

func up(failures, successes int) statemachine.Status {
	return statemachine.Status{State: model.StateUp, Failures: failures, Successes: successes}
}

func unknown(failures, successes int) statemachine.Status {
	return statemachine.Status{State: model.StateUnknown, Failures: failures, Successes: successes}
}

func success(sec int) checkstatus.Result {
	return checkstatus.Result{NetworkID: testNetworkID, CheckedAt: at(sec), Success: true, LatencyMs: ptr(float32(15))}
}

func failure(sec int) checkstatus.Result {
	return failureWith(sec, testError)
}

func failureWith(sec int, msg string) checkstatus.Result {
	return checkstatus.Result{NetworkID: testNetworkID, CheckedAt: at(sec), Success: false, Error: msg}
}

// upRow: a healthy check_status row last checked at at(0), for sequences
// driven through checkstatus.Apply.
func upRow() checkstatus.Row {
	return checkstatus.Row{
		CheckID:        testCheckID,
		Status:         up(0, 4),
		LastCheckedAt:  ptr(at(0)),
		LastLatencyMs:  ptr(float32(12)),
		LastNetworkID:  ptr(testNetworkID),
		StateChangedAt: t0.Add(-time.Hour),
	}
}

// ----------- Assertions -----------
// Every assertion takes `call`, a short description of what was called, so
// a failure says where it came from.

// mustDecide calls Decide and stops the test if it returns an error or
// panics. Recovering here means a nil dereference fails only this test,
// instead of aborting the whole run and hiding every result after it.
func mustDecide(t *testing.T, call string, open *Incident, ev statemachine.Event,
	next statemachine.Status, res checkstatus.Result) Action {
	t.Helper()
	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("%s panicked: %v", call, p)
		}
	}()
	got, err := Decide(open, testCheckID, ev, next, res)
	if err != nil {
		t.Fatalf("%s: error = %v, want nil", call, err)
	}
	return got
}

func assertKind(t *testing.T, call string, got, want ActionKind) {
	t.Helper()
	if got != want {
		t.Errorf("%s: Kind = %s, want %s", call, showKind(got), showKind(want))
	}
}

// requireKind stops the test when the action kind is wrong, for tests whose
// later checks only make sense for that kind.
func requireKind(t *testing.T, call string, got, want ActionKind) {
	t.Helper()
	if got != want {
		t.Fatalf("%s: Kind = %s, want %s", call, showKind(got), showKind(want))
	}
}

// assertAction reports a wrong kind and each wrong field of the incident,
// one per line.
func assertAction(t *testing.T, call string, got, want Action) {
	t.Helper()
	assertKind(t, call, got.Kind, want.Kind)
	if diff := diffIncidents(got.Incident, want.Incident); diff != "" {
		t.Errorf("%s returned the wrong incident:\n%s", call, diff)
	}
}

// assertNone checks for ActionNone with a zero Incident.
func assertNone(t *testing.T, call string, got Action) {
	t.Helper()
	assertAction(t, call, got, Action{Kind: ActionNone})
}

func showKind(k ActionKind) string {
	switch k {
	case ActionNone:
		return "ActionNone"
	case ActionOpen:
		return "ActionOpen"
	case ActionUpdate:
		return "ActionUpdate"
	case ActionResolve:
		return "ActionResolve"
	default:
		return fmt.Sprintf("ActionKind(%d)", int(k))
	}
}

// diffIncidents returns one "Field: got X, want Y" line per differing field,
// or "" if they match. ResolvedAt is compared by the time it points to.
func diffIncidents(got, want Incident) string {
	var b strings.Builder
	field := func(name, g, w string) {
		if g != w {
			fmt.Fprintf(&b, "    %-14s got %s, want %s\n", name+":", g, w)
		}
	}
	field("ID", fmt.Sprint(got.ID), fmt.Sprint(want.ID))
	field("CheckID", fmt.Sprint(got.CheckID), fmt.Sprint(want.CheckID))
	field("NetworkID", fmt.Sprint(got.NetworkID), fmt.Sprint(want.NetworkID))
	field("StartedAt", showTime(got.StartedAt), showTime(want.StartedAt))
	field("ResolvedAt", showTimePtr(got.ResolvedAt), showTimePtr(want.ResolvedAt))
	field("FailureCount", fmt.Sprint(got.FailureCount), fmt.Sprint(want.FailureCount))
	field("FirstError", fmt.Sprintf("%q", got.FirstError), fmt.Sprintf("%q", want.FirstError))
	field("LastError", fmt.Sprintf("%q", got.LastError), fmt.Sprintf("%q", want.LastError))
	field("Notes", fmt.Sprintf("%q", got.Notes), fmt.Sprintf("%q", want.Notes))
	return strings.TrimRight(b.String(), "\n")
}

func showTimePtr(p *time.Time) string {
	if p == nil {
		return "nil"
	}
	return showTime(*p)
}

// showTime prints a time as an offset from t0 (e.g. "at(10)").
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
