package install

import "strings"

// mergePath appends the entries of extra that current does not already hold.
// Entries compare without case or trailing separators, as Windows treats them.
func mergePath(current, extra, sep string) string {
	key := func(entry string) string {
		return strings.ToLower(strings.TrimRight(strings.TrimSpace(entry), `\/`))
	}
	seen := map[string]struct{}{}
	for _, entry := range strings.Split(current, sep) {
		seen[key(entry)] = struct{}{}
	}
	out := current
	for _, entry := range strings.Split(extra, sep) {
		k := key(entry)
		if k == "" {
			continue
		}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		if out != "" && !strings.HasSuffix(out, sep) {
			out += sep
		}
		out += strings.TrimSpace(entry)
	}
	return out
}
