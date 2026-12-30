//go:build !controlplane

package main

import (
	"errors"
	"os"
	"os/exec"
)

func probeGroup(string) error                                 { return errors.New("cgroups require Linux") }
func attachGroup(string, *exec.Cmd, Limits) (*os.File, error) { return nil, probeGroup("") }
func releaseGroup(*os.File)                                   {}

func killGroup(*os.File) {}

func updateGroup(*os.File, adjustment) error { return probeGroup("") }
