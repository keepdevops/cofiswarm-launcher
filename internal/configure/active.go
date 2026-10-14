package configure

import (
	"fmt"
	"log"
	"os"
	"strings"
)

// SelectActive keeps the port groups whose catalog server group is on this host's infer roster
// (COFISWARM_ACTIVE_SERVER_GROUPS, comma-separated — the same list the deploy's
// start-host-inference.sh runs). START used to spawn every model the agent config mentioned,
// so a group switched off for memory (gemma9b) came back whenever someone pressed START.
//
// skipped names each dropped port and why. With no roster configured it returns an error
// rather than guessing: the deploy always sets it.
func SelectActive(groups []PortGroup) (active []PortGroup, skipped []string, err error) {
	raw := strings.TrimSpace(os.Getenv("COFISWARM_ACTIVE_SERVER_GROUPS"))
	if raw == "" {
		return nil, nil, fmt.Errorf("COFISWARM_ACTIVE_SERVER_GROUPS is not set — the infer roster decides which model servers START may run")
	}
	on := map[string]bool{}
	for _, g := range strings.Split(raw, ",") {
		if g = strings.TrimSpace(g); g != "" {
			on[g] = true
		}
	}
	byPort := catalogByPort()
	if len(byPort) == 0 {
		return nil, nil, fmt.Errorf("models catalog unavailable (%s) — cannot map ports to server groups", catalogPath())
	}
	for _, g := range groups {
		cat, ok := byPort[g.Port]
		switch {
		case !ok:
			skipped = append(skipped, fmt.Sprintf("%d: port not in the models catalog", g.Port))
		case !on[cat.ServerGroup]:
			skipped = append(skipped, fmt.Sprintf("%d: server group %s is not on the infer roster", g.Port, cat.ServerGroup))
		default:
			active = append(active, g)
		}
	}
	for _, s := range skipped {
		log.Printf("configure: not starting %s (agents %v)", s, namesOnPort(groups, s))
	}
	return active, skipped, nil
}

func namesOnPort(groups []PortGroup, skipped string) []string {
	for _, g := range groups {
		if strings.HasPrefix(skipped, fmt.Sprintf("%d:", g.Port)) {
			return g.Names
		}
	}
	return nil
}
