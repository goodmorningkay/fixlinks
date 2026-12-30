package updates

import (
	"context"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// Squirrel invokes the same Update.exe commands as Electron on Windows.
// All paths come from the installed executable. The release feed is fixed.
type Squirrel struct {
	Path       string
	Executable string
	URL        string
}

func (s Squirrel) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, s.Path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd
}

func (s Squirrel) Check() (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	out, err := s.command(ctx, "--checkForUpdate", s.URL).Output()
	if err != nil {
		return false, err
	}
	return available(out)
}

func (s Squirrel) Download() error {
	return s.command(context.Background(), "--update", s.URL).Run()
}

func (s Squirrel) Restart() error {
	cmd := s.command(context.Background(), "--processStartAndWait", s.Executable)
	cmd.SysProcAttr.CreationFlags = windows.DETACHED_PROCESS
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func (s Squirrel) Shortcuts(install bool) error {
	action := "--removeShortcut="
	if install {
		action = "--createShortcut="
	}
	return s.command(context.Background(), action+s.Executable).Run()
}
