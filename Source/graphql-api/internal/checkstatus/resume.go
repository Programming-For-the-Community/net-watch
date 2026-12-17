package checkstatus

import (
	"time"

	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/statemachine"
)

// Resume resumes a check status and records when the state changed.
func Resume(r Row, now time.Time) (Row, error) {
	resumeStatus, err := statemachine.Resume(r.Status)

	if err != nil {
		return r, err
	}

	newRow := r
	newRow.Status = resumeStatus
	newRow.StateChangedAt = now

	return newRow, nil
}
