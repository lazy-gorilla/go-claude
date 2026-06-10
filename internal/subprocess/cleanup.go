package subprocess

import (
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"syscall"
)

// childRegistry tracks live CLI subprocesses so they are terminated when the
// parent Go process receives SIGINT/SIGTERM or exits, mirroring the Python SDK's
// _ACTIVE_CHILDREN parent-exit cleanup. It prevents orphaned `claude` processes
// from leaking when callers crash before calling Close.
var childRegistry = struct {
	mu       sync.Mutex
	children map[*exec.Cmd]struct{}
	once     sync.Once
}{children: map[*exec.Cmd]struct{}{}}

// registerChild adds a started command to the registry and installs the
// signal handler on first use.
func registerChild(cmd *exec.Cmd) {
	childRegistry.once.Do(installSignalHandler)

	childRegistry.mu.Lock()
	childRegistry.children[cmd] = struct{}{}
	childRegistry.mu.Unlock()
}

// unregisterChild removes a command from the registry once it has been reaped.
func unregisterChild(cmd *exec.Cmd) {
	childRegistry.mu.Lock()
	delete(childRegistry.children, cmd)
	childRegistry.mu.Unlock()
}

// installSignalHandler spawns a goroutine that, on SIGINT/SIGTERM, sends
// SIGTERM to every registered child's process group, then re-raises the signal
// so the default disposition (exit) still applies.
func installSignalHandler() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		sig := <-ch

		killAllChildren()

		signal.Stop(ch)

		if s, ok := sig.(syscall.Signal); ok {
			_ = syscall.Kill(syscall.Getpid(), s)
		}
	}()
}

// killAllChildren sends SIGTERM to the process group of every registered child.
// Negating the PID targets the whole group (the children are started with
// Setpgid), matching the Python SDK's group-terminate cleanup.
func killAllChildren() {
	childRegistry.mu.Lock()
	defer childRegistry.mu.Unlock()

	for cmd := range childRegistry.children {
		if cmd.Process == nil {
			continue
		}

		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		delete(childRegistry.children, cmd)
	}
}
