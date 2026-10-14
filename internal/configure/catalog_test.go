package configure

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeCatalog(t *testing.T, body string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COFISWARM_MODELS_MANIFEST", p)
}

const sampleCatalog = `{
  "server_groups": [
    {
      "server_group": "coder7b",
      "engine": "llama",
      "port": 8086,
      "server": {
        "parallel": 4,
        "ctx_per_slot": 1024,
        "ctx_cap": 6144,
        "flash_attn": true,
        "kv_unified": true,
        "cache_type_k": "q8_0",
        "cache_type_v": "q8_0"
      }
    },
    {
      "server_group": "mlx1b",
      "engine": "mlx",
      "port": 8083
    }
  ]
}`

func TestApplyCatalogTuningUsesServerParallelNotAgentCount(t *testing.T) {
	writeCatalog(t, sampleCatalog)
	groups, err := BuildPortGroups([]Agent{
		{Name: "architect", Model: "m.gguf", Port: 8086, Engine: "llama", Context: 1024},
		{Name: "programmer", Model: "m.gguf", Port: 8086, Engine: "llama", Context: 1024},
	})
	if err != nil {
		t.Fatal(err)
	}
	ApplyCatalogTuning(groups)
	if groups[0].Parallel != 4 {
		t.Fatalf("parallel=%d want catalog 4 (not agent count %d)", groups[0].Parallel, len(groups[0].Names))
	}
	if groups[0].Context != 1024 || groups[0].CtxCap != 6144 {
		t.Fatalf("ctx=%d cap=%d want per-slot 1024 cap 6144", groups[0].Context, groups[0].CtxCap)
	}
	if !groups[0].FlashAttn || groups[0].KVCacheType != "q8_0,q8_0" {
		t.Fatalf("flash/kv not from catalog: %+v", groups[0])
	}
	args := buildLlamaArgs(groups[0])
	if argValue(args, "--parallel") != "4" || argValue(args, "-c") != "4096" {
		t.Fatalf("llama argv parallel/ctx = %s/%s want 4/4096: %v",
			argValue(args, "--parallel"), argValue(args, "-c"), args)
	}
	if !containsArg(args, "--kv-unified") {
		t.Fatalf("catalog kv_unified=true must pass --kv-unified (else -c splits per slot): %v", args)
	}
}

func containsArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

func TestApplyCatalogTuningUIParallelOverride(t *testing.T) {
	writeCatalog(t, sampleCatalog)
	groups, err := BuildPortGroups([]Agent{{
		Name: "programmer", Model: "m.gguf", Port: 8086, Engine: "llama", Parallel: 2,
	}})
	if err != nil {
		t.Fatal(err)
	}
	ApplyCatalogTuning(groups)
	if groups[0].Parallel != 2 {
		t.Fatalf("UI parallel override lost: %d", groups[0].Parallel)
	}
	if groups[0].Context != 1024 {
		t.Fatalf("catalog ctx_per_slot still applies under override, got %d", groups[0].Context)
	}
}

func TestConfiguredInferPortsPrefersCatalog(t *testing.T) {
	writeCatalog(t, sampleCatalog)
	swarm := filepath.Join(t.TempDir(), "swarm-config.json")
	if err := os.WriteFile(swarm, []byte(`{"agents":[{"name":"a","port":9001}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COFISWARM_SWARM_CONFIG", swarm)
	got := configuredInferPorts()
	if !reflect.DeepEqual(got, []int{8083, 8086}) {
		t.Fatalf("shutdown ports %v want catalog [8083 8086], not swarm 9001", got)
	}
}

// A catalog group with no cache_type runs f16 on both launch paths, not spawn's q8_0 fallback.
func TestApplyCatalogTuningDefaultsCacheTypeToF16(t *testing.T) {
	writeCatalog(t, `{"server_groups":[{"server_group":"gemma2b","engine":"llama","port":8087,
	  "server":{"parallel":1,"ctx_per_slot":4096,"ctx_cap":8192,"flash_attn":true,"kv_unified":true}}]}`)
	groups, err := BuildPortGroups([]Agent{{Name: "scout", Model: "g.gguf", Port: 8087, Engine: "llama"}})
	if err != nil {
		t.Fatal(err)
	}
	args := buildLlamaArgs(groups[0])
	if argValue(args, "--cache-type-k") != "f16" || argValue(args, "--cache-type-v") != "f16" {
		t.Fatalf("cache types = %s/%s, want f16/f16: %v",
			argValue(args, "--cache-type-k"), argValue(args, "--cache-type-v"), args)
	}
}

// A request's extra_args cache type (stale agent config, old UI tab) must not override the catalog.
func TestCatalogCacheTypeBeatsRequestExtraArgs(t *testing.T) {
	writeCatalog(t, sampleCatalog) // coder7b: q8_0 / q8_0
	groups, err := BuildPortGroups([]Agent{{Name: "programmer", Model: "m.gguf", Port: 8086, Engine: "llama",
		ExtraArgs: []string{"--cache-type-k", "q4_0", "--cache-type-v", "q8_0", "--batch-size", "512"}}})
	if err != nil {
		t.Fatal(err)
	}
	args := buildLlamaArgs(groups[0])
	if argValue(args, "--cache-type-k") != "q8_0" || argValue(args, "--cache-type-v") != "q8_0" {
		t.Fatalf("cache types = %s/%s, want the catalog's q8_0/q8_0: %v",
			argValue(args, "--cache-type-k"), argValue(args, "--cache-type-v"), args)
	}
	if argValue(args, "--batch-size") != "512" {
		t.Fatalf("non-cache extra_args must survive: %v", args)
	}
	n := 0
	for _, a := range args {
		if a == "--cache-type-k" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("--cache-type-k appears %d times: %v", n, args)
	}
}
