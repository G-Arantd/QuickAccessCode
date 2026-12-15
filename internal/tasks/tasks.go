package tasks

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

func OpenCodium(path string) error {
	cmd := exec.Command("codium", path)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd.Start()
}

func InitRepo(path string) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("folder already exists: %s", path)
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		return err
	}
	out, err := exec.Command("git", "init", path).CombinedOutput()
	if err != nil {
		return fmt.Errorf("git init failed: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
