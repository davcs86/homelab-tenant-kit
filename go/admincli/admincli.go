// Package admincli implements the `admin` verbs: local accounts, role assignments, grants and access tokens.
package admincli

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/directory"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/identity/ldap"
	"github.com/davcs86/homelab-tenant-kit/go/identity/local"
	"github.com/davcs86/homelab-tenant-kit/go/identity/sessionsvc"
	"github.com/davcs86/homelab-tenant-kit/go/store"
	"github.com/davcs86/homelab-tenant-kit/go/useradmin"
)

const usage = `usage: admin <verb>
  create <username> --role <role>        password on stdin
  list
  roles                                  each role and its permissions, from roles.yaml
  disable <username>
  enable <username>
  reset-password <username>              password on stdin
  assign <username> <role>
  revoke <username> <role>
  grant <username> <resource-type> <resource-id> <role>
  ungrant <username> <resource-type> <resource-id> <role>
  token create <username> --name <name> --scope <scope> [--scope <scope> ...] --ttl <duration>
  create-external <username> --issuer <issuer> --subject <subject>   roles from the issuer's groups
  link <username> --issuer <issuer> --subject <subject>              roles from then on from the issuer's groups
      the issuer is the provider's URL as the service is configured with it, or ldap for the directory, whose
      subject is the person's entryUUID
      link keeps the user's local password, sessions and access tokens, but drops their assigned roles:
      a local sign-in, a session or an access token of a linked user then holds no role at all
  unlink <username> [--issuer <issuer>]                   removes the identity and ends the user's sessions
      the issuer defaults to the service's single sign-on issuer (with tenantkit.yaml's directory); removing the
      user's last identity from a directory or a provider also runs the role-loss hook and clears their roles
      refused when tenantkit.yaml sets admin_cli.unlink false: the tenant unlinks people its own way
  relink <username> --issuer <issuer> --subject <subject> replaces the identity from the issuer, keeping the roles
With tenantkit.yaml's directory, in the running API container (docker compose exec <tenant>-api):
  enable <username>                      a directory user is resolved first and must hold a role
  recheck                                every directory user past the 24-hour bound, checked and applied, no cap
  held-pass list [--ids]                 the people a held pass kept (--ids: their user ids)
  held-pass apply                        re-checks each and applies only the losses still confirmed
  pending-cleanup list [--ids]           the role-loss cleanups not yet run (--ids: one line each)
  pending-cleanup apply <username>|--all runs a cleanup now, after a fresh check
  pending-cleanup cancel <username>|--all
  pending-cleanup suspend|resume         stops or restarts the cleanup runner, across restarts`

// Env is what the verbs act on. Passwords are read from Stdin only; nothing secret is written
// except a new access token, once, to Stdout. Each change writes one audit line to Stderr.
type Env struct {
	DB     *store.DB
	Roles  acl.RoleSet
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	// Sources are the identity sources compiled in and AuthMode is AUTH_MODE; unset, password sign-in is assumed on.
	Sources  []string
	AuthMode string
	// RoleLoss is the tenant's role-loss hook, which disable and the last unlink run inside their transaction, and a
	// pending cleanup's apply runs (spec 2026-12-09 decision 26).
	RoleLoss directory.Hook
	// PreChange is the tenant's pre-change hook, which disable, assign, revoke, grant, ungrant and the last unlink run
	// first inside their transaction (spec 2026-12-09 §6.9, G19).
	PreChange acl.PreChangeHook
	// UsesDirectory is tenantkit.yaml's directory; Tenant is the tenant's name, which a refusal of a verb needing the
	// directory names. Directory and Cleanup are the directory's refresher and cleanup runner, nil in a process without
	// the directory's settings (a network-less admin service, spec 2026-12-09 §6.8): there those verbs are refused.
	UsesDirectory bool
	Tenant        string
	Directory     *directory.Refresher
	Cleanup       *directory.Runner
	// Issuer is the identity unlink removes when --issuer is not given; empty, --issuer is needed.
	Issuer string
	// UnlinkOff is tenantkit.yaml's admin_cli.unlink false: unlink refuses, naming Tenant, which unlinks people through
	// its own path (spec 2026-12-09 §8.3).
	UnlinkOff bool
}

