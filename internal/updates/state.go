package updates

// State controls which tray action is available on the UI thread.
type State int

const (
	Unavailable State = iota
	Waiting
	Idle
	Checking
	Downloading
	Ready
	Installing
	Failed
)

func (s State) Menu() (label string, enabled bool) {
	switch s {
	case Unavailable:
		return "Updates require the Windows installer", false
	case Waiting:
		return "Updates start shortly…", false
	case Checking:
		return "Checking for update…", false
	case Downloading:
		return "Downloading update…", false
	case Ready:
		return "Restart to update", true
	case Installing:
		return "Restarting…", false
	default:
		return "Check for update", true
	}
}

type Notice int

const (
	Current Notice = iota
	Downloaded
	Error
)
