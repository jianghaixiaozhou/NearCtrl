//go:build windows

package updater

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// applyReplacement spawns a hidden PowerShell helper that waits for the current
// process to exit, replaces the executable with the staged binary, and relaunches it.
func applyReplacement(exePath, stagePath string) error {
	scriptPath := filepath.Join(os.TempDir(), fmt.Sprintf("nearctrl-update-%d.cmd", os.Getpid()))
	script := fmt.Sprintf(
		"@echo off\r\n"+
			"timeout /t 2 /nobreak >nul\r\n"+
			"move /y \"%s\" \"%s\" >nul\r\n"+
			"start \"\" \"%s\"\r\n"+
			"del \"%%~f0\" >nul 2>&1\r\n",
		stagePath, exePath, exePath,
	)
	if err := os.WriteFile(scriptPath, []byte(script), 0o700); err != nil {
		return err
	}
	cmd := exec.Command("cmd.exe", "/C", scriptPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}
