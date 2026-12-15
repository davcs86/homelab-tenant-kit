package ldap

import (
	"context"
	"errors"
	"slices"
	"time"

	goldap "github.com/go-ldap/ldap/v3"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
)

// The platform's names (homelab-platform scripts/sso_sync.py): the attribute holding a person's OIDC subject, which
// the deploy's reconcile writes, and the group of people who may sign in with single sign-on.
const (
	SubAttribute = "sso-sub"
	PeopleGroup  = "sso_people"
)

// Directory answers, through the tenant's read-only account, what the platform's directory holds for a person the
// kit already knows: tenantkit.yaml's directory: {ldap: true} (spec 2026-12-09 §6.8, decision 20). It shares the
// sign-in source's settings, transport rule, timeouts and bound on concurrent use.
type Directory struct {
	src   *Source
	roles acl.RoleSet
}

// RoleSet is the role set the directory's answers map groups to: with it, role refresh and the import's pre-flight apply
// roles.yaml's grant_only and exclusive (spec 2026-12-09 §6.9).
func (d *Directory) RoleSet() acl.RoleSet { return d.roles }

// NewDirectory checks s as New does and returns the directory of the tenant named tenant; roles maps the groups
// <tenant>-<role> of an answer to the tenant's roles.
func NewDirectory(s Settings, tenant string, roles acl.RoleSet) (*Directory, error) {
	src, err := New(s, tenant)
	if err != nil {
		return nil, err
	}
	return &Directory{src: src, roles: roles}, nil
}

// Person is a user's directory identity as the kit recorded it: the identity's issuer and subject, the entryUUID it was
// last resolved to, and the LLDAP user id recorded at sign-in or resolution. UserID is the kit's user, never sent.
type Person struct {
	UserID, Issuer, Subject, EntryUUID, DirectoryUserID string
}

// Answer is what the directory holds for a person. Found is false when no entry is theirs, which is an answer, not a
// failure. EntryUUID and UID are the entry's, for the caller to store; InPeople and InTenant say whether the entry is in
// sso_people and in the group named after the tenant; Roles are the tenant's roles its groups <tenant>-<role> grant,
// sorted, whatever the two flags say.
type Answer struct {
	Found              bool
	EntryUUID, UID     string
	InPeople, InTenant bool
	Roles              []string
}

// errNotDirectory refuses to resolve an identity that has no directory entry.
var errNotDirectory = errors.New("ldap: only a single sign-on or ldap identity is resolved in the directory")

