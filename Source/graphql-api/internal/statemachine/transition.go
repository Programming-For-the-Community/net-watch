package statemachine

// Transition represents a change in status, including the previous status,
// the next status, and the event that caused the transition.
type Transition struct {
	Prev  Status
	Next  Status
	Event Event
}
