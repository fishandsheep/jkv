package main

import (
	"sort"

	"github.com/fishandsheep/jkv/internal/catalog"
	"github.com/fishandsheep/jkv/internal/store"
)

// runtimeCatalog is the set of tools this invocation can manage. It starts
// from the built-in fallback table and extends it with candidates from the
// locally trusted signed snapshot, so tools added to jkv-catalog work for
// activation, completion and validation without a new jkv release.
//
// Resolution never touches the network: it only verifies the offline trusted
// cache the same way list and install do. Without a trusted snapshot the
// built-in table applies and behavior matches releases before snapshot
// candidates existed.
type runtimeCatalog struct {
	names    []string
	known    map[string]bool
	homeEnvs map[string]string
}

// loadRuntimeCatalog resolves the candidate registry. Snapshot home_env
// values win over the built-in fallback because the signed catalog is the
// reviewed source of truth for how a tool activates.
func loadRuntimeCatalog(s *store.Store) *runtimeCatalog {
	rc := &runtimeCatalog{known: map[string]bool{}, homeEnvs: map[string]string{}}
	for _, candidate := range catalog.Candidates {
		rc.names = append(rc.names, candidate.Name)
		rc.known[candidate.Name] = true
		rc.homeEnvs[candidate.Name] = homeVars[candidate.Name]
	}
	fallbackNames := rc.names
	fallback := func() *runtimeCatalog {
		sort.Strings(rc.names)
		return rc
	}
	state, err := s.LoadTrustedCatalog()
	if err != nil {
		return fallback()
	}
	keys, _, keyErr := catalogSettings()
	if keyErr != nil {
		return fallback()
	}
	verified, err := verifiedTrustedSnapshot(state, keys)
	if err != nil {
		return fallback()
	}
	snapshot, err := compatibleCatalogSnapshot(verified.Snapshot)
	if err != nil {
		return fallback()
	}
	rc.names = fallbackNames
	for _, candidate := range snapshot.Candidates {
		rc.known[candidate.Name] = true
		if _, known := rc.homeEnvs[candidate.Name]; !known {
			rc.names = append(rc.names, candidate.Name)
		}
		if candidate.HomeEnv != "" {
			rc.homeEnvs[candidate.Name] = candidate.HomeEnv
		}
	}
	sort.Strings(rc.names)
	return rc
}

// Names returns every manageable tool name in deterministic order.
func (rc *runtimeCatalog) Names() []string {
	return append([]string(nil), rc.names...)
}

// IsCandidate reports whether the tool is known from the built-in table or
// the trusted snapshot. A known tool without a declared home_env still counts:
// it installs and validates fine but cannot be activated.
func (rc *runtimeCatalog) IsCandidate(name string) bool {
	return rc.known[name]
}

// homeEnv returns the *_HOME variable that activates a tool. It returns ""
// when the trusted catalog declares no activation variable and the tool is
// not one of the built-ins with a fallback mapping.
func (rc *runtimeCatalog) homeEnv(name string) string {
	return rc.homeEnvs[name]
}
