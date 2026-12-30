package links

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"unicode/utf16"
)

// The same corpus runs against Electron 1.4.0 in the installed test.
func TestElectronCompatibility(t *testing.T) {
	data, err := os.ReadFile("../../test/fixtures/links.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Cases []struct {
			Input, Expected string
			Options         json.RawMessage
		}
		Hosts []struct{ Input, Expected string }
	}
	if err = json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	if len(corpus.Cases) == 0 || len(corpus.Hosts) == 0 {
		t.Fatal("empty fixture")
	}
	for _, c := range corpus.Cases {
		options := Defaults()
		if c.Options != nil {
			if err = json.Unmarshal(c.Options, &options); err != nil {
				t.Fatal(err)
			}
		}
		if got := Rewrite(c.Input, options); got != c.Expected {
			t.Errorf("%q: got %q, want %q", c.Input, got, c.Expected)
		}
		if c.Expected != "" {
			chars := utf16.Encode([]rune(c.Input))
			if !PossiblePrefix(chars) {
				t.Errorf("clipboard filter rejected %q", c.Input)
			}
		}
	}
	for _, c := range corpus.Hosts {
		if got, ok := NormalizeHost(c.Input); got != c.Expected || ok != (c.Expected != "") {
			t.Errorf("host %q: got %q (%t), want %q", c.Input, got, ok, c.Expected)
		}
	}
}

func FuzzRewrite(f *testing.F) {
	f.Add("https://x.com/a/status/1")
	f.Add(" https://instagram.com/p/🍋?ref=a#b ")
	f.Fuzz(func(t *testing.T, s string) {
		opts := Defaults()
		out := Rewrite(s, opts)
		if out == "" {
			return
		}
		if Rewrite(out, opts) != "" {
			t.Fatal("rewrote a converted URL")
		}
		// CF_UNICODETEXT terminates at the first NUL. The prefix filter
		// must allow any complete clipboard text that the rules can use.
		if !strings.ContainsRune(s, 0) && !PossiblePrefix(utf16.Encode([]rune(s))) {
			t.Fatal("prefix filter discarded a supported URL")
		}
	})
}

func BenchmarkRewrite(b *testing.B) {
	for name, input := range map[string]string{
		"post":    "https://x.com/example/status/123456789?ref=12#abc",
		"other":   "https://example.com/a",
		"large":   strings.Repeat("ordinary text", 100000),
		"unicode": " https://instagram.com/p/🍋?été=é#z ",
	} {
		b.Run(name, func(b *testing.B) {
			options := Defaults()
			b.ReportAllocs()
			for b.Loop() {
				Rewrite(input, options)
			}
		})
	}
}
