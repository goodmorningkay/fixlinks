package updates

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

var failure = errors.New("simulated failure")

type backend struct {
	update               bool
	checkErr, restartErr error
}

func (b *backend) Check() (bool, error) { return b.update, b.checkErr }
func (b *backend) Download() error      { return nil }
func (b *backend) Restart() error       { return b.restartErr }

type fixture struct {
	Manager
	backend backend
	queue   chan func()
	notices []Notice
	states  []State
}

func newFixture(auto, first bool) *fixture {
	f := &fixture{queue: make(chan func(), 4)}
	f.Backend = &f.backend
	f.Post = func(fn func()) { f.queue <- fn }
	f.Notify = func(n Notice) { f.notices = append(f.notices, n) }
	f.Changed = func(s State) { f.states = append(f.states, s) }
	f.Start(auto, first)
	return f
}

func (f *fixture) drain() {
	for {
		synctest.Wait()
		select {
		case fn := <-f.queue:
			fn()
		default:
			return
		}
	}
}

func (f *fixture) expect(t *testing.T, state State, notices ...Notice) {
	t.Helper()
	f.drain()
	if f.State() != state || !slices.Equal(f.notices, notices) {
		t.Fatalf("states %v, notices %v, want %d %v", f.states, f.notices, state, notices)
	}
}

func TestInstalledFeedAndResponse(t *testing.T) {
	if Feed("1.4.0") != "https://update.electronjs.org/goodmorningkay/fixlinks/win32-x64/1.4.0" {
		t.Fatal("wrong feed")
	}
	if _, err := available([]byte("invalid response")); err == nil {
		t.Fatal("treated a failed check as current")
	}
	responses := map[string]bool{
		`{"releasesToApply":[]}`:                                false,
		"100\r\n" + `{"releasesToApply":[{"version":"1.5.0"}]}`: true,
	}
	for out, want := range responses {
		if got, err := available([]byte(out)); err != nil || got != want {
			t.Errorf("%q: %v %v", out, got, err)
		}
	}
}

func TestAutomaticSchedulingAndFirstRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(true, true)
		defer f.Stop()
		f.Start(true, true)
		if f.CheckNow() {
			t.Fatal("check during install lock")
		}
		time.Sleep(10 * time.Second)
		f.expect(t, Idle)
		time.Sleep(19 * time.Second)
		f.expect(t, Idle)
		if len(f.states) != 2 {
			t.Fatal(f.states)
		}
		time.Sleep(time.Second)
		f.expect(t, Idle)
		if !slices.Equal(f.states, []State{Waiting, Idle, Checking, Idle}) {
			t.Fatal(f.states)
		}
		f.backend.checkErr = failure
		time.Sleep(6*time.Hour - time.Second)
		f.expect(t, Idle)
		time.Sleep(time.Second)
		f.expect(t, Failed)
		f.backend.checkErr = nil
		f.backend.update = true
		time.Sleep(6 * time.Hour)
		f.expect(t, Ready, Downloaded)
		time.Sleep(24 * time.Hour)
		f.expect(t, Ready, Downloaded)
	})
}

func TestFailedRestartLeavesUpdateReady(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(false, false)
		defer f.Stop()
		f.backend.update = true
		if !f.CheckNow() || f.CheckNow() {
			t.Fatal("expected one manual check")
		}
		f.expect(t, Ready, Downloaded)
		f.backend.restartErr = failure
		if f.Restart() {
			t.Fatal("failed restart accepted")
		}
		f.expect(t, Ready, Downloaded, Error)
		f.backend.restartErr = nil
		if !f.Restart() || f.Restart() || f.CheckNow() {
			t.Fatal("unexpected restart state")
		}
		f.expect(t, Installing, Downloaded, Error)
	})
}

func TestDisableAutomaticAndIgnoreLateEvents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(true, false)
		time.Sleep(30 * time.Second)
		synctest.Wait() // A timer callback may already be queued when disabled.
		f.SetAutomatic(false)
		time.Sleep(12 * time.Hour)
		f.expect(t, Idle)
		if len(f.states) != 1 {
			t.Fatal(f.states)
		}
		f.backend.update = true
		f.SetAutomatic(true)
		time.Sleep(30 * time.Second)
		(<-f.queue)()
		(<-f.queue)()
		if f.State() != Downloading {
			t.Fatal(f.states)
		}
		f.Stop()
		f.expect(t, Downloading)
		if f.Restart() || f.CheckNow() {
			t.Fatal("action after shutdown")
		}
	})
}
