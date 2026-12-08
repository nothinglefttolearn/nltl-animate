package ffmpeg

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/nothinglefttolearn/nltl-animate/internal/video"
)

// stderrTailLines caps how much tool output is copied into an error message.
const stderrTailLines = 20

// FrameSource produces raw RGBA frames (4 bytes per pixel, no row padding)
// that are piped to ffmpeg's stdin instead of looping a still image.
type FrameSource interface {
	// Size is the width and height of every frame.
	Size() (width, height int)
	// WriteFrames writes exactly n frames to w, in order.
	WriteFrames(w io.Writer, n int) error
}

type Options struct {
	// ImagePath is a still image looped for the whole clip. It is ignored
	// when Frames is set.
	ImagePath string
	// Frames, when set, supplies every video frame at video.FPS.
	Frames FrameSource

	// AudioPath is the soundtrack. Without one the clip is silent.
	AudioPath  string
	OutputPath string
	// Filter is a filtergraph applied to the video input. It may contain
	// several ';'-separated chains (e.g. split/xstack) but must have exactly
	// one unlabeled input and output; Render adds the [0:v] and [v] labels.
	Filter   string
	Duration float64
	// NumFrames, when > 0, sets the clip length in frames exactly, in place
	// of Duration (e.g. a silent clip made to loop).
	NumFrames int
	Preview   bool
	Verbose   bool
}

func GetDuration(audioPath string) (float64, error) {
	cmd := exec.Command("ffprobe",
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		audioPath,
	)
	// Output() captures stderr into the returned *exec.ExitError.
	out, err := cmd.Output()
	if err != nil {
		var stderr []byte
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			stderr = exitErr.Stderr
		}
		return 0, commandError("ffprobe", err, stderr)
	}
	s := strings.TrimSpace(string(out))
	d, err := strconv.ParseFloat(s, 64)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("ffprobe: could not read a duration from %s (got %q)", audioPath, s)
	}
	return d, nil
}

// DecodeMono decodes up to maxSeconds of audio from path as mono 32-bit
// float samples at rate Hz.
func DecodeMono(path string, rate int, maxSeconds float64) ([]float32, error) {
	cmd := exec.Command("ffmpeg",
		"-hide_banner", "-loglevel", "error",
		"-i", path,
		"-t", fmt.Sprintf("%.3f", maxSeconds),
		"-vn", "-ac", "1", "-ar", strconv.Itoa(rate),
		"-f", "f32le", "pipe:1",
	)
	out, err := cmd.Output()
	if err != nil {
		var stderr []byte
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			stderr = exitErr.Stderr
		}
		return nil, commandError("ffmpeg", err, stderr)
	}
	samples := make([]float32, len(out)/4)
	for i := range samples {
		samples[i] = math.Float32frombits(binary.LittleEndian.Uint32(out[4*i:]))
	}
	return samples, nil
}

// StreamMono decodes path as DecodeMono does, but hands the samples to fn
// in blocks as ffmpeg produces them, so a recording of any length never has
// to fit in memory. It stops ffmpeg and returns fn's first error.
func StreamMono(path string, rate int, fn func(samples []float32) error) error {
	cmd := exec.Command("ffmpeg",
		"-hide_banner", "-loglevel", "error",
		"-i", path,
		"-vn", "-ac", "1", "-ar", strconv.Itoa(rate),
		"-f", "f32le", "pipe:1",
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	// After a kill, don't wait long for anything ffmpeg started to let go of
	// stderr.
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return commandError("ffmpeg", err, nil)
	}

	buf := make([]byte, 32*1024)
	samples := make([]float32, 0, len(buf)/4)
	have := 0 // bytes in buf, possibly ending in part of a sample
	for {
		n, readErr := out.Read(buf[have:])
		have += n
		whole := have / 4 * 4
		if whole > 0 {
			samples = samples[:0]
			for i := 0; i < whole; i += 4 {
				samples = append(samples, math.Float32frombits(binary.LittleEndian.Uint32(buf[i:])))
			}
			if err := fn(samples); err != nil {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
				return err
			}
			have = copy(buf, buf[whole:have])
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return readErr
		}
	}
	if err := cmd.Wait(); err != nil {
		return commandError("ffmpeg", err, stderr.Bytes())
	}
	return nil
}

// PCMReader decodes path for playback: 16-bit little-endian stereo at rate
// Hz, read as ffmpeg produces it. Closing it stops ffmpeg; reading after
// the end gives io.EOF, or ffmpeg's error if it failed.
func PCMReader(path string, rate int) (io.ReadCloser, error) {
	cmd := exec.Command("ffmpeg",
		"-hide_banner", "-loglevel", "error",
		"-i", path,
		"-vn", "-ac", "2", "-ar", strconv.Itoa(rate),
		"-f", "s16le", "pipe:1",
	)
	r := &pcmReader{cmd: cmd}
	cmd.Stderr = &r.stderr
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, commandError("ffmpeg", err, nil)
	}
	r.out = out
	return r, nil
}

type pcmReader struct {
	cmd    *exec.Cmd
	out    io.ReadCloser
	stderr bytes.Buffer
	done   bool
}

func (r *pcmReader) Read(p []byte) (int, error) {
	n, err := r.out.Read(p)
	if err == io.EOF && !r.done {
		r.done = true
		if werr := r.cmd.Wait(); werr != nil {
			return n, commandError("ffmpeg", werr, r.stderr.Bytes())
		}
	}
	return n, err
}

func (r *pcmReader) Close() error {
	if !r.done {
		r.done = true
		_ = r.cmd.Process.Kill()
		_ = r.cmd.Wait()
	}
	return nil
}

