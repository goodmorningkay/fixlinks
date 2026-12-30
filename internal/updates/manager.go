// Package updates runs the installed updater off the window thread. The UI
// thread owns all state. Post returns timer and worker results to that thread.
package updates

import "time"

const (
	firstRunDelay = 10 * time.Second // Squirrel can still hold its install lock.
	startupDelay  = 30 * time.Second
	checkInterval = 6 * time.Hour
)

// Backend checks and downloads updates in the background. Restart starts
// the launcher and returns immediately so the old app can exit.
type Backend interface {
	Check() (bool, error)
	Download() error
	Restart() error
}

// Manager handles one check or download at a time. Set the callbacks before
// Start. A nil Backend leaves the controls disabled in standalone builds.
type Manager struct {
	Backend Backend
	Post    func(func())
	Notify  func(Notice)
	Changed func(State) // optional observer for the installed test

	state     State
	started   bool
	stopped   bool
	automatic bool

	firstRun   *time.Timer
	scheduled  *time.Timer
	generation uint64
}

func (m *Manager) State() State { return m.state }

func (m *Manager) set(state State) {
	m.state = state
	if m.Changed != nil {
		m.Changed(state)
	}
}

func (m *Manager) Start(automatic, firstRun bool) {
	if m.started || m.stopped || m.Backend == nil {
		return
	}
	m.started = true
	m.automatic = automatic
	if firstRun {
		m.set(Waiting)
		m.firstRun = time.AfterFunc(firstRunDelay, func() {
			m.Post(func() {
				if !m.stopped && m.state == Waiting {
					m.set(Idle)
				}
			})
		})
	} else {
		m.set(Idle)
	}
	m.schedule(startupDelay)
}

// SetAutomatic changes future checks. A download in progress can finish.
func (m *Manager) SetAutomatic(enabled bool) {
	m.automatic = enabled
	m.schedule(startupDelay)
}

func (m *Manager) cancelScheduled() {
	// Stop cannot withdraw a callback already queued on the UI thread.
	m.generation++
	if m.scheduled != nil {
		m.scheduled.Stop()
		m.scheduled = nil
	}
}

func (m *Manager) schedule(delay time.Duration) {
	m.cancelScheduled()
	if !m.automatic || m.stopped || (m.state != Waiting && m.state != Idle && m.state != Failed) {
		return
	}
	generation := m.generation
	m.scheduled = time.AfterFunc(delay, func() {
		m.Post(func() {
			if generation == m.generation {
				m.check(false)
			}
		})
	})
}

// CheckNow starts a manual check and reports whether the request was accepted.
func (m *Manager) CheckNow() bool { return m.check(true) }

func (m *Manager) check(manual bool) bool {
	if m.stopped || (m.state != Idle && m.state != Failed) {
		return false
	}
	m.cancelScheduled()
	m.set(Checking)
	go func() {
		available, err := m.Backend.Check()
		m.Post(func() { m.checked(manual, available, err) })
	}()
	return true
}

func (m *Manager) checked(manual, available bool, err error) {
	if m.stopped {
		return
	}
	if err != nil || !available {
		m.finishCheck(manual, err)
		return
	}
	m.set(Downloading)
	go func() {
		err := m.Backend.Download()
		m.Post(func() { m.downloaded(manual, err) })
	}()
}

func (m *Manager) downloaded(manual bool, err error) {
	if m.stopped {
		return
	}
	if err != nil {
		m.finishCheck(manual, err)
		return
	}
	// A staged release stays ready until the user restarts or exits.
	m.set(Ready)
	m.Notify(Downloaded)
}

// A check without a staged release schedules the next automatic check.
// Only a manual request needs feedback for errors or an up-to-date app.
func (m *Manager) finishCheck(manual bool, err error) {
	notice := Current
	if err != nil {
		m.set(Failed)
		notice = Error
	} else {
		m.set(Idle)
	}
	m.schedule(checkInterval)
	if manual {
		m.Notify(notice)
	}
}

// Restart returns true only after the launcher accepts the restart.
func (m *Manager) Restart() bool {
	if m.state != Ready || m.stopped {
		return false
	}
	m.set(Installing)
	if err := m.Backend.Restart(); err != nil {
		m.set(Ready)
		// Let the caller restore clipboard processing before a modal alert.
		m.Post(func() {
			if !m.stopped {
				m.Notify(Error)
			}
		})
		return false
	}
	return true
}

func (m *Manager) Stop() {
	m.stopped = true
	m.cancelScheduled()
	if m.firstRun != nil {
		m.firstRun.Stop()
	}
}
