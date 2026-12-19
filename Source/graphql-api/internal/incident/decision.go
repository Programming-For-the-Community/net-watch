package incident

import (
	"time"

	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/checkstatus"
	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/model"
	"github.com/Programming-For-the-Community/net-watch/graphql-api/internal/statemachine"
)

// Decide determines the appropriate action to take based on the current incident state, check ID, event, next status, and result of the check.
func Decide(open *Incident, checkID int64, ev statemachine.Event, next statemachine.Status, res checkstatus.Result) (Action, error) {
	if open == nil {
		return NilIncidentHandler(checkID, ev, res, next), nil
	}

	return NonNilIncidentHandler(open, checkID, ev, res, next)
}

// NilIncidentHandler handles the Incident decisions when the open incident is nil
func NilIncidentHandler(checkID int64, ev statemachine.Event, res checkstatus.Result, next statemachine.Status) Action {
	var incident Incident
	var action ActionKind

	switch ev {
	case statemachine.EventWentDown:
		action = ActionOpen
		incident = Incident{
			CheckID:      checkID,
			NetworkID:    res.NetworkID,
			StartedAt:    res.CheckedAt,
			FailureCount: next.Failures,
			FirstError:   res.Error,
			LastError:    res.Error,
			Notes:        "",
		}
	default:
		action = ActionNone
	}

	return Action{action, incident}
}

// NonNilIncidentHandler handles the Incident decisions when the open incident is not nil
func NonNilIncidentHandler(open *Incident, checkID int64, ev statemachine.Event, res checkstatus.Result, next statemachine.Status) (Action, error) {
	var incident Incident
	var action ActionKind
	var err error

	if open.CheckID != checkID {
		return Action{ActionNone, Incident{}}, ErrIncidentWrongCheck
	}

	if open.ResolvedAt != nil {
		return Action{ActionNone, Incident{}}, ErrIncidentNotOpen
	}

	switch ev {
	case statemachine.EventWentDown:
		action = ActionNone
		err = ErrIncidentAlreadyOpen
	case statemachine.EventNone:
		if next.State == model.StateDown && !res.Success {
			action = ActionUpdate
			incident = Incident{
				ID:           open.ID,
				CheckID:      checkID,
				NetworkID:    open.NetworkID,
				StartedAt:    open.StartedAt,
				ResolvedAt:   open.ResolvedAt,
				FailureCount: open.FailureCount + 1,
				FirstError:   open.FirstError,
				LastError:    res.Error,
				Notes:        open.Notes,
			}
		}
	case statemachine.EventRecovered:
		if res.CheckedAt.Before(open.StartedAt) {
			err = ErrResolvedBeforeStarted
			action = ActionNone
		} else {
			action = ActionResolve
			incident = *open
			incident.ResolvedAt = &res.CheckedAt
		}
	default:
		action = ActionNone
	}

	return Action{action, incident}, err
}

// OnPause is called when a check is paused. It resolves the open incident at
// the pause time and notes why, or returns ActionNone if there is none.
func OnPause(open *Incident, at time.Time) Action {
	if open == nil {
		return Action{ActionNone, Incident{}}
	}

	incident := *open
	pausedTimeNote := "check paused at " + at.UTC().Format(time.RFC3339)

	incident.ResolvedAt = &at

	if open.Notes == "" {
		incident.Notes = pausedTimeNote
	} else {
		incident.Notes = open.Notes + "; " + pausedTimeNote
	}

	return Action{ActionResolve, incident}
}
