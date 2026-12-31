package device

import (
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Waking, the Kindle's doze asks nothing about Wi-Fi: the answer took 8.5 s after a long sleep, taps ignored meanwhile
// (2026-12-30). Wi-Fi's state, changed while asleep, is not seen: the wake's usage line has the one from before.
func TestKindleWakeAsksNoWiFi(t *testing.T) {
	old, stdout := simDir, os.Stdout
	simDir = t.TempDir()
	defer func() { simDir, os.Stdout = old, stdout }()
	os.MkdirAll(filepath.Join(simDir, "dev"), 0o755)
	os.MkdirAll(filepath.Join(simDir, "sim"), 0o755)
	wifi := func(state string) { os.WriteFile(filepath.Join(simDir, "sim", "wifi"), []byte(state+"\n"), 0o644) }
	scr, err := openSimScreen()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		kept             bool // turned on by the reader and kept: off for the sleep
		asleep, wantWake string
	}{
		{false, "off", " wifi=on"},
		{true, "on", " wifi=off"},
	} {
		wifi("on")
		d := &Device{Screen: scr, Kind: Kindle, wake: make(chan struct{}, 4)}
		d.wifi.chip, d.wifi.kept = c.kept, c.kept
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		os.Stdout = w
		said := make(chan string)
		go func() { b, _ := io.ReadAll(r); said <- string(b) }()
		done := make(chan struct{})
		go func() { d.kindleDoze(image.NewGray(image.Rect(0, 0, scr.W, scr.H))); close(done) }()
		time.Sleep(300 * time.Millisecond) // the sleep screen shown
		wifi(c.asleep)
		d.wake <- struct{}{}
		<-done
		w.Close()
		os.Stdout = stdout
		var sleep, wake string
		for _, l := range strings.Split(<-said, "\n") {
			if strings.HasPrefix(l, "usage: sleep") {
				sleep = l
			} else if strings.HasPrefix(l, "usage: wake") {
				wake = l
			}
		}
		if !strings.HasSuffix(sleep, " wifi=on") || !strings.HasSuffix(wake, c.wantWake) {
			t.Errorf("kept %v:\n%s\n%s\nwant wifi=on, then%s", c.kept, sleep, wake, c.wantWake)
		}
	}
}
