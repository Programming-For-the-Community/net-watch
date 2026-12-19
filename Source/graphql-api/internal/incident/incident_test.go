package incident

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/checkstatus"
	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/statemachine"
)

// ============================================================================
// Implementation order: 3 of 10
// Depends on: statemachine.Event, checkstatus.Result (#2)
// Unblocks:   notify.Build (#4)
// ============================================================================
//
// Decide works out what to do with the incidents table after one result. It
// returns a description of the write and doesn't touch the DB, so the
// caller does the insert/update in the same transaction as check_status.
//
// Suggested API (internal/incident/decide.go):
//
//	// Incident mirrors incidents (DB/tables/050_incidents.sql).
//	type Incident struct {
//		ID           int64
//		CheckID      int64
//		NetworkID    int64
//		StartedAt    time.Time
//		ResolvedAt   *time.Time
//		FailureCount int
//		FirstError   string
//		LastError    string
//		Notes        string
//	}
//
//	type ActionKind int
//
//	const (
//		ActionNone    ActionKind = iota
//		ActionOpen               // INSERT a new incident
//		ActionUpdate             // UPDATE the open incident's counters/error
//		ActionResolve            // set resolved_at on the open incident
//	)
//
//	type Action struct {
//		Kind     ActionKind
//		Incident Incident // row to write; zero value for ActionNone
//	}
//
//	func Decide(open *Incident, checkID int64, ev statemachine.Event,
//		next statemachine.Status, res checkstatus.Result) (Action, error)
//
//	func OnPause(open *Incident, at time.Time) Action
//
// Action.Incident is always the whole row as it should be after the write:
// for ActionOpen, ID is 0 (the DB assigns it); for ActionUpdate and
// ActionResolve, it is the open incident with the changed fields applied.
//
// Sentinels these tests expect (internal/incident/errors.go):
//
//	var (
//		ErrIncidentAlreadyOpen   = errors.New("check already has an open incident")
//		ErrIncidentWrongCheck    = errors.New("open incident belongs to a different check")
//		ErrIncidentNotOpen       = errors.New("incident passed as open is already resolved")
//		ErrResolvedBeforeStarted = errors.New("incident would be resolved before it started")
//	)
//
// On any error Decide returns Action{} (ActionNone, zero Incident), so a
// caller that ignores the error still writes nothing.

// ----------- Opening -----------

// openAtThreshold is the call every opening test makes: the 3rd failure at
// at(10), on otherNetworkID, trips the check with no incident open.
func openAtThreshold(t *testing.T) (Action, string) {
	t.Helper()
	const call = "Decide(nil, 42, EventWentDown, Down{Failures: 3}, failure(10) on network 99)"
	res := failure(10)
	res.NetworkID = otherNetworkID
	return mustDecide(t, call, nil, statemachine.EventWentDown, down(3, 0), res), call
}

// [ ] TestDecide_WentDownWithNoOpenIncidentOpensOne
//
//	ActionOpen with the whole new row: ID 0 (the DB assigns it), not resolved,
//	no notes.
func TestDecide_WentDownWithNoOpenIncidentOpensOne(t *testing.T) {
	got, call := openAtThreshold(t)

	assertAction(t, call, got, Action{
		Kind: ActionOpen,
		Incident: Incident{
			CheckID:      testCheckID,
			NetworkID:    otherNetworkID,
			StartedAt:    at(10),
			FailureCount: 3,
			FirstError:   testError,
			LastError:    testError,
		},
	})
}

// [ ] TestDecide_OpenedIncidentHasCheckAndNetworkFromResult
//
//	CheckID from the checkID argument, NetworkID from res.NetworkID.
func TestDecide_OpenedIncidentHasCheckAndNetworkFromResult(t *testing.T) {
	got, call := openAtThreshold(t)

	if got.Incident.CheckID != testCheckID {
		t.Errorf("%s: CheckID = %d, want %d", call, got.Incident.CheckID, testCheckID)
	}
	if got.Incident.NetworkID != otherNetworkID {
		t.Errorf("%s: NetworkID = %d, want %d (the result's network)", call, got.Incident.NetworkID, otherNetworkID)
	}
}

