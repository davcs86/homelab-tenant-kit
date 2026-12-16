package directory

import (
	"context"
	"errors"
	"fmt"

	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/identity/ldap"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

// Directory is what the kit asks the platform's directory: *ldap.Directory.
type Directory interface {
	Resolve(ctx context.Context, p ldap.Person) (ldap.Answer, error)
	Probe(ctx context.Context) error
}

var (
	// ErrNoDirectoryIdentity is a user with no single sign-on or ldap identity: the directory decides nothing for them.
	ErrNoDirectoryIdentity = errors.New("directory: the user has no directory identity")
	// ErrIdentitiesDisagree is a user whose identities resolve to different entries: nothing is decided.
	ErrIdentitiesDisagree = errors.New("directory: the user's identities resolve to different entries")
)

// Persons returns userID's directory identities as the kit recorded them, by issuer.
func Persons(ctx context.Context, db *store.DB, userID string) ([]ldap.Person, error) {
	rows, err := db.Reader().QueryContext(ctx, `SELECT issuer, subject, COALESCE(entry_uuid, ''), COALESCE(directory_user_id, '')
		FROM identities WHERE user_id = $1 AND issuer <> $2 ORDER BY issuer`, userID, identity.LocalIssuer)
	if err != nil {
		return nil, fmt.Errorf("directory: read identities: %w", err)
	}
	defer rows.Close()
	var out []ldap.Person
	for rows.Next() {
		p := ldap.Person{UserID: userID}
		if err := rows.Scan(&p.Issuer, &p.Subject, &p.EntryUUID, &p.DirectoryUserID); err != nil {
			return nil, fmt.Errorf("directory: read identities: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("directory: read identities: %w", err)
	}
	return out, nil
}

// ErrUnresolved is a person never resolved whom the directory does not find: nothing is decided (decision 20), and the
// last roles stand within the 24-hour bound.
var ErrUnresolved = errors.New("directory: the person was never resolved and the directory does not find them")

// answer is what the directory says of a user's identities: the entry one of them resolved to, and which.
type answer struct {
	found    bool
	entry    ldap.Answer
	identity ldap.Person
}

// ask resolves each of persons, the directory identities of one user (decision 20). An entry found is the answer, and
// two identities resolving to different entries decide nothing. When none is found, the absence counts only for a
// person once resolved (a stored entryUUID, or an ldap identity, whose subject is its entryUUID) and only when probe
// passes; otherwise it is ErrUnresolved, or probe's error.
func ask(ctx context.Context, d Directory, persons []ldap.Person, probe func(context.Context) error) (answer, error) {
	if len(persons) == 0 {
		return answer{}, ErrNoDirectoryIdentity
	}
	var out answer
	once := false
	for _, p := range persons {
		a, err := d.Resolve(ctx, p)
		switch {
		case err != nil:
			return answer{}, err
		case !a.Found:
		case !out.found:
			out = answer{found: true, entry: a, identity: p}
		case out.entry.EntryUUID != a.EntryUUID:
			return answer{}, ErrIdentitiesDisagree
		}
		once = once || p.EntryUUID != "" || p.Issuer == ldap.Issuer
	}
	if err := ctx.Err(); err != nil {
		return answer{}, err
	}
	if out.found {
		return out, nil
	}
	if !once {
		return answer{}, ErrUnresolved
	}
	if err := probe(ctx); err != nil {
		return answer{}, err
	}
	return out, nil
}

// Fresh is the cleanup runner's fresh check (decision 26): the role set the directory confirms for userID now. It needs
// a passing sanity probe first; then the user's identities are resolved as ask does. No entry for a person once
// resolved, or one out of sso_people or the tenant's group, confirms no role; otherwise the entry's roles, an exclusive
// conflict or admin held with a grant counting as holding neither role (acl.RoleSet.HeldRoles), so a conflict never
// blocks the cleanup. A failing
// probe, a directory that cannot answer, an ambiguous answer, identities resolving to different entries and a person
// never resolved and not found are each an error that decides nothing.
func Fresh(ctx context.Context, db *store.DB, d Directory, userID string) ([]string, error) {
	persons, err := Persons(ctx, db, userID)
	if err != nil {
		return nil, err
	}
	if len(persons) == 0 {
		return nil, ErrNoDirectoryIdentity
	}
	if err := d.Probe(ctx); err != nil {
		return nil, err
	}
	a, err := ask(ctx, d, persons, func(context.Context) error { return nil })
	if err != nil {
		return nil, err
	}
	return rules(d).HeldRoles(ctx, db.Reader(), userID, a.roles())
}

// roles is the role set an answer confirms (decision 20): none for no entry, or one out of sso_people or the tenant's
// group; otherwise the roles its groups grant.
func (a answer) roles() []string {
	if !a.found || !a.entry.InPeople || !a.entry.InTenant {
		return nil
	}
	return a.entry.Roles
}
