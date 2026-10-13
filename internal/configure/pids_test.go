package configure

import (
	"os/exec"
	"syscall"
	"testing"
)

func TestWriteReadRemovePID(t *testing.T) {
	t.Setenv("COFISWARM_LAUNCHER_STATE", t.TempDir())
	cmd := exec.Command("sleep", "30")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() }()
	if err := WritePID(18086, cmd.Process.Pid); err != nil {
		t.Fatal(err)
	}
	if got := ReadPID(18086); got != cmd.Process.Pid {
		t.Fatalf("ReadPID=%d want %d", got, cmd.Process.Pid)
	}
	RemovePID(18086)
	if got := ReadPID(18086); got != 0 {
		t.Fatalf("after remove ReadPID=%d", got)
	}
}

func TestStopPIDReapsProcessGroup(t *testing.T) {
	t.Setenv("COFISWARM_LAUNCHER_STATE", t.TempDir())
	cmd := exec.Command("sleep", "60")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if err := WritePID(18087, cmd.Process.Pid); err != nil {
		t.Fatal(err)
	}
	StopPort(18087)
	_, _ = cmd.Process.Wait()
	if pidAlive(cmd.Process.Pid) {
		t.Fatal("sleep still alive after StopPort")
	}
	if ReadPID(18087) != 0 {
		t.Fatal("pidfile not cleared")
	}
}

func TestShutdownInferenceOnlyTouchesPidfiles(t *testing.T) {
	t.Setenv("COFISWARM_LAUNCHER_STATE", t.TempDir())
	if ports := ShutdownInference(); len(ports) != 0 {
		t.Fatalf("empty pid dir: stopped %v", ports)
	}
}

func TestShutdownAllInferenceIsolatedKillsPidfileOnly(t *testing.T) {
	t.Setenv("COFISWARM_LAUNCHER_STATE", t.TempDir())
	t.Cleanup(IsolateInferShutdown())
	cmd := exec.Command("sleep", "60")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if err := WritePID(18088, cmd.Process.Pid); err != nil {
		t.Fatal(err)
	}
	ports := ShutdownAllInference()
	_, _ = cmd.Process.Wait()
	if pidAlive(cmd.Process.Pid) {
		t.Fatal("pidfile process still alive")
	}
	if len(ports) != 1 || ports[0] != 18088 {
		t.Fatalf("stopped %v", ports)
	}
}
