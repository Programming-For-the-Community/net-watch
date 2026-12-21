package notify

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/incident"
	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/statemachine"
)

// ============================================================================
// Implementation order: 4 of 10
// Depends on: statemachine.Event, incident.Incident (#3)
// Unblocks:   the GraphQL subscription payload / Electron native notifications
// ============================================================================
//
// Build turns an event into the text of a desktop notification. Keeping it in
// Go means the UI, tray and AI assistant all describe an outage the same way.
//
// Suggested API (internal/notify/notify.go):
//
//	type Severity int
//
//	const (
//		SeverityInfo Severity = iota
//		SeverityCritical
//	)
//
//	type Subject struct {
//		CheckID    int64
//		DeviceName string
//		CheckName  string
//	}
//
//	type Notification struct {
//		Key      string // same for a check's down and recovery, e.g. "check:42"
//		Title    string
//		Body     string
//		Severity Severity
//	}
//
//	// ok is false when the event shouldn't notify.
//	func Build(ev statemachine.Event, s Subject, inc *incident.Incident) (n Notification, ok bool)
//
// The plan had a now time.Time parameter; it was dropped because the outage
// duration comes from the incident, not from when Build runs.
//
//	func FormatDuration(d time.Duration) string
//
// What the rest of the app means for Build (schema in Source/DB/tables):
//
//   - Device names are unique only per network, check names only per device
//     (030_devices.sql, 040_checks.sql), and a device can be renamed while it
//     is down. The Key must therefore come from the check ID alone.
//   - A device has several checks, and the title names only the device, so
//     the body must say which check went down or recovered.
//   - incidents.last_error is nullable (050_incidents.sql): it reaches Go as
//     "". It holds raw checker output, which can be long, multi-line and
//     non-ASCII.
//   - inc is the row the caller is about to write to the incidents table, so
//     Build must not modify it. inc may be nil (lookup failed), and Build
//     must still notify without panicking.
//   - SeverityInfo is the zero value, so a test can't tell "set to Info" from
//     "never set" by Severity alone; the Info tests also check the rest of the
//     notification.
//   - When ok is false Build returns Notification{}, so a caller that ignores
//     ok has nothing to show (same convention as incident.Decide on error).
//   - The outage duration is inc.ResolvedAt - inc.StartedAt, not the time
//     since StartedAt: incident.Decide sets ResolvedAt from the result that
//     recovered the check, and a notification sent late must still report
//     how long the outage lasted. The fixtures start at t0, long before the
//     real clock, so a Build that reads time.Now gets the duration wrong.

// ----------- Fixtures -----------

const (
	testCheckID   int64 = 42
	otherCheckID  int64 = 43
	testDevice          = "NAS"
	testCheckName       = "Ping"
	otherCheck          = "HTTP"
	firstError          = "timeout"
	lastError           = "connection refused"

	// DECIDE (resolved; raised from the plan's 200): error text in the body is
	// cut to maxErrorRunes runes followed by the ellipsis, i.e. at most
	// maxErrorRunes+1 runes of error text.
	maxErrorRunes = 500
	ellipsis      = "…"

	// tailMarker is placed past the limit in truncation tests and must not
	// reach the body.
	tailMarker = "TAILMARKER"

	// outage is how long the incident in recovered() lasted.
	outage = 12 * time.Minute
)

// t0 is when every fixture incident started. It is far from the real clock,
// so a duration taken from time.Now instead of ResolvedAt is months long.
var t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func downTitle(name string) string { return name + " is down" }
func upTitle(name string) string   { return name + " is back up" }
func after(d string) string        { return "after " + d }

func subject() Subject {
	return Subject{CheckID: testCheckID, DeviceName: testDevice, CheckName: testCheckName}
}

// openIncident: the incident for check 42, open since t0. FirstError and
// LastError differ, so a body showing the wrong one fails.
func openIncident() *incident.Incident {
	return &incident.Incident{
		ID:           5,
		CheckID:      testCheckID,
		NetworkID:    7,
		StartedAt:    t0,
		FailureCount: 3,
		FirstError:   firstError,
		LastError:    lastError,
		Notes:        "router rebooted by hand",
	}
}

// resolvedIncident: openIncident as incident.Decide resolves it, d after
// it started.
func resolvedIncident(d time.Duration) *incident.Incident {
	inc := openIncident()
	resolved := t0.Add(d)
	inc.ResolvedAt = &resolved
	return inc
}

