package checkstatus

import (
	"time"

	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/statemachine"
)

// New returns a new Row with the given checkID and the current time as StateChangedAt.
func New(checkID int64, now time.Time) Row {
	return Row{
		CheckID:        checkID,
		Status:         statemachine.Reset(),
		StateChangedAt: now,
	}
}
