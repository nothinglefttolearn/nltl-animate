// Package audioin is nltl-live's live audio: the audio interface's input,
// mixed to mono and resampled for the beat tracker, kept going whatever
// happens to the device. If it goes quiet (unplugged, say), silence fills
// in, so the clock coasts and goes free instead of the picture freezing,
// and the device is looked for again every 2 s. See docs/live.md,
// "Reliability".
//
// The device itself is behind Backend: CoreAudio on macOS (through purego,
// so no cgo; see docs/adr/0005-live-input-without-cgo.md), a fake in tests.
package audioin

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/beat"
)

const (
	// quietAfter is how long without any audio from the device counts as
	// losing it. CoreAudio delivers every few milliseconds while it runs.
	quietAfter = time.Second
	// retryEvery is how often a lost device is looked for.
	retryEvery = 2 * time.Second
	// tickEvery is how often the watchdog looks.
	tickEvery = 100 * time.Millisecond
	// silentHint is how long nothing but digital silence may come from a
	// running device before the log suggests checking the microphone
	// permission.
	silentHint = 5 * time.Second
)

// Device is an audio input.
type Device struct {
	// UID stays the same for a device across unplugging and restarts;
	// Name is what people call it.
	UID, Name string
	// Channels is how many input channels it has, and Rate its sample
	// rate.
	Channels int
	Rate     float64
	// Default is true for the system's default input.
	Default bool
}

// Backend is where devices come from.
type Backend interface {
	// Devices lists the inputs there are now.
	Devices() ([]Device, error)
	// Open starts capturing d's first channels (at most 2), and calls
	// deliver with interleaved float32 frames of channels channels at d's
	// rate, from another goroutine, until the Stream is closed.
	Open(d Device, deliver func(frames []float32, channels int)) (Stream, error)
}

// Stream is a device capturing.
type Stream interface {
	Close() error
}