// [ ] TestDecide_OpenedIncidentFailureCountIsStreakLength
//
//	== next.Failures, which equals the failure threshold. Decide isn't given
//	the thresholds, so the count must come from next, not a constant.
func TestDecide_OpenedIncidentFailureCountIsStreakLength(t *testing.T) {
	for _, failures := range []int{1, 3, 5} {
		call := fmt.Sprintf("Decide(nil, 42, EventWentDown, Down{Failures: %d}, failure(10))", failures)

		got := mustDecide(t, call, nil, statemachine.EventWentDown, down(failures, 0), failure(10))

		if got.Incident.FailureCount != failures {
			t.Errorf("%s: FailureCount = %d, want %d", call, got.Incident.FailureCount, failures)
		}
	}
}

// [ ] TestDecide_OpenedIncidentFirstAndLastErrorAreResultError
func TestDecide_OpenedIncidentFirstAndLastErrorAreResultError(t *testing.T) {
	got, call := openAtThreshold(t)

	if got.Incident.FirstError != testError {
		t.Errorf("%s: FirstError = %q, want %q", call, got.Incident.FirstError, testError)
	}
	if got.Incident.LastError != testError {
		t.Errorf("%s: LastError = %q, want %q", call, got.Incident.LastError, testError)
	}
}

// Decided: StartedAt is the CheckedAt of the result that reached the
// threshold. It's exact ("confirmed down at") and doesn't need the interval
// passed in.
// [ ] TestDecide_OpenedIncidentStartedAtIsResultTime
func TestDecide_OpenedIncidentStartedAtIsResultTime(t *testing.T) {
	got, call := openAtThreshold(t)

	if !got.Incident.StartedAt.Equal(at(10)) {
		t.Errorf("%s: StartedAt = %s, want at(10)", call, showTime(got.Incident.StartedAt))
	}
	if got.Incident.ResolvedAt != nil {
		t.Errorf("%s: ResolvedAt = %s, want nil", call, showTimePtr(got.Incident.ResolvedAt))
	}
}

// ----------- While down -----------

// [ ] TestDecide_FailureWhileDownUpdatesOpenIncident
//
//	ActionUpdate, FailureCount+1, LastError = res.Error
func TestDecide_FailureWhileDownUpdatesOpenIncident(t *testing.T) {
	const call = "Decide(open incident with 3 failures, 42, EventNone, Down{Failures: 4}, failure(10))"

	got := mustDecide(t, call, openIncident(), statemachine.EventNone, down(4, 0), failure(10))

	want := *openIncident()
	want.FailureCount = 4
	want.LastError = testError
	assertAction(t, call, got, Action{Kind: ActionUpdate, Incident: want})
}

// [ ] TestDecide_UpdateKeepsFirstErrorAndStartedAt
func TestDecide_UpdateKeepsFirstErrorAndStartedAt(t *testing.T) {
	const call = "Decide(open incident started at(0) with \"timeout\", 42, EventNone, Down{Failures: 4}, failure(10))"

	got := mustDecide(t, call, openIncident(), statemachine.EventNone, down(4, 0), failure(10))
	requireKind(t, call, got.Kind, ActionUpdate)

	if got.Incident.FirstError != firstError {
		t.Errorf("%s: FirstError = %q, want %q (the first error must not move)", call, got.Incident.FirstError, firstError)
	}
	if !got.Incident.StartedAt.Equal(at(0)) {
		t.Errorf("%s: StartedAt = %s, want at(0)", call, showTime(got.Incident.StartedAt))
	}
}

// Decided: an incident's NetworkID is the network it was opened on. A later
// failure seen from another network doesn't move it.
// [ ] TestDecide_UpdateKeepsIncidentNetwork
func TestDecide_UpdateKeepsIncidentNetwork(t *testing.T) {
	const call = "Decide(open incident on network 7, 42, EventNone, Down{Failures: 4}, failure(10) on network 99)"
	res := failure(10)
	res.NetworkID = otherNetworkID

	got := mustDecide(t, call, openIncident(), statemachine.EventNone, down(4, 0), res)
	requireKind(t, call, got.Kind, ActionUpdate)

	if got.Incident.NetworkID != testNetworkID {
		t.Errorf("%s: NetworkID = %d, want %d (the network the incident opened on)", call, got.Incident.NetworkID, testNetworkID)
	}
}

