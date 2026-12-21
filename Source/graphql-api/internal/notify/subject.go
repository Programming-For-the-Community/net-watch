package notify

// Subject identifies the check a notification is about, with the names to
// show for it.
type Subject struct {
	CheckID int64
	// DeviceName is shown in the title. If it is empty, CheckName is used
	// instead.
	DeviceName string
	CheckName  string
}

// displayName is the name to show in a notification title: the device name,
// or the check name if the device name is empty.
func (s Subject) displayName() string {
	if s.DeviceName != "" {
		return s.DeviceName
	}
	return s.CheckName
}
