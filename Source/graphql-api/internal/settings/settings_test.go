package settings

// ============================================================================
// Implementation order: 6 of 10
// Depends on: statemachine.Thresholds
// Unblocks:   check.Spec defaults (#8)
// ============================================================================
//
// The settings table (DB/tables/100_settings.sql) is a key → jsonb store.
// Parse turns its rows into one typed, validated struct so nothing else reads
// raw JSON.
//
// Suggested API (internal/settings/settings.go):
//
//	type Settings struct {
//		RawRetentionDays         int           // retention.raw_days
//		RollupRetentionDays      int           // retention.rollup_days
//		DefaultInterval          time.Duration // defaults.interval_seconds
//		DefaultFailureThreshold  int           // defaults.failure_threshold
//		DefaultRecoveryThreshold int           // defaults.recovery_threshold
//	}
//
//	func Defaults() Settings
//	func Parse(rows map[string]json.RawMessage) (Settings, error)
//	func (s Settings) Validate() error
//	func (s Settings) Thresholds() statemachine.Thresholds

// ----------- Defaults -----------
// [ ] TestDefaults_MatchSeedValuesInSettingsSQL
//       30, 365, 60s, 3, 2. Keep in sync with 100_settings.sql
// [ ] TestDefaults_AreValid

// ----------- Parse -----------
// [ ] TestParse_EmptyMapReturnsDefaults
// [ ] TestParse_AllKeysPresentOverridesEveryField
// [ ] TestParse_OnlyOverridesKeysThatArePresent
// DECIDE: unknown keys are an error or ignored? Recommended: ignored, so an
// older binary still starts against a DB that a newer one has added keys to.
// [ ] TestParse_UnknownKeysAreIgnored
// [ ] TestParse_WrongJSONTypeReturnsErrorNamingTheKey
//       e.g. retention.raw_days = "\"thirty\"", and the error contains the key
// [ ] TestParse_FractionalNumberReturnsError
//       e.g. 30.5 for a day count
// [ ] TestParse_JSONNullReturnsError
//       the column is NOT NULL, but the JSON literal null still fits in it
// [ ] TestParse_IntervalSecondsBecomesDuration
// [ ] TestParse_RunsValidate
//       a parsed-but-invalid value (raw_days = 0) returns a Validate error

// ----------- Validate -----------
// [ ] TestValidate_RawRetentionBelowOneReturnsError
// [ ] TestValidate_RollupRetentionShorterThanRawReturnsError
//       get_uptime relies on rollups covering at least as far back as raw data
// [ ] TestValidate_DefaultIntervalBelowFiveSecondsReturnsError
//       matches checks_interval_ck in 040_checks.sql
// [ ] TestValidate_DefaultIntervalNotWholeSecondsReturnsError
// [ ] TestValidate_DefaultThresholdsWrapStatemachineErrors
//       errors.Is(err, statemachine.ErrThresholdsFailureTooLow), via
//       Thresholds().Validate() rather than duplicating the rule

// ----------- Thresholds -----------
// [ ] TestSettings_ThresholdsReturnsDefaultThresholds