// needsDirectory refuses verb unless the directory's refresher and runner are here.
func (e Env) needsDirectory(verb string) error {
	switch {
	case !e.UsesDirectory:
		return fmt.Errorf("admin: %s needs tenantkit.yaml's directory, which this tenant does not use", verb)
	case e.Directory == nil || e.Cleanup == nil:
		return fmt.Errorf("admin: needs the directory: run it in the running API container: docker compose exec %s-api /%s-api admin %s",
			e.Tenant, e.Tenant, verb)
	}
	return nil
}

// directoryError is the CLI's answer to an error of the directory's: a directory that did not answer is named by its
// reason only, never by what its error holds.
func directoryError(err error) error {
	var down *ldap.UnavailableError
	if errors.As(err, &down) {
		return fmt.Errorf("admin: the directory did not answer (%s): %w", down.Reason, identity.ErrUnavailable)
	}
	return err
}

// errNoLocalSignIn refuses a local password where nobody signs in with one.
var errNoLocalSignIn = errors.New("admin: password sign-in is off here (no local identity source, or AUTH_MODE is " +
	"oidc): people sign in through the directory or the provider; use create-external or link")

// localSignIn reports whether anyone can sign in with a password.
func (e Env) localSignIn() bool {
	return (e.Sources == nil || slices.Contains(e.Sources, "local")) && e.AuthMode != sessionsvc.AuthModeOIDC
}

var errUsage = errors.New("admin: invalid arguments; see usage")

// userID resolves username for action; a refusal is audited by its outcome, never with the name given.
func userID(ctx context.Context, env Env, action, username string) (string, error) {
	id, err := identity.UserID(ctx, env.DB, username)
	if err != nil {
		ops(env).Audit(ctx, useradmin.HostOperator, action, "", err)
	}
	return id, err
}

// ops returns the shared operations; their audit lines go to Stderr, so Stdout stays as it was.
func ops(env Env) *useradmin.Admin {
	w := env.Stderr
	if w == nil {
		w = io.Discard
	}
	var opts []useradmin.Option
	if !env.localSignIn() {
		opts = append(opts, useradmin.WithoutLocalSignIn())
	}
	if env.RoleLoss != nil {
		opts = append(opts, useradmin.WithRoleLossHook(env.RoleLoss))
	}
	if env.PreChange != nil {
		opts = append(opts, useradmin.WithPreChangeHook(env.PreChange))
	}
	return useradmin.New(env.DB, env.Roles, slog.New(slog.NewJSONHandler(w, nil)), opts...)
}

// Run runs the verb in args, which excludes the word "admin".
func Run(ctx context.Context, env Env, args []string) error {
	err := run(ctx, env, args)
	if errors.Is(err, errUsage) {
		fmt.Fprintln(env.Stderr, usage)
	}
	return err
}

