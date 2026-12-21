package notify

// Notification is the text of one desktop notification, built by Build for
// the GraphQL subscription that Electron turns into a native notification.
type Notification struct {
	// Key identifies the check the notification is about. It is the same for
	// a check's down and recovery notifications, so Electron can replace the
	// "down" one instead of stacking both.
	Key string
	// Title names the device, e.g. "NAS is down".
	Title string
	// Body names the check and adds detail: the last error when it went down,
	// the outage length when it recovered.
	Body     string
	Severity Severity
}
