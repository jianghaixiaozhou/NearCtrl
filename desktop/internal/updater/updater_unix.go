//go:build !windows

package updater

import (
	"os"
	"os/exec"
)

func applyReplacement(exePath, stagePath string) error {
	if err := os.Rename(stagePath, exePath); err != nil {
		return err
	}
	cmd := exec.Command(exePath, os.Args[1:]...)
	return cmd.Start()
}
