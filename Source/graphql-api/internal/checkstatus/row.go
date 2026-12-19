package checkstatus

import (
	"time"

	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/statemachine"
)

// Row contains the current check status and incident information.
type Row struct {
	CheckID           int64
	Status            statemachine.Status
	LastCheckedAt     *time.Time
	LastLatencyMs     *float32
	LastError         *string
	LastNetworkID     *int64
	StateChangedAt    time.Time
	CurrentIncidentID *int64
}

// NewRowFromResult returns an updated row from the provided result
func (r Row) NewRowFromResult(res Result) Row {
	newRow := r

	newRow.LastCheckedAt = &res.CheckedAt
	newRow.LastLatencyMs = res.LatencyMs
	newRow.LastError = nil
	newRow.LastNetworkID = &res.NetworkID

	if !res.Success {
		newRow.LastError = &res.Error
	}

	return newRow
}
