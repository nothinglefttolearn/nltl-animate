package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/audioin"
)

func TestWriteDevices(t *testing.T) {
	var b bytes.Buffer
	writeDevices(&b, []audioin.Device{
		{Name: "MacBook Pro Microphone", Channels: 1, Rate: 48000, Default: true},
		{Name: "Scarlett 2i2 USB", Channels: 2, Rate: 44100},
	}, []display{{Name: "Built-in Retina Display", W: 1512, H: 982}, {Name: "LG HDR 4K", W: 1920, H: 1080}})
	out := b.String()
	for _, want := range []string{
		"* MacBook Pro Microphone", "1 channel, 48 kHz  (the default)",
		"  Scarlett 2i2 USB", "2 channels, 44.1 kHz\n",
		"1 Built-in Retina Display", "1512x982\n",
		"2 LG HDR 4K", "1920x1080  (live, play uses this one",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	b.Reset()
	writeDevices(&b, nil, nil)
	if strings.Count(b.String(), "none") != 2 {
		t.Errorf("nothing to list:\n%s", b.String())
	}
}

func TestDevicesCmd(t *testing.T) {
	oldI, oldD := listInputs, listDisplays
	defer func() { listInputs, listDisplays = oldI, oldD }()

	listInputs, listDisplays = nil, nil
	if err := run(t, devicesCmd()); !errors.Is(err, audioin.ErrNotSupported) {
		t.Errorf("without a Mac: %v", err)
	}
	listInputs = func() ([]audioin.Device, error) { return nil, errors.New("CoreAudio says no") }
	listDisplays = func() []display { return nil }
	if err := run(t, devicesCmd()); err == nil || !strings.Contains(err.Error(), "CoreAudio says no") {
		t.Errorf("an error listing: %v", err)
	}
	listInputs = func() ([]audioin.Device, error) {
		return []audioin.Device{{Name: "Mic", Channels: 1, Rate: 48000}}, nil
	}
	if err := run(t, devicesCmd()); err != nil {
		t.Error(err)
	}
}

func run(t *testing.T, cmd *cobra.Command) error {
	t.Helper()
	var out bytes.Buffer
	cmd.SetArgs(nil)
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	return cmd.Execute()
}
