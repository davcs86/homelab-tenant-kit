// Command tenantkit generates a tenant repository from tenantkit.yaml and keeps its kit-owned files current.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/scaffold"
)

const usage = `usage: tenantkit <command>
  new [--config <file>] [--kit-path <dir>] [<dir>]   generate a repository (default: the current directory)
  add <part>                                         add a part to tenantkit.yaml and write its files
  check [--manifest]                                 kit-owned files match tenantkit.yaml; or validate platform-tenant.yml
  upgrade                                            move to this tenantkit's kit version and rewrite kit-owned files
  gen                                                regenerate gen/ from proto/ (TENANTKIT_CODEGEN=local: buf on PATH)
  manifest mem-limit <service>                       print services.<service>.mem_limit of platform-tenant.yml
  roles service-classes                              print the service_classes api/acl/roles.yaml declares, one a line
  cross-product count | get <index> | plan <batches> the release gate's configurations: how many, one, or their batches
  cross-product role-sets                            the indices whose UI tests run under every role set, one a line`

var errUsage = errors.New("tenantkit: invalid arguments; see usage")

// rolesFile is the tenant's role set, as the API embeds it.
const rolesFile = "api/acl/roles.yaml"

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout, os.Stderr); err != nil {
		if errors.Is(err, errUsage) {
			fmt.Fprintln(os.Stderr, usage)
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	fs := flag.NewFlagSet("tenantkit "+args[0], flag.ContinueOnError)
	fs.SetOutput(stderr)
	switch args[0] {
	case "new":
		config := fs.String("config", "", "tenantkit.yaml to generate from (default: <dir>/tenantkit.yaml)")
		kitPath := fs.String("kit-path", "", "local kit checkout (its go/ directory) to replace the kit module with")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() > 1 {
			return errUsage
		}
		dir := "."
		if fs.NArg() == 1 {
			dir = fs.Arg(0)
		}
		if *config == "" {
			*config = dir + "/" + scaffold.ConfigFile
		}
		b, err := os.ReadFile(*config)
		if err != nil {
			return err
		}
		if err := scaffold.New(ctx, dir, b, scaffold.NewOptions{KitPath: *kitPath}); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "generated %s\n", dir)
		return nil
	case "add":
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 1 {
			return errUsage
		}
		return inRoot(func(root string) error { return scaffold.Add(ctx, root, fs.Arg(0), stdout) })
	case "check":
		manifest := fs.Bool("manifest", false, "validate platform-tenant.yml against the edge platform's schema")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return errUsage
		}
		return inRoot(func(root string) error {
			if *manifest {
				if err := scaffold.CheckManifest(root); err != nil {
					return err
				}
				fmt.Fprintf(stdout, "%s passes the edge platform's schema\n", scaffold.ManifestFile)
				return nil
			}
			problems, err := scaffold.Check(root)
			if err != nil {
				return err
			}
			printNotices(stdout, root)
			if len(problems) > 0 {
				return fmt.Errorf("tenantkit check:\n  %s", strings.Join(problems, "\n  "))
			}
			fmt.Fprintln(stdout, "kit-owned files match", scaffold.ConfigFile)
			return nil
		})
	case "upgrade":
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return errUsage
		}
		version, err := kitVersion()
		if err != nil {
			return err
		}
		return inRoot(func(root string) error {
			if err := scaffold.Upgrade(ctx, root, version); err != nil {
				return err
			}
			printNotices(stdout, root)
			return nil
		})
	case "gen":
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return errUsage
		}
		return inRoot(func(root string) error { return scaffold.Gen(ctx, root) })
	case "manifest":
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 2 || fs.Arg(0) != "mem-limit" {
			return errUsage
		}
		return inRoot(func(root string) error {
			limit, err := scaffold.ManifestMemLimit(root, fs.Arg(1))
			if err != nil {
				return err
			}
			fmt.Fprintln(stdout, limit)
			return nil
		})
	case "roles":
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 1 || fs.Arg(0) != "service-classes" {
			return errUsage
		}
		// The kit's smoke and end-to-end scripts give the API a throwaway SERVICE_KEYS entry for each class.
		return inRoot(func(root string) error {
			roles, err := acl.LoadRoles(os.DirFS(root), rolesFile)
			if err != nil {
				return err
			}
			for _, class := range slices.Sorted(maps.Keys(roles.ServiceClasses())) {
				fmt.Fprintln(stdout, class)
			}
			return nil
		})
	case "cross-product":
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() == 0 {
			return errUsage
		}
		docs, err := scaffold.CrossProduct(nil)
		if err != nil {
			return err
		}
		switch {
		case fs.Arg(0) == "count" && fs.NArg() == 1:
			fmt.Fprintln(stdout, len(docs))
			return nil
		case fs.Arg(0) == "get" && fs.NArg() == 2:
			i, err := strconv.Atoi(fs.Arg(1))
			if err != nil || i < 0 || i >= len(docs) {
				return fmt.Errorf("tenantkit: cross-product index %q is not in 0..%d", fs.Arg(1), len(docs)-1)
			}
			_, err = stdout.Write(docs[i])
			return err
		case fs.Arg(0) == "plan" && fs.NArg() == 2:
			n, err := strconv.Atoi(fs.Arg(1))
			if err != nil {
				return errUsage
			}
			plan, err := scaffold.CrossProductPlan(docs, n)
			if err != nil {
				return fmt.Errorf("tenantkit: %w", err)
			}
			return json.NewEncoder(stdout).Encode(plan)
		case fs.Arg(0) == "role-sets" && fs.NArg() == 1:
			indices, err := scaffold.CrossProductRoleSets(docs)
			if err != nil {
				return fmt.Errorf("tenantkit: %w", err)
			}
			for _, i := range indices {
				fmt.Fprintln(stdout, i)
			}
			return nil
		}
		return errUsage
	default:
		return errUsage
	}
}

func printNotices(w io.Writer, root string) {
	for _, n := range scaffold.Notices(root) {
		fmt.Fprintln(w, "notice:", n)
	}
}

func inRoot(f func(root string) error) error {
	root, err := scaffold.FindRoot(".")
	if err != nil {
		return err
	}
	return f(root)
}

// kitVersion is the version of the kit module this binary was built from, as go.mod required it.
func kitVersion() (string, error) {
	bi, ok := debug.ReadBuildInfo()
	if ok {
		v := ""
		if bi.Main.Path == scaffold.KitModule {
			v = bi.Main.Version
		}
		for _, d := range bi.Deps {
			if d.Path == scaffold.KitModule {
				v = d.Version
			}
		}
		if v != "" && v != "(devel)" {
			return v, nil
		}
	}
	return "", errors.New("tenantkit: upgrade needs a released kit; run it as `go tool tenantkit upgrade` after `go get " + scaffold.KitModule + "@<version>`")
}
