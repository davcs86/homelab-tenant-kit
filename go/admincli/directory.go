package admincli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/useradmin"
)

// errLocalUser is enableDirectoryUser's answer for a user with no directory identity, whom enable enables as before.
var errLocalUser = errors.New("admin: a local user")

// enableDirectoryUser enables id, a directory user, only once the directory gives them a role (spec 2026-12-09 §6.8,
// OQ-19); it needs the directory, and a refusal is audited.
func enableDirectoryUser(ctx context.Context, env Env, id string) error {
	u, err := identity.Lookup(ctx, env.DB, id)
	if err != nil {
		return err
	}
	if u.Source == identity.LocalIssuer {
		return errLocalUser
	}
	admin := ops(env)
	if err := env.needsDirectory("enable"); err != nil {
		admin.Audit(ctx, useradmin.HostOperator, "SetUserDisabled", id, useradmin.ErrDenied)
		return err
	}
	enabled := false
	err = env.Directory.Reenable(ctx, id, func(ctx context.Context) error {
		enabled = true
		return admin.SetDisabled(ctx, useradmin.HostOperator, id, false)
	})
	switch {
	case err == nil:
		return nil
	case enabled:
		// SetDisabled audited its own outcome; the directory's answer is applied at the next check.
		return directoryError(err)
	case errors.Is(err, identity.ErrNoRole):
		admin.Audit(ctx, useradmin.HostOperator, "SetUserDisabled", id, err)
		return fmt.Errorf("admin: the directory gives %s no role here; they stay disabled: %w", u.Username, identity.ErrNoRole)
	}
	admin.Audit(ctx, useradmin.HostOperator, "SetUserDisabled", id, err)
	return directoryError(err)
}

// unlink removes a user's identity from an issuer (useradmin.Unlink).
func unlink(ctx context.Context, env Env, args []string) error {
	var issuer string
	pos, err := parse(env, args, 1, func(fs *flag.FlagSet) {
		fs.StringVar(&issuer, "issuer", "", "the issuer whose identity to remove")
	})
	if err != nil {
		return err
	}
	if issuer == "" {
		issuer = env.Issuer
	}
	if issuer == "" {
		return errUsage
	}
	id, err := userID(ctx, env, "UnlinkIdentity", pos[0])
	if err != nil {
		return err
	}
	if err := ops(env).Unlink(ctx, useradmin.HostOperator, id, issuer); err != nil {
		return err
	}
	fmt.Fprintf(env.Stdout, "unlinked %s; their sessions are ended\n", pos[0])
	return nil
}

// relink replaces a user's identity from an issuer with a new subject (useradmin.Relink); the subject is not printed.
func relink(ctx context.Context, env Env, args []string) error {
	var issuer, subject string
	pos, err := parse(env, args, 1, func(fs *flag.FlagSet) {
		fs.StringVar(&issuer, "issuer", "", "the issuer whose identity to replace")
		fs.StringVar(&subject, "subject", "", "the person's new subject at the issuer")
	})
	if err != nil {
		return err
	}
	if issuer == "" || subject == "" {
		return errUsage
	}
	id, err := userID(ctx, env, "RelinkIdentity", pos[0])
	if err != nil {
		return err
	}
	if err := ops(env).Relink(ctx, useradmin.HostOperator, id, issuer, subject); err != nil {
		return err
	}
	fmt.Fprintf(env.Stdout, "relinked %s; their roles are kept, and the directory resolves them afresh\n", pos[0])
	return nil
}

// recheck is the rollback re-check (spec 2026-12-09 §6.8): it fails when the directory does not answer.
func recheck(ctx context.Context, env Env, args []string) error {
	if err := env.needsDirectory("recheck"); err != nil {
		return err
	}
	if _, err := parse(env, args, 0, nil); err != nil {
		return err
	}
	res, err := env.Directory.Recheck(ctx)
	fmt.Fprintf(env.Stdout, "rechecked %d, changed %d, undecided %d\n", res.Checked, res.Changed, res.Undecided)
	if err != nil {
		return directoryError(err)
	}
	return nil
}

