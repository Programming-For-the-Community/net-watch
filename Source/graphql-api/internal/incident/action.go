package incident

// ActionKind says which write, if any, the caller should make to the
// incidents table.
type ActionKind int

// Possible values of ActionKind.
const (
	ActionNone    ActionKind = iota // nothing to write
	ActionOpen                      // INSERT a new incident
	ActionUpdate                    // UPDATE the open incident's counters/error
	ActionResolve                   // set resolved_at on the open incident
)

// Action is the write Decide or OnPause asks the caller to make. Incident is
// the whole row as it should be after the write, or the zero value for
// ActionNone.
type Action struct {
	Kind     ActionKind
	Incident Incident
}
