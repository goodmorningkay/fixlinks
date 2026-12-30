// Package clipboard serializes clipboard notifications. Only the worker opens
// the clipboard, so delayed rendering cannot block the tray's message loop.
package clipboard

import (
	"sync"
	"time"

	"github.com/goodmorningkay/fixlinks/internal/links"
)

// Port excludes other writers from Open until Close. Text returns an empty
// string for non-text data. Replace must try to restore the original on failure.
type Port interface {
	Sequence() uint32
	Open() bool
	Close()
	Text() (string, error)
	Replace(original, replacement string) error
}

type config struct {
	enabled  bool
	options  links.Options
	revision uint64
}

func (c config) active(revision uint64) bool {
	return c.enabled && c.revision == revision
}

// A copy and a rule change can each require a new conversion. Remember their
// counters so we never have to keep clipboard text between notifications.
type change struct {
	sequence uint32
	revision uint64
}

// Monitor runs one worker. The UI can send notifications and change options
// even while another app is still preparing its clipboard data.
type Monitor struct {
	port Port
	wake chan struct{}
	stop chan struct{}
	done chan struct{}

	// Serialize changes to the options with the final write. Never hold this
	// lock while asking another process for clipboard data.
	mu     sync.Mutex
	config config
}

// Start records the current sequence so pre-existing text stays unchanged.
func Start(port Port, options links.Options) *Monitor {
	m := &Monitor{
		port:   port,
		wake:   make(chan struct{}, 1),
		stop:   make(chan struct{}),
		done:   make(chan struct{}),
		config: config{enabled: true, options: options},
	}
	go m.run(change{sequence: port.Sequence()})
	return m
}

// Changed coalesces bursts. The worker always reads the latest value.
func (m *Monitor) Changed() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// Configure invalidates work in progress. Resume and rule changes must
// reconsider the current clipboard even if its sequence number did not change.
func (m *Monitor) Configure(enabled bool, options links.Options) {
	m.mu.Lock()
	m.config.enabled = enabled
	m.config.options = options
	m.config.revision++
	m.mu.Unlock()
	m.Changed()
}

func (m *Monitor) snapshot() config {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.config
}

// Stop waits for a write in progress. A delayed read can finish after
// shutdown, but it can no longer write.
func (m *Monitor) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.config.enabled = false
	close(m.stop)
}

var retryDelays = [...]time.Duration{
	5 * time.Millisecond, 15 * time.Millisecond, 30 * time.Millisecond,
	60 * time.Millisecond, 120 * time.Millisecond, 250 * time.Millisecond,
	500 * time.Millisecond,
}

func (m *Monitor) run(last change) {
	defer close(m.done)
	var retry <-chan time.Time // nil disables the timer case at idle
	retries := 0
	for {
		retryDue := false
		select {
		case <-m.stop:
			return
		case <-m.wake:
		case <-retry:
			retryDue = true
		}

		cfg := m.snapshot()
		if !cfg.enabled {
			retry = nil
			continue
		}

		next := change{sequence: m.port.Sequence(), revision: cfg.revision}
		if next != last {
			retries = 0
		} else if !retryDue {
			// Ignore duplicate notifications, including our own writes. Only
			// the timer may retry the same change after a failure.
			continue
		}

		retry = nil
		sequence, ok := m.process(cfg, next.sequence)
		last = change{sequence: sequence, revision: cfg.revision}
		if !ok && retries < len(retryDelays) {
			retry = time.After(retryDelays[retries])
			retries++
		}
	}
}

// process returns the sequence we actually handled. Only a failed attempt
// needs another try. An unsupported value is a successful no-op.
func (m *Monitor) process(cfg config, sequence uint32) (uint32, bool) {
	if !m.port.Open() {
		return sequence, false
	}
	text, err := m.port.Text()
	sequence = m.port.Sequence() // Delayed rendering can change the sequence.
	m.port.Close()
	if err != nil {
		return sequence, false
	}

	replacement := links.Rewrite(text, cfg.options)
	if replacement == "" {
		return sequence, true
	}
	return m.replaceIfCurrent(change{sequence: sequence, revision: cfg.revision}, text, replacement)
}

// The clipboard was unlocked during conversion. Recheck both the content
// and the options before committing the replacement.
func (m *Monitor) replaceIfCurrent(source change, text, replacement string) (uint32, bool) {
	if !m.snapshot().active(source.revision) || !m.port.Open() {
		return source.sequence, false
	}
	defer m.port.Close()
	if m.port.Sequence() != source.sequence {
		return source.sequence, false
	}
	current, err := m.port.Text()
	if err != nil || current != text || m.port.Sequence() != source.sequence {
		return source.sequence, false
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.config.active(source.revision) {
		return source.sequence, false
	}
	err = m.port.Replace(text, replacement)
	// A recovery write after a failure also advances the sequence. Remember
	// it so the recovery notification cannot restart the retry budget.
	return m.port.Sequence(), err == nil
}