// heldPass lists or applies a held pass (decision 20).
func heldPass(ctx context.Context, env Env, args []string) error {
	if err := env.needsDirectory("held-pass"); err != nil {
		return err
	}
	if len(args) == 0 {
		return errUsage
	}
	switch args[0] {
	case "list":
		var ids bool
		if _, err := parse(env, args[1:], 0, func(fs *flag.FlagSet) { fs.BoolVar(&ids, "ids", false, "list the user ids") }); err != nil {
			return err
		}
		held, err := env.Directory.Held(ctx)
		if err != nil {
			return err
		}
		fmt.Fprintf(env.Stdout, "held people: %d\n", len(held))
		if ids {
			for _, id := range held {
				fmt.Fprintln(env.Stdout, id)
			}
		}
		return nil
	case "apply":
		if _, err := parse(env, args[1:], 0, nil); err != nil {
			return err
		}
		res, err := env.Directory.ApplyHeld(ctx)
		fmt.Fprintf(env.Stdout, "applied %d, changed %d, undecided %d\n", res.Checked, res.Changed, res.Undecided)
		if err != nil {
			return directoryError(err)
		}
		return nil
	}
	return errUsage
}

// pendingCleanup is the owner's command over the pending role-loss cleanups (decision 26).
func pendingCleanup(ctx context.Context, env Env, args []string) error {
	if err := env.needsDirectory("pending-cleanup"); err != nil {
		return err
	}
	if len(args) == 0 {
		return errUsage
	}
	runner, admin := env.Cleanup, ops(env)
	switch args[0] {
	case "list":
		var ids bool
		if _, err := parse(env, args[1:], 0, func(fs *flag.FlagSet) { fs.BoolVar(&ids, "ids", false, "one line each") }); err != nil {
			return err
		}
		list, err := runner.List(ctx)
		if err != nil {
			return err
		}
		held := 0
		for _, p := range list {
			if p.Held {
				held++
			}
		}
		fmt.Fprintf(env.Stdout, "pending cleanups: %d (held %d)\n", len(list), held)
		if !ids || len(list) == 0 {
			return nil
		}
		tw := tabwriter.NewWriter(env.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "USER ID\tLOST\tDUE\tFAILURES\tHELD")
		for _, p := range list {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%t\n", p.UserID, strings.Join(p.Lost, ","), p.DueAt.UTC().Format("2006-01-02T15:04:05Z"),
				p.Failures, p.Held)
		}
		return tw.Flush()
	case "apply", "cancel":
		verb := args[0]
		action := map[string]string{"apply": "ApplyCleanup", "cancel": "CancelCleanup"}[verb]
		username, all, err := oneOrAll(env, args[1:])
		if err != nil {
			return err
		}
		do := func(id string) (string, error) {
			if verb == "cancel" {
				err := runner.Cancel(ctx, id)
				admin.Audit(ctx, useradmin.HostOperator, action, id, err)
				return "cancelled", err
			}
			out, err := runner.Apply(ctx, id)
			admin.Audit(ctx, useradmin.HostOperator, action, id, err)
			return string(out), err
		}
		if !all {
			id, err := userID(ctx, env, action, username)
			if err != nil {
				return err
			}
			out, err := do(id)
			if err != nil {
				return directoryError(err)
			}
			fmt.Fprintf(env.Stdout, "the cleanup of %s: %s\n", username, out)
			return nil
		}
		list, err := runner.List(ctx)
		if err != nil {
			return err
		}
		counts := map[string]int{}
		failed := 0
		for _, p := range list {
			out, err := do(p.UserID)
			if err != nil {
				failed++
				continue
			}
			counts[out]++
		}
		fmt.Fprintf(env.Stdout, "ran %d, cancelled %d, not done %d\n", counts["ran"], counts["cancelled"], failed)
		if failed > 0 {
			return fmt.Errorf("admin: %d pending cleanups were not done: the directory did not answer, the hook failed, or the record changed; they stay pending", failed)
		}
		return nil
	case "suspend", "resume":
		if _, err := parse(env, args[1:], 0, nil); err != nil {
			return err
		}
		var err error
		if args[0] == "suspend" {
			err = runner.Suspend(ctx)
		} else {
			err = runner.Resume(ctx)
		}
		admin.Audit(ctx, useradmin.HostOperator, map[string]string{"suspend": "SuspendCleanups", "resume": "ResumeCleanups"}[args[0]], "", err)
		if err != nil {
			return err
		}
		fmt.Fprintf(env.Stdout, "the cleanup runner is %sd\n", args[0])
		return nil
	}
	return errUsage
}

// oneOrAll takes a username or --all, exactly one.
func oneOrAll(env Env, args []string) (username string, all bool, err error) {
	n := 1
	if len(args) > 0 && strings.HasPrefix(args[0], "-") {
		n = 0
	}
	pos, err := parse(env, args, n, func(fs *flag.FlagSet) { fs.BoolVar(&all, "all", false, "every pending cleanup") })
	if err != nil {
		return "", false, err
	}
	if (n == 1) == all {
		return "", false, errUsage
	}
	if n == 1 {
		username = pos[0]
	}
	return username, all, nil
}
