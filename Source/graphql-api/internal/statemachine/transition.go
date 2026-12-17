package statemachine

// Transition represents a change in status, including the previous status,
// the next status, and the event that caused the transition.
type Transition struct {
	Prev  Status
	Next  Status
	Event Event
}

// StateChanged compares the previous and next statuses in the transition
// and returns true if the state has changed, false otherwise.
func (tr Transition) StateChanged() bool {
	return tr.Prev.State != tr.Next.State
}
