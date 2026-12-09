package audioin

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/beat"
)

// fake is a Backend with devices that can come and go.
type fake struct {
	mu      sync.Mutex
	devices []Device
	open    map[string]func([]float32, int)
	failing bool
	opened  int
}

func (f *fake) Devices() ([]Device, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failing {
		return nil, errors.New("CoreAudio says no")
	}
	return append([]Device(nil), f.devices...), nil
}

type stream struct {
	f   *fake
	uid string
}

func (s stream) Close() error {
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	delete(s.f.open, s.uid)
	return nil
}

func (f *fake) Open(d Device, deliver func([]float32, int)) (Stream, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.open == nil {
		f.open = map[string]func([]float32, int){}
	}
	f.open[d.UID] = deliver
	f.opened++
	return stream{f, d.UID}, nil
}

// play sends a tick's worth (0.1 s) of a steady signal at 44.1 kHz stereo
// from the device.
func (f *fake) play(uid string) bool {
	const seconds = 0.1
	f.mu.Lock()
	deliver := f.open[uid]
	f.mu.Unlock()
	if deliver == nil {
		return false
	}
	frames := make([]float32, 2*int(seconds*44100))
	for i := range frames {
		frames[i] = 0.3
	}
	deliver(frames, 2)
	return true
}

var (
	builtIn  = Device{UID: "BuiltInMic", Name: "MacBook Pro Microphone", Channels: 1, Rate: 48000, Default: true}
	scarlett = Device{UID: "AppleUSB:1234", Name: "Scarlett 2i2 USB", Channels: 2, Rate: 44100}
	scarlet4 = Device{UID: "AppleUSB:5678", Name: "Scarlett 4i4 USB", Channels: 4, Rate: 48000}
)

func TestFind(t *testing.T) {
	devs := []Device{builtIn, scarlett, scarlet4}
	for name, want := range map[string]string{
		"": "BuiltInMic", "Scarlett 2i2 USB": "AppleUSB:1234", "AppleUSB:5678": "AppleUSB:5678", "2i2": "AppleUSB:1234", "macbook": "BuiltInMic",
	} {
		if d, err := Find(devs, name); err != nil || d.UID != want {
			t.Errorf("%q: %v, %v; want %s", name, d.UID, err, want)
		}
	}
	for name, want := range map[string]string{
		"scarlett": `could be any of "Scarlett 2i2 USB", "Scarlett 4i4 USB"`,
		"motu":     `no audio input called "motu": the inputs are "MacBook Pro Microphone", "Scarlett 2i2 USB", "Scarlett 4i4 USB"`,
	} {
		if _, err := Find(devs, name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", name, err, want)
		}
	}
	if _, err := Find([]Device{scarlett}, ""); err == nil || !strings.Contains(err.Error(), "no default") {
		t.Errorf("no default: %v", err)
	}
	if _, err := Find(nil, "x"); err == nil || !strings.Contains(err.Error(), "there are no audio inputs") {
		t.Errorf("no inputs: %v", err)
	}
}

// clock is a settable time.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

// step moves the clock on by a watchdog tick.
func (c *clock) step() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(tickEvery)
}