// Resolve finds p's entry (decision 20): by the stored entryUUID (for an ldap identity, its subject when none is
// stored); when that finds nothing, by sso-sub equal to the subject for a single sign-on identity; then by uid equal to
// the recorded LLDAP user id. Never by the app's username. An entry found under a new entryUUID, as after people were
// recreated in a rebuilt directory, is answered with it. Several entries answering one question, a directory that
// cannot answer and a caller gone are each an *UnavailableError, which decides nothing; no error holds a DN, a subject
// or a uid in its Reason or Class.
func (d *Directory) Resolve(ctx context.Context, p Person) (Answer, error) {
	if p.Issuer == "" || p.Issuer == identity.LocalIssuer || p.Subject == "" {
		return Answer{}, errNotDirectory
	}
	var filters []string
	uuid := p.EntryUUID
	if uuid == "" && p.Issuer == Issuer {
		uuid = p.Subject
	}
	if uuid != "" {
		filters = append(filters, "(entryUUID="+goldap.EscapeFilter(uuid)+")")
	}
	if p.Issuer != Issuer {
		filters = append(filters, "("+SubAttribute+"="+goldap.EscapeFilter(p.Subject)+")")
	}
	if p.DirectoryUserID != "" {
		filters = append(filters, personFilter(p.DirectoryUserID))
	}
	var out Answer
	err := d.session(ctx, func(conn *goldap.Conn) error {
		for _, f := range filters {
			switch e, err := d.lookup(ctx, conn, f); {
			case err != nil:
				return err
			case e != nil:
				out, err = d.answer(e)
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Answer{}, err
	}
	return out, nil
}

// Probe is decision 20's sanity probe: the tenant's group exists and has a member, and the bind account reads its own
// entry. An error, an *UnavailableError, means no absence found in the same pass may count.
func (d *Directory) Probe(ctx context.Context) error {
	return d.session(ctx, func(conn *goldap.Conn) error {
		self, err := d.base(conn, d.src.bindDN, "entryUUID")
		switch {
		case ctx.Err() != nil:
			return failed(ctx, "probe_bind_entry", false, err)
		case err != nil && !goldap.IsErrorWithCode(err, goldap.LDAPResultNoSuchObject):
			return failed(ctx, "probe_bind_entry", false, err)
		case err != nil || len(self.Entries) != 1:
			return &UnavailableError{Reason: "probe_bind_entry", Err: errors.New("the bind account does not read its own entry")}
		}
		group, err := d.base(conn, "cn="+goldap.EscapeDN(d.src.tenant)+","+d.src.groupsBase, "member", "uniqueMember")
		switch {
		case ctx.Err() != nil:
			return failed(ctx, "probe_tenant_group", false, err)
		case err != nil && !goldap.IsErrorWithCode(err, goldap.LDAPResultNoSuchObject):
			return failed(ctx, "probe_tenant_group", false, err)
		case err != nil || len(group.Entries) != 1:
			return &UnavailableError{Reason: "probe_tenant_group", Err: errors.New("the tenant's group does not exist")}
		}
		g := group.Entries[0]
		if len(g.GetEqualFoldAttributeValues("member"))+len(g.GetEqualFoldAttributeValues("uniqueMember")) == 0 {
			return &UnavailableError{Reason: "probe_tenant_group", Err: errors.New("the tenant's group has no member")}
		}
		return nil
	})
}

// session runs work on a connection bound as the service account, holding one of the source's slots.
func (d *Directory) session(ctx context.Context, work func(*goldap.Conn) error) error {
	release, err := d.src.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	conn, done, err := d.src.dial(ctx)
	if err != nil {
		return err
	}
	defer done()
	conn.SetTimeout(d.src.bindTimeout)
	if err := conn.Bind(d.src.bindDN, d.src.bindPassword); err != nil {
		return failed(ctx, "service_bind", false, err)
	}
	conn.SetTimeout(d.src.searchTimeout)
	if err := work(conn); err != nil {
		return err
	}
	// A caller gone during the work gets no answer, whatever the directory said.
	if ctx.Err() != nil {
		return failed(ctx, "search", false, nil)
	}
	return nil
}

// base reads the entry dn itself.
func (d *Directory) base(conn *goldap.Conn, dn string, attrs ...string) (*goldap.SearchResult, error) {
	return conn.Search(goldap.NewSearchRequest(dn, goldap.ScopeBaseObject, goldap.NeverDerefAliases, 1,
		d.searchSeconds(), false, "(objectClass=*)", attrs, nil))
}

func (d *Directory) searchSeconds() int { return max(1, int(d.src.searchTimeout/time.Second)) }

// lookup returns the one person directly under ou=people that filter matches, nil when none is, or an
// *UnavailableError when several are. The service account's entry is no person.
func (d *Directory) lookup(ctx context.Context, conn *goldap.Conn, filter string) (*goldap.Entry, error) {
	res, err := conn.Search(goldap.NewSearchRequest(d.src.peopleBase, goldap.ScopeSingleLevel, goldap.NeverDerefAliases,
		2, d.searchSeconds(), false, filter, []string{"uid", "entryUUID", "memberOf"}, nil))
	switch {
	case ctx.Err() != nil:
		return nil, failed(ctx, "search", false, err)
	case goldap.IsErrorWithCode(err, goldap.LDAPResultSizeLimitExceeded):
		return nil, &UnavailableError{Reason: "ambiguous", Err: errors.New("several entries answer one question")}
	case err != nil:
		return nil, failed(ctx, "search", false, err)
	}
	var people []*goldap.Entry
	for _, e := range res.Entries {
		dn, err := goldap.ParseDN(e.DN)
		if err != nil || len(dn.RDNs) != len(d.src.people.RDNs)+1 || !d.src.people.AncestorOfFold(dn) ||
			dn.EqualFold(d.src.service) || d.src.isService(ctx, conn, e) {
			continue
		}
		people = append(people, e)
	}
	switch len(people) {
	case 0:
		return nil, nil
	case 1:
		return people[0], nil
	}
	return nil, &UnavailableError{Reason: "ambiguous", Err: errors.New("several entries answer one question")}
}

// answer reads e: one entryUUID, its uid and its groups.
func (d *Directory) answer(e *goldap.Entry) (Answer, error) {
	uuids := e.GetEqualFoldAttributeValues("entryUUID")
	if len(uuids) != 1 || uuids[0] == "" {
		return Answer{}, &UnavailableError{Reason: "entry", Err: errors.New("the person's entry has no single entryUUID")}
	}
	groups := d.src.groupCNs(e.GetEqualFoldAttributeValues("memberOf"))
	return Answer{Found: true, EntryUUID: uuids[0], UID: e.GetEqualFoldAttributeValue("uid"),
		InPeople: slices.Contains(groups, PeopleGroup), InTenant: slices.Contains(groups, d.src.tenant),
		Roles: d.roles.GroupRoles(d.src.tenant+"-", groups)}, nil
}
