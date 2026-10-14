package configure

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestConfiguredInferPortsFromSwarmConfig(t *testing.T) {
	t.Setenv("COFISWARM_MODELS_MANIFEST", filepath.Join(t.TempDir(), "no-catalog.json"))
	p := filepath.Join(t.TempDir(), "swarm-config.json")
	doc := `{"agents":[{"name":"a","port":9002},{"name":"b","port":9001},{"name":"c","port":9002},{"name":"d"}]}`
	if err := os.WriteFile(p, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COFISWARM_SWARM_CONFIG", p)
	if got := configuredInferPorts(); !reflect.DeepEqual(got, []int{9001, 9002}) {
		t.Fatalf("got %v, want distinct sorted [9001 9002]", got)
	}
}

func TestConfiguredInferPortsMissingConfigIsEmpty(t *testing.T) {
	t.Setenv("COFISWARM_MODELS_MANIFEST", filepath.Join(t.TempDir(), "no-catalog.json"))
	t.Setenv("COFISWARM_SWARM_CONFIG", filepath.Join(t.TempDir(), "absent.json"))
	if got := configuredInferPorts(); got != nil {
		t.Fatalf("missing config must yield no ports (pidfiles only), got %v", got)
	}
}