func Render(opts Options) error {
	duration := opts.Duration
	if opts.Preview && duration > video.PreviewSeconds {
		duration = video.PreviewSeconds
	}
	nFrames := video.FrameCount(duration)
	if opts.NumFrames > 0 {
		nFrames = opts.NumFrames
		if opts.Preview {
			nFrames = min(nFrames, video.PreviewSeconds*video.FPS)
		}
	}

	cmd := exec.Command("ffmpeg", buildArgs(opts, duration, nFrames)...)

	run := cmd.Run
	if opts.Frames != nil {
		stdin, err := cmd.StdinPipe()
		if err != nil {
			return fmt.Errorf("ffmpeg stdin: %w", err)
		}
		run = func() error { return runWithFrames(cmd, stdin, opts.Frames, nFrames) }
	}

	if opts.Verbose {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := run(); err != nil {
			return commandError("ffmpeg", err, nil) // output already shown
		}
		return nil
	}

	var stderr bytes.Buffer
	cmd.Stdout = io.Discard
	cmd.Stderr = &stderr
	if err := runWithSpinner("Rendering", run); err != nil {
		return commandError("ffmpeg", err, stderr.Bytes())
	}
	return nil
}

// buildArgs limits the clip to nFrames frames when opts.NumFrames is set,
// else to duration seconds.
func buildArgs(opts Options, duration float64, nFrames int) []string {
	args := []string{"-y", "-hide_banner"}
	if !opts.Verbose {
		// Only errors on stderr, so what we capture is the useful part.
		args = append(args, "-loglevel", "error")
	}

	if opts.Frames != nil {
		w, h := opts.Frames.Size()
		args = append(args,
			"-f", "rawvideo",
			"-pixel_format", "rgba",
			"-video_size", fmt.Sprintf("%dx%d", w, h),
			"-framerate", strconv.Itoa(video.FPS),
			"-i", "pipe:0",
		)
	} else {
		args = append(args, "-loop", "1", "-i", opts.ImagePath)
	}

	hasAudio := opts.AudioPath != ""
	if hasAudio {
		args = append(args, "-i", opts.AudioPath)
	}
	args = append(args,
		"-filter_complex", "[0:v]"+opts.Filter+"[v]",
		"-map", "[v]",
	)
	if hasAudio {
		args = append(args, "-map", "1:a")
	}
	args = append(args, "-c:v", "libx264")

	switch {
	case opts.Preview:
		args = append(args, "-preset", "ultrafast", "-crf", "35")
	case opts.Frames == nil:
		args = append(args, "-tune", "stillimage", "-crf", "18")
	default:
		args = append(args, "-crf", "18")
	}

	args = append(args, "-pix_fmt", "yuv420p")
	if hasAudio {
		args = append(args, "-c:a", "aac", "-b:a", "192k")
	}
	args = append(args, "-r", strconv.Itoa(video.FPS))
	if opts.NumFrames > 0 {
		args = append(args, "-frames:v", strconv.Itoa(nFrames))
	} else {
		args = append(args, "-t", fmt.Sprintf("%.3f", duration))
	}
	if hasAudio {
		args = append(args, "-shortest")
	}
	return append(args, opts.OutputPath)
}

// runWithFrames starts ffmpeg, streams n frames into its stdin and waits.
// ffmpeg's own failure takes precedence over the write error it causes
// (a broken pipe), and a broken pipe after ffmpeg succeeded (it stopped
// reading because of -t/-shortest) is not an error.
func runWithFrames(cmd *exec.Cmd, stdin io.WriteCloser, src FrameSource, n int) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	writeErr := make(chan error, 1)
	go func() {
		err := src.WriteFrames(stdin, n)
		if cerr := stdin.Close(); err == nil {
			err = cerr
		}
		writeErr <- err
	}()

	waitErr := cmd.Wait()
	werr := <-writeErr
	if waitErr != nil {
		return waitErr
	}
	if werr != nil && !isBrokenPipe(werr) {
		return fmt.Errorf("writing frames: %w", werr)
	}
	return nil
}

func isBrokenPipe(err error) bool {
	return errors.Is(err, syscall.EPIPE) || errors.Is(err, os.ErrClosed) || errors.Is(err, io.ErrClosedPipe)
}

// commandError wraps a failed tool invocation with the last lines of its
// stderr, and turns a missing binary into an actionable message.
func commandError(name string, err error, stderr []byte) error {
	if errors.Is(err, exec.ErrNotFound) {
		return fmt.Errorf("%s not found in PATH — install ffmpeg (which includes ffprobe): %w", name, err)
	}
	tail := lastLines(strings.TrimSpace(string(stderr)), stderrTailLines)
	if tail == "" {
		return fmt.Errorf("%s failed: %w", name, err)
	}
	return fmt.Errorf("%s failed: %w\n%s", name, err, indent(tail, "  "))
}

func lastLines(s string, n int) string {
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = append([]string{"..."}, lines[len(lines)-n:]...)
	}
	return strings.Join(lines, "\n")
}

func indent(s, prefix string) string {
	return prefix + strings.ReplaceAll(s, "\n", "\n"+prefix)
}

func runWithSpinner(title string, fn func() error) error {
	frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	done := make(chan error, 1)
	go func() { done <- fn() }()

	i := 0
	line := "  " + title
	for {
		select {
		case err := <-done:
			fmt.Printf("\r%s\r", strings.Repeat(" ", len(line)+4))
			return err
		default:
			fmt.Printf("\r%s %s", frames[i%len(frames)], line)
			i++
			time.Sleep(80 * time.Millisecond)
		}
	}
}