// withLastError returns openIncident with LastError replaced.
func withLastError(msg string) *incident.Incident {
	inc := openIncident()
	inc.LastError = msg
	return inc
}

// mustBuild calls Build, turning a panic into a failure of this test only,
// so a nil dereference doesn't abort the whole run.
func mustBuild(t *testing.T, call string, ev statemachine.Event, s Subject,
	inc *incident.Incident) (n Notification, ok bool) {
	t.Helper()
	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("%s panicked: %v", call, p)
		}
	}()
	return Build(ev, s, inc)
}

// buildDown calls Build for EventWentDown and requires ok.
func buildDown(t *testing.T, call string, s Subject, inc *incident.Incident) Notification {
	t.Helper()
	n, ok := mustBuild(t, call, statemachine.EventWentDown, s, inc)
	requireNotifies(t, call, ok)
	return n
}

// buildUp calls Build for EventRecovered and requires ok.
func buildUp(t *testing.T, call string, s Subject, inc *incident.Incident) Notification {
	t.Helper()
	n, ok := mustBuild(t, call, statemachine.EventRecovered, s, inc)
	requireNotifies(t, call, ok)
	return n
}

// wentDown: NAS/Ping goes down at t0 with its open incident.
func wentDown(t *testing.T) (Notification, string) {
	t.Helper()
	const call = "Build(EventWentDown, NAS/Ping, openIncident)"
	return buildDown(t, call, subject(), openIncident()), call
}

// recovered: NAS/Ping's incident is resolved 12 minutes after it started.
func recovered(t *testing.T) (Notification, string) {
	t.Helper()
	const call = "Build(EventRecovered, NAS/Ping, resolved after 12m)"
	return buildUp(t, call, subject(), resolvedIncident(outage)), call
}

// ----------- Assertions -----------

func requireNotifies(t *testing.T, call string, ok bool) {
	t.Helper()
	if !ok {
		t.Fatalf("%s: ok = false, want true", call)
	}
}

func assertNoNotification(t *testing.T, call string, n Notification, ok bool) {
	t.Helper()
	if ok {
		t.Errorf("%s: ok = true, want false", call)
	}
	if n != (Notification{}) {
		t.Errorf("%s: Notification = %s, want zero value", call, showNotification(n))
	}
}

func assertTitle(t *testing.T, call string, n Notification, want string) {
	t.Helper()
	if n.Title != want {
		t.Errorf("%s: Title = %s, want %s", call, brief(n.Title), brief(want))
	}
}

func assertBodyContains(t *testing.T, call string, n Notification, want string) {
	t.Helper()
	if !strings.Contains(n.Body, want) {
		t.Errorf("%s:\n    Body = %s\n    want it to contain %s", call, brief(n.Body), brief(want))
	}
}

func assertBodyLacks(t *testing.T, call string, n Notification, unwanted string) {
	t.Helper()
	if strings.Contains(n.Body, unwanted) {
		t.Errorf("%s:\n    Body = %s\n    want it not to contain %s", call, brief(n.Body), brief(unwanted))
	}
}

// assertTidyBody checks for the leftovers of an empty or badly joined
// part: surrounding spaces, doubled spaces, or a dangling ":".
func assertTidyBody(t *testing.T, call string, n Notification) {
	t.Helper()
	b := n.Body
	switch {
	case b == "":
		t.Errorf("%s: Body is empty", call)
	case b != strings.TrimSpace(b):
		t.Errorf("%s: Body = %s, has leading or trailing whitespace", call, brief(b))
	case strings.Contains(b, "  "):
		t.Errorf("%s: Body = %s, has a double space", call, brief(b))
	case strings.HasSuffix(b, ":"):
		t.Errorf("%s: Body = %s, ends in a dangling ':'", call, brief(b))
	}
}

// ----------- Failure output -----------

// brief quotes s for a failure message. A string longer than
// briefHead+briefTail runes is shown as its start and end with its length,
// so a 500-rune test error doesn't flood the output; the end is kept because
// that is where truncation shows ("…" or not).
func brief(s string) string {
	const briefHead, briefTail = 40, 15
	if s == "" {
		return `"" (empty)`
	}
	r := []rune(s)
	if len(r) <= briefHead+briefTail {
		return fmt.Sprintf("%q", s)
	}
	return fmt.Sprintf("%q ... %q (%d runes)", string(r[:briefHead]), string(r[len(r)-briefTail:]), len(r))
}

