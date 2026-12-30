//go:build !controlplane

package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

func configureGroup(path string, l Limits) error {
	for name, value := range map[string]string{
		"cpu.max":    fmt.Sprintf("%d 100000", l.CPUPercent*1000),
		"memory.max": fmt.Sprint(int64(l.MemoryMiB) << 20),
	} {
		if name == "cpu.max" && l.CPUPercent == 0 || name == "memory.max" && l.MemoryMiB == 0 {
			continue
		}
		if err := writeControl(path, name, value); err != nil {
			return err
		}
	}
	return nil
}

func writeControl(path, name, value string) error {
	f, err := os.OpenFile(filepath.Join(path, name), os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(value)
	return err
}

func attachGroup(root string, cmd *exec.Cmd, l Limits) (*os.File, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(root, &stat); err != nil {
		return nil, err
	}
	if stat.Type != 0x63677270 {
		return nil, fmt.Errorf("expected a delegated cgroup v2 directory")
	}
	path, err := os.MkdirTemp(root, "synaxis-")
	if err != nil {
		return nil, err
	}
	success := false
	defer func() {
		if !success {
			os.Remove(path)
		}
	}()
	if err := configureGroup(path, l); err != nil {
		return nil, err
	}
	dir, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{UseCgroupFD: true, CgroupFD: int(dir.Fd())}
	success = true
	return dir, nil
}

func probeGroup(root string) error {
	cmd := exec.Command("/bin/true")
	group, err := attachGroup(root, cmd, Limits{CPUPercent: 100, MemoryMiB: 64})
	if err != nil {
		return err
	}
	defer releaseGroup(group)
	return cmd.Run()
}

func killGroup(group *os.File) { _ = writeControl(group.Name(), "cgroup.kill", "1") }

func releaseGroup(group *os.File) {
	if group == nil {
		return
	}
	path := group.Name()
	group.Close()
	if os.Remove(path) == nil {
		return
	}
	_ = writeControl(path, "cgroup.kill", "1")
	for range 20 {
		if err := os.Remove(path); err == nil || os.IsNotExist(err) {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	log.Printf("could not remove cgroup %s", path)
}

func updateGroup(group *os.File, change adjustment) error {
	if group == nil {
		return fmt.Errorf("missing session group")
	}
	value := "max"
	switch change.Field {
	case "cpu":
		if change.Value > 0 {
			value = fmt.Sprint(change.Value * 1000)
		}
		return writeControl(group.Name(), "cpu.max", value+" 100000")
	case "memory":
		if change.Value > 0 {
			value = fmt.Sprint(int64(change.Value) << 20)
		}
		return writeControl(group.Name(), "memory.max", value)
	}
	return fmt.Errorf("unsupported controller")
}