// [ ] TestDecide_UpdateCountsEveryFailureOfTheIncident
//
//	FailureCount is the incident's total, not the current streak. A success
//	partway through an outage resets next.Failures to 0, so the next failure
//	arrives with Down{Failures: 1}; the incident's count must still go up by
//	one, from 5 to 6, not drop to 1.
func TestDecide_UpdateCountsEveryFailureOfTheIncident(t *testing.T) {
	const call = "Decide(open incident with 5 failures, 42, EventNone, Down{Failures: 1}, failure(10))"
	open := openIncident()
	open.FailureCount = 5

	got := mustDecide(t, call, open, statemachine.EventNone, down(1, 0), failure(10))
	requireKind(t, call, got.Kind, ActionUpdate)

	if got.Incident.FailureCount != 6 {
		t.Errorf("%s: FailureCount = %d, want 6 (open.FailureCount + 1, not next.Failures)", call, got.Incident.FailureCount)
	}
}

// Decided: a failure while Down with no open incident (deleted by hand, or
// older data) is ActionNone without an error, the same as Recovered with no
// open incident. There is no row to update, and opening one here would give
// it the wrong StartedAt and FailureCount.
// [ ] TestDecide_FailureWhileDownWithNoOpenIncidentIsNone
func TestDecide_FailureWhileDownWithNoOpenIncidentIsNone(t *testing.T) {
	const call = "Decide(nil, 42, EventNone, Down{Failures: 4}, failure(10))"

	got := mustDecide(t, call, nil, statemachine.EventNone, down(4, 0), failure(10))

	assertNone(t, call, got)
}

// [ ] TestDecide_PausedIsNone
//
//	Apply returns EventNone for a result that arrives after a pause. Decide
//	must not treat it as a failure while down, whether or not an incident is
//	still open.
func TestDecide_PausedIsNone(t *testing.T) {
	cases := []struct {
		name string
		open *Incident
		res  checkstatus.Result
	}{
		{"failure_no_open_incident", nil, failure(10)},
		{"failure_with_open_incident", openIncident(), failure(10)},
		{"success_no_open_incident", nil, success(10)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			call := fmt.Sprintf("Decide(open=%v, 42, EventNone, Paused, success=%v)", c.open != nil, c.res.Success)

			got := mustDecide(t, call, c.open, statemachine.EventNone, statemachine.Pause(), c.res)

			assertNone(t, call, got)
		})
	}
}

// [ ] TestDecide_SuccessWhileDownBelowRecoveryIsNone
//
//	Down{Successes: 1} building toward recovery: nothing to write
func TestDecide_SuccessWhileDownBelowRecoveryIsNone(t *testing.T) {
	const call = "Decide(open incident, 42, EventNone, Down{Successes: 1}, success(10))"

	got := mustDecide(t, call, openIncident(), statemachine.EventNone, down(0, 1), success(10))

	assertNone(t, call, got)
}

// [ ] TestDecide_UpdateDoesNotMutateTheInput
//
//	the *Incident passed in is unchanged after Decide, for every kind of
//	write that starts from it
func TestDecide_UpdateDoesNotMutateTheInput(t *testing.T) {
	cases := []struct {
		name string
		call string
		ev   statemachine.Event
		next statemachine.Status
		res  checkstatus.Result
	}{
		{"update", "Decide(open, 42, EventNone, Down{Failures: 4}, failure(10))",
			statemachine.EventNone, down(4, 0), failure(10)},
		{"resolve", "Decide(open, 42, EventRecovered, Up{Successes: 2}, success(10))",
			statemachine.EventRecovered, up(0, 2), success(10)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			open := openIncident()

			mustDecide(t, c.call, open, c.ev, c.next, c.res)

			if diff := diffIncidents(*open, *openIncident()); diff != "" {
				t.Errorf("%s changed the incident passed in:\n%s", c.call, diff)
			}
		})
	}
}

// ----------- Resolving -----------

// [ ] TestDecide_RecoveredResolvesOpenIncident
//
//	ActionResolve with the open incident and ResolvedAt set; everything else,
//	including FailureCount and LastError, is kept.
func TestDecide_RecoveredResolvesOpenIncident(t *testing.T) {
	const call = "Decide(open incident, 42, EventRecovered, Up{Successes: 2}, success(10))"

	got := mustDecide(t, call, openIncident(), statemachine.EventRecovered, up(0, 2), success(10))

	want := *openIncident()
	want.ResolvedAt = ptr(at(10))
	assertAction(t, call, got, Action{Kind: ActionResolve, Incident: want})
}

