//go:build installedtest

// This driver is compiled only into isolated installed test packages. The
// released app has no HTTP listener, test clipboard or feed override.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/goodmorningkay/fixlinks/internal/clipboard"
	"github.com/goodmorningkay/fixlinks/internal/links"
	"github.com/goodmorningkay/fixlinks/internal/updates"
)

type testConfig struct {
	ID, Feed, Profile, Log, Token string
	ControlPort                   int
}

// The driver supplies synthetic clipboard changes. The test binary never
// reads the clipboard on the machine that runs the installed test.
type testClipboard struct {
	sync.Mutex
	seq  atomic.Uint32
	text string
}

func (p *testClipboard) Sequence() uint32      { return p.seq.Load() }
func (p *testClipboard) Open() bool            { p.Lock(); return true }
func (p *testClipboard) Close()                { p.Unlock() }
func (p *testClipboard) Text() (string, error) { return p.text, nil }
func (p *testClipboard) Replace(_, next string) error {
	p.text = next
	p.seq.Add(1)
	return nil
}

func configuration(exe string) (environment, error) {
	data, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "installed-test.json"))
	if err != nil {
		return environment{}, err
	}
	var c testConfig
	if err := json.Unmarshal(data, &c); err != nil {
		return environment{}, err
	}
	if !strings.HasPrefix(c.ID, "fixlinks-update-test-") || !strings.HasPrefix(c.Feed, "http://127.0.0.1:") || c.Token == "" {
		return environment{}, errors.New("invalid installed test configuration")
	}
	driver := &testDriver{config: c, exe: exe, messages: []testMessage{}}
	return environment{
		id:      c.ID,
		profile: c.Profile,
		feed:    c.Feed + "/feed/" + version,
		connect: driver.connect,
	}, nil
}

type testItem struct {
	Label   string `json:"label"`
	Enabled bool   `json:"enabled"`
	Checked bool   `json:"checked"`
}

type testMessage struct {
	Message string   `json:"message,omitempty"`
	Buttons []string `json:"buttons,omitempty"`
}

type testDriver struct {
	config   testConfig
	exe      string
	app      *application
	port     testClipboard
	history  [][]testItem
	messages []testMessage
	response int
}

func (d *testDriver) log(event string, detail any) {
	f, err := os.OpenFile(d.config.Log, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer f.Close()
	json.NewEncoder(f).Encode(map[string]any{
		"event":   event,
		"detail":  detail,
		"version": version,
		"pid":     os.Getpid(),
		"time":    time.Now().UTC(),
	})
}

func (d *testDriver) connect(a *application) error {
	d.app = a
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", d.config.ControlPort))
	if err != nil {
		return err
	}
	a.monitor = clipboard.Start(&d.port, a.store.Current().Options)
	a.updater.Changed = func(_ updates.State) {
		items := d.items()
		d.history = append(d.history, items)
		d.log("menu", items)
	}
	a.updater.Notify = func(n updates.Notice) {
		d.log("notice", n)
		if n == updates.Downloaded {
			a.notice(n)
			return
		}
		msg := "FixLinks is up to date."
		if n == updates.Error {
			msg = "Could not complete the update. Try again later."
		}
		d.messages = append(d.messages, testMessage{Message: msg})
	}
	a.confirm = func() bool {
		d.messages = append(d.messages, testMessage{
			Buttons: []string{"Return to settings", "Discard changes and restart"},
		})
		return d.response == 1
	}
	d.log("launch", d.exe)
	server := &http.Server{Handler: d, ReadHeaderTimeout: 3 * time.Second}
	go server.Serve(listener)
	return nil
}

func (d *testDriver) items() []testItem {
	var items []testItem
	for _, item := range d.app.menu() {
		items = append(items, testItem{Label: item.Label, Enabled: !item.Disabled, Checked: item.Checked})
	}
	return items
}

type request struct {
	Label, Text string
	Hosts       links.Hosts
	Response    int
}

func (d *testDriver) action(path string, in request) error {
	a := d.app
	switch path {
	case "/status":
	case "/click":
		for _, item := range a.menu() {
			if item.Label == in.Label && item.ID != 0 && !item.Disabled {
				a.command(item.ID)
				return nil
			}
		}
		return errors.New("menu command unavailable")
	case "/clipboard":
		d.port.Lock()
		d.port.Replace("", in.Text)
		d.port.Unlock()
		a.monitor.Changed()
	case "/dialog":
		d.response = in.Response
	case "/save-settings":
		if !a.window.TestSave(in.Hosts) {
			return errors.New("save failed")
		}
	default:
		return errors.New("unknown test request")
	}
	return nil
}

func (d *testDriver) status() map[string]any {
	a := d.app
	windows := []string{}
	if a.window.HasSettings() {
		windows = append(windows, "Fix services")
	}
	d.port.Lock()
	text := d.port.text
	d.port.Unlock()
	return map[string]any{
		"version":       version,
		"pid":           os.Getpid(),
		"execPath":      d.exe,
		"isPackaged":    a.installed,
		"clipboardText": text,
		"menu":          d.items(),
		"history":       d.history,
		"windows":       windows,
		"messages":      d.messages,
		"login":         map[string]bool{"openAtLogin": a.login.Enabled()},
	}
}

func (d *testDriver) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("x-test-token") != d.config.Token {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var in request
	if r.Method == "POST" {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&in); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
	}
	type reply struct {
		code int
		data []byte
	}
	// Menu operations and the status snapshot must both run on the window
	// thread. A buffered reply lets that thread finish after a client timeout.
	result := make(chan reply, 1)
	d.app.window.Post(func() {
		code := http.StatusOK
		var data []byte
		if err := d.action(r.URL.Path, in); err != nil {
			code = http.StatusBadRequest
			data, _ = json.Marshal(map[string]string{"error": err.Error()})
		} else {
			data, _ = json.Marshal(d.status())
		}
		result <- reply{code, data}
	})
	select {
	case out := <-result:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(out.code)
		w.Write(out.data)
	case <-r.Context().Done():
	}
}
