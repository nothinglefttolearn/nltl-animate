// Command nltl-live plays nltl-animate's layouts, grades, motions and variations live,
// following the music from a DJ mixer. It is being built in milestones (see
// docs/live.md): it plays a Set live from an audio input, restarting after
// a crash, or rehearses it against a recording, with live controls
// (`play`), makes and changes Sets with forms (`edit`), lists the inputs
// and displays (`devices`), checks Sets, renders stills and shows how the
// beat tracker follows a recording (`check`, `still`, `track`).
package main

import (
	"errors"
	"os"
	"runtime/debug"

	"github.com/spf13/cobra"
)

// version can be set at build time:
//
//	go build -ldflags "-X main.version=v1.2.3" ./cmd/nltl-live
var version string

func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

func main() {
	if err := newRootCmd().Execute(); err != nil {
		os.Exit(exitCode(err))
	}
}

// exitCode is 1 for a mistake in what the command was given, 3 for a
// player that failed while playing: the supervisor restarts the latter,
// never the former.
func exitCode(err error) int {
	var p playingError
	if errors.As(err, &p) {
		return 3
	}
	return 1
}

// playingError is an error after the show started.
type playingError struct{ err error }

func (p playingError) Error() string { return p.err.Error() }
func (p playingError) Unwrap() error { return p.err }

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "nltl-live",
		Short: "Live visuals that follow the music",
		Long: `Live visuals that follow the music: plays sets of scenes (a layout with
images, a grade and a motion, as in nltl-animate) fullscreen, in time with
the audio coming from a DJ mixer.

It plays a Set live ("play"), restarting itself after a crash, or
rehearses it against a recording ("play --audio"). "edit" makes and
changes a Set with forms. See docs/guide.md, "Live
visuals", and docs/live.md for the design.`,
		Version:       buildVersion(),
		SilenceErrors: false,
	}
	root.AddCommand(checkCmd(), devicesCmd(), editCmd(), playCmd(), stillCmd(), trackCmd())
	return root
}
