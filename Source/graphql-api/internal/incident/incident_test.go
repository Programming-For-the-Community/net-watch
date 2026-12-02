package incident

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

// ----------- Opening -----------
// [ ] TestDecide_WentDownWithNoOpenIncidentOpensOne
// [ ] TestDecide_OpenedIncidentHasCheckAndNetworkFromResult
// [ ] TestDecide_OpenedIncidentFailureCountIsStreakLength
//       == next.Failures, which equals the failure threshold
// [ ] TestDecide_OpenedIncidentFirstAndLastErrorAreResultError
// DECIDE: StartedAt is the time of the result that reached the threshold, or
// an estimate of the first failure (CheckedAt - (Failures-1) * interval)?
// Recommended: the result's CheckedAt. It's exact ("confirmed down at") and
// doesn't need the interval passed in.
// [ ] TestDecide_OpenedIncidentStartedAtIsResultTime

// ----------- While down -----------
// [ ] TestDecide_FailureWhileDownUpdatesOpenIncident
//       ActionUpdate, FailureCount+1, LastError = res.Error
// [ ] TestDecide_UpdateKeepsFirstErrorAndStartedAt
// [ ] TestDecide_SuccessWhileDownBelowRecoveryIsNone
//       Down{Successes: 1} building toward recovery: nothing to write
// [ ] TestDecide_UpdateDoesNotMutateTheInput
//       the *Incident passed in is unchanged after Decide

// ----------- Resolving -----------
// [ ] TestDecide_RecoveredResolvesOpenIncident
// [ ] TestDecide_ResolvedAtIsResultTime
// [ ] TestDecide_ResolvedAtBeforeStartedAtReturnsError
//       DB constraint incidents_time_order_ck would reject it anyway

// ----------- Nothing to do -----------
// [ ] TestDecide_CameUpIsNone
// [ ] TestDecide_NoneWhileUpIsNone
// [ ] TestDecide_NoneWhileUnknownIsNone

// ----------- Inconsistent input -----------
// [ ] TestDecide_WentDownWithOpenIncidentReturnsError
//       incidents_one_open_per_check_uq would reject a second open incident
// [ ] TestDecide_OpenIncidentForDifferentCheckReturnsError
// [ ] TestDecide_ResolvedIncidentPassedAsOpenReturnsError
// DECIDE: Recovered with no open incident (deleted by hand, or older data).
// Recommended: ActionNone without an error. The check really did recover,
// and there's nothing to resolve.
// [ ] TestDecide_RecoveredWithNoOpenIncidentIsNone

// ----------- Pausing (answers the open question in pause_test.go) -----------
// Resume resets to Unknown, so if a Down check is paused with its incident
// left open, the next WentDown after resuming would try to open a second
// incident and hit incidents_one_open_per_check_uq.
// Recommended: OnPause resolves the open incident and notes why.
// [ ] TestOnPause_OpenIncidentIsResolvedAtPauseTime
// [ ] TestOnPause_ResolvedIncidentNotesThatItWasPaused
// [ ] TestOnPause_NoOpenIncidentIsNone

// ----------- Sequences -----------
// [ ] TestDecide_FullOutageProducesOpenThenUpdatesThenResolve
//       drive with checkstatus.Apply; expect exactly one Open, one Update per
//       extra failure, one Resolve, and nothing else
