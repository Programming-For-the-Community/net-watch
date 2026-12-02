package statemachine

import (
	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/model"
)

// Pause returns a new status with the state set to paused and the counters reset.
func Pause() Status {
	return Status{State: model.StatePaused}
}

// Reset returns a status with no history: unknown, with both counters at 0.
// Use it when a check is created, resumed after a pause, or reconfigured.
func Reset() Status {
	return Status{State: model.StateUnknown}
}

// Resume returns a new status with state unknown to undo a pause. It returns an error
// and the original statusif the input status is not paused. The counters are reset to 0.
func Resume(s Status) (Status, error) {

	err := s.Validate()

	if err != nil {
		return s, err
	}

	if s.State != model.StatePaused {
		return s, ErrInvalidResumeState
	}

	return Status{State: model.StateUnknown}, err
}
