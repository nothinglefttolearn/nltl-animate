//go:build darwin

package audioin

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// CoreAudio is the macOS Backend: the audio inputs CoreAudio knows, captured
// with an AudioQueue. It calls the system frameworks through purego, as
// Ebitengine's own audio does, so nltl-live needs no cgo.
func CoreAudio() (Backend, error) {
	if err := loadFrameworks(); err != nil {
		return nil, err
	}
	return coreAudio{}, nil
}

type coreAudio struct{}

// Four-character codes and constants from CoreAudio's headers.
const (
	systemObject = 1

	propDevices      = 0x64657623 // 'dev#'
	propDefaultInput = 0x64496E20 // 'dIn '
	propName         = 0x6C6E616D // 'lnam'
	propUID          = 0x75696420 // 'uid '
	propStreamConfig = 0x736C6179 // 'slay'
	propNominalRate  = 0x6E737274 // 'nsrt'
	scopeGlobal      = 0x676C6F62 // 'glob'
	scopeInput       = 0x696E7074 // 'inpt'
	elementMain      = 0

	queueCurrentDevice = 0x61716364 // 'aqcd'

	formatLinearPCM   = 0x6C70636D // 'lpcm'
	formatFloatPacked = 1 | 8      // kAudioFormatFlagIsFloat | kAudioFormatFlagIsPacked

	encodingUTF8 = 0x08000100
)

type propertyAddress struct {
	selector, scope, element uint32
}

type streamDescription struct {
	sampleRate       float64
	formatID         uint32
	formatFlags      uint32
	bytesPerPacket   uint32
	framesPerPacket  uint32
	bytesPerFrame    uint32
	channelsPerFrame uint32
	bitsPerChannel   uint32
	_                uint32 // reserved
}

// queueBuffer is AudioQueueBuffer; only its data and size are used, the
// rest is there for the layout.
type queueBuffer struct {
	_    uint32 // capacity
	data unsafe.Pointer
	size uint32
	_    uintptr // user data
	_    uint32  // packet descriptions: capacity, array, count
	_    uintptr
	_    uint32
}

var (
	loadOnce sync.Once
	loadErr  error

	audioObjectGetPropertyDataSize func(obj uint32, addr *propertyAddress, qualSize uint32, qual unsafe.Pointer, outSize *uint32) int32
	audioObjectGetPropertyData     func(obj uint32, addr *propertyAddress, qualSize uint32, qual unsafe.Pointer, ioSize *uint32, out unsafe.Pointer) int32

	audioQueueNewInput       func(format *streamDescription, callback uintptr, userData uintptr, runLoop uintptr, runLoopMode uintptr, flags uint32, outAQ *uintptr) int32
	audioQueueAllocateBuffer func(aq uintptr, size uint32, out **queueBuffer) int32
	audioQueueEnqueueBuffer  func(aq uintptr, buf *queueBuffer, n uint32, descs uintptr) int32
	audioQueueSetProperty    func(aq uintptr, id uint32, data unsafe.Pointer, size uint32) int32
	audioQueueStart          func(aq uintptr, startTime uintptr) int32
	audioQueueStop           func(aq uintptr, immediate bool) int32
	audioQueueDispose        func(aq uintptr, immediate bool) int32

	cfStringGetCString        func(s uintptr, buf *byte, size int, encoding uint32) bool
	cfStringCreateWithCString func(alloc uintptr, s *byte, encoding uint32) uintptr
	cfRelease                 func(obj uintptr)
	inputCallback             uintptr
)

