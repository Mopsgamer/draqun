package internal

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Mopsgamer/draqun/server/environment"
	"github.com/gofiber/fiber/v3/log"
)

const (
	upgradeCommand      = "upgrade"
	upgradeTimeout      = 30 * time.Second
	upgradePollInterval = 100 * time.Millisecond
)

func runUpgradeCommand(embedFS fs.FS) error {
	if err := environment.LoadEnv(embedFS); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		return errors.New("graceful upgrade via SIGHUP is not supported on Windows")
	}

	pidPath := environment.PIDFile
	oldPID, err := readPIDFile(pidPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("no running server found: PID file %q does not exist", pidPath)
		}
		return fmt.Errorf("read PID file %q: %w", pidPath, err)
	}

	proc, err := os.FindProcess(oldPID)
	if err != nil {
		return fmt.Errorf("find server process %d: %w", oldPID, err)
	}
	if err := proc.Signal(syscall.SIGHUP); err != nil {
		return fmt.Errorf("send SIGHUP to server process %d: %w", oldPID, err)
	}

	log.Infof("Sent SIGHUP to server process %d, waiting for the new process...", oldPID)
	lastLog := time.Now()
	for {
		newPID, err := readPIDFile(pidPath)
		if err == nil && newPID != oldPID {
			log.Infof("Server upgraded: PID %d -> %d", oldPID, newPID)
			return nil
		}
		if !processAlive(oldPID) {
			// The PID file may have been updated right before the old process exited.
			if newPID, err := readPIDFile(pidPath); err == nil && newPID != oldPID {
				log.Infof("Server upgraded: PID %d -> %d", oldPID, newPID)
				return nil
			}
			return fmt.Errorf("server process %d exited before the upgraded process became ready", oldPID)
		}
		if time.Since(lastLog) >= 5*time.Second {
			log.Infof("Waiting for server process %d to finish active calls and start the new process...", oldPID)
			lastLog = time.Now()
		}
		time.Sleep(upgradePollInterval)
	}
}

func readPIDFile(path string) (int, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(content)))
	if err != nil || pid <= 0 {
		return 0, fmt.Errorf("invalid PID in %q", path)
	}
	return pid, nil
}

func writePIDFile(path string, pid int) error {
	dir := filepath.Dir(path)
	tempFile, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	tempName := tempFile.Name()
	defer os.Remove(tempName)

	if _, err := tempFile.WriteString(strconv.Itoa(pid)); err != nil {
		_ = tempFile.Close()
		return err
	}
	if err := tempFile.Chmod(0644); err != nil {
		_ = tempFile.Close()
		return err
	}
	if err := tempFile.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, path)
}

func cleanupPIDFile(path string) {
	pid, err := readPIDFile(path)
	if err != nil || pid != os.Getpid() {
		return
	}
	_ = os.Remove(path)
}
