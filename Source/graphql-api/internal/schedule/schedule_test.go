package schedule

// ============================================================================
// Implementation order: 10 of 10
// Depends on: statemachine.Pause()/Resume (pause_test.go)
// Unblocks:   the poller's scheduler loop, "next check in 23s" in the UI,
//             "pause the NAS for 30 minutes" from the assistant
// ============================================================================
//
// The Go-side twin of get_due_checks (DB/functions/010_get_due_checks.sql).
// The SQL decides which checks to run; this package answers the same
// questions without a DB round trip, and handles timed pauses. Boundaries
// must match the SQL exactly: it treats `paused_until <= now()` as not
// paused and `last_checked_at + interval <= now()` as due.
//
// Suggested API (internal/schedule/schedule.go):
//
//	func IsPaused(pausedUntil *time.Time, now time.Time) bool
//	func EffectivePausedUntil(check, device *time.Time, now time.Time) *time.Time
//	func PauseUntil(now time.Time, d time.Duration) (time.Time, error)
//	func NextRunAt(lastCheckedAt *time.Time, interval time.Duration, now time.Time) time.Time
//
//	type Due struct {
//		Enabled          bool
//		CheckPausedUntil *time.Time
//		DevicePausedUntil *time.Time
//		LastCheckedAt    *time.Time
//		Interval         time.Duration
//	}
//	func (d Due) IsDue(now time.Time) bool
//
//	func ShouldAutoResume(state model.CheckState, pausedUntil *time.Time, now time.Time) bool

// ----------- IsPaused -----------
// [ ] TestIsPaused_NilIsNotPaused
// [ ] TestIsPaused_FutureIsPaused
// [ ] TestIsPaused_PastIsNotPaused
// [ ] TestIsPaused_ExactlyNowIsNotPaused
//       matches SQL `paused_until <= now()`

// ----------- EffectivePausedUntil -----------
// A device pause covers every check on it, so the later of the two wins.
// [ ] TestEffectivePausedUntil_BothNilIsNil
// [ ] TestEffectivePausedUntil_OnlyOneSetReturnsIt
// [ ] TestEffectivePausedUntil_BothFutureReturnsLater
// [ ] TestEffectivePausedUntil_ExpiredValuesAreIgnored
//       one expired + one future → the future one; both expired → nil

// ----------- PauseUntil -----------
// [ ] TestPauseUntil_AddsDurationToNow
// [ ] TestPauseUntil_ZeroOrNegativeReturnsError
// DECIDE: maximum timed pause. Recommended: 30 days, so the assistant
// misreading "3000 minutes" as hours fails instead of silencing a device for
// months. Indefinite pauses go through a separate path (see below).
// [ ] TestPauseUntil_LongerThanMaximumReturnsError
// [ ] TestPauseUntil_TruncatesToWholeSeconds
//       keeps UI countdowns from showing "29:59.999"

// ----------- NextRunAt -----------
// [ ] TestNextRunAt_NeverRunIsNow
// [ ] TestNextRunAt_IsLastCheckedPlusInterval
// [ ] TestNextRunAt_OverdueIsNowNotInThePast

// ----------- IsDue -----------
// [ ] TestIsDue_NeverRunEnabledCheckIsDue
// [ ] TestIsDue_IntervalElapsedIsDue
// [ ] TestIsDue_IntervalExactlyElapsedIsDue
//       matches SQL `last_checked_at + interval <= now()`
// [ ] TestIsDue_IntervalNotElapsedIsNotDue
// [ ] TestIsDue_DisabledIsNotDue
// [ ] TestIsDue_CheckPausedIsNotDue
// [ ] TestIsDue_DevicePausedIsNotDue
// [ ] TestIsDue_ExpiredPauseIsDue
// [ ] TestIsDue_AgreesWithNextRunAt
//       for a table of cases: IsDue(now) == !NextRunAt(...).After(now)

// ----------- Timed pause ↔ StatePaused -----------
// Two pause mechanisms exist: checks.paused_until (what get_due_checks reads)
// and check_status.state = 'paused' (what the state machine reads). Something
// has to call Resume when a timed pause runs out.
// DECIDE: how to store an indefinite pause, since get_due_checks only looks
// at paused_until. Recommended: paused_until = 'infinity' (Postgres supports
// it for timestamptz), so the SQL needs no change.
// [ ] TestShouldAutoResume_PausedWithExpiredPausedUntilIsTrue
// [ ] TestShouldAutoResume_PausedWithFuturePausedUntilIsFalse
// [ ] TestShouldAutoResume_PausedWithNilPausedUntilIsFalse
//       treat nil as "paused indefinitely" until the DECIDE above is settled
// [ ] TestShouldAutoResume_NotPausedIsFalse
//       Up/Down/Unknown with an expired paused_until: nothing to resume