func showNotification(n Notification) string {
	return fmt.Sprintf("{Key: %s, Title: %s, Body: %s, Severity: %s}",
		brief(n.Key), brief(n.Title), brief(n.Body), showSeverity(n.Severity))
}

// diffIncident returns one "Field: got X, want Y" line per field that
// differs, or "" if none do. ResolvedAt is compared by the time it points to.
func diffIncident(got, want incident.Incident) string {
	var b strings.Builder
	field := func(name, g, w string) {
		if g != w {
			fmt.Fprintf(&b, "\n    %-13s got %s, want %s", name+":", g, w)
		}
	}
	field("ID", fmt.Sprint(got.ID), fmt.Sprint(want.ID))
	field("CheckID", fmt.Sprint(got.CheckID), fmt.Sprint(want.CheckID))
	field("NetworkID", fmt.Sprint(got.NetworkID), fmt.Sprint(want.NetworkID))
	field("StartedAt", got.StartedAt.String(), want.StartedAt.String())
	field("ResolvedAt", showTimePtr(got.ResolvedAt), showTimePtr(want.ResolvedAt))
	field("FailureCount", fmt.Sprint(got.FailureCount), fmt.Sprint(want.FailureCount))
	field("FirstError", brief(got.FirstError), brief(want.FirstError))
	field("LastError", brief(got.LastError), brief(want.LastError))
	field("Notes", brief(got.Notes), brief(want.Notes))
	return b.String()
}

func showTimePtr(p *time.Time) string {
	if p == nil {
		return "nil"
	}
	return p.String()
}

func assertSeverity(t *testing.T, call string, got, want Severity) {
	t.Helper()
	if got != want {
		t.Errorf("%s: Severity = %s, want %s", call, showSeverity(got), showSeverity(want))
	}
}

func showSeverity(s Severity) string {
	switch s {
	case SeverityInfo:
		return "SeverityInfo"
	case SeverityCritical:
		return "SeverityCritical"
	default:
		return fmt.Sprintf("Severity(%d)", int(s))
	}
}

// ----------- Which events notify -----------

// [ ] TestBuild_WentDownNotifies
func TestBuild_WentDownNotifies(t *testing.T) {
	wentDown(t)
}

// [ ] TestBuild_RecoveredNotifies
func TestBuild_RecoveredNotifies(t *testing.T) {
	recovered(t)
}

// [ ] TestBuild_CameUpDoesNotNotify
//
//	a check's first decision isn't news
func TestBuild_CameUpDoesNotNotify(t *testing.T) {
	const call = "Build(EventCameUp, NAS/Ping, nil)"
	n, ok := mustBuild(t, call, statemachine.EventCameUp, subject(), nil)
	assertNoNotification(t, call, n, ok)
}

// [ ] TestBuild_NoneDoesNotNotify
//
//	Even with an open incident: EventNone is every result that changes
//	nothing, including failures during an outage that is already notified.
func TestBuild_NoneDoesNotNotify(t *testing.T) {
	const call = "Build(EventNone, NAS/Ping, openIncident)"
	n, ok := mustBuild(t, call, statemachine.EventNone, subject(), openIncident())
	assertNoNotification(t, call, n, ok)
}

// [ ] TestBuild_UnknownEventValueDoesNotNotify
//
//	e.g. statemachine.Event(99), and -1: an event added later must not
//	notify until Build is taught about it.
func TestBuild_UnknownEventValueDoesNotNotify(t *testing.T) {
	for _, ev := range []statemachine.Event{-1, 4, 99} {
		call := fmt.Sprintf("Build(Event(%d), NAS/Ping, openIncident)", int(ev))
		n, ok := mustBuild(t, call, ev, subject(), openIncident())
		assertNoNotification(t, call, n, ok)
	}
}

// ----------- Content: went down -----------

// [ ] TestBuild_WentDownTitleNamesDevice
//
//	e.g. "NAS is down"
func TestBuild_WentDownTitleNamesDevice(t *testing.T) {
	n, call := wentDown(t)
	assertTitle(t, call, n, downTitle(testDevice))
}

// [ ] TestBuild_WentDownBodyIncludesCheckNameAndLastError
//
//	LastError, not FirstError: by the time the threshold trips the most
//	recent error is the relevant one.
func TestBuild_WentDownBodyIncludesCheckNameAndLastError(t *testing.T) {
	n, call := wentDown(t)
	assertBodyContains(t, call, n, testCheckName)
	assertBodyContains(t, call, n, lastError)
	assertBodyLacks(t, call, n, firstError)
	assertTidyBody(t, call, n)
}

