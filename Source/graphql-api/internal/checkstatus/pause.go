package checkstatus

import (
	"time"

	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/model"
	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/statemachine"
)

// Pause marks a row as paused and updates its state-change timestamp if needed.
func Pause(r Row, now time.Time) Row {
	newRow := r
	newRow.Status = statemachine.Pause()

	if r.Status.State != model.StatePaused {
		newRow.StateChangedAt = now
	}

	return newRow
}
