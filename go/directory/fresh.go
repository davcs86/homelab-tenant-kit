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

// Fresh is the cleanup runner's fresh check (decision 26): the role set the directory confirms for userID now. It needs
// a passing sanity probe first, so an absence counts; then each directory identity is resolved. No entry, or one out of
// sso_people or the tenant's group, confirms no role; otherwise the entry's roles. A failing probe, a directory that
// cannot answer, an ambiguous answer and identities resolving to different entries are each an error that decides
// nothing.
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
	var found *ldap.Answer
	for _, p := range persons {
		a, err := d.Resolve(ctx, p)
		switch {
		case err != nil:
			return nil, err
		case !a.Found:
		case found == nil:
			found = &a
		case found.EntryUUID != a.EntryUUID:
			return nil, ErrIdentitiesDisagree
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return Roles(found), nil
}

// Roles is the role set an answer confirms (decision 20): none for no entry, or one out of sso_people or the tenant's
// group; otherwise the roles its groups grant.
func Roles(a *ldap.Answer) []string {
	if a == nil || !a.Found || !a.InPeople || !a.InTenant {
		return nil
	}
	return a.Roles
}