// [ ] TestBuild_WentDownIsCritical
func TestBuild_WentDownIsCritical(t *testing.T) {
	n, call := wentDown(t)
	assertSeverity(t, call, n.Severity, SeverityCritical)
}

// [ ] TestBuild_WentDownWithEmptyLastErrorHasTidyBody
//
//	last_error is nullable. The body still names the check, with no
//	dangling separator where the error would have been.
func TestBuild_WentDownWithEmptyLastErrorHasTidyBody(t *testing.T) {
	const call = `Build(EventWentDown, NAS/Ping, LastError "")`
	n := buildDown(t, call, subject(), withLastError(""))
	assertBodyContains(t, call, n, testCheckName)
	assertTidyBody(t, call, n)
}

// [ ] TestBuild_WentDownWithoutIncidentStillNotifies
//
//	No incident means no error text, but the outage is still news.
func TestBuild_WentDownWithoutIncidentStillNotifies(t *testing.T) {
	const call = "Build(EventWentDown, NAS/Ping, nil)"
	n := buildDown(t, call, subject(), nil)
	assertTitle(t, call, n, downTitle(testDevice))
	assertSeverity(t, call, n.Severity, SeverityCritical)
	assertBodyContains(t, call, n, testCheckName)
	assertTidyBody(t, call, n)
}

// ----------- Content: recovered -----------

// [ ] TestBuild_RecoveredTitleNamesDevice
//
//	e.g. "NAS is back up"
func TestBuild_RecoveredTitleNamesDevice(t *testing.T) {
	n, call := recovered(t)
	assertTitle(t, call, n, upTitle(testDevice))
}

// [ ] TestBuild_RecoveredBodyIncludesCheckName
//
//	A device has several checks: "NAS is back up" alone doesn't say whether
//	Ping or HTTP recovered while the other may still be down.
func TestBuild_RecoveredBodyIncludesCheckName(t *testing.T) {
	n, call := recovered(t)
	assertBodyContains(t, call, n, testCheckName)
}

// [ ] TestBuild_RecoveredBodyIncludesOutageDuration
//
//	inc.ResolvedAt - inc.StartedAt, via FormatDuration: "after 12m".
func TestBuild_RecoveredBodyIncludesOutageDuration(t *testing.T) {
	n, call := recovered(t)
	assertBodyContains(t, call, n, after("12m"))
	assertTidyBody(t, call, n)
}

// [ ] TestBuild_RecoveredDurationUsesResolvedAtNotClock
//
//	The duration is ResolvedAt - StartedAt. The fixture incident started at
//	t0 (1 Jan 2026), so a Build that measures to time.Now reports months,
//	not the 12m outage, and a notification sent late would too.
func TestBuild_RecoveredDurationUsesResolvedAtNotClock(t *testing.T) {
	n, call := recovered(t)
	assertBodyContains(t, call, n, after("12m"))
}

// [ ] TestBuild_RecoveredDurationUsesFormatDuration
//
//	Longer outages use the same units as FormatDuration, so the UI and the
//	notification never disagree.
func TestBuild_RecoveredDurationUsesFormatDuration(t *testing.T) {
	for _, d := range []time.Duration{30 * time.Second, 2*time.Hour + 5*time.Minute, 50 * time.Hour} {
		call := fmt.Sprintf("Build(EventRecovered, NAS/Ping, resolved after %v)", d)
		n := buildUp(t, call, subject(), resolvedIncident(d))
		assertBodyContains(t, call, n, after(FormatDuration(d)))
	}
}

// [ ] TestBuild_RecoveredAtStartShowsUnderOneMinute
//
//	ResolvedAt == StartedAt (the minimum the incidents_time_order_ck
//	constraint allows) is a zero-length outage, not an empty duration.
func TestBuild_RecoveredAtStartShowsUnderOneMinute(t *testing.T) {
	const call = "Build(EventRecovered, NAS/Ping, ResolvedAt == StartedAt)"
	n := buildUp(t, call, subject(), resolvedIncident(0))
	assertBodyContains(t, call, n, after("<1m"))
}

