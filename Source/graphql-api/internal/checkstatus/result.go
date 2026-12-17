package checkstatus

import (
	"time"
)

// Result contains the outcome of a network check.
type Result struct {
	NetworkID int64
	CheckedAt time.Time
	Success   bool
	LatencyMs *float32
	Error     string
}