// Find picks the input called name: the default input for "", else one
// whose UID or name is name, else the one whose name contains it (ignoring
// case), if only one does.
func Find(devices []Device, name string) (Device, error) {
	if name == "" {
		for _, d := range devices {
			if d.Default {
				return d, nil
			}
		}
		return Device{}, fmt.Errorf("no default audio input%s", listed(devices))
	}
	for _, d := range devices {
		if d.UID == name || d.Name == name {
			return d, nil
		}
	}
	var found []Device
	for _, d := range devices {
		if strings.Contains(strings.ToLower(d.Name), strings.ToLower(name)) {
			found = append(found, d)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return Device{}, fmt.Errorf("no audio input called %q%s", name, listed(devices))
	}
	names := make([]string, len(found))
	for i, d := range found {
		names[i] = fmt.Sprintf("%q", d.Name)
	}
	return Device{}, fmt.Errorf("%q could be any of %s: give more of the name", name, strings.Join(names, ", "))
}

func listed(devices []Device) string {
	if len(devices) == 0 {
		return " (there are no audio inputs)"
	}
	names := make([]string, len(devices))
	for i, d := range devices {
		names[i] = fmt.Sprintf("%q", d.Name)
	}
	slices.Sort(names)
	return ": the inputs are " + strings.Join(names, ", ")
}

// Input is a device kept capturing: Take gives its audio as mono at
// beat.SampleRate, with silence wherever the device went quiet.
type Input struct {
	backend Backend
	log     func(string)
	now     func() time.Time

	mu       sync.Mutex
	dev      Device
	stream   Stream
	gen      int // which stream's audio counts: older ones' late deliveries don't
	res      *Resampler
	pending  []float32
	total    int // samples produced, audio and silence
	lastData time.Time
	lost     bool
	nextTry  time.Time
	zeros    int // silence produced since lostFrom
	lostFrom time.Time
	started  time.Time
	heard    bool // anything but digital silence yet
	hinted   bool

	stop     chan struct{}
	done     chan struct{}
	watching bool
}

// Open starts capturing the input called name (see Find), logging when it
// is lost and found again.
func Open(b Backend, name string, log func(string)) (*Input, error) {
	in, err := open(b, name, log, time.Now)
	if err != nil {
		return nil, err
	}
	in.watching = true
	go in.watch()
	return in, nil
}

// Resume starts capturing d again after a restart. Unlike Open, a device
// that isn't there is no error: the input starts lost, filling in silence,
// and looks for it (by its UID) as for a device lost while playing.
func Resume(b Backend, d Device, log func(string)) *Input {
	in := resume(b, d, log, time.Now)
	in.watching = true
	go in.watch()
	return in
}

func resume(b Backend, d Device, log func(string), now func() time.Time) *Input {
	in := &Input{backend: b, log: log, now: now, stop: make(chan struct{}), done: make(chan struct{})}
	in.started = in.now()
	in.res = NewResampler(max(1, d.Rate), beat.SampleRate, 1)
	devs, err := b.Devices()
	if err == nil {
		if i := slices.IndexFunc(devs, func(x Device) bool { return x.UID == d.UID }); i >= 0 {
			if err := in.open(devs[i]); err == nil {
				return in
			}
		}
	}
	in.dev = d
	in.lost, in.lostFrom, in.nextTry = true, in.now(), in.now().Add(retryEvery)
	in.log(fmt.Sprintf("the input %q isn't there: looking for it every %s", d.Name, retryEvery))
	return in
}

// open is Open without the watchdog's goroutine, on the clock now: tests
// call tick themselves.
func open(b Backend, name string, log func(string), now func() time.Time) (*Input, error) {
	in := &Input{backend: b, log: log, now: now, stop: make(chan struct{}), done: make(chan struct{})}
	devs, err := b.Devices()
	if err != nil {
		return nil, err
	}
	d, err := Find(devs, name)
	if err != nil {
		return nil, err
	}
	in.started = in.now()
	if err := in.open(d); err != nil {
		return nil, fmt.Errorf("%s: %w", d.Name, err)
	}
	return in, nil
}

// open starts capturing d.
func (in *Input) open(d Device) error {
	in.mu.Lock()
	in.gen++
	gen := in.gen
	in.res = NewResampler(d.Rate, beat.SampleRate, min(2, max(1, d.Channels)))
	in.dev = d
	in.lastData = in.now()
	in.mu.Unlock()
	s, err := in.backend.Open(d, func(frames []float32, channels int) { in.deliver(gen, frames, channels) })
	if err != nil {
		return err
	}
	in.mu.Lock()
	in.stream = s
	in.mu.Unlock()
	return nil
}

func (in *Input) deliver(gen int, frames []float32, channels int) {
	in.mu.Lock()
	defer in.mu.Unlock()
	if gen != in.gen || in.lost {
		return
	}
	if channels != in.res.channels {
		in.res = NewResampler(in.dev.Rate, beat.SampleRate, channels)
	}
	n := len(in.pending)
	in.pending = in.res.Write(frames, in.pending)
	in.total += len(in.pending) - n
	in.lastData = in.now()
	if !in.heard {
		in.heard = slices.ContainsFunc(frames, func(v float32) bool { return v != 0 })
	}
}

func (in *Input) watch() {
	defer close(in.done)
	t := time.NewTicker(tickEvery)
	defer t.Stop()
	for {
		select {
		case <-in.stop:
			return
		case <-t.C:
			in.tick()
		}
	}
}

// tick is one look at the device: losing it, filling in silence, looking
// for it again.
func (in *Input) tick() {
	now := in.now()
	in.mu.Lock()
	var closing Stream
	if !in.lost && now.Sub(in.lastData) > quietAfter {
		in.lost, in.lostFrom, in.zeros = true, in.lastData, 0
		in.nextTry = now
		closing, in.stream = in.stream, nil
		in.gen++
		in.log(fmt.Sprintf("lost the input %q: looking for it every %s", in.dev.Name, retryEvery))
	}
	if in.lost {
		want := int(now.Sub(in.lostFrom).Seconds() * beat.SampleRate)
		if n := want - in.zeros; n > 0 {
			in.pending = append(in.pending, make([]float32, n)...)
			in.total += n
			in.zeros = want
		}
	}
	if !in.lost && !in.heard && !in.hinted && now.Sub(in.started) > silentHint {
		in.hinted = true
		in.log(fmt.Sprintf("nothing but silence from %q so far: if it stays silent, check that the terminal may use the microphone (System Settings → Privacy & Security → Microphone)", in.dev.Name))
	}
	retry := in.lost && !now.Before(in.nextTry)
	uid := in.dev.UID
	in.mu.Unlock()

	if closing != nil {
		_ = closing.Close()
	}
	if retry {
		in.reconnect(now, uid)
	}
}

func (in *Input) reconnect(now time.Time, uid string) {
	in.mu.Lock()
	in.nextTry = now.Add(retryEvery)
	in.mu.Unlock()
	devs, err := in.backend.Devices()
	if err != nil {
		return
	}
	i := slices.IndexFunc(devs, func(d Device) bool { return d.UID == uid })
	if i < 0 {
		return
	}
	// Silence up to now, then the device's audio from here on.
	in.mu.Lock()
	want := int(in.now().Sub(in.lostFrom).Seconds() * beat.SampleRate)
	if n := want - in.zeros; n > 0 {
		in.pending = append(in.pending, make([]float32, n)...)
		in.total += n
	}
	in.lost = false
	in.mu.Unlock()
	if err := in.open(devs[i]); err != nil {
		in.mu.Lock()
		in.lost, in.lostFrom, in.zeros = true, in.now(), 0
		in.mu.Unlock()
		return
	}
	in.log(fmt.Sprintf("found the input %q again", devs[i].Name))
}

// Take is the audio since the last Take: mono, at beat.SampleRate.
func (in *Input) Take() []float32 {
	in.mu.Lock()
	defer in.mu.Unlock()
	out := in.pending
	in.pending = nil
	return out
}

// Seconds is how much audio (and silence) has been produced so far.
func (in *Input) Seconds() float64 {
	in.mu.Lock()
	defer in.mu.Unlock()
	return float64(in.total) / beat.SampleRate
}

// Lost reports whether the device is lost (silence is filling in).
func (in *Input) Lost() bool {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.lost
}

// Device is the device being captured (or looked for).
func (in *Input) Device() Device {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.dev
}

// Name is the device's name.
func (in *Input) Name() string {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.dev.Name
}

// Close stops capturing.
func (in *Input) Close() error {
	close(in.stop)
	if in.watching {
		<-in.done
	}
	in.mu.Lock()
	s := in.stream
	in.stream = nil
	in.gen++
	in.mu.Unlock()
	if s != nil {
		return s.Close()
	}
	return nil
}

// ErrNotSupported is returned where there is no live input yet.
var ErrNotSupported = errors.New("live audio input only works on macOS")