// [ ] TestDecide_ResolvedAtIsResultTime
func TestDecide_ResolvedAtIsResultTime(t *testing.T) {
	const call = "Decide(open incident, 42, EventRecovered, Up{Successes: 2}, success(25))"

	got := mustDecide(t, call, openIncident(), statemachine.EventRecovered, up(0, 2), success(25))
	requireKind(t, call, got.Kind, ActionResolve)

	if got.Incident.ResolvedAt == nil || !got.Incident.ResolvedAt.Equal(at(25)) {
		t.Errorf("%s: ResolvedAt = %s, want at(25)", call, showTimePtr(got.Incident.ResolvedAt))
	}
}

// [ ] TestDecide_ResolvedAtBeforeStartedAtReturnsError
//
//	DB constraint incidents_time_order_ck would reject it anyway
func TestDecide_ResolvedAtBeforeStartedAtReturnsError(t *testing.T) {
	const call = "Decide(open incident started at(100), 42, EventRecovered, Up{Successes: 2}, success(50))"
	open := openIncident()
	open.StartedAt = at(100)

	got, err := Decide(open, testCheckID, statemachine.EventRecovered, up(0, 2), success(50))

	assertErrorAndNone(t, call, got, err, ErrResolvedBeforeStarted)
}

// ----------- Nothing to do -----------

// [ ] TestDecide_CameUpIsNone
//
//	Unknown → Up is a check's first decision, not the end of an outage.
func TestDecide_CameUpIsNone(t *testing.T) {
	const call = "Decide(nil, 42, EventCameUp, Up{Successes: 2}, success(10))"

	got := mustDecide(t, call, nil, statemachine.EventCameUp, up(0, 2), success(10))

	assertNone(t, call, got)
}

// [ ] TestDecide_NoneWhileUpIsNone
//
//	a failure below the threshold doesn't open anything yet
func TestDecide_NoneWhileUpIsNone(t *testing.T) {
	cases := []struct {
		name string
		next statemachine.Status
		res  checkstatus.Result
	}{
		{"success", up(0, 5), success(10)},
		{"failure_below_threshold", up(2, 0), failure(10)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			call := fmt.Sprintf("Decide(nil, 42, EventNone, %+v, success=%v)", c.next, c.res.Success)

			got := mustDecide(t, call, nil, statemachine.EventNone, c.next, c.res)

			assertNone(t, call, got)
		})
	}
}

// [ ] TestDecide_NoneWhileUnknownIsNone
func TestDecide_NoneWhileUnknownIsNone(t *testing.T) {
	cases := []struct {
		name string
		next statemachine.Status
		res  checkstatus.Result
	}{
		{"success", unknown(0, 1), success(10)},
		{"failure", unknown(2, 0), failure(10)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			call := fmt.Sprintf("Decide(nil, 42, EventNone, %+v, success=%v)", c.next, c.res.Success)

			got := mustDecide(t, call, nil, statemachine.EventNone, c.next, c.res)

			assertNone(t, call, got)
		})
	}
}

// ----------- Inconsistent input -----------

// [ ] TestDecide_WentDownWithOpenIncidentReturnsError
//
//	incidents_one_open_per_check_uq would reject a second open incident
func TestDecide_WentDownWithOpenIncidentReturnsError(t *testing.T) {
	const call = "Decide(open incident, 42, EventWentDown, Down{Failures: 3}, failure(10))"

	got, err := Decide(openIncident(), testCheckID, statemachine.EventWentDown, down(3, 0), failure(10))

	assertErrorAndNone(t, call, got, err, ErrIncidentAlreadyOpen)
}

// [ ] TestDecide_OpenIncidentForDifferentCheckReturnsError
//
//	whatever the event, an incident for check 99 can't be updated or
//	resolved on behalf of check 42
func TestDecide_OpenIncidentForDifferentCheckReturnsError(t *testing.T) {
	cases := []struct {
		name string
		ev   statemachine.Event
		next statemachine.Status
		res  checkstatus.Result
	}{
		{"failure_while_down", statemachine.EventNone, down(4, 0), failure(10)},
		{"recovered", statemachine.EventRecovered, up(0, 2), success(10)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			call := fmt.Sprintf("Decide(incident for check 99, 42, %v, %+v, success=%v)", c.ev, c.next, c.res.Success)
			open := openIncident()
			open.CheckID = 99

			got, err := Decide(open, testCheckID, c.ev, c.next, c.res)

			assertErrorAndNone(t, call, got, err, ErrIncidentWrongCheck)
		})
	}
}

