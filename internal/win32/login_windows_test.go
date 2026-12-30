package win32

import "testing"

func TestOnlyMatchOurStartupCommand(t *testing.T) {
	login := Login{ID: "test", Launcher: `C:\Users\Test User\AppData\Local\fixlinks\FixLinks.exe`}
	if !login.matches(`"C:\USERS\Test User\AppData\Local\fixlinks\fixlinks.exe" --started-at-login`) {
		t.Fatal("did not recognize the original Electron entry")
	}
	if login.matches(`"C:\Users\Test User\AppData\Local\other\FixLinks.exe" --started-at-login`) {
		t.Fatal("matched an unrelated installation")
	}
}