// [ ] TestBuild_ResolvedBeforeStartShowsUnderOneMinute
//
//	The DB rejects resolved_at < started_at, and Decide returns
//	ErrResolvedBeforeStarted, so this is a corrupt row reaching Build anyway.
//	The body must not read "after -3m".
func TestBuild_ResolvedBeforeStartShowsUnderOneMinute(t *testing.T) {
	const call = "Build(EventRecovered, NAS/Ping, ResolvedAt = StartedAt-3m)"
	n := buildUp(t, call, subject(), resolvedIncident(-3*time.Minute))
	assertBodyContains(t, call, n, after("<1m"))
	assertBodyLacks(t, call, n, "-")
}

// [ ] TestBuild_RecoveredWithoutResolvedAtOmitsDuration
//
//	DECIDE: an incident not yet marked resolved has no end time. Recommended:
//	omit the duration rather than measure to the current time, so a late
//	notification never reports a wrong length.
func TestBuild_RecoveredWithoutResolvedAtOmitsDuration(t *testing.T) {
	const call = "Build(EventRecovered, NAS/Ping, ResolvedAt nil)"
	n := buildUp(t, call, subject(), openIncident())
	assertTitle(t, call, n, upTitle(testDevice))
	assertBodyContains(t, call, n, testCheckName)
	assertBodyLacks(t, call, n, "after")
	assertTidyBody(t, call, n)
}

// [ ] TestBuild_RecoveredWithoutIncidentOmitsDuration
func TestBuild_RecoveredWithoutIncidentOmitsDuration(t *testing.T) {
	const call = "Build(EventRecovered, NAS/Ping, nil)"
	n := buildUp(t, call, subject(), nil)
	assertTitle(t, call, n, upTitle(testDevice))
	assertBodyContains(t, call, n, testCheckName)
	assertBodyLacks(t, call, n, "after")
	assertTidyBody(t, call, n)
}

// [ ] TestBuild_RecoveredIsInfo
//
//	SeverityInfo is the zero value, so this also checks that the
//	notification was filled in; Severity alone can't show that.
func TestBuild_RecoveredIsInfo(t *testing.T) {
	n, call := recovered(t)
	assertSeverity(t, call, n.Severity, SeverityInfo)
	if n.Title == "" || n.Key == "" {
		t.Errorf("%s: Notification = %s, want Title and Key set", call, showNotification(n))
	}
}

// [ ] TestBuild_RecoveredBodyOmitsError
//
//	The check is healthy again; repeating the outage's error would read as
//	if it were still failing.
func TestBuild_RecoveredBodyOmitsError(t *testing.T) {
	n, call := recovered(t)
	assertBodyLacks(t, call, n, lastError)
	assertBodyLacks(t, call, n, firstError)
}

// ----------- Key -----------

// [ ] TestBuild_KeyIsSameForDownAndRecoveryOfSameCheck
//
//	lets Electron replace the "down" notification instead of stacking
func TestBuild_KeyIsSameForDownAndRecoveryOfSameCheck(t *testing.T) {
	down, _ := wentDown(t)
	up, _ := recovered(t)

	if down.Key == "" {
		t.Errorf("WentDown Key is empty, want a key identifying check %d", testCheckID)
	}
	if down.Key != up.Key {
		t.Errorf("Key: WentDown = %q, Recovered = %q, want them equal", down.Key, up.Key)
	}
}

// [ ] TestBuild_KeyDiffersBetweenChecks
func TestBuild_KeyDiffersBetweenChecks(t *testing.T) {
	n42, _ := wentDown(t)

	other := Subject{CheckID: otherCheckID, DeviceName: testDevice, CheckName: otherCheck}
	n43 := buildDown(t, "Build(EventWentDown, NAS/HTTP check 43, nil)", other, nil)

	if n42.Key == n43.Key {
		t.Errorf("Key for checks %d and %d are both %q, want them to differ", testCheckID, otherCheckID, n42.Key)
	}
}

// [ ] TestBuild_KeyDiffersForSameNamesOnDifferentChecks
//
//	Names are unique only per network: "NAS / Ping" can exist on two
//	networks as two different checks, and both can be down at once.
func TestBuild_KeyDiffersForSameNamesOnDifferentChecks(t *testing.T) {
	n42, _ := wentDown(t)

	twin := subject()
	twin.CheckID = otherCheckID
	n43 := buildDown(t, "Build(EventWentDown, NAS/Ping check 43, nil)", twin, nil)

	if n42.Key == n43.Key {
		t.Errorf("Key for two checks both named NAS/Ping is %q for both, want them to differ", n42.Key)
	}
}