// [ ] TestDecide_ResolvedIncidentPassedAsOpenReturnsError
func TestDecide_ResolvedIncidentPassedAsOpenReturnsError(t *testing.T) {
	cases := []struct {
		name string
		ev   statemachine.Event
		next statemachine.Status
		res  checkstatus.Result
	}{
		{"failure_while_down", statemachine.EventNone, down(4, 0), failure(10)},
		{"recovered", statemachine.EventRecovered, up(0, 2), success(10)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			call := fmt.Sprintf("Decide(incident resolved at(5), 42, %v, %+v, success=%v)", c.ev, c.next, c.res.Success)
			open := openIncident()
			open.ResolvedAt = ptr(at(5))

			got, err := Decide(open, testCheckID, c.ev, c.next, c.res)

			assertErrorAndNone(t, call, got, err, ErrIncidentNotOpen)
		})
	}
}

// Decided: Recovered with no open incident (deleted by hand, or older data)
// is ActionNone without an error. The check really did recover, and there's
// nothing to resolve.
// [ ] TestDecide_RecoveredWithNoOpenIncidentIsNone
func TestDecide_RecoveredWithNoOpenIncidentIsNone(t *testing.T) {
	const call = "Decide(nil, 42, EventRecovered, Up{Successes: 2}, success(10))"

	got := mustDecide(t, call, nil, statemachine.EventRecovered, up(0, 2), success(10))

	assertNone(t, call, got)
}

func assertErrorAndNone(t *testing.T, call string, got Action, err, wantErr error) {
	t.Helper()
	if !errors.Is(err, wantErr) {
		t.Errorf("%s: error = %v, want an error wrapping %q", call, err, wantErr)
	}
	assertNone(t, call, got)
}

// ----------- Pausing (answers the open question in pause_test.go) -----------
// Resume resets to Unknown, so if a Down check is paused with its incident
// left open, the next WentDown after resuming would try to open a second
// incident and hit incidents_one_open_per_check_uq.
// Decided: OnPause resolves the open incident and notes why.

// [ ] TestOnPause_OpenIncidentIsResolvedAtPauseTime
//
//	ActionResolve, ResolvedAt == at, every other field except Notes kept
//	(Notes is checked below), and the input is not mutated.
func TestOnPause_OpenIncidentIsResolvedAtPauseTime(t *testing.T) {
	const call = "OnPause(open incident, at(100))"
	open := openIncident()

	got := OnPause(open, at(100))

	want := *openIncident()
	want.ResolvedAt = ptr(at(100))
	want.Notes = got.Incident.Notes // checked by TestOnPause_ResolvedIncidentNotesThatItWasPaused
	assertAction(t, call, got, Action{Kind: ActionResolve, Incident: want})

	if diff := diffIncidents(*open, *openIncident()); diff != "" {
		t.Errorf("%s changed the incident passed in:\n%s", call, diff)
	}
}

// [ ] TestOnPause_ResolvedIncidentNotesThatItWasPaused
//
//	Notes mentions the pause, and a note someone already wrote is kept at
//	the start rather than overwritten. With no earlier note, Notes doesn't
//	start with a separator such as "; ".
//
// Decided: the pause time is written as RFC 3339 in UTC (e.g.
// "2026-01-01T12:01:40Z"), so it is unambiguous whatever zone `at` is in.
// The test passes `at` in UTC-5 to check the conversion.
func TestOnPause_ResolvedIncidentNotesThatItWasPaused(t *testing.T) {
	pausedAt := at(100).In(time.FixedZone("UTC-5", -5*60*60))
	wantTime := at(100).UTC().Format(time.RFC3339)

	cases := []struct {
		name  string
		notes string
	}{
		{"no_existing_notes", ""},
		{"keeps_existing_notes", testNotes},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			call := fmt.Sprintf("OnPause(open incident with Notes %q, at(100) in UTC-5)", c.notes)
			open := openIncident()
			open.Notes = c.notes

			got := OnPause(open, pausedAt)
			requireKind(t, call, got.Kind, ActionResolve)
			notes := got.Incident.Notes

			if !strings.Contains(strings.ToLower(notes), "paused") {
				t.Errorf("%s: Notes = %q, want it to mention that the check was paused", call, notes)
			}
			if !strings.Contains(notes, wantTime) {
				t.Errorf("%s: Notes = %q, want it to contain the pause time as %q (RFC 3339, UTC)", call, notes, wantTime)
			}
			if c.notes == "" {
				if trimmed := strings.TrimLeft(notes, ";, "); trimmed != notes {
					t.Errorf("%s: Notes = %q, want no leading separator when there was no earlier note", call, notes)
				}
			} else if !strings.HasPrefix(notes, c.notes) {
				t.Errorf("%s: Notes = %q, want it to start with the earlier note %q", call, notes, c.notes)
			}
		})
	}
}

