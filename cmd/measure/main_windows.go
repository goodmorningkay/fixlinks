// Command measure exercises the installed app on an isolated Windows desktop.
// It replaces clipboard contents with synthetic text. It never logs that text.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/goodmorningkay/fixlinks/internal/win32"
)

type options struct {
	launch string
	image  string
	count  int
	warmup time.Duration
	idle   time.Duration
}

type result struct {
	LaunchMS  float64     `json:"launchMs,omitempty"`
	Idle      *idleResult `json:"idle,omitempty"`
	Copies    int         `json:"copies"`
	MedianMS  float64     `json:"medianMs"`
	P95MS     float64     `json:"p95Ms"`
	Timeouts  int         `json:"timeouts"`
	Incorrect int         `json:"incorrect"`
}

type observer struct {
	win32.Clipboard
	changed chan struct{}
}

// copy times one conversion from releasing the clipboard until the expected
// result is readable. A zero duration with no error means the deadline passed.
func (o observer) copy(id int, limit time.Duration) (time.Duration, error) {
	input := fmt.Sprintf("https://x.com/benchmark/status/%d?ref=test", id)
	expected := fmt.Sprintf("https://fixupx.com/benchmark/status/%d?ref=test", id)
	deadline := time.Now().Add(limit)
	for !o.Open() {
		if time.Now().After(deadline) {
			return 0, errors.New("clipboard is busy")
		}
		time.Sleep(time.Millisecond)
	}
	err := o.Replace("", input)
	o.Close()
	start := time.Now()
	if err != nil {
		return 0, err
	}
	timer := time.NewTimer(limit)
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
			return 0, nil
		case <-o.changed:
		}
		for !o.Open() {
			if time.Now().After(deadline) {
				return 0, nil
			}
			time.Sleep(time.Millisecond)
		}
		got, err := o.Text()
		o.Close()
		if err != nil {
			return 0, err
		}
		if got == expected {
			return time.Since(start), nil
		}
		if got != input {
			return 0, errors.New("unexpected clipboard result")
		}
	}
}

func checkStopped(image string) error {
	ids, err := matchingProcesses(image)
	if err != nil {
		return err
	}
	if len(ids) != 0 {
		return errors.New("close the app before using -launch")
	}
	return nil
}

// A launcher may exit before the app is ready. Observe the first successful
// conversion so that startup and clipboard registration are both included.
func (o observer) launchAndWait(path string) (time.Duration, error) {
	if err := checkStopped(filepath.Base(path)); err != nil {
		return 0, err
	}
	start := time.Now()
	app := exec.Command(path)
	if err := app.Start(); err != nil {
		return 0, err
	}
	app.Process.Release()
	for id := 100001; time.Since(start) < 10*time.Second; id++ {
		latency, err := o.copy(id, 50*time.Millisecond)
		if err != nil {
			return 0, err
		}
		if latency > 0 {
			return time.Since(start), nil
		}
	}
	return 0, errors.New("startup timeout")
}

func (o observer) measure(r *result, opts options) error {
	if opts.launch != "" {
		elapsed, err := o.launchAndWait(opts.launch)
		if err != nil {
			return err
		}
		r.LaunchMS = milliseconds(elapsed)
		opts.image = filepath.Base(opts.launch)
	}
	if opts.idle > 0 {
		time.Sleep(opts.warmup)
		stats, err := sampleIdle(opts.image, opts.idle)
		if err != nil {
			return err
		}
		r.Idle = stats
	}
	return o.measureCopies(r, opts.count)
}

func (o observer) measureCopies(r *result, count int) error {
	times := make([]time.Duration, 0, count)
	for i := 1; i <= count; i++ {
		// Avoid synchronizing the writer with Electron's 500 ms poll.
		time.Sleep(rand.N(500 * time.Millisecond))
		d, err := o.copy(i, 2*time.Second)
		r.Copies++
		switch {
		case err != nil:
			r.Incorrect++
		case d == 0:
			r.Timeouts++
		default:
			times = append(times, d)
		}
		if r.Incorrect+r.Timeouts >= 5 {
			return errors.New("five conversions failed")
		}
	}
	slices.Sort(times)
	if n := len(times); n > 0 {
		r.MedianMS = milliseconds(median(times))
		// Nearest-rank percentile, converted to a zero-based index.
		r.P95MS = milliseconds(times[(95*n-1)/100])
	}
	if r.Timeouts+r.Incorrect > 0 {
		return errors.New("conversion failed")
	}
	return nil
}

func milliseconds(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// The samples are non-negative, sorted and non-empty.
func median[T ~uint64 | ~int64](values []T) T {
	a, b := values[(len(values)-1)/2], values[len(values)/2]
	return a + (b-a)/2
}

func run() error {
	var opts options
	allow := flag.Bool("replace-clipboard", false, "allow the test to replace clipboard data")
	flag.StringVar(&opts.launch, "launch", "", "path to the installed application, if stopped")
	flag.StringVar(&opts.image, "image", "FixLinks.exe", "executable name of the running application")
	flag.IntVar(&opts.count, "count", 500, "number of synthetic links")
	flag.DurationVar(&opts.warmup, "warmup", time.Minute, "delay before idle sampling")
	flag.DurationVar(&opts.idle, "idle", 10*time.Minute, "idle sampling period (0 skips)")
	flag.Parse()
	if !*allow || opts.count < 1 || opts.idle < 0 || opts.warmup < 0 {
		return errors.New("use -replace-clipboard on a test desktop with a positive count and nonnegative durations")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w, err := win32.NewWindow("FixLinksMeasure", "")
	if err != nil {
		return err
	}
	defer w.Close()
	o := observer{
		Clipboard: win32.Clipboard{Window: w.Handle, AllText: true},
		changed:   make(chan struct{}, 1),
	}
	w.OnClipboard = func() {
		select {
		case o.changed <- struct{}{}:
		default:
		}
	}
	if err = w.Listen(); err != nil {
		return err
	}
	report := result{}
	finished := make(chan error, 1)
	go func() {
		finished <- o.measure(&report, opts)
		w.Post(w.Quit)
	}()
	if err := w.Run(); err != nil {
		return err
	}
	select {
	case err = <-finished:
		if writeErr := json.NewEncoder(os.Stdout).Encode(report); writeErr != nil {
			return writeErr
		}
		return err
	default:
		return errors.New("test interrupted")
	}
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