// [ ] TestBuild_KeyIgnoresNames
//
//	A device renamed during an outage must still have its recovery replace
//	the "down" notification.
func TestBuild_KeyIgnoresNames(t *testing.T) {
	down, _ := wentDown(t)

	renamed := Subject{CheckID: testCheckID, DeviceName: "Basement NAS", CheckName: "ICMP"}
	up := buildUp(t, "Build(EventRecovered, renamed check 42, resolved after 12m)", renamed, resolvedIncident(outage))

	if down.Key != up.Key {
		t.Errorf("Key changed after rename: WentDown = %q, Recovered = %q, want them equal", down.Key, up.Key)
	}
}

// ----------- Error text -----------

// DECIDE (resolved): limit on error text in the body is maxErrorRunes (500)
// runes with "…". Call descriptions are built from maxErrorRunes so they
// stay right if the limit changes.

// [ ] TestBuild_LongErrorIsTruncated
func TestBuild_LongErrorIsTruncated(t *testing.T) {
	kept := strings.Repeat("a", maxErrorRunes)
	call := fmt.Sprintf("Build(EventWentDown, NAS/Ping, LastError of %d 'a' + marker)", maxErrorRunes)
	n := buildDown(t, call, subject(), withLastError(kept+tailMarker))
	assertBodyContains(t, call, n, kept+ellipsis)
	assertBodyLacks(t, call, n, tailMarker)
}

// [ ] TestBuild_ErrorAtLimitIsNotTruncated
//
//	The boundary: exactly maxErrorRunes runes fit, so no ellipsis.
func TestBuild_ErrorAtLimitIsNotTruncated(t *testing.T) {
	exact := strings.Repeat("a", maxErrorRunes)
	call := fmt.Sprintf("Build(EventWentDown, NAS/Ping, LastError of exactly %d runes)", maxErrorRunes)
	n := buildDown(t, call, subject(), withLastError(exact))
	assertBodyContains(t, call, n, exact)
	assertBodyLacks(t, call, n, ellipsis)
}

// [ ] TestBuild_ErrorOneOverLimitIsTruncated
//
//	The other side of the boundary: maxErrorRunes+1 runes lose the last one.
func TestBuild_ErrorOneOverLimitIsTruncated(t *testing.T) {
	kept := strings.Repeat("a", maxErrorRunes)
	call := fmt.Sprintf("Build(EventWentDown, NAS/Ping, LastError of %d 'a' + 'Z')", maxErrorRunes)
	n := buildDown(t, call, subject(), withLastError(kept+"Z"))
	assertBodyContains(t, call, n, kept+ellipsis)
	assertBodyLacks(t, call, n, kept+"Z")
}

// [ ] TestBuild_TruncationDoesNotSplitMultiByteCharacters
//
//	The limit is in runes, not bytes. "é" is 2 bytes and "😀" is 4, and a
//	leading ASCII byte shifts every boundary, so a byte-based cut either
//	keeps too few characters or leaves invalid UTF-8.
func TestBuild_TruncationDoesNotSplitMultiByteCharacters(t *testing.T) {
	const extra = 50
	for _, r := range []string{"é", "😀"} {
		call := fmt.Sprintf("Build(EventWentDown, NAS/Ping, LastError of 'x' + %d %q)", maxErrorRunes+extra, r)
		msg := "x" + strings.Repeat(r, maxErrorRunes+extra)

		n := buildDown(t, call, subject(), withLastError(msg))

		if !utf8.ValidString(n.Body) {
			t.Errorf("%s: Body is not valid UTF-8: %s", call, brief(n.Body))
		}
		assertBodyContains(t, call, n, "x"+strings.Repeat(r, maxErrorRunes-1)+ellipsis)
		assertBodyLacks(t, call, n, strings.Repeat(r, maxErrorRunes))
	}
}

// [ ] TestBuild_ShortNonASCIIErrorIsUnchanged
//
//	Under the limit in runes but over it in bytes (maxErrorRunes/2 emoji ×
//	4 bytes = 2 × maxErrorRunes bytes): must not be cut.
func TestBuild_ShortNonASCIIErrorIsUnchanged(t *testing.T) {
	count := maxErrorRunes / 2
	msg := strings.Repeat("😀", count)
	call := fmt.Sprintf("Build(EventWentDown, NAS/Ping, LastError of %d emoji (%d bytes))", count, len(msg))
	n := buildDown(t, call, subject(), withLastError(msg))
	assertBodyContains(t, call, n, msg)
	assertBodyLacks(t, call, n, ellipsis)
}

