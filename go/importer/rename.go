package importer

import (
	"strings"

	"github.com/davcs86/homelab-tenant-kit/go/identity"
)

// suffixLengths are the lengths of the id suffix the rename rule tries, in order (OQ-18).
var suffixLengths = []int{6, 8}

// RenameUsername is the rename rule of spec 2026-12-09 decision 21: leading '.', '_' and '-' are stripped; a name that
// taken says is held (taken compares without case, as the users table does) gets '-' and the first 6 characters of
// id's [a-z0-9], then 8 (OQ-18). The result must still match the kit's username pattern. It returns false when nothing
// is left, the pattern refuses the name, or every suffix still collides or makes the name too long: the rule cannot
// resolve it, and the import's Check refuses it.
func RenameUsername(name, id string, taken func(string) bool) (string, bool) {
	name = strings.TrimLeft(name, "._-")
	if !identity.UsernamePattern.MatchString(name) {
		return "", false
	}
	if !taken(name) {
		return name, true
	}
	var chars strings.Builder
	for _, c := range id {
		if 'a' <= c && c <= 'z' || '0' <= c && c <= '9' {
			chars.WriteRune(c)
		}
	}
	suffix := chars.String()
	for _, n := range suffixLengths {
		if len(suffix) < n {
			break
		}
		if candidate := name + "-" + suffix[:n]; identity.UsernamePattern.MatchString(candidate) && !taken(candidate) {
			return candidate, true
		}
	}
	return "", false
}

// rename gives each user their kit username: names the kit accepts as they are keep them, taken first, in the given
// order; the others, in the given order, follow RenameUsername against every name already given (decision 21). It
// returns the names by user id, the renames and the ids the rule cannot resolve.
func rename(users []ImportedUser) (map[string]string, Renames, []string) {
	names := map[string]string{}
	held := map[string]bool{}
	taken := func(n string) bool { return held[strings.ToLower(n)] }
	for _, u := range users {
		if identity.UsernamePattern.MatchString(u.Username) && !taken(u.Username) {
			names[u.ID] = u.Username
			held[strings.ToLower(u.Username)] = true
		}
	}
	var renames Renames
	var unresolved []string
	for _, u := range users {
		if _, ok := names[u.ID]; ok {
			continue
		}
		to, ok := RenameUsername(u.Username, u.ID, taken)
		if !ok {
			unresolved = append(unresolved, u.ID)
			continue
		}
		names[u.ID] = to
		held[strings.ToLower(to)] = true
		renames = append(renames, Rename{ID: u.ID, From: u.Username, To: to})
	}
	return names, renames, unresolved
}
