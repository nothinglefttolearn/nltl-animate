package main

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/audioin"
)

// display is a screen to play on.
type display struct {
	Name string
	// W and H are its size in points (on a Retina display, half its
	// pixels).
	W, H int
}

// The system's inputs and displays; set on macOS (devices_darwin.go).
var (
	listInputs   func() ([]audioin.Device, error)
	listDisplays func() []display
)

func devicesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "devices",
		Short: "List the audio inputs and displays play can use",
		Long: `Lists the audio inputs (for play's --input) and the displays (for its
--display), so a gig's setup can be checked before going live.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			if listInputs == nil || listDisplays == nil {
				return audioin.ErrNotSupported
			}
			inputs, err := listInputs()
			if err != nil {
				return err
			}
			writeDevices(cmd.OutOrStdout(), inputs, listDisplays())
			return nil
		},
	}
}

func writeDevices(w io.Writer, inputs []audioin.Device, displays []display) {
	p := func(format string, args ...any) { _, _ = fmt.Fprintf(w, format, args...) }
	p("Audio inputs (--input NAME, or part of it):\n")
	if len(inputs) == 0 {
		p("  none\n")
	}
	for _, d := range inputs {
		mark, note := " ", ""
		if d.Default {
			mark, note = "*", "  (the default)"
		}
		ch := "channels"
		if d.Channels == 1 {
			ch = "channel"
		}
		p("  %s %-32s %d %s, %g kHz%s\n", mark, d.Name, d.Channels, ch, d.Rate/1000, note)
	}
	p("\nDisplays (--display N):\n")
	if len(displays) == 0 {
		p("  none\n")
	}
	for i, d := range displays {
		note := ""
		if i == len(displays)-1 {
			note = "  (live, play uses this one unless told otherwise)"
		}
		p("  %d %-32s %dx%d%s\n", i+1, d.Name, d.W, d.H, note)
	}
}
