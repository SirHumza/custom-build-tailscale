//go:build !freebsd

package main

// acquireInstanceLock is only needed on the console. Elsewhere the daemon may
// be run side by side with another instance.
func acquireInstanceLock(pidFile string) (int, error) { return 0, nil }
