package statemachine

// Step takes a Status and a boolean indicating whether the latest check was successful, and
// returns a Transition with the previous status, the next status, and the event that occurred.
// It also returns an error if the next status or event could not be determined.
func Step(status Status, success bool, thresholds Thresholds) (Transition, error) {
	next, nextErr := Next(status, success, thresholds)

	if nextErr != nil {
		return Transition{}, nextErr
	}

	event, classifyErr := Classify(status, next)

	if classifyErr != nil {
		return Transition{}, classifyErr
	}

	return Transition{
		Prev:  status,
		Next:  next,
		Event: event,
	}, nil
}
