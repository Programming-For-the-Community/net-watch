package incident

import "errors"

// Errors Decide returns when its input is inconsistent with the incidents
// table's constraints.
var (
	ErrIncidentAlreadyOpen   = errors.New("check already has an open incident")
	ErrIncidentWrongCheck    = errors.New("open incident belongs to a different check")
	ErrIncidentNotOpen       = errors.New("incident passed as open is already resolved")
	ErrResolvedBeforeStarted = errors.New("incident would be resolved before it started")
)
