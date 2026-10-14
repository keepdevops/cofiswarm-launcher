package bus

import (
	"log"
	"os"
	"path/filepath"
	"testing"
)

// TestMain keeps the tests off the real ~/.config and ~/.local: XDG points into a temp dir,
// with a one-group models catalog and infer roster so START's roster filter has its inputs.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "launcher-bus-test")
	if err != nil {
		log.Fatalf("temp dir: %v", err)
	}
	catalog := filepath.Join(dir, "manifest.json")
	if err := os.WriteFile(catalog, []byte(`{"server_groups":[{"server_group":"coder7b","engine":"llama","port":8086}]}`), 0o644); err != nil {
		log.Fatalf("write catalog: %v", err)
	}
	for k, v := range map[string]string{
		"XDG_CONFIG_HOME": filepath.Join(dir, "config"), "XDG_DATA_HOME": filepath.Join(dir, "share"),
		"XDG_STATE_HOME": filepath.Join(dir, "state"), "COFISWARM_MODELS_MANIFEST": catalog,
		"COFISWARM_ACTIVE_SERVER_GROUPS": "coder7b",
	} {
		os.Setenv(k, v)
	}
	code := m.Run()
	if err := os.RemoveAll(dir); err != nil {
		log.Printf("cleanup %s: %v", dir, err)
	}
	os.Exit(code)
}
