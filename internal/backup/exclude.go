package backup

import (
	"path"
	"strings"
)

// matchesExclude checks whether a slash-separated relative path matches any exclude pattern.
// Supports base-name patterns (e.g. "node_modules", "*.log") and path patterns (e.g. "cache/*").
func matchesExclude(relPath string, patterns []string) bool {
	if len(patterns) == 0 {
		return false
	}
	relPath = strings.TrimPrefix(strings.TrimSuffix(relPath, "/"), "./")
	base := path.Base(relPath)
	segments := strings.Split(relPath, "/")

	for _, raw := range patterns {
		pat := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(raw, "./"), "/"))
		if pat == "" {
			continue
		}
		if ok, _ := path.Match(pat, relPath); ok {
			return true
		}
		if !strings.Contains(pat, "/") {
			if ok, _ := path.Match(pat, base); ok {
				return true
			}
			for _, seg := range segments {
				if ok, _ := path.Match(pat, seg); ok {
					return true
				}
			}
		}
	}
	return false
}
