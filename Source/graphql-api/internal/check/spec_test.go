package check

// ============================================================================
// Implementation order: 8 of 10
// Depends on: model.CheckType (#5), settings (#6), checkconfig (#7),
//             statemachine.Thresholds
// Unblocks:   createCheck / updateCheck GraphQL mutations
// ============================================================================
//
// Spec is the user-editable part of a check (DB/tables/040_checks.sql).
// Validate mirrors the table's CHECK constraints so the UI and assistant get
// a clear error instead of a Postgres constraint name.
//
// This lives in its own package, not in model: it needs statemachine, and
// statemachine already imports model, so putting it in model would create an
// import cycle.
//
// Suggested API (internal/check/spec.go):
//
//	type Spec struct {
//		DeviceID          int64
//		Type              model.CheckType
//		Name              string
//		IntervalSeconds   int
//		TimeoutMs         int
//		FailureThreshold  int
//		RecoveryThreshold int
//		Config            json.RawMessage
//	}
//
//	func (s Spec) WithDefaults(d settings.Settings) Spec // fills zero values only
//	func (s Spec) Validate() error
//	func (s Spec) Thresholds() statemachine.Thresholds
//	func NeedsStatusReset(old, updated Spec) bool
//
// `enabled` is left out on purpose: its zero value (false) is a real choice,
// so WithDefaults couldn't tell "unset" from "off". Handle it at the GraphQL
// layer with a nullable input.

// ----------- WithDefaults -----------
// [ ] TestWithDefaults_FillsZeroIntervalAndThresholdsFromSettings
// [ ] TestWithDefaults_FillsZeroTimeoutWith2000
//       matches the column default; timeout isn't in settings
// [ ] TestWithDefaults_KeepsValuesAlreadySet
// [ ] TestWithDefaults_EmptyConfigBecomesEmptyObject
// [ ] TestWithDefaults_DoesNotMutateReceiver

// ----------- Validate -----------
// [ ] TestValidate_DefaultedSpecIsValid
// [ ] TestValidate_MissingDeviceIDReturnsError
// [ ] TestValidate_BlankNameReturnsError
//       "" and "   "
// DECIDE: max name length. Recommended: 100 runes, so names fit in a tray
// menu and a notification title.
// [ ] TestValidate_NameTooLongReturnsError
// [ ] TestValidate_InvalidTypeReturnsErrUnknownCheckType
// [ ] TestValidate_IntervalBelowFiveSecondsReturnsError
//       checks_interval_ck
// [ ] TestValidate_NonPositiveTimeoutReturnsError
//       checks_timeout_ck
// DECIDE: may the timeout be longer than the interval? Recommended: no.
// Otherwise a slow target gets a second check started before the first one
// finishes.
// [ ] TestValidate_TimeoutNotShorterThanIntervalReturnsError
// [ ] TestValidate_BadThresholdsWrapStatemachineErrors
//       errors.Is(err, statemachine.ErrThresholdsFailureTooLow)
// [ ] TestValidate_InvalidConfigReturnsCheckconfigError
//       e.g. Type TCP with Config {} → missing port
// [ ] TestValidate_ReportsAllProblemsAtOnce
//       DECIDE: first error vs errors.Join. Recommended: errors.Join, so a
//       form can highlight every bad field in one round trip

// ----------- Thresholds -----------
// [ ] TestSpec_ThresholdsCopiesBothFields

// ----------- NeedsStatusReset -----------
// Reset's doc says to reset a check's status when it is reconfigured. This
// decides which edits count. A stored Down{Failures: 4} can become invalid
// under new thresholds (see Status.ValidWithThresholds).
// [ ] TestNeedsStatusReset_TypeChangeIsTrue
// [ ] TestNeedsStatusReset_ConfigChangeIsTrue
//       compare decoded configs, not raw bytes: {"port":22} vs { "port": 22 }
//       is not a change
// [ ] TestNeedsStatusReset_ThresholdChangeIsTrue
// [ ] TestNeedsStatusReset_DeviceChangeIsTrue
// [ ] TestNeedsStatusReset_NameIntervalOrTimeoutChangeIsFalse
// [ ] TestNeedsStatusReset_IdenticalSpecsIsFalse
