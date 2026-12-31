package app

import (
	"log"
	"slices"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// wslDistros are the names of the WSL distributions there are, the default
// first. They're read from the registry, which starts none, as wsl.exe -l may.
func wslDistros() []string {
	const list = `Software\Microsoft\Windows\CurrentVersion\Lxss`
	key, err := registry.OpenKey(registry.CURRENT_USER, list, registry.QUERY_VALUE|registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		log.Printf("no WSL distributions found: %v", err)
		return nil
	}
	defer key.Close()
	usual, _, _ := key.GetStringValue("DefaultDistribution")
	ids, _ := key.ReadSubKeyNames(-1)
	var names []string
	for _, id := range ids {
		distro, err := registry.OpenKey(key, id, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		name, _, _ := distro.GetStringValue("DistributionName")
		state, _, _ := distro.GetIntegerValue("State")
		distro.Close()
		const installed = 1
		switch {
		case name == "" || state != installed:
		case strings.EqualFold(id, usual):
			names = slices.Insert(names, 0, name)
		// Containers' own, with no user or shell to go to: Windows Terminal
		// leaves them out too.
		case strings.HasPrefix(name, "docker-desktop") || strings.HasPrefix(name, "rancher-desktop"):
		default:
			names = append(names, name)
		}
	}
	return names
}
