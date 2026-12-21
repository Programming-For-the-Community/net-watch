package notify

// Severity is how urgent a Notification is.
type Severity int

// Severity levels, lowest first.
const (
	SeverityInfo     Severity = iota // a check recovered
	SeverityCritical                 // a check went down
)
