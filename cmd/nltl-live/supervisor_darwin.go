//go:build darwin

package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/charmbracelet/x/term"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/runlog"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/supervise"
)

// runSupervised plays live as a supervisor: the player is a child process
// (this program, with --child), started again with --resume if it crashes.
// See docs/live.md, "Reliability".
func runSupervised(o playOptions) error {
	log := openLog()
	defer func() { _ = log.Close() }()
	say := func(line string) {
		fmt.Fprintln(os.Stderr, "nltl-live: "+line)
		log.Line("supervisor: " + line)
	}
	log.Line(fmt.Sprintf("supervisor: playing %s live (pid %d)", o.setPath, os.Getpid()))

	self, err := os.Executable()
	if err != nil {
		return err
	}
	// Awake across restarts too.
	if err := exec.Command("caffeinate", caffeinateArgs(os.Getpid())...).Start(); err != nil {
		say("couldn't keep the Mac awake (caffeinate): " + err.Error())
	}
	// A crashed player can leave the terminal in its raw mode: put it back
	// after every run.
	var restore func()
	if isTerminal(os.Stdin) {
		if st, err := term.GetState(os.Stdin.Fd()); err == nil {
			restore = func() { _ = term.Restore(os.Stdin.Fd(), st) }
		}
	}

	// Signals to the supervisor go to the player too, and end the show.
	var (
		mu       sync.Mutex
		current  *os.Process
		stopping atomic.Bool
	)
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(signals)
	go func() {
		for sig := range signals {
			stopping.Store(true)
			mu.Lock()
			if current != nil {
				_ = current.Signal(sig)
			}
			mu.Unlock()
		}
	}()

	run := func(resume bool) supervise.Exit {
		cmd := exec.Command(self, childArgs(os.Args[1:], resume)...) //nolint:gosec // ourselves
		cmd.Stdin, cmd.Stdout = os.Stdin, os.Stdout
		// Its stderr (a panic's trace, say) goes to the log as well.
		cmd.Stderr = io.MultiWriter(os.Stderr, log)
		if err := cmd.Start(); err != nil {
			return supervise.Exit{Err: err}
		}
		mu.Lock()
		current = cmd.Process
		mu.Unlock()
		_ = cmd.Wait()
		mu.Lock()
		current = nil
		mu.Unlock()
		if restore != nil {
			restore()
		}
		return exitOf(cmd.ProcessState)
	}
	err = supervise.Loop(supervise.Config{
		Run: run, Stopping: stopping.Load, Log: say, Now: time.Now, Sleep: time.Sleep,
	})
	if err != nil && log.Path() != "" {
		log.Line("supervisor: " + err.Error())
		fmt.Fprintln(os.Stderr, "nltl-live: the log is "+log.Path())
	}
	return err
}

// exitOf is how a process ended.
func exitOf(ps *os.ProcessState) supervise.Exit {
	if ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return supervise.Exit{Code: -1, Signal: ws.Signal().String()}
	}
	return supervise.Exit{Code: ps.ExitCode()}
}

// openLog opens today's log, or says why not and carries on without one.
func openLog() *runlog.Log {
	dir, err := runlog.Dir()
	if err == nil {
		var l *runlog.Log
		if l, err = runlog.Open(dir, time.Now); err == nil {
			return l
		}
	}
	fmt.Fprintln(os.Stderr, "nltl-live: no log file: "+err.Error())
	return nil
}
