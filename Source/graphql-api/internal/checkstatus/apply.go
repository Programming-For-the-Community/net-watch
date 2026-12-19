package checkstatus

import (
	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/statemachine"

	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/model"
)

// Apply applies a check result to a row and returns the resulting event.
func Apply(r Row, res Result, t statemachine.Thresholds) (Row, statemachine.Event, error) {

	if res.CheckedAt.IsZero() {
		return r, statemachine.EventNone, ErrMissingCheckedAt
	}

	if r.LastCheckedAt != nil && res.CheckedAt.Before(*r.LastCheckedAt) {
		return r, statemachine.EventNone, ErrStaleResult
	}

	if r.Status.State == model.StatePaused {
		return r, statemachine.EventNone, nil
	}

	newRow := r.NewRowFromResult(res)

	transition, transitionErr := statemachine.Step(r.Status, res.Success, t)

	newRow.Status = transition.Next

	if transitionErr != nil {
		return r, statemachine.EventNone, transitionErr
	}

	if transition.StateChanged() {
		newRow.StateChangedAt = res.CheckedAt
	}

	return newRow, transition.Event, nil
}