func TestInputLosesAndFindsTheDevice(t *testing.T) {
	f := &fake{devices: []Device{builtIn, scarlett}}
	clk := &clock{t: time.Unix(1000, 0)}
	var logged []string
	var logMu sync.Mutex
	log := func(s string) { logMu.Lock(); defer logMu.Unlock(); logged = append(logged, s) }
	in, err := open(f, "2i2", log, clk.now)
	if err != nil {
		t.Fatal(err)
	}
	if in.Name() != "Scarlett 2i2 USB" {
		t.Errorf("name %q", in.Name())
	}
	// 2 s of audio, delivered as it comes.
	// (Audio is delivered once captured: a block arrives at its end.)
	for range 20 {
		clk.step()
		f.play(scarlett.UID)
		in.tick()
	}
	got := in.Take()
	if n := len(got); float64(n) < 1.99*beat.SampleRate || float64(n) > 2.01*beat.SampleRate || in.Lost() {
		t.Fatalf("%d samples for 2 s, lost %v", n, in.Lost())
	}
	if v := got[len(got)/2]; v < 0.29 || v > 0.31 {
		t.Errorf("the signal came through as %g", v)
	}

	// Unplugged: after a second of nothing it's lost, and silence fills in
	// from the last audio, so the total keeps up with the wall clock.
	f.mu.Lock()
	f.devices = []Device{builtIn}
	f.mu.Unlock()
	for range 30 { // 3 s
		clk.step()
		in.tick()
	}
	if !in.Lost() {
		t.Fatal("not lost after 3 s of nothing")
	}
	if s := in.Seconds(); s < 4.9 || s > 5.01 {
		t.Errorf("%g s of audio and silence after 5 s", s)
	}
	for _, v := range in.Take() {
		if v != 0 {
			t.Fatal("not silence while lost")
		}
	}
	// Plugged back in: found within a retry, audio again.
	f.mu.Lock()
	f.devices = []Device{builtIn, scarlett}
	f.mu.Unlock()
	for range 25 {
		clk.step()
		f.play(scarlett.UID) // once it's open again
		in.tick()
	}
	if in.Lost() || f.opened != 2 {
		t.Fatalf("not found again: lost %v, opened %d times", in.Lost(), f.opened)
	}
	if s := in.Seconds(); s < 7.45 || s > 7.55 {
		t.Errorf("%g s of audio and silence after 7.5 s", s)
	}
	logMu.Lock()
	all := strings.Join(logged, "\n")
	logMu.Unlock()
	if !strings.Contains(all, `lost the input "Scarlett 2i2 USB"`) || !strings.Contains(all, `found the input "Scarlett 2i2 USB" again`) {
		t.Errorf("log:\n%s", all)
	}
	if err := in.Close(); err != nil {
		t.Fatal(err)
	}
	if f.play(scarlett.UID) {
		t.Error("still open after Close")
	}
}

func TestInputHintsAtThePermission(t *testing.T) {
	f := &fake{devices: []Device{builtIn}}
	clk := &clock{t: time.Unix(0, 0)}
	var logged []string
	in, err := open(f, "", func(s string) { logged = append(logged, s) }, clk.now)
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	deliver := f.open[builtIn.UID]
	f.mu.Unlock()
	for range 60 { // 6 s of digital silence
		deliver(make([]float32, 4800), 1)
		clk.step()
		in.tick()
	}
	if len(logged) != 1 || !strings.Contains(logged[0], "Microphone") {
		t.Errorf("log %q", logged)
	}
}

func TestOpenErrors(t *testing.T) {
	if _, err := open(&fake{failing: true}, "", nil, time.Now); err == nil {
		t.Error("no error when the devices can't be listed")
	}
	if _, err := open(&fake{devices: []Device{scarlett}}, "motu", nil, time.Now); err == nil {
		t.Error("no error for a missing input")
	}
}

func TestWatchRuns(t *testing.T) {
	f := &fake{devices: []Device{builtIn}}
	in, err := Open(f, "", func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(250 * time.Millisecond)
	if err := in.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestResume(t *testing.T) {
	// There: captured at once.
	f := &fake{devices: []Device{builtIn, scarlett}}
	clk := &clock{t: time.Unix(0, 0)}
	in := resume(f, scarlett, func(string) {}, clk.now)
	if in.Lost() || f.opened != 1 || in.Device().UID != scarlett.UID {
		t.Fatalf("lost %v, opened %d", in.Lost(), f.opened)
	}
	_ = in.Close()

	// Not there (still unplugged after the crash): no error, but lost,
	// with silence, until it turns up.
	f = &fake{devices: []Device{builtIn}}
	var logged []string
	in = resume(f, scarlett, func(s string) { logged = append(logged, s) }, clk.now)
	for range 10 {
		clk.step()
		in.tick()
	}
	if !in.Lost() || in.Name() != "Scarlett 2i2 USB" || in.Seconds() < 0.99 {
		t.Fatalf("lost %v, %q, %g s", in.Lost(), in.Name(), in.Seconds())
	}
	f.mu.Lock()
	f.devices = []Device{builtIn, scarlett}
	f.mu.Unlock()
	for range 25 {
		clk.step()
		f.play(scarlett.UID)
		in.tick()
	}
	if in.Lost() {
		t.Fatal("not found")
	}
	if len(logged) != 2 || !strings.Contains(logged[0], `the input "Scarlett 2i2 USB" isn't there`) || !strings.Contains(logged[1], "found the input") {
		t.Errorf("log %q", logged)
	}
	_ = in.Close()

	// CoreAudio failing to list the devices: the same.
	f = &fake{failing: true}
	if in := resume(f, scarlett, func(string) {}, clk.now); !in.Lost() {
		t.Error("not lost")
	}
	// Open, with its goroutine.
	f = &fake{devices: []Device{scarlett}}
	in = Resume(f, scarlett, func(string) {})
	if err := in.Close(); err != nil {
		t.Fatal(err)
	}
}
