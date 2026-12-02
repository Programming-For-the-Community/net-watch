package checkstatus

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

// ----------- New -----------
// [ ] TestNew_IsResetStatus
//       Row.Status == statemachine.Reset()
// [ ] TestNew_StateChangedAtIsNow
// [ ] TestNew_LastFieldsAndIncidentAreNil

// ----------- Copying the result -----------
// [ ] TestApply_SetsLastCheckedAtToResultTime
// [ ] TestApply_SetsLastNetworkIDToResultNetwork
// [ ] TestApply_SuccessStoresLatency
// [ ] TestApply_FailureStoresError
// DECIDE: does a success clear last_error? Recommended: yes. The UI shows
// last_error next to the current state, and the incident row keeps the
// history (#3).
// [ ] TestApply_SuccessClearsLastError
// DECIDE: does a failure with no latency keep the previous latency?
// Recommended: no, store nil. Showing a stale "12 ms" on a device that is
// down is misleading.
// [ ] TestApply_FailureWithoutLatencyStoresNilLatency

// ----------- State and state_changed_at -----------
// [ ] TestApply_UpdatesStatusLikeStep
// [ ] TestApply_ReturnsEventFromStep
//       e.g. the failure that reaches the threshold returns EventWentDown
// [ ] TestApply_StateChangeSetsStateChangedAtToResultTime
// [ ] TestApply_CounterOnlyChangeKeepsStateChangedAt
// [ ] TestApply_DoesNotChangeCheckIDOrCurrentIncidentID

// ----------- Paused checks -----------
// get_due_checks never returns a paused check, but a result can still
// arrive if a worker was already running when the user paused it.
// DECIDE: ignore the result entirely, or record last_* but not the state?
// Recommended: return the row unchanged with EventNone, so a paused check
// looks frozen in the UI.
// [ ] TestApply_PausedRowIgnoresResult

// ----------- Ordering and validation -----------
// The worker pool can finish checks out of order.
// DECIDE: is an older result an error or silently ignored? Recommended: an
// ErrStaleResult sentinel, so the caller can drop it and log it.
// [ ] TestApply_ResultOlderThanLastCheckedAtReturnsErrStaleResult
// [ ] TestApply_ResultAtSameTimeAsLastCheckedAtIsAccepted
// [ ] TestApply_ZeroCheckedAtReturnsError
// [ ] TestApply_InvalidThresholdsReturnsErrorAndUnchangedRow
// [ ] TestApply_InvalidStoredStatusReturnsErrorAndUnchangedRow
//       e.g. a row whose counters were edited by hand in the DB

// ----------- User actions: Pause / Resume -----------
// [ ] TestPause_SetsStatusToStatemachinePause
// [ ] TestPause_SetsStateChangedAtToNow
// [ ] TestPause_AlreadyPausedRowKeepsStateChangedAt
//       pausing twice must not move the timestamp
// [ ] TestPause_KeepsLastFieldsAndIncidentID
//       last_* still describe the last real result; the caller resolves the
//       incident with incident.OnPause (#3) and clears CurrentIncidentID
// [ ] TestResume_PausedRowBecomesResetWithStateChangedAtNow
// [ ] TestResume_NotPausedRowReturnsErrInvalidResumeStateAndUnchangedRow

// ----------- Sequences -----------
// [ ] TestApply_FullOutageMovesStateChangedAtExactlyTwice
//       Up → (failures) → Down → (successes) → Up; StateChangedAt equals
//       the CheckedAt of the tripping failure, then the tripping success
// [ ] TestApply_ResultsWhilePausedLeaveRowUnchanged
//       Down row → Pause → Apply several results (both kinds) → row equals
//       the paused row
// [ ] TestApply_AfterResumeStartsFromScratch
//       Down{Failures: 9} row → Pause → Resume → Apply(success) with
//       Recovery: 2 → Unknown{Successes: 1}, not Up, and EventNone (not
//       EventRecovered)
