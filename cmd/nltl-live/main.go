// Command nltl-live plays nltl-animate's layouts, grades and motions live,
// following the music from a DJ mixer. It is being built in milestones (see
// docs/live.md): so far it rehearses a Set against a recording, with live
// controls (`play`), and checks Sets, renders stills and shows how the beat
// tracker follows a recording (`check`, `still`, `track`).
package main

import (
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
		os.Exit(1)
	}
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "nltl-live",
		Short: "Live visuals that follow the music",
		Long: `Live visuals that follow the music: plays sets of scenes (a layout with
images, a grade and a motion, as in nltl-animate) fullscreen, in time with
the audio coming from a DJ mixer.

Still being built: so far it rehearses a Set against a recording ("play
--audio"), with live input and the gig's fullscreen to come. See
docs/live.md for the plan.`,
		Version:       buildVersion(),
		SilenceErrors: false,
	}
	root.AddCommand(checkCmd(), playCmd(), stillCmd(), trackCmd())
	return root
}