// [ ] TestBuild_ErrorWhitespaceIsCollapsed
//
//	DECIDE: checker errors are raw output and can be multi-line (e.g. an
//	HTTP response body). Recommended: trim the error and collapse each run
//	of whitespace, newlines included, to one space, so the notification
//	renders as one line on every OS. Collapsing happens before truncation,
//	so the maxErrorRunes runes are all visible text.
func TestBuild_ErrorWhitespaceIsCollapsed(t *testing.T) {
	const call = `Build(EventWentDown, NAS/Ping, LastError "  dial tcp:\n\ti/o timeout\r\n")`
	n := buildDown(t, call, subject(), withLastError("  dial tcp:\n\ti/o timeout\r\n"))
	assertBodyContains(t, call, n, "dial tcp: i/o timeout")
	if strings.ContainsAny(n.Body, "\r\n\t") {
		t.Errorf("%s: Body = %s, want no newlines or tabs", call, brief(n.Body))
	}
	assertTidyBody(t, call, n)
}

// [ ] TestBuild_WhitespaceOnlyErrorCountsAsEmpty
//
//	Follows from the collapse rule above: "  \n" is no error text.
func TestBuild_WhitespaceOnlyErrorCountsAsEmpty(t *testing.T) {
	const call = `Build(EventWentDown, NAS/Ping, LastError "  \n")`
	n := buildDown(t, call, subject(), withLastError("  \n"))
	assertBodyContains(t, call, n, testCheckName)
	assertTidyBody(t, call, n)
}

// ----------- Names -----------

// [ ] TestBuild_EmptyDeviceNameFallsBackToCheckName
//
//	devices.name is NOT NULL, so this guards a caller that didn't load it.
func TestBuild_EmptyDeviceNameFallsBackToCheckName(t *testing.T) {
	s := Subject{CheckID: testCheckID, CheckName: testCheckName}

	down := buildDown(t, "Build(EventWentDown, no device/Ping, openIncident)", s, openIncident())
	assertTitle(t, "Build(EventWentDown, no device/Ping)", down, downTitle(testCheckName))

	up := buildUp(t, "Build(EventRecovered, no device/Ping, resolved after 12m)", s, resolvedIncident(outage))
	assertTitle(t, "Build(EventRecovered, no device/Ping)", up, upTitle(testCheckName))
}

// [ ] TestBuild_NonASCIINamesArePreserved
//
//	Users name devices freely ("Mom's 📺", "Küche"); names pass through
//	unchanged.
func TestBuild_NonASCIINamesArePreserved(t *testing.T) {
	s := Subject{CheckID: testCheckID, DeviceName: "Mom's 📺", CheckName: "Küche ping"}
	const call = "Build(EventWentDown, non-ASCII names, openIncident)"
	n := buildDown(t, call, s, openIncident())
	assertTitle(t, call, n, downTitle("Mom's 📺"))
	assertBodyContains(t, call, n, "Küche ping")
}

// ----------- Inputs are not trusted or changed -----------

// [ ] TestBuild_DoesNotModifyIncident
//
//	The caller writes inc to the incidents table after Build returns. The
//	error is long and multi-line, so truncating or collapsing it in place
//	would show up here. ResolvedAt is a pointer, so the time it points to is
//	checked too. Requires ok, so a Build that does nothing can't pass.
func TestBuild_DoesNotModifyIncident(t *testing.T) {
	long := strings.Repeat("a", maxErrorRunes+50) + "\n"
	cases := []struct {
		ev  statemachine.Event
		inc *incident.Incident
	}{
		{statemachine.EventWentDown, withLastError(long)},
		{statemachine.EventRecovered, resolvedIncident(outage)},
	}
	for _, c := range cases {
		call := fmt.Sprintf("Build(%v, NAS/Ping, incident with long error)", c.ev)
		c.inc.LastError = long
		before := *c.inc
		var resolvedBefore time.Time
		if c.inc.ResolvedAt != nil {
			resolvedBefore = *c.inc.ResolvedAt
		}

		_, ok := mustBuild(t, call, c.ev, subject(), c.inc)

		requireNotifies(t, call, ok)
		if *c.inc != before {
			diff := diffIncident(*c.inc, before)
			if diff == "" {
				// Same values; only the ResolvedAt pointer was swapped.
				diff = "\n    ResolvedAt:   pointer replaced"
			}
			t.Errorf("%s modified the incident:%s", call, diff)
		}
		if c.inc.ResolvedAt != nil && !c.inc.ResolvedAt.Equal(resolvedBefore) {
			t.Errorf("%s changed *ResolvedAt: got %v, want %v", call, *c.inc.ResolvedAt, resolvedBefore)
		}
	}
}

