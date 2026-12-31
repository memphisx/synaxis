package main

import (
	"errors"
	"flag"
	"log"
	"os"
	"path/filepath"
)

// A backup is itself a usable standalone state directory. Never merge files
// into an existing installation or make a failed copy look complete.
func copyState(src, dst string) error {
	if err := os.Mkdir(dst, 0700); err != nil {
		return err
	}
	marker := filepath.Join(dst, ".incomplete")
	if err := os.WriteFile(marker, nil, 0600); err != nil {
		return err
	}
	if err := walkState(src, func(name, _ string, data []byte) error {
		file, err := os.OpenFile(filepath.Join(dst, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, err = file.Write(data)
		if err == nil {
			err = file.Sync()
		}
		closeErr := file.Close()
		if err != nil {
			return err
		}
		return closeErr
	}); err != nil {
		return err
	}
	for _, name := range []string{".key-protected", ".setup-pending"} {
		info, err := os.Lstat(filepath.Join(src, name))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() != 0 {
			return errors.New("unexpected setup marker")
		}
		if err = os.WriteFile(filepath.Join(dst, name), nil, 0600); err != nil {
			return err
		}
	}
	return os.Remove(marker)
}
func stateFlags() func() bool {
	check := flag.String("verify-state", "", "validate a stopped standalone state directory and exit")
	backup := flag.String("backup-state", "", "copy a stopped standalone state directory to a new destination given as the last argument")
	return func() bool {
		if *check == "" && *backup == "" {
			return false
		}
		if flag.NFlag() != 1 {
			log.Fatal("Use one standalone state operation at a time.")
		}
		if *check != "" {
			if flag.NArg() != 0 {
				log.Fatal("usage: synaxis -verify-state DIRECTORY")
			}
			count := 0
			if err := walkState(*check, func(_, _ string, _ []byte) error { count++; return nil }); err != nil {
				log.Fatal(err)
			}
			log.Printf("Validated %d Synaxis state files", count)
		} else {
			if flag.NArg() != 1 {
				log.Fatal("usage: synaxis -backup-state SOURCE NEW_DIRECTORY")
			}
			if err := copyState(*backup, flag.Arg(0)); err != nil {
				log.Fatal(err)
			}
			log.Print("Standalone backup complete")
		}
		return true
	}
}
