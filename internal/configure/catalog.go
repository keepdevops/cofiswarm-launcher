package configure

import (
	"encoding/json"
	"log"
	"os"
	"sort"

	"github.com/keepdevops/cofiswarm-launcher/internal/xdgpath"
)

type catalogServer struct {
	Parallel   int    `json:"parallel"`
	CtxPerSlot int    `json:"ctx_per_slot"`
	CtxCap     int    `json:"ctx_cap"`
	FlashAttn  bool   `json:"flash_attn"`
	KVUnified  *bool  `json:"kv_unified"`
	CacheTypeK string `json:"cache_type_k"`
	CacheTypeV string `json:"cache_type_v"`
}

type catalogGroup struct {
	ServerGroup string         `json:"server_group"`
	Port        int            `json:"port"`
	Engine      string         `json:"engine"`
	Server      *catalogServer `json:"server"`
}

func catalogPath() string {
	if p := os.Getenv("COFISWARM_MODELS_MANIFEST"); p != "" {
		return p
	}
	return xdgpath.Config("models", "manifest.json")
}

func loadCatalogGroups() []catalogGroup {
	path := catalogPath()
	raw, err := os.ReadFile(path)
	if err != nil {
		log.Printf("configure: catalog: read %s: %v", path, err)
		return nil
	}
	var doc struct {
		ServerGroups []catalogGroup `json:"server_groups"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		log.Printf("configure: catalog: parse %s: %v", path, err)
		return nil
	}
	return doc.ServerGroups
}

func catalogByPort() map[int]catalogGroup {
	out := map[int]catalogGroup{}
	for _, g := range loadCatalogGroups() {
		if g.Port > 0 {
			out[g.Port] = g
		}
	}
	return out
}

// catalogInferPorts is every catalog server port — the same set host-inference
// and SHUTDOWN should free, including groups that are currently off.
func catalogInferPorts() []int {
	seen := map[int]bool{}
	var ports []int
	for _, g := range loadCatalogGroups() {
		if g.Port > 0 && !seen[g.Port] {
			seen[g.Port] = true
			ports = append(ports, g.Port)
		}
	}
	sort.Ints(ports)
	return ports
}

// ApplyCatalogTuning overlays catalog server.parallel / ctx / flash / KV onto
// llama groups. A positive Agent.Parallel (UI slots field) keeps that count;
// ctx_per_slot and ctx_cap still come from the catalog so START matches
// start-host-inference.sh rather than agent cardinality.
func ApplyCatalogTuning(groups []PortGroup) {
	byPort := catalogByPort()
	if len(byPort) == 0 {
		return
	}
	for i := range groups {
		cat, ok := byPort[groups[i].Port]
		if !ok || cat.Server == nil {
			continue
		}
		applyServerBlock(&groups[i], cat.Server)
	}
}

func applyServerBlock(g *PortGroup, srv *catalogServer) {
	if !g.SlotsOverride && srv.Parallel > 0 {
		g.Parallel = srv.Parallel
	}
	if srv.CtxPerSlot > 0 {
		g.Context = srv.CtxPerSlot
	}
	if srv.CtxCap > 0 {
		g.CtxCap = srv.CtxCap
	}
	g.FlashAttn = srv.FlashAttn
	// Cache-type flags in a request's extra_args used to win over the catalog (agent configs
	// carried --cache-type-k q4_0, which garbles qwen2.5-coder). For catalog-tuned groups the
	// catalog decides; drop them, and say so.
	g.ExtraArgs = dropCacheTypeArgs(g.Port, g.ExtraArgs)
	g.KVUnified = srv.KVUnified
	// The catalog decides the KV cache type for the groups it tunes: no cache_type means
	// llama.cpp's f16, as start-host-inference.sh runs it — not the flash-attn q8_0 fallback
	// spawn would otherwise add, which made START and launchd run different servers.
	k, v := srv.CacheTypeK, srv.CacheTypeV
	if k == "" {
		k = "f16"
	}
	if v == "" {
		v = "f16"
	}
	g.KVCacheType = k + "," + v
}

// dropCacheTypeArgs removes --cache-type-k/-v and their values from args, logging what it dropped.
func dropCacheTypeArgs(port int, args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if (args[i] == "--cache-type-k" || args[i] == "--cache-type-v") && i+1 < len(args) {
			log.Printf("configure: :%d ignoring %s %s from the request — the models catalog sets the KV cache type", port, args[i], args[i+1])
			i++
			continue
		}
		out = append(out, args[i])
	}
	return out
}