// [ ] TestBuild_IncidentForOtherCheckIsIgnored
//
//	DECIDE: Build has no error return, so a mismatched incident can't be
//	reported. Recommended: treat it as nil, so another check's error or
//	duration never appears under this check's name.
func TestBuild_IncidentForOtherCheckIsIgnored(t *testing.T) {
	openForeign := openIncident()
	openForeign.CheckID = otherCheckID

	// Built exactly as with inc == nil: still a full notification, not an
	// empty one, minus anything taken from the foreign incident.
	const downCall = "Build(EventWentDown, check 42, incident for check 43)"
	down := buildDown(t, downCall, subject(), openForeign)
	assertTitle(t, downCall, down, downTitle(testDevice))
	assertBodyContains(t, downCall, down, testCheckName)
	assertBodyLacks(t, downCall, down, lastError)
	assertSeverity(t, downCall, down.Severity, SeverityCritical)

	resolvedForeign := resolvedIncident(outage)
	resolvedForeign.CheckID = otherCheckID

	const upCall = "Build(EventRecovered, check 42, resolved incident for check 43)"
	up := buildUp(t, upCall, subject(), resolvedForeign)
	assertTitle(t, upCall, up, upTitle(testDevice))
	assertBodyContains(t, upCall, up, testCheckName)
	assertBodyLacks(t, upCall, up, "after")
}

// ----------- FormatDuration -----------
// DECIDE (resolved, plan's recommendation): the two largest units, each
// truncated (never rounded up), a zero second unit dropped; anything under a
// minute, including negative durations from clock skew, is "<1m".

// [ ] TestFormatDuration_Table
func TestFormatDuration_Table(t *testing.T) {
	const underOneMinute = "<1m"
	const day = 24 * time.Hour
	tests := []struct {
		name string
		d    time.Duration
		want string
	}{
		{"zero", 0, underOneMinute},
		{"1ns", 1, underOneMinute},
		{"59.999s", time.Minute - time.Millisecond, underOneMinute},
		{"exactly 1m", time.Minute, "1m"},
		{"90s truncates", 90 * time.Second, "1m"},
		{"119s does not round up", 119 * time.Second, "1m"},
		{"59m59s does not round up to 1h", time.Hour - time.Second, "59m"},
		{"exactly 1h drops 0m", time.Hour, "1h"},
		{"1h 30s drops seconds", time.Hour + 30*time.Second, "1h"},
		{"1h5m", time.Hour + 5*time.Minute, "1h 5m"},
		{"23h59m59s does not round up to 1d", day - time.Second, "23h 59m"},
		{"exactly 1d drops 0h", day, "1d"},
		{"26h", 26 * time.Hour, "1d 2h"},
		{"1d 0h 30m keeps two largest units", day + 30*time.Minute, "1d"},
		{"1d 2h 59m drops minutes", day + 2*time.Hour + 59*time.Minute, "1d 2h"},
		{"10d3h", 10*day + 3*time.Hour, "10d 3h"},
		{"400d stays in days", 400 * day, "400d"},
		{"negative 3m (clock skew)", -3 * time.Minute, underOneMinute},
		{"negative 2d (clock skew)", -2 * day, underOneMinute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FormatDuration(tt.d); got != tt.want {
				t.Errorf("FormatDuration(%v) = %s, want %s", tt.d, brief(got), brief(tt.want))
			}
		})
	}
}

// [ ] TestFormatDuration_ExtremesDoNotPanic
//
//	time.Duration's limits (about ±292 years) can come from a zero or
//	corrupt StartedAt.
func TestFormatDuration_ExtremesDoNotPanic(t *testing.T) {
	for _, d := range []time.Duration{1<<63 - 1, -1 << 63} {
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("FormatDuration(%v) panicked: %v", d, p)
				}
			}()
			if got := FormatDuration(d); got == "" || strings.HasPrefix(got, "-") {
				t.Errorf("FormatDuration(%v) = %s, want a non-empty, non-negative value", d, brief(got))
			}
		}()
	}
}
