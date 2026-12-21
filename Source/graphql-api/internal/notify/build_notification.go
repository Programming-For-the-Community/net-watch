package notify

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/incident"
	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/statemachine"
)

// maxRuneLimit is the most runes of error text shown in Notification.Body;
// longer errors are cut and end in "…".
const maxRuneLimit = 500

// zeroTime matches a zero-valued unit ("0d", "0h", "0m") as a whole token,
// so the "0h" in "10h" doesn't match.
var zeroTime = regexp.MustCompile(`\b0[dhm]\b`)

// Build returns the desktop notification for event ev on check s.
//
// Only EventWentDown and EventRecovered notify; for any other event ok is
// false and the Notification is zero. inc is the check's incident, if
// known: the one just opened for EventWentDown, the one just resolved for
// EventRecovered. It adds the last error or the outage length to the body,
// and may be nil. Build doesn't modify inc.
func Build(ev statemachine.Event, s Subject, inc *incident.Incident) (Notification, bool) {
	key := fmt.Sprintf("CheckID: %v", s.CheckID)
	errText, resolvedAfter := incidentDetails(s, inc)

	switch ev {
	case statemachine.EventWentDown:
		return Notification{
			Key:      key,
			Title:    s.displayName() + " is down",
			Body:     s.CheckName + errText,
			Severity: SeverityCritical,
		}, true
	case statemachine.EventRecovered:
		return Notification{
			Key:      key,
			Title:    s.displayName() + " is back up",
			Body:     s.CheckName + resolvedAfter,
			Severity: SeverityInfo,
		}, true
	default:
		return Notification{}, false
	}
}

// incidentDetails returns the error text and outage duration to add to a
// notification body, each starting with ": ", or "" for each when inc is nil
// or belongs to another check. Only an incident for s's own check is used, so
// another check's error or duration never appears under s's name.
func incidentDetails(s Subject, inc *incident.Incident) (errText, resolvedAfter string) {
	if inc == nil || inc.CheckID != s.CheckID {
		return "", ""
	}

	if text := strings.Join(strings.Fields(inc.LastError), " "); text != "" {
		errText = ": " + truncate(text)
	}

	if inc.ResolvedAt != nil {
		resolvedAfter = ": resolved after " + FormatDuration(inc.ResolvedAt.Sub(inc.StartedAt))
	}

	return errText, resolvedAfter
}

// FormatDuration formats d for a notification, using at most two units and
// always rounding down: "1d 2h" (minutes dropped), "1h 5m" (seconds
// dropped), "12m". A unit of zero is left out ("1h", not "1h 0m"), and
// anything under a minute, including a negative d, is "<1m".
func FormatDuration(d time.Duration) string {

	const day = 24 * time.Hour

	if d < time.Minute {
		return "<1m"
	}

	days := int(d / day)
	hours := int(d % day / time.Hour)
	minutes := 0

	if days == 0 {
		minutes = int(d % time.Hour / time.Minute)
	}

	formattedTime := fmt.Sprintf("%dd %dh %dm", days, hours, minutes)

	// Remove the zero units (0d, 0h, 0m; not the 0 in 10h), then collapse the
	// spaces they leave behind.
	return strings.Join(strings.Fields(zeroTime.ReplaceAllString(formattedTime, "")), " ")
}

// truncate cuts s to maxRuneLimit runes, ending it in "…" if it was cut.
// It counts runes, not bytes, so it never splits a multi-byte character.
func truncate(s string) string {
	r := []rune(s)

	if len(r) <= maxRuneLimit {
		return s
	}

	return string(r[:maxRuneLimit]) + "\u2026"
}