func loadFrameworks() error {
	loadOnce.Do(func() {
		open := func(name string) uintptr {
			if loadErr != nil {
				return 0
			}
			h, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
			if err != nil {
				loadErr = fmt.Errorf("loading %s: %w", name, err)
			}
			return h
		}
		ca, tb, cf := open("CoreAudio"), open("AudioToolbox"), open("CoreFoundation")
		if loadErr != nil {
			return
		}
		purego.RegisterLibFunc(&audioObjectGetPropertyDataSize, ca, "AudioObjectGetPropertyDataSize")
		purego.RegisterLibFunc(&audioObjectGetPropertyData, ca, "AudioObjectGetPropertyData")
		purego.RegisterLibFunc(&audioQueueNewInput, tb, "AudioQueueNewInput")
		purego.RegisterLibFunc(&audioQueueAllocateBuffer, tb, "AudioQueueAllocateBuffer")
		purego.RegisterLibFunc(&audioQueueEnqueueBuffer, tb, "AudioQueueEnqueueBuffer")
		purego.RegisterLibFunc(&audioQueueSetProperty, tb, "AudioQueueSetProperty")
		purego.RegisterLibFunc(&audioQueueStart, tb, "AudioQueueStart")
		purego.RegisterLibFunc(&audioQueueStop, tb, "AudioQueueStop")
		purego.RegisterLibFunc(&audioQueueDispose, tb, "AudioQueueDispose")
		purego.RegisterLibFunc(&cfStringGetCString, cf, "CFStringGetCString")
		purego.RegisterLibFunc(&cfStringCreateWithCString, cf, "CFStringCreateWithCString")
		purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")
		// One callback for every queue (purego never frees callbacks); the
		// user data says which queue it is.
		inputCallback = purego.NewCallback(onInput)
	})
	return loadErr
}

// property reads a fixed-size property into out.
func property[T any](obj uint32, sel, scope uint32, out *T) error {
	addr := propertyAddress{sel, scope, elementMain}
	size := uint32(unsafe.Sizeof(*out))                                                            //nolint:gosec // a few bytes
	if st := audioObjectGetPropertyData(obj, &addr, 0, nil, &size, unsafe.Pointer(out)); st != 0 { //nolint:gosec // CoreAudio fills it
		return fmt.Errorf("CoreAudio property %08x: error %d", sel, st)
	}
	return nil
}

// propertyBytes reads a variable-size property, 8-byte aligned.
func propertyBytes(obj uint32, sel, scope uint32) ([]uint64, uint32, error) {
	addr := propertyAddress{sel, scope, elementMain}
	var size uint32
	if st := audioObjectGetPropertyDataSize(obj, &addr, 0, nil, &size); st != 0 {
		return nil, 0, fmt.Errorf("CoreAudio property %08x size: error %d", sel, st)
	}
	buf := make([]uint64, (size+7)/8+1)
	if size == 0 {
		return buf, 0, nil
	}
	if st := audioObjectGetPropertyData(obj, &addr, 0, nil, &size, unsafe.Pointer(&buf[0])); st != 0 { //nolint:gosec // CoreAudio fills it
		return nil, 0, fmt.Errorf("CoreAudio property %08x: error %d", sel, st)
	}
	return buf, size, nil
}

func stringProperty(obj uint32, sel uint32) (string, error) {
	var ref uintptr
	if err := property(obj, sel, scopeGlobal, &ref); err != nil {
		return "", err
	}
	if ref == 0 {
		return "", nil
	}
	defer cfRelease(ref)
	buf := make([]byte, 1024)
	if !cfStringGetCString(ref, &buf[0], len(buf), encodingUTF8) {
		return "", fmt.Errorf("CoreAudio property %08x: not a string", sel)
	}
	for i, b := range buf {
		if b == 0 {
			return string(buf[:i]), nil
		}
	}
	return string(buf), nil
}

// word32 is the k-th 32-bit value in buf, as the (little-endian) Mac
// stores it.
func word32(buf []uint64, k int) uint32 {
	w := buf[k/2]
	if k%2 == 1 {
		return uint32(w >> 32)
	}
	return uint32(w) //nolint:gosec // the low half, on purpose
}

// inputChannels is how many input channels a device has.
func inputChannels(id uint32) (int, error) {
	buf, size, err := propertyBytes(id, propStreamConfig, scopeInput)
	if err != nil || size < 8 {
		return 0, err
	}
	// AudioBufferList: a count, then {channels, byte size, data pointer}
	// for each buffer, 16 bytes each from offset 8 (on 64-bit).
	n := int(word32(buf, 0))
	channels := 0
	for i := range n {
		if k := 2 + 4*i; 4*k+4 <= int(size) {
			channels += int(word32(buf, k))
		}
	}
	return channels, nil
}

