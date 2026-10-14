package configure

import (
	"encoding/json"
	"log"
	"os"
	"sort"

	"github.com/keepdevops/cofiswarm-launcher/internal/xdgpath"
)

// swarmConfigPath is COFISWARM_SWARM_CONFIG, else $XDG_CONFIG_HOME/cofiswarm/config/swarm-config.json.
func swarmConfigPath() string {
	if p := os.Getenv("COFISWARM_SWARM_CONFIG"); p != "" {
		return p
	}
	return xdgpath.Config("config", "swarm-config.json")
}

// configuredInferPorts returns the distinct model-server ports of the agents in the swarm
// config — the servers Shutdown should free even when they were started outside configure.
// It replaces a hardcoded 8083–8087 list. An unreadable config is logged and yields none, so
// Shutdown falls back to pidfiles only rather than guessing ports.
func configuredInferPorts() []int {
	if ports := catalogInferPorts(); len(ports) > 0 {
		return ports
	}
	path := swarmConfigPath()
	raw, err := os.ReadFile(path)
	if err != nil {
		log.Printf("configure: infer ports: read %s: %v (shutdown uses pidfiles only)", path, err)
		return nil
	}
	var doc struct {
		Agents []struct {
			Port int `json:"port"`
		} `json:"agents"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		log.Printf("configure: infer ports: parse %s: %v (shutdown uses pidfiles only)", path, err)
		return nil
	}
	seen := map[int]bool{}
	var ports []int
	for _, a := range doc.Agents {
		if a.Port > 0 && !seen[a.Port] {
			seen[a.Port] = true
			ports = append(ports, a.Port)
		}
	}
	sort.Ints(ports)
	return ports
}