func run(ctx context.Context, env Env, args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	verb, rest := args[0], args[1:]
	if (verb == "create" || verb == "reset-password") && !env.localSignIn() {
		return errNoLocalSignIn
	}
	switch verb {
	case "create":
		return create(ctx, env, rest)
	case "list":
		if _, err := parse(env, rest, 0, nil); err != nil {
			return err
		}
		return list(ctx, env)
	case "roles":
		if _, err := parse(env, rest, 0, nil); err != nil {
			return err
		}
		fmt.Fprintln(env.Stdout, "ROLE PERMISSIONS")
		roles := env.Roles.Roles()
		for _, name := range slices.Sorted(maps.Keys(roles)) {
			fmt.Fprintf(env.Stdout, "%s %s\n", name, strings.Join(roles[name], ","))
		}
		return nil
	case "disable", "enable":
		pos, err := parse(env, rest, 1, nil)
		if err != nil {
			return err
		}
		id, err := userID(ctx, env, "SetUserDisabled", pos[0])
		if err != nil {
			return err
		}
		if verb == "enable" && env.UsesDirectory {
			if err := enableDirectoryUser(ctx, env, id); !errors.Is(err, errLocalUser) {
				if err != nil {
					return err
				}
				fmt.Fprintf(env.Stdout, "enabled %s; their roles are the directory's\n", pos[0])
				return nil
			}
		}
		if err := ops(env).SetDisabled(ctx, useradmin.HostOperator, id, verb == "disable"); err != nil {
			return err
		}
		fmt.Fprintf(env.Stdout, "%sd %s\n", verb, pos[0])
		return nil
	case "reset-password":
		pos, err := parse(env, rest, 1, nil)
		if err != nil {
			return err
		}
		pw, err := readPassword(env.Stdin)
		if err != nil {
			return err
		}
		id, err := userID(ctx, env, "ResetPassword", pos[0])
		if err != nil {
			return err
		}
		if err := ops(env).ResetPassword(ctx, useradmin.HostOperator, id, pw); err != nil {
			return err
		}
		fmt.Fprintf(env.Stdout, "password reset for %s; their sessions are revoked\n", pos[0])
		return nil
	case "assign", "revoke":
		pos, err := parse(env, rest, 2, nil)
		if err != nil {
			return err
		}
		action := map[string]string{"assign": "AssignRole", "revoke": "RevokeRole"}[verb]
		id, err := userID(ctx, env, action, pos[0])
		if err != nil {
			return err
		}
		if verb == "assign" {
			err = ops(env).AssignRole(ctx, useradmin.HostOperator, id, pos[1])
		} else {
			err = ops(env).RevokeRole(ctx, useradmin.HostOperator, id, pos[1])
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(env.Stdout, "%s %s: %s\n", verb, pos[0], pos[1])
		return nil
	case "grant", "ungrant":
		pos, err := parse(env, rest, 4, nil)
		if err != nil {
			return err
		}
		action := map[string]string{"grant": "Grant", "ungrant": "Ungrant"}[verb]
		id, err := userID(ctx, env, action, pos[0])
		if err != nil {
			return err
		}
		if verb == "grant" {
			err = ops(env).Grant(ctx, useradmin.HostOperator, id, pos[1], pos[2], pos[3])
			// A target acl.GrantTx refuses answers exactly as an unknown username (spec 2026-12-09 §6.9).
			if errors.Is(err, acl.ErrNoTarget) {
				err = identity.ErrNoUser
			}
		} else {
			err = ops(env).Ungrant(ctx, useradmin.HostOperator, id, pos[1], pos[2], pos[3])
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(env.Stdout, "%s %s: %s on %s %s\n", verb, pos[0], pos[3], pos[1], pos[2])
		return nil
	case "create-external", "link":
		return external(ctx, env, verb, rest)
	case "unlink":
		if env.UnlinkOff {
			tenant := cmp.Or(env.Tenant, "this tenant")
			return fmt.Errorf("admin: unlink is off for %s (tenantkit.yaml admin_cli.unlink: false): unlink people through "+
				"%s's own admin path, which also removes what %s keeps for them", tenant, tenant, tenant)
		}
		return unlink(ctx, env, rest)
	case "relink":
		return relink(ctx, env, rest)
	case "recheck":
		return recheck(ctx, env, rest)
	case "held-pass":
		return heldPass(ctx, env, rest)
	case "pending-cleanup":
		return pendingCleanup(ctx, env, rest)
	case "token":
		if len(rest) == 0 || rest[0] != "create" {
			return errUsage
		}
		return tokenCreate(ctx, env, rest[1:])
	default:
		return errUsage
	}
}

// parse takes n positional arguments, then flags; anything else is a usage error.
func parse(env Env, args []string, n int, flags func(*flag.FlagSet)) ([]string, error) {
	if len(args) < n {
		return nil, errUsage
	}
	pos := args[:n]
	for _, p := range pos {
		if p == "" || strings.HasPrefix(p, "-") {
			return nil, errUsage
		}
	}
	fs := flag.NewFlagSet("admin", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	fs.Usage = func() {}
	if flags != nil {
		flags(fs)
	}
	if err := fs.Parse(args[n:]); err != nil || fs.NArg() != 0 {
		return nil, errUsage
	}
	return pos, nil
}

func create(ctx context.Context, env Env, args []string) error {
	var role string
	pos, err := parse(env, args, 1, func(fs *flag.FlagSet) { fs.StringVar(&role, "role", "", "role to assign") })
	if err != nil {
		return err
	}
	if role == "" {
		return errUsage
	}
	pw, err := readPassword(env.Stdin)
	if err != nil {
		return err
	}
	if _, err := ops(env).CreateUser(ctx, useradmin.HostOperator, pos[0], pw, role); err != nil {
		return err
	}
	fmt.Fprintf(env.Stdout, "created %s with role %s\n", pos[0], role)
	return nil
}

// external creates a user with only an external identity, or links one to an existing user.
func external(ctx context.Context, env Env, verb string, args []string) error {
	var issuer, subject string
	pos, err := parse(env, args, 1, func(fs *flag.FlagSet) {
		fs.StringVar(&issuer, "issuer", "", "the provider's URL as the service is configured with it, or ldap")
		fs.StringVar(&subject, "subject", "", "the person's subject at the issuer; for ldap, their entryUUID")
	})
	if err != nil {
		return err
	}
	if issuer == "" || subject == "" {
		return errUsage
	}
	if verb == "create-external" {
		if _, err := ops(env).CreateExternalUser(ctx, useradmin.HostOperator, pos[0], issuer, subject); err != nil {
			return err
		}
		fmt.Fprintf(env.Stdout, "created %s; roles come from the issuer's groups\n", pos[0])
		return nil
	}
	id, err := userID(ctx, env, "LinkIdentity", pos[0])
	if err != nil {
		return err
	}
	if err := ops(env).LinkIdentity(ctx, useradmin.HostOperator, id, issuer, subject); err != nil {
		return err
	}
	fmt.Fprintf(env.Stdout, "linked %s; roles come from the issuer's groups; a local sign-in now holds no role\n", pos[0])
	return nil
}

// readPassword returns the first line of r, without its line ending.
func readPassword(r io.Reader) (string, error) {
	if r == nil {
		return "", errors.New("admin: the password is read from stdin")
	}
	line, err := bufio.NewReader(io.LimitReader(r, local.MaxPasswordLen+2)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", errors.New("admin: reading the password from stdin failed")
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if line == "" {
		return "", errors.New("admin: no password on stdin")
	}
	return line, nil
}

func list(ctx context.Context, env Env) error {
	users, err := ops(env).List(ctx)
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(env.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "USERNAME\tSTATUS\tSOURCE\tROLES")
	for _, u := range users {
		status, source, roles := "enabled", "local", "-"
		if u.Disabled {
			status = "disabled"
		}
		if u.Source != identity.LocalIssuer {
			source = "directory"
		}
		// A directory user's roles are those their groups gave at their last sign-in through the issuer.
		if len(u.Roles) > 0 {
			roles = strings.Join(u.Roles, ",")
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", u.Username, status, source, roles)
	}
	return tw.Flush()
}

type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

func tokenCreate(ctx context.Context, env Env, args []string) error {
	var name string
	var scopes stringList
	var ttl time.Duration
	pos, err := parse(env, args, 1, func(fs *flag.FlagSet) {
		fs.StringVar(&name, "name", "", "token name")
		fs.Var(&scopes, "scope", "scope from roles.yaml; repeatable")
		fs.DurationVar(&ttl, "ttl", 0, "lifetime, for example 720h")
	})
	if err != nil {
		return err
	}
	if name == "" || len(scopes) == 0 || ttl <= 0 {
		return errUsage
	}
	admin := ops(env)
	if err := admin.CheckScopes(scopes); err != nil {
		admin.Audit(ctx, useradmin.HostOperator, "CreateToken", "", err)
		return err
	}
	id, err := userID(ctx, env, "CreateToken", pos[0])
	if err != nil {
		return err
	}
	tok, _, err := admin.CreateToken(ctx, useradmin.HostOperator, id, name, scopes, ttl)
	if err != nil {
		return err
	}
	fmt.Fprintln(env.Stdout, tok)
	return nil
}
