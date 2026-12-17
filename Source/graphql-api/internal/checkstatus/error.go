package checkstatus

import "errors"

var (
	// ErrStaleResult indicates that a result is stale.
	ErrStaleResult = errors.New("stale result")
	// ErrMissingCheckedAt indicates that checked_at is missing.
	ErrMissingCheckedAt = errors.New("missing checked_at")
)
