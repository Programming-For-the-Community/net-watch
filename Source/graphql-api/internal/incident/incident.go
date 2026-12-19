package incident

import "time"

// Incident mirrors a row of the incidents table (DB/tables/050_incidents.sql).
type Incident struct {
	ID           int64
	CheckID      int64
	NetworkID    int64
	StartedAt    time.Time
	ResolvedAt   *time.Time
	FailureCount int
	FirstError   string
	LastError    string
	Notes        string
}
