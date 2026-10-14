package configure

import (
	"strings"
	"testing"
)

const rosterCatalog = `{"server_groups":[
  {"server_group":"coder7b","engine":"llama","port":8086},
  {"server_group":"gemma9b","engine":"llama","port":8084}]}`

func TestSelectActiveKeepsOnlyRosterGroups(t *testing.T) {
	writeCatalog(t, rosterCatalog)
	t.Setenv("COFISWARM_ACTIVE_SERVER_GROUPS", "coder7b")
	groups := []PortGroup{
		{Port: 8086, Names: []string{"programmer"}},
		{Port: 8084, Names: []string{"security"}},
		{Port: 9999, Names: []string{"stray"}},
	}
	active, skipped, err := SelectActive(groups)
	if err != nil || len(active) != 1 || active[0].Port != 8086 {
		t.Fatalf("active = %+v, %v", active, err)
	}
	if len(skipped) != 2 || !strings.Contains(skipped[0], "gemma9b is not on the infer roster") ||
		!strings.Contains(skipped[1], "not in the models catalog") {
		t.Fatalf("skipped = %q", skipped)
	}
}

func TestSelectActiveNeedsRosterAndCatalog(t *testing.T) {
	writeCatalog(t, rosterCatalog)
	t.Setenv("COFISWARM_ACTIVE_SERVER_GROUPS", "")
	if _, _, err := SelectActive([]PortGroup{{Port: 8086}}); err == nil ||
		!strings.Contains(err.Error(), "COFISWARM_ACTIVE_SERVER_GROUPS") {
		t.Fatalf("unset roster: %v", err)
	}
	t.Setenv("COFISWARM_ACTIVE_SERVER_GROUPS", "coder7b")
	t.Setenv("COFISWARM_MODELS_MANIFEST", t.TempDir()+"/missing.json")
	if _, _, err := SelectActive([]PortGroup{{Port: 8086}}); err == nil {
		t.Fatal("missing catalog must fail, not start everything")
	}
}

func TestLlamaBinHasNoPathFallback(t *testing.T) {
	t.Setenv("MATRIX_LLAMA_SERVER", "")
	if b := llamaBin(); b != "" {
		t.Fatalf("llamaBin() = %q with MATRIX_LLAMA_SERVER unset; want empty (no PATH fallback)", b)
	}
}
