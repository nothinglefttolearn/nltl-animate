//go:build !darwin

package main

import "errors"

var errOnlyMacOS = errors.New("play only works on macOS so far")

func runPlay(playOptions) error { return errOnlyMacOS }

func runSupervised(playOptions) error { return errOnlyMacOS }