func (coreAudio) Devices() ([]Device, error) {
	buf, size, err := propertyBytes(systemObject, propDevices, scopeGlobal)
	if err != nil {
		return nil, err
	}
	ids := make([]uint32, size/4)
	for k := range ids {
		ids[k] = word32(buf, k)
	}
	var def uint32
	_ = property(systemObject, propDefaultInput, scopeGlobal, &def)
	var out []Device
	for _, id := range ids {
		ch, err := inputChannels(id)
		if err != nil || ch == 0 {
			continue // an output only
		}
		d := Device{Channels: ch, Default: id == def}
		if d.Name, err = stringProperty(id, propName); err != nil {
			continue
		}
		if d.UID, err = stringProperty(id, propUID); err != nil {
			continue
		}
		if err := property(id, propNominalRate, scopeGlobal, &d.Rate); err != nil || d.Rate <= 0 {
			d.Rate = 48000
		}
		out = append(out, d)
	}
	return out, nil
}

const (
	queueBuffers = 4
	queueFrames  = 1024 // per buffer: about 21–23 ms at 44.1–48 kHz
)

// queue is one AudioQueue capturing.
type queue struct {
	aq       uintptr
	id       uintptr
	channels int
	deliver  func([]float32, int)
	uid      uintptr // the device's UID as a CFString, kept while the queue lives

	mu      sync.Mutex
	closing bool
	scratch []float32
}

var (
	queuesMu sync.Mutex
	queues   = map[uintptr]*queue{}
	nextID   uintptr
)

func (coreAudio) Open(d Device, deliver func([]float32, int)) (Stream, error) {
	ch := min(2, max(1, d.Channels))
	format := streamDescription{
		sampleRate:       d.Rate,
		formatID:         formatLinearPCM,
		formatFlags:      formatFloatPacked,
		bytesPerPacket:   uint32(4 * ch),
		framesPerPacket:  1,
		bytesPerFrame:    uint32(4 * ch),
		channelsPerFrame: uint32(ch),
		bitsPerChannel:   32,
	}
	queuesMu.Lock()
	nextID++
	q := &queue{id: nextID, channels: ch, deliver: deliver}
	queues[q.id] = q
	queuesMu.Unlock()
	fail := func(what string, st int32) (Stream, error) {
		q.dispose()
		return nil, fmt.Errorf("%s: CoreAudio error %d", what, st)
	}
	if st := audioQueueNewInput(&format, inputCallback, q.id, 0, 0, 0, &q.aq); st != 0 {
		return fail("starting to listen", st)
	}
	cuid := append([]byte(d.UID), 0)
	q.uid = cfStringCreateWithCString(0, &cuid[0], encodingUTF8)
	if st := audioQueueSetProperty(q.aq, queueCurrentDevice, unsafe.Pointer(&q.uid), 8); st != 0 { //nolint:gosec // a CFStringRef, which CoreAudio copies
		return fail("choosing the input", st)
	}
	for range queueBuffers {
		var b *queueBuffer
		if st := audioQueueAllocateBuffer(q.aq, uint32(queueFrames*4*ch), &b); st != 0 {
			return fail("allocating buffers", st)
		}
		if st := audioQueueEnqueueBuffer(q.aq, b, 0, 0); st != 0 {
			return fail("queueing buffers", st)
		}
	}
	if st := audioQueueStart(q.aq, 0); st != 0 {
		return fail("starting the input", st)
	}
	return q, nil
}

// onInput is CoreAudio handing over a filled buffer, on its own thread:
// pass the audio on and give the buffer back.
func onInput(userData, aq uintptr, buf *queueBuffer, _, _, _ uintptr) {
	queuesMu.Lock()
	q := queues[userData]
	queuesMu.Unlock()
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closing {
		return
	}
	n := int(buf.size / 4)
	if n > 0 {
		samples := unsafe.Slice((*float32)(buf.data), n) //nolint:gosec // the buffer CoreAudio filled, copied out at once
		q.scratch = append(q.scratch[:0], samples...)
		q.deliver(q.scratch, q.channels)
	}
	_ = audioQueueEnqueueBuffer(aq, buf, 0, 0)
}

func (q *queue) Close() error {
	q.mu.Lock()
	q.closing = true
	q.mu.Unlock()
	q.dispose()
	return nil
}

func (q *queue) dispose() {
	if q.aq != 0 {
		_ = audioQueueStop(q.aq, true)
		_ = audioQueueDispose(q.aq, true)
		q.aq = 0
	}
	if q.uid != 0 {
		cfRelease(q.uid)
		q.uid = 0
	}
	queuesMu.Lock()
	delete(queues, q.id)
	queuesMu.Unlock()
}
