//go:build freebsd

package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Only one daemon may run: two would share one Tailscale identity and fight
// over it. A new instance first asks the old one to stop through its status
// page, but that page can be unreachable, so the daemon also holds an
// exclusive lock on a pid file for as long as it runs.
//
// The kernel releases the lock when the process exits, even if it is killed,
// so a lock that can be taken always means the pid in the file is stale and
// must not be signalled. A lock that is still held names a live instance.

// instanceLock is kept open for the life of the process to hold the lock.
var instanceLock *os.File

// acquireInstanceLock takes the pid file lock, stopping a previous holder if
// one is still alive, and writes this process's pid. It reports the pid it
// stopped, or 0.
func acquireInstanceLock(pidFile string) (stopped int, err error) {
	f, err := os.OpenFile(pidFile, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return 0, err
	}
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		if err := writeLockPID(f); err != nil {
			f.Close()
			return 0, err
		}
		instanceLock = f
		return 0, nil
	}
	if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EAGAIN) {
		f.Close()
		return 0, err
	}

	pid := readLockPID(f)
	if pid > 1 && pid != os.Getpid() {
		if syscall.Kill(pid, 0) == nil {
			syscall.Kill(pid, syscall.SIGTERM)
		}
		deadline := time.Now().Add(10 * time.Second)
		for {
			err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
			if err == nil {
				stopped = pid
				break
			}
			if time.Now().After(deadline) {
				syscall.Kill(pid, syscall.SIGKILL)
				deadline = time.Now().Add(2 * time.Second)
				for time.Now().Before(deadline) {
					if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
						stopped = pid
						break
					}
					time.Sleep(50 * time.Millisecond)
				}
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	} else {
		// The lock is held but the file names no usable process to ask;
		// wait a short while in case it is still being written.
		deadline := time.Now().Add(time.Second)
		for err != nil && time.Now().Before(deadline) {
			time.Sleep(50 * time.Millisecond)
			err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		}
	}
	if err != nil {
		f.Close()
		return 0, fmt.Errorf("%s is locked by another instance: %w", pidFile, err)
	}
	if err := writeLockPID(f); err != nil {
		f.Close()
		return 0, err
	}
	instanceLock = f
	return stopped, nil
}

func readLockPID(f *os.File) int {
	b := make([]byte, 64)
	n, _ := f.ReadAt(b, 0)
	pid, err := strconv.Atoi(strings.TrimSpace(string(b[:n])))
	if err != nil || pid <= 1 {
		return 0
	}
	return pid
}

func writeLockPID(f *os.File) error {
	if err := f.Truncate(0); err != nil {
		return err
	}
	if _, err := f.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\n"), 0); err != nil {
		return err
	}
	return f.Sync()
}
