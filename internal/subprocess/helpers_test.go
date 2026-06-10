package subprocess

import "syscall"

// syscallProcessAlive probes whether a pid is still alive by sending signal 0.
// It returns nil when the process exists and an error otherwise, so tests can
// assert a child was reaped.
func syscallProcessAlive(pid int) error {
	return syscall.Kill(pid, 0)
}
