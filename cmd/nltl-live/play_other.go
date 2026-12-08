//go:build !darwin

package main

import "errors"

func runPlay(playOptions) error {
	return errors.New("play only works on macOS so far")
}
