package clipboard

import (
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/goodmorningkay/fixlinks/internal/links"
)

const input = "https://x.com/a/status/1?ref=x"
const output = "https://fixupx.com/a/status/1?ref=x"

// The tests use a virtual clock. synctest.Wait lets the worker finish before
// the test reads the clipboard or supplies the next event.
type fakePort struct {
	seq          uint32
	text         string
	busy, open   bool
	opens, reads int
	writes       atomic.Int32 // inspected between timed retries
	afterRead    func()
	onRestore    func()
}

func (p *fakePort) copy(text string) {
	p.seq++
	p.text = text
}

func (p *fakePort) Sequence() uint32 { return p.seq }

func (p *fakePort) Open() bool {
	if p.open {
		panic("concurrent clipboard access")
	}
	p.opens++
	p.open = !p.busy
	return p.open
}

func (p *fakePort) Text() (string, error) {
	if !p.open {
		panic("unprotected read")
	}
	p.reads++
	return p.text, nil
}

func (p *fakePort) Close() {
	p.open = false
	if action := p.afterRead; action != nil {
		p.afterRead = nil
		action()
	}
}

func (p *fakePort) Replace(original, replacement string) error {
	if !p.open || original != p.text {
		panic("stale or unprotected write")
	}
	p.writes.Add(1)
	if p.onRestore != nil {
		p.copy(original)
		p.onRestore()
		return errors.New("write failed and original restored")
	}
	p.copy(replacement)
	return nil
}

func TestIgnoreExistingTextAndOwnWrites(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &fakePort{text: input}
		m := Start(p, links.Defaults())
		defer m.Stop()
		m.Changed()
		synctest.Wait()
		if p.reads != 0 {
			t.Fatal("read existing clipboard")
		}
		p.copy(input)
		m.Changed()
		synctest.Wait()
		m.Changed() // Windows reports the app's replacement too.
		time.Sleep(time.Hour)
		synctest.Wait()
		if p.text != output || p.writes.Load() != 1 || p.reads != 2 || p.open {
			t.Fatalf("unexpected clipboard activity: %+v", p)
		}
	})
}

func TestNewerCopyWinsBetweenReads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &fakePort{}
		m := Start(p, links.Defaults())
		defer m.Stop()
		p.afterRead = func() {
			p.copy("newer text")
			m.Changed()
		}
		p.copy(input)
		m.Changed()
		synctest.Wait()
		if p.text != "newer text" || p.writes.Load() != 0 {
			t.Fatal("overwrote a newer copy")
		}
	})
}

func TestPauseDuringReadAndResumeWithNewRules(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := links.Defaults()
		p := &fakePort{}
		m := Start(p, cfg)
		defer m.Stop()
		p.afterRead = func() { m.Configure(false, cfg) }
		p.copy(input)
		m.Changed()
		synctest.Wait()
		m.Changed()
		synctest.Wait()
		if p.writes.Load() != 0 || p.reads != 1 {
			t.Fatal("accessed clipboard after pause")
		}
		cfg.RemoveMetadata = true
		m.Configure(true, cfg)
		synctest.Wait()
		if p.text != "https://fixupx.com/a/status/1" || p.writes.Load() != 1 {
			t.Fatal("did not apply the new rules on resume")
		}
	})
}

func TestNewCopySupersedesBusyClipboardRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &fakePort{busy: true}
		m := Start(p, links.Defaults())
		defer m.Stop()
		p.copy(input)
		m.Changed()
		time.Sleep(10 * time.Millisecond)
		synctest.Wait()
		if p.opens < 2 {
			t.Fatal("did not retry a busy clipboard")
		}
		p.busy = false
		p.copy("https://instagram.com/p/NEW")
		m.Changed()
		synctest.Wait()
		if p.text != "https://kkinstagram.com/p/NEW" || p.writes.Load() != 1 {
			t.Fatal("new link waited for the old retry")
		}
	})
}

func TestRecoveryNotificationsCannotStartAWriteLoop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &fakePort{}
		m := Start(p, links.Defaults())
		defer m.Stop()
		p.onRestore = m.Changed
		p.copy(input)
		m.Changed()
		synctest.Wait()
		if p.writes.Load() != 1 {
			t.Fatal("notification bypassed retry delay")
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if p.text != input || int(p.writes.Load()) != 1+len(retryDelays) {
			t.Fatalf("unexpected number of attempts: %d", p.writes.Load())
		}
	})
}

func TestStopDuringReadPreventsLateWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &fakePort{}
		m := Start(p, links.Defaults())
		p.afterRead = m.Stop
		p.copy(input)
		m.Changed()
		<-m.done
		if p.text != input || p.writes.Load() != 0 {
			t.Fatal("modified the clipboard during shutdown")
		}
	})
}