// [ ] TestOnPause_NoOpenIncidentIsNone
func TestOnPause_NoOpenIncidentIsNone(t *testing.T) {
	assertNone(t, "OnPause(nil, at(100))", OnPause(nil, at(100)))
}

// ----------- Sequences -----------

// [ ] TestDecide_FullOutageProducesOpenThenUpdatesThenResolve
//
//	drive with checkstatus.Apply; expect exactly one Open, one Update per
//	extra failure, one Resolve, and nothing else. A success partway through
//	resets the streak but not the incident's FailureCount. The test plays the DB:
//	it gives the opened incident an ID, keeps each written row as the open
//	incident, and drops it once resolved.
func TestDecide_FullOutageProducesOpenThenUpdatesThenResolve(t *testing.T) {
	// Failure: 3, Recovery: 2 → opens at(3), updates at(4), one success at(5)
	// that doesn't recover, updates at(6) (streak back to 1, incident at 5
	// failures), resolves at(8).
	steps := []struct {
		res  checkstatus.Result
		want ActionKind
	}{
		{failureWith(1, firstError), ActionNone},
		{failureWith(2, firstError), ActionNone},
		{failureWith(3, firstError), ActionOpen},
		{failureWith(4, firstError), ActionUpdate},
		{success(5), ActionNone},
		{failureWith(6, testError), ActionUpdate},
		{success(7), ActionNone},
		{success(8), ActionResolve},
		{success(9), ActionNone},
	}

	var (
		row      = upRow()
		open     *Incident
		resolved *Incident
		counts   = map[ActionKind]int{}
	)
	for i, s := range steps {
		call := fmt.Sprintf("step %d: Decide after Apply(..., success=%v at(%d))", i+1, s.res.Success, i+1)

		var ev statemachine.Event
		var err error
		row, ev, err = checkstatus.Apply(row, s.res, defaultThresholds)
		if err != nil {
			t.Fatalf("setup: step %d: checkstatus.Apply error = %v, want nil (fix checkstatus first)", i+1, err)
		}

		got := mustDecide(t, call, open, ev, row.Status, s.res)
		assertKind(t, call, got.Kind, s.want)
		counts[got.Kind]++

		switch got.Kind {
		case ActionOpen:
			inserted := got.Incident
			inserted.ID = testIncidentID
			open = &inserted
		case ActionUpdate:
			updated := got.Incident
			open = &updated
		case ActionResolve:
			done := got.Incident
			resolved = &done
			open = nil
		case ActionNone:
		}
	}

	wantCounts := map[ActionKind]int{ActionNone: 5, ActionOpen: 1, ActionUpdate: 2, ActionResolve: 1}
	for _, k := range []ActionKind{ActionNone, ActionOpen, ActionUpdate, ActionResolve} {
		if counts[k] != wantCounts[k] {
			t.Errorf("%s count = %d, want %d", showKind(k), counts[k], wantCounts[k])
		}
	}

	if resolved == nil {
		t.Fatal("the outage was never resolved")
	}
	want := Incident{
		ID:           testIncidentID,
		CheckID:      testCheckID,
		NetworkID:    testNetworkID,
		StartedAt:    at(3),
		ResolvedAt:   ptr(at(8)),
		FailureCount: 5,
		FirstError:   firstError,
		LastError:    testError,
	}
	if diff := diffIncidents(*resolved, want); diff != "" {
		t.Errorf("resolved incident is wrong:\n%s", diff)
	}
}
