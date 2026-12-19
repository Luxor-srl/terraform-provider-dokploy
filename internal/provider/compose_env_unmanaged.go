package provider

import (
	"strings"
)

// Helpers for `env_unmanaged_keys` on dokploy_compose.
//
// Dokploy stores a compose's environment as a single KEY=VALUE string, so Terraform can only
// own it as a whole. Some keys, however, are written by something else at deploy time: the
// typical case is IMAGE_TAG, set by CI right before triggering a deployment so that the compose
// file can reference `image: repo/app:${IMAGE_TAG}`. Without help, any apply that touches the
// compose resends the configured env and silently drops those keys.
//
// The keys listed in env_unmanaged_keys are left to whoever writes them: on update the provider
// reads their current values from Dokploy and appends them to the configured env.

// envLineKey returns the variable name defined by a dotenv line, and false for blank lines,
// comments and lines without '='. A leading `export ` is accepted, as dotenv parsers do.
func envLineKey(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return "", false
	}
	trimmed = strings.TrimPrefix(trimmed, "export ")
	key, _, found := strings.Cut(trimmed, "=")
	if !found {
		return "", false
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return "", false
	}
	return key, true
}

func keySet(keys []string) map[string]struct{} {
	set := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		set[k] = struct{}{}
	}
	return set
}

// envKeysPresent returns, in order of appearance and without duplicates, the keys among `keys`
// that `env` defines.
func envKeysPresent(env string, keys []string) []string {
	wanted := keySet(keys)
	seen := map[string]struct{}{}
	var found []string
	for _, line := range strings.Split(env, "\n") {
		key, ok := envLineKey(line)
		if !ok {
			continue
		}
		if _, isWanted := wanted[key]; !isWanted {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		found = append(found, key)
	}
	return found
}

// stripEnvKeys removes from `env` the lines that define one of `keys`, keeping everything else
// (comments and blank lines included) as it is.
func stripEnvKeys(env string, keys []string) string {
	if len(keys) == 0 || env == "" {
		return env
	}
	drop := keySet(keys)
	lines := strings.Split(env, "\n")
	kept := lines[:0]
	for _, line := range lines {
		if key, ok := envLineKey(line); ok {
			if _, isDropped := drop[key]; isDropped {
				continue
			}
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

// mergeUnmanagedEnv returns the env to send to Dokploy: the Terraform-managed env, followed by
// the lines of `remote` that define one of `keys`. Any definition of those keys inside `managed`
// is dropped first, so the remote value always wins and a key is never defined twice.
func mergeUnmanagedEnv(managed, remote string, keys []string) string {
	if len(keys) == 0 {
		return managed
	}
	keep := keySet(keys)
	var preserved []string
	for _, line := range strings.Split(remote, "\n") {
		if key, ok := envLineKey(line); ok {
			if _, isKept := keep[key]; isKept {
				preserved = append(preserved, strings.TrimRight(line, "\r"))
			}
		}
	}

	result := stripEnvKeys(managed, keys)
	if len(preserved) == 0 {
		return result
	}
	result = strings.TrimRight(result, "\n")
	if result != "" {
		result += "\n"
	}
	return result + strings.Join(preserved, "\n")
}
