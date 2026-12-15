package importer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/identity/ldap"
)

// Directory is what the pre-flight asks the platform's directory: *ldap.Directory.
type Directory interface {
	Resolve(ctx context.Context, p ldap.Person) (ldap.Answer, error)
	Probe(ctx context.Context) error
}

// DirectoryPreFlight is the import's directory pre-flight (spec 2026-12-09 §6.3, §7.2 :571-580, decision 20): every
// enabled imported user with an external identity resolves in the directory, by sso-sub for single sign-on and by
// entryUUID for ldap, to one entry that is in sso_people and the tenant's group and grants the role the source implied.
// Disabled users are skipped: they are resolved again before re-enabling. With tx, each resolution is recorded as a
// refresh records it (the identity's entry_uuid and directory_user_id, and the user's checked_at), so the first role
// refresh starts from the entries the import confirmed; without tx (migrate --import-check --directory) nothing is
// written. A sanity probe comes first.
//
// A probe that fails, a directory that cannot answer and an ambiguous answer decide nothing: the refusal is
// directory_unavailable, retried at the next start. Anyone unresolved, out of a group or without the implied role
// refuses with directory_mismatch, as does anyone whose roles conflict (roles.yaml's exclusive, or, with tx, a role that
// can never hold grants while holding an imported one; §6.9), when dir says its role set (*ldap.Directory's RoleSet).
// Either refusal carries counts only; the problems name user ids, for the terminal.
func DirectoryPreFlight(ctx context.Context, tx *sql.Tx, dir Directory, users []ImportedUser) ([]Problem, error) {
	unavailable := func(counts Counts) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return &Refusal{Code: CodeDirectoryUnavailable, Counts: counts}
	}
	var checked []ImportedUser
	for _, u := range users {
		if !u.Disabled && len(u.External) > 0 {
			checked = append(checked, u)
		}
	}
	counts := Counts{"directory_users": int64(len(checked))}
	if err := dir.Probe(ctx); err != nil {
		return nil, unavailable(counts)
	}
	type found struct {
		answer ldap.Answer
		ext    ExternalIdentity
	}
	var rules acl.RoleSet
	if r, ok := dir.(interface{ RoleSet() acl.RoleSet }); ok {
		rules = r.RoleSet()
	}
	var problems []Problem
	resolved := map[string]found{}
	for _, u := range checked {
		// As a refresh asks (decision 20): an entry found is the answer; identities resolving to different entries
		// resolve no one.
		var entry *found
		problem := ""
		for _, e := range u.External {
			a, err := dir.Resolve(ctx, ldap.Person{UserID: u.ID, Issuer: e.Issuer, Subject: e.Subject})
			switch {
			case err != nil:
				return nil, unavailable(counts)
			case !a.Found:
			case entry == nil:
				entry = &found{a, e}
			case entry.answer.EntryUUID != a.EntryUUID:
				problem = "directory_unresolved"
			}
		}
		switch {
		case problem != "":
		case entry == nil:
			problem = "directory_unresolved"
		case !entry.answer.InPeople || !entry.answer.InTenant:
			problem = "directory_groups"
		case u.Role != "" && !slices.Contains(entry.answer.Roles, u.Role):
			problem = "directory_role"
		default:
			conflict, err := conflicted(ctx, tx, rules, u.ID, entry.answer.Roles)
			if err != nil {
				return nil, err
			}
			if conflict {
				problem = "directory_conflict"
			}
		}
		if problem != "" {
			problems = append(problems, Problem{Code: problem, ID: u.ID})
			continue
		}
		resolved[u.ID] = *entry
	}
	if len(problems) > 0 {
		counts["directory_mismatched"] = int64(len(problems))
		return problems, &Refusal{Code: CodeDirectoryMismatch, Counts: counts}
	}
	if tx == nil {
		return nil, nil
	}
	now := time.Now().Unix()
	for _, u := range checked {
		f := resolved[u.ID]
		if _, err := tx.ExecContext(ctx, `UPDATE identities SET entry_uuid = $1, directory_user_id = $2
			WHERE user_id = $3 AND issuer = $4 AND subject = $5`, f.answer.EntryUUID, identity.FoldUsername(f.answer.UID),
			u.ID, f.ext.Issuer, f.ext.Subject); err != nil {
			return nil, fmt.Errorf("importer: record the resolution: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET checked_at = $1 WHERE id = $2`, now, u.ID); err != nil {
			return nil, fmt.Errorf("importer: record the check: %w", err)
		}
	}
	return nil, nil
}

// conflicted reports whether roles, which the directory gives userID, conflict: with tx, as acl.RoleSet.Conflicted
// says, over the grants imported in it; without one (migrate --import-check), when they hold both of an exclusive pair.
func conflicted(ctx context.Context, tx *sql.Tx, rules acl.RoleSet, userID string, roles []string) (bool, error) {
	if tx == nil {
		return errors.Is(rules.CheckRoles(roles), acl.ErrRoleConflict), nil
	}
	return rules.Conflicted(ctx, tx, userID, roles)
}

// directoryStep runs the directory pre-flight over src's users: a source that lists no users cannot be checked.
func directoryStep(ctx context.Context, tx *sql.Tx, dir Directory, src Source, srcDB *sql.DB) ([]Problem, error) {
	us, ok := src.(UserSource)
	if !ok {
		return nil, &Refusal{Code: CodeCheckFailed}
	}
	users, err := us.Users(ctx, srcDB)
	if err != nil {
		return nil, refusal(err, CodeCheckFailed)
	}
	return DirectoryPreFlight(ctx, tx, dir, users)
}

// errNoDirectorySettings refuses migrate --import-check --directory without the directory's settings.
var errNoDirectorySettings = errors.New("config: migrate --import-check --directory needs the directory's settings (LDAP_URL and the rest)")

// PreFlightDirectory decides a command's directory pre-flight (spec 2026-12-09 §7.2) in a tenant with tenantkit.yaml's
// directory. required (serve, and migrate --import-check --directory) needs the directory's settings; otherwise (migrate
// --import), with none set (LDAP_URL unset, as in the rehearsal, which has no network), the pre-flight is skipped and
// nil is returned. With settings, open builds the directory; its error is returned.
func PreFlightDirectory(getenv func(string) string, required bool, open func() (Directory, error)) (Directory, error) {
	if getenv("LDAP_URL") == "" {
		if required {
			return nil, errNoDirectorySettings
		}
		return nil, nil
	}
	return open()
}
