package notify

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
//	func Build(ev statemachine.Event, s Subject, inc *incident.Incident,
//		now time.Time) (n Notification, ok bool)
//
//	func FormatDuration(d time.Duration) string

// ----------- Which events notify -----------
// [ ] TestBuild_WentDownNotifies
// [ ] TestBuild_RecoveredNotifies
// [ ] TestBuild_CameUpDoesNotNotify
//       a check's first decision isn't news
// [ ] TestBuild_NoneDoesNotNotify
// [ ] TestBuild_UnknownEventValueDoesNotNotify
//       e.g. statemachine.Event(99)

// ----------- Content -----------
// [ ] TestBuild_WentDownTitleNamesDevice
//       e.g. "NAS is down"
// [ ] TestBuild_WentDownBodyIncludesCheckNameAndLastError
// [ ] TestBuild_WentDownIsCritical
// [ ] TestBuild_RecoveredTitleNamesDevice
//       e.g. "NAS is back up"
// [ ] TestBuild_RecoveredBodyIncludesOutageDuration
//       now - inc.StartedAt, via FormatDuration: "after 12m"
// [ ] TestBuild_RecoveredWithoutIncidentOmitsDuration
// [ ] TestBuild_RecoveredIsInfo
// [ ] TestBuild_KeyIsSameForDownAndRecoveryOfSameCheck
//       lets Electron replace the "down" notification instead of stacking
// [ ] TestBuild_KeyDiffersBetweenChecks
// DECIDE: limit on error text in the body. Recommended: 200 runes with "…".
// [ ] TestBuild_LongErrorIsTruncated
// [ ] TestBuild_TruncationDoesNotSplitMultiByteCharacters
// [ ] TestBuild_EmptyDeviceNameFallsBackToCheckName

// ----------- FormatDuration -----------
// DECIDE: exact format. Recommended, as one table-driven test:
//       0s, 59s     → "<1m"
//       90s         → "1m"
//       1h5m        → "1h 5m"
//       26h         → "1d 2h"
//       negative    → "<1m"  (clock skew must not print "-3m")
// [ ] TestFormatDuration_Table
