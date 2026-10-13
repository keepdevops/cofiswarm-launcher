package configure

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/keepdevops/cofiswarm-launcher/internal/xdgpath"
)

// DefaultInferPorts are the host llama/MLX ports start-host-inference.sh uses.
// Shutdown walks pidfiles first, then these, so a button press frees unified memory
// even when the servers were started outside configure.
var DefaultInferPorts = []int{8083, 8084, 8085, 8086, 8087}

// inferShutdownPorts is DefaultInferPorts; tests must IsolateInferShutdown
// so they cannot SIGTERM the developer's live llama-servers.
var inferShutdownPorts = DefaultInferPorts

// IsolateInferShutdown makes ShutdownAllInference touch pidfiles only.
// Tests in this package and in bus MUST call this; the bus shutdown
// route otherwise walks 8083–8087.
func IsolateInferShutdown() func() {
	old := inferShutdownPorts
	inferShutdownPorts = nil
	return func() { inferShutdownPorts = old }
}

func pidDir() string {
	root := os.Getenv("COFISWARM_LAUNCHER_STATE")
	if root == "" {
		root = xdgpath.State("launcher")
	}
	return filepath.Join(root, "pids")
}

func pidPath(port int) string {
	return filepath.Join(pidDir(), fmt.Sprintf("%d.pid", port))
}

// WritePID records the process that owns port so shutdown can SIGTERM the group.
func WritePID(port, pid int) error {
	if port < 1 || pid <= 1 {
		return fmt.Errorf("invalid port=%d pid=%d", port, pid)
	}
	if err := os.MkdirAll(pidDir(), 0o755); err != nil {
		return err
	}
	return os.WriteFile(pidPath(port), []byte(strconv.Itoa(pid)+"\n"), 0o644)
}

// ReadPID returns the recorded pid for port, or 0 if none/stale.
func ReadPID(port int) int {
	b, err := os.ReadFile(pidPath(port))
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 1 {
		return 0
	}
	if err := syscall.Kill(pid, 0); err != nil {
		_ = os.Remove(pidPath(port))
		return 0
	}
	return pid
}

func RemovePID(port int) { _ = os.Remove(pidPath(port)) }

func pidfilePorts() []int {
	var out []int
	ents, _ := os.ReadDir(pidDir())
	for _, e := range ents {
		name := strings.TrimSuffix(e.Name(), ".pid")
		p, err := strconv.Atoi(name)
		if err == nil && p > 0 {
			out = append(out, p)
		}
	}
	return out
}

func pidAlive(pid int) bool {
	return pid > 1 && syscall.Kill(pid, 0) == nil
}

// StopPID sends SIGTERM to the process group, then SIGKILL if it is still up.
func StopPID(pid int) {
	if pid <= 1 {
		return
	}
	_ = syscall.Kill(pid, syscall.SIGTERM)
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !pidAlive(pid) {
			return
		}
		time.Sleep(40 * time.Millisecond)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var st syscall.WaitStatus
		wpid, err := syscall.Wait4(pid, &st, syscall.WNOHANG, nil)
		if err == nil && wpid == pid {
			return
		}
		if !pidAlive(pid) {
			return
		}
		time.Sleep(40 * time.Millisecond)
	}
}

// killPort SIGTERMs llama-server / mlx python bound to port (lsof fallback).
func killPort(port int) {
	out, err := exec.Command("lsof", "-ti", fmt.Sprintf("tcp:%d", port)).Output()
	if err != nil || len(out) == 0 {
		return
	}
	for _, pidStr := range strings.Fields(string(out)) {
		pid, err := strconv.Atoi(pidStr)
		if err != nil || pid <= 1 || pid == os.Getpid() {
			continue
		}
		name, _ := exec.Command("ps", "-p", pidStr, "-o", "comm=").Output()
		n := string(name)
		if strings.Contains(n, "cofiswarm-configure") {
			continue
		}
		if !strings.Contains(n, "llama-server") &&
			!strings.Contains(n, "cofiswarm") &&
			!strings.Contains(n, "python") &&
			!strings.Contains(n, "mlx") {
			continue
		}
		StopPID(pid)
	}
}

// StopPort frees one inference port: pidfile process group, then lsof, then drop the file.
func StopPort(port int) {
	if pid := ReadPID(port); pid > 0 {
		log.Printf("configure: stop port %d pid %d", port, pid)
		StopPID(pid)
	}
	killPort(port)
	RemovePID(port)
}

// ShutdownInference stops processes recorded in pidfiles only (safe for tests).
func ShutdownInference() []int {
	ports := pidfilePorts()
	for _, p := range ports {
		StopPort(p)
	}
	return ports
}

// ShutdownAllInference is the coordinator SHUTDOWN path: pidfiles plus the
// host-inference ports, so Metal-resident models are actually torn down.
func ShutdownAllInference() []int {
	seen := map[int]bool{}
	var ports []int
	add := func(p int) {
		if p > 0 && !seen[p] {
			seen[p] = true
			ports = append(ports, p)
		}
	}
	for _, p := range pidfilePorts() {
		add(p)
	}
	for _, p := range inferShutdownPorts {
		add(p)
	}
	for _, p := range ports {
		StopPort(p)
	}
	return ports
}
