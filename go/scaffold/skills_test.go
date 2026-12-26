package scaffold

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/davcs86/homelab-tenant-kit/go/admincli"
	"github.com/davcs86/homelab-tenant-kit/go/app"
)

// skillNames are the skills spec 6.11 ships with the kit, and add-offline-screen (spec 2026-12-15 §7).
var skillNames = []string{
	"setup-tenant", "add-rpc", "add-role-or-permission", "add-migration", "add-mcp-tool",
	"add-screen", "add-offline-screen", "add-part", "configure-identity", "platform-manifest", "release",
}

// skills returns each skill's SKILL.md by name; skills/ holds exactly skillNames.
func skills(t *testing.T) map[string]string {
	t.Helper()
	root := filepath.Join(kitPath, "..", "skills")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range entries {
		if !slices.Contains(skillNames, e.Name()) {
			t.Errorf("skills/%s is not one of skillNames", e.Name())
		}
	}
	for _, name := range skillNames {
		b, err := os.ReadFile(filepath.Join(root, name, "SKILL.md"))
		if err != nil {
			t.Errorf("skill %s: %v", name, err)
			continue
		}
		out[name] = string(b)
	}
	return out
}

// designDocs returns ui/design-system/*.md by path, as tenantkit vendors them into .agents/design-system/.
func designDocs(t *testing.T) map[string]string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(kitPath, "..", "ui", "design-system", "*.md"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no ui/design-system/*.md: %v", err)
	}
	out := map[string]string{}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		out["ui/design-system/"+filepath.Base(p)] = string(b)
	}
	return out
}

// sections returns the body under each "## " heading.
func sections(text string) map[string]string {
	out := map[string]string{}
	heading, fence := "", false
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fence = !fence
		}
		if !fence && strings.HasPrefix(line, "## ") {
			heading = strings.TrimSpace(strings.TrimPrefix(line, "## "))
			out[heading] = ""
			continue
		}
		if heading != "" {
			out[heading] += line + "\n"
		}
	}
	return out
}

// Each skill says when to use it (its description), the commands to run (Steps) and the check that proves the work
// (Check, with at least one command).
func TestEverySkillExistsWithItsSections(t *testing.T) {
	for name, text := range skills(t) {
		front, ok := strings.CutPrefix(text, "---\n")
		front, _, closed := strings.Cut(front, "\n---\n")
		if !ok || !closed {
			t.Errorf("%s: SKILL.md does not open with a front matter block", name)
			continue
		}
		var meta struct {
			Name        string `yaml:"name"`
			Description string `yaml:"description"`
		}
		if err := yaml.Unmarshal([]byte(front), &meta); err != nil {
			t.Errorf("%s: front matter: %v", name, err)
		}
		if meta.Name != name {
			t.Errorf("%s: front matter names %q", name, meta.Name)
		}
		if !strings.Contains(meta.Description, "Use when") {
			t.Errorf("%s: the description does not say when to use it (\"Use when ...\")", name)
		}
		s := sections(text)
		for _, want := range []string{"Steps", "Check"} {
			if strings.TrimSpace(s[want]) == "" {
				t.Errorf("%s: no \"## %s\" section, or an empty one", name, want)
			}
		}
		block, _, _ := skillCommands(s["Check"])
		if !slices.ContainsFunc(block, provesWork) {
			t.Errorf("%s: \"## Check\" has no command in a sh block that checks something (not cd or git)", name)
		}
	}
}

var (
	inlineCode = regexp.MustCompile("`([^`]+)`")
	shellSplit = regexp.MustCompile(`\s*(?:&&|\|\||;|\|)\s*`)
	envPrefix  = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*=`)
	tenantBin  = regexp.MustCompile(`^<[a-z-]+>-api$`)
	scriptPath = regexp.MustCompile(`^(?:\./)?scripts/`)
	flagName   = regexp.MustCompile(`(?m)^\s+-([a-z][a-z-]*)`)
	toolLine   = regexp.MustCompile(`(?m)^tool\s+(\S+)$`)
	literalURL = regexp.MustCompile(`[a-z]+://[A-Za-z0-9]`)
	// programLike is an inline span's first word that reads as a program: it must resolve.
	programLike = regexp.MustCompile(`^[a-z][a-z0-9.-]*$`)
	apiBinary   = regexp.MustCompile(`^[^/:\s]+-api$`)
)

// fenceLanguages are the code fences a skill may open; only sh holds commands.
var fenceLanguages = []string{"sh", "go", "proto", "sql", "ts", "svelte", "yaml", "css"}

// proseSpans are inline spans whose first word reads as a program but which are not commands a skill asks to run.
var proseSpans = []string{
	"buf breaking", "corepack enable", // what the generated CI runs, named
	"platform-tenant.yml passes the edge platform's schema", "kit-owned files match tenantkit.yaml", "internal error", // output
	"option (tenantkit.auth.v1.access)", "option (tenantkit.auth.v1.mcp_tool)", // proto
}

// provesWork reports whether a sh-block command checks something: a part that is not cd or git.
func provesWork(cmd string) bool {
	for _, part := range shellSplit.Split(cmd, -1) {
		if f := strings.Fields(part); len(f) > 0 && f[0] != "cd" && f[0] != "git" {
			return true
		}
	}
	return false
}

// skillCommands returns the lines of the sh blocks in text (each must resolve), its inline code spans, and the code
// blocks the test could not read: a fence outside fenceLanguages, a ~~~ fence, or an indented code block.
func skillCommands(text string) (block, inline, problems []string) {
	var prose strings.Builder
	shell, inFence, blank, pending := false, false, true, ""
	for i, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "~~~"):
			problems = append(problems, fmt.Sprintf("line %d: a ~~~ fence; use ```", i+1))
		case strings.HasPrefix(trimmed, "```") && inFence:
			if trimmed != "```" {
				problems = append(problems, fmt.Sprintf("line %d: a fence must close on ``` alone", i+1))
			}
			inFence, shell = false, false
			continue
		case strings.HasPrefix(trimmed, "```"):
			lang := strings.TrimPrefix(trimmed, "```")
			if !slices.Contains(fenceLanguages, lang) {
				problems = append(problems, fmt.Sprintf("line %d: fence language %q is not one of %v", i+1, lang, fenceLanguages))
			}
			inFence, shell = true, lang == "sh"
			continue
		}
		switch {
		case !inFence:
			indent := len(line) - len(strings.TrimLeft(line, " \t"))
			if trimmed != "" && blank && (indent >= 4 || strings.HasPrefix(line, "\t")) {
				problems = append(problems, fmt.Sprintf("line %d: an indented code block; use a fence", i+1))
			}
			blank = trimmed == ""
			prose.WriteString(line + "\n")
		case shell:
			if c, more := strings.CutSuffix(trimmed, "\\"); more {
				pending += c + " "
				continue
			}
			trimmed = pending + trimmed
			pending = ""
			if i := strings.Index(trimmed, " #"); i >= 0 {
				trimmed = trimmed[:i]
			}
			if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
				block = append(block, strings.Join(strings.Fields(trimmed), " "))
			}
		}
	}
	if inFence {
		problems = append(problems, "a fence never closes")
	}
	for _, m := range inlineCode.FindAllStringSubmatch(prose.String(), -1) {
		inline = append(inline, strings.Join(strings.Fields(m[1]), " "))
	}
	return block, inline, problems
}

// commandResolver knows what a generated repository and the real tenantkit and admin CLIs accept.
type commandResolver struct {
	tenantkit   map[string]cli  // subcommand: its arguments
	admin       map[string]cli  // verb: its arguments
	apiCommands []string        // the generated API's subcommands
	tools       []string        // go.mod's tool names
	ci          string          // the generated CI workflows, for go run targets
	paths       map[string]bool // files and directories of the generated repositories
	pnpmScripts map[string]bool
	scripts     map[string]string // scripts/*: their text
}

// cli is what one subcommand accepts: its flags, those that take a value, and how many positional arguments.
type cli struct {
	flags, valued []string
	positionals   int
}

// usageSyntax reads a usage line such as "  add <part>   add a part ..." into the subcommand's name and its cli.
// Flags come from the syntax; a <value> after a --flag is that flag's, any other <arg> a positional argument.
func usageSyntax(line string, words int) (string, cli) {
	syntax := strings.Fields(regexp.MustCompile(`\s{3,}`).Split(strings.TrimSpace(line), 2)[0])
	var c cli
	var words2 []string
	for _, w := range syntax[min(words, len(syntax)):] {
		// An argument with alternatives, <username>|--all, takes either.
		words2 = append(words2, strings.Split(w, "|")...)
	}
	syntax = append(syntax[:min(words, len(syntax)):min(words, len(syntax))], words2...)
	for i, w := range syntax[min(words, len(syntax)):] {
		w = strings.Trim(w, "[]")
		prev := ""
		if j := words + i - 1; j >= 0 {
			prev = strings.Trim(syntax[j], "[]")
		}
		switch {
		case strings.HasPrefix(w, "--"):
			c.flags = append(c.flags, strings.TrimPrefix(w, "--"))
		case strings.HasPrefix(w, "<") && strings.HasPrefix(prev, "--"):
			c.valued = append(c.valued, strings.TrimPrefix(prev, "--"))
		case strings.HasPrefix(w, "<"):
			c.positionals++
		}
	}
	return strings.Join(syntax[:min(words, len(syntax))], " "), c
}

// check refuses a flag c lacks and more positional arguments than it takes.
func (c cli) check(name string, args []string) error {
	n := 0
	for i := 0; i < len(args); i++ {
		a := strings.Trim(args[i], "[]")
		switch {
		case a == "..." || a == "":
		case strings.HasPrefix(a, "-"):
			flag, _, inline := strings.Cut(strings.TrimLeft(a, "-"), "=")
			if !slices.Contains(c.flags, flag) {
				return fmt.Errorf("%s has no flag %s", name, args[i])
			}
			if slices.Contains(c.valued, flag) && !inline {
				i++
			}
		default:
			n++
		}
	}
	if n > c.positionals {
		return fmt.Errorf("%s takes %d positional arguments, not %d: %v", name, c.positionals, n, args)
	}
	return nil
}

func newCommandResolver(t *testing.T) commandResolver {
	t.Helper()
	r := commandResolver{tenantkit: map[string]cli{}, admin: map[string]cli{}, paths: map[string]bool{}, pnpmScripts: map[string]bool{},
		scripts: map[string]string{}}
	bin := filepath.Join(t.TempDir(), "tenantkit")
	build := exec.Command("go", "build", "-o", bin, "./cmd/tenantkit")
	build.Dir = kitPath
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build tenantkit: %v\n%s", err, out)
	}
	usage, _ := exec.Command(bin).CombinedOutput()
	for _, line := range strings.Split(string(usage), "\n") {
		f := strings.Fields(line)
		if !strings.HasPrefix(line, "  ") || len(f) == 0 {
			continue
		}
		out, _ := exec.Command(bin, f[0], "-h").CombinedOutput()
		if !strings.Contains(string(out), "Usage of tenantkit "+f[0]+":") {
			t.Fatalf("tenantkit %s -h does not print its flags:\n%s", f[0], out)
		}
		name, c := usageSyntax(line, 1)
		// The flags are the ones the subcommand's flag set defines, as -h prints them.
		c.flags = nil
		for _, m := range flagName.FindAllStringSubmatch(string(out), -1) {
			c.flags = append(c.flags, m[1])
		}
		r.tenantkit[name] = c
	}
	if len(r.tenantkit) == 0 {
		t.Fatalf("tenantkit printed no subcommands:\n%s", usage)
	}
	var stderr bytes.Buffer
	_ = admincli.Run(context.Background(), admincli.Env{Stderr: &stderr}, nil)
	for _, line := range strings.Split(stderr.String(), "\n") {
		if !strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "   ") {
			continue
		}
		// A verb of two words: token create, held-pass list, pending-cleanup apply; a second word with alternatives
		// (suspend|resume) is a verb each.
		words := 1
		if slices.Contains(twoWordVerbs, strings.Fields(line)[0]) {
			words = 2
		}
		verb, c := usageSyntax(line, words)
		first, second, _ := strings.Cut(verb, " ")
		for _, alt := range strings.Split(second, "|") {
			r.admin[strings.TrimSpace(first+" "+alt)] = c
		}
	}
	if len(r.admin) == 0 {
		t.Fatalf("admin printed no verbs:\n%s", stderr.String())
	}
	// With no arguments the API's entry point returns its usage: "usage: serve | admin <verb> | migrate".
	usageErr := app.Run(context.Background(), app.Spec{Stdout: io.Discard})
	if usageErr == nil {
		t.Fatal("the API's entry point ran with no subcommand")
	}
	for _, alt := range strings.Split(strings.TrimPrefix(usageErr.Error(), "usage:"), "|") {
		if f := strings.Fields(alt); len(f) > 0 {
			r.apiCommands = append(r.apiCommands, f[0])
		}
	}
	for _, dir := range generatedRepos(t) {
		for p, e := range snapshot(t, dir) {
			p = filepath.ToSlash(p)
			for d := p; d != "."; d = path.Dir(d) {
				r.paths[d] = true
			}
			switch p {
			case "go.mod":
				for _, m := range toolLine.FindAllStringSubmatch(e.data, -1) {
					if name := path.Base(m[1]); !slices.Contains(r.tools, name) {
						r.tools = append(r.tools, name)
					}
				}
			case path.Join("scripts", path.Base(p)):
				r.scripts[p] = e.data
			case ".github/workflows/ci.yml":
				r.ci += e.data
			case "ui/package.json":
				var pkg struct {
					Scripts map[string]string `json:"scripts"`
				}
				if err := json.Unmarshal([]byte(e.data), &pkg); err != nil {
					t.Fatal(err)
				}
				for s := range pkg.Scripts {
					r.pnpmScripts[s] = true
				}
			}
		}
	}
	return r
}

// resolve reports whether cmd starts with a program a skill may cite and, if so, whether every part of it resolves.
// An inline span that reads as a program it cannot resolve (make, docker, <name>-api spelt out) is an error.
func (r commandResolver) resolve(cmd string, inline bool) (bool, error) {
	cited := false
	for i, part := range shellSplit.Split(cmd, -1) {
		words := strings.Fields(part)
		for len(words) > 0 && envPrefix.MatchString(words[0]) {
			words = words[1:]
		}
		if len(words) == 0 && i == 0 {
			return false, nil // a setting, such as AUTH_MODE=oidc
		}
		if len(words) == 0 {
			return true, fmt.Errorf("empty command in %q", cmd)
		}
		known, err := r.program(words)
		if i == 0 && !known && inline && !slices.Contains(proseSpans, cmd) &&
			(apiBinary.MatchString(words[0]) || len(words) > 1 && programLike.MatchString(words[0])) {
			return true, fmt.Errorf("%q: %s is not a program a skill may cite", cmd, words[0])
		}
		if i == 0 {
			cited = known
		}
		if !cited {
			return false, nil
		}
		if !known {
			return true, fmt.Errorf("%q: no resolver for %s", cmd, words[0])
		}
		if err != nil {
			return true, fmt.Errorf("%q: %w", cmd, err)
		}
	}
	return cited, nil
}

func (r commandResolver) program(w []string) (bool, error) {
	switch {
	case w[0] == "tenantkit":
		return true, r.tenantkitArgs(w[1:])
	case w[0] == "go":
		return true, r.goArgs(w[1:])
	case w[0] == "gofmt":
		if !strings.Contains(r.ci, "gofmt") {
			return true, errors.New("the generated CI does not run gofmt")
		}
		return true, nil
	case w[0] == "pnpm":
		return true, r.pnpmArgs(w[1:])
	case w[0] == "cd":
		if len(w) != 2 || !r.path(w[1]) {
			return true, fmt.Errorf("cd: no directory %v in a generated repository", w[1:])
		}
		return true, nil
	case w[0] == "admin":
		return true, r.adminArgs(w[1:])
	case tenantBin.MatchString(w[0]):
		if len(w) > 1 && w[1] == "admin" {
			return true, r.adminArgs(w[2:])
		}
		if len(w) == 4 && w[1] == "migrate" && w[2] == "--import-check" && w[3] == app.MigrateDirectoryFlag {
			return true, nil
		}
		if len(w) == 3 && w[1] == "migrate" {
			if !slices.Contains(app.MigrateFlags, w[2]) {
				return true, fmt.Errorf("%s migrate: %s is not one of %v", w[0], w[2], app.MigrateFlags)
			}
			return true, nil
		}
		if len(w) > 2 || len(w) == 2 && !slices.Contains(r.apiCommands, w[1]) {
			return true, fmt.Errorf("%s: %v is not one of %v", w[0], w[1:], r.apiCommands)
		}
		return true, nil
	case scriptPath.MatchString(w[0]):
		return true, r.scriptArgs(w)
	case w[0] == "git":
		// Committing is part of the work; git is the one tool outside tenantkit and the generated repository.
		if len(w) < 2 || !slices.Contains([]string{"add", "commit", "push", "switch"}, w[1]) {
			return true, fmt.Errorf("git: subcommand %v is not one a skill may cite", w[1:])
		}
		return true, nil
	}
	return false, nil
}

func (r commandResolver) path(p string) bool {
	p = strings.TrimSuffix(strings.TrimPrefix(p, "./"), "/")
	return p == "" || p == "." || p == ".." || r.paths[p]
}

// scriptArgs resolves a script and its arguments: a placeholder only if the script reads $1, a literal only if the
// script's text holds it as a word.
func (r commandResolver) scriptArgs(w []string) error {
	p := strings.TrimPrefix(w[0], "./")
	text, ok := r.scripts[p]
	if !ok {
		if r.path(p) && len(w) == 1 {
			return nil // a directory under scripts/, named
		}
		return fmt.Errorf("no script %s in a generated repository", w[0])
	}
	for _, a := range w[1:] {
		word := regexp.MustCompile(`(^|[^A-Za-z0-9_-])` + regexp.QuoteMeta(a) + `($|[^A-Za-z0-9_-])`)
		switch {
		case placeholder(a) && !strings.Contains(text, "$1") && !strings.Contains(text, "${1"):
			return fmt.Errorf("%s takes no argument, given %s", w[0], a)
		case !placeholder(a) && !word.MatchString(text):
			return fmt.Errorf("%s does not take %s", w[0], a)
		}
	}
	return nil
}

func placeholder(w string) bool { return strings.HasPrefix(w, "<") || strings.HasPrefix(w, "[") }

func (r commandResolver) tenantkitArgs(w []string) error {
	if len(w) == 0 {
		return nil // the program named alone
	}
	c, ok := r.tenantkit[w[0]]
	if !ok {
		return fmt.Errorf("tenantkit has no subcommand %q", w[0])
	}
	for _, a := range w[1:] {
		if w[0] == "add" && !placeholder(a) && (!slices.Contains(AvailableParts(), a) || slices.Contains(testParts, a)) {
			return fmt.Errorf("tenantkit add: %q is not a part this kit generates", a)
		}
	}
	return c.check("tenantkit "+w[0], w[1:])
}

func (r commandResolver) goArgs(w []string) error {
	if len(w) == 0 {
		return errors.New("go: no subcommand")
	}
	var args []string
	for _, a := range w[1:] {
		if !strings.HasPrefix(a, "-") {
			args = append(args, a)
		}
	}
	switch w[0] {
	case "tool":
		if len(w) < 2 || !slices.Contains(r.tools, w[1]) {
			return fmt.Errorf("go tool: %v is not a tool in the generated go.mod (%v)", w[1:], r.tools)
		}
		if w[1] == "tenantkit" {
			return r.tenantkitArgs(w[2:])
		}
	case "run", "get":
		if len(args) == 0 {
			return fmt.Errorf("go %s: no target", w[0])
		}
		module, _, _ := strings.Cut(args[0], "@")
		switch {
		case w[0] == "run" && module == KitModule+"/cmd/tenantkit":
			return r.tenantkitArgs(w[slices.Index(w, args[0])+1:])
		case w[0] == "get" && module == KitModule:
		case w[0] == "run" && strings.Contains(r.ci, "go run "+args[0]):
		default:
			return fmt.Errorf("go %s %s is neither the kit nor run by the generated CI", w[0], args[0])
		}
	case "test", "vet":
		for _, a := range args {
			if !r.path(strings.TrimSuffix(a, "...")) {
				return fmt.Errorf("go %s: no package %s in a generated repository", w[0], a)
			}
		}
	case "mod":
		if len(args) != 1 || args[0] != "tidy" {
			return fmt.Errorf("go mod %v is not one a skill may cite", args)
		}
	default:
		return fmt.Errorf("go %s is not one a skill may cite", w[0])
	}
	return nil
}

func (r commandResolver) pnpmArgs(w []string) error {
	if len(w) > 0 && w[0] == "run" {
		w = w[1:]
	}
	switch {
	case len(w) == 0:
		return errors.New("pnpm: no script")
	case w[0] == "install":
	case !r.pnpmScripts[w[0]]:
		return fmt.Errorf("pnpm %s: the generated ui/package.json has no such script", w[0])
	}
	return nil
}

// twoWordVerbs start the admin CLI's verbs of two words, such as token create.
var twoWordVerbs = []string{"token", "held-pass", "pending-cleanup"}

func (r commandResolver) adminArgs(w []string) error {
	if len(w) == 0 {
		return nil
	}
	verb := w[0]
	if slices.Contains(twoWordVerbs, verb) && len(w) > 1 {
		verb += " " + w[1]
	}
	c, ok := r.admin[verb]
	if !ok {
		return fmt.Errorf("admin has no verb %q", verb)
	}
	return c.check("admin "+verb, w[len(strings.Fields(verb)):])
}

// Every command a skill cites exists in tenantkit or in a repository generated from the covering set.
func TestEverySkillCommandResolves(t *testing.T) {
	r := newCommandResolver(t)
	// migrate takes one of app.MigrateFlags, alone, or the pair --import-check --directory; the generated main.go
	// refuses anything else. The admin CLI's two-word verbs (token, held-pass, pending-cleanup) and their alternatives
	// resolve as its usage spells them.
	for cmd, ok := range map[string]bool{
		"<name>-api migrate --import-status": true, "<name>-api migrate --import-check": true,
		"<name>-api migrate --import": true, "<name>-api migrate --dry-run": false,
		"<name>-api migrate --import-status --import":   false,
		"<name>-api migrate --import-check --directory": true, "<name>-api migrate --import --directory": false,
		"<name>-api migrate --directory":     false,
		"<name>-api admin unlink <username>": true, "<name>-api admin unlink <username> --issuer ldap": true,
		"<name>-api admin unlink <username> --subject <subject>":                   false,
		"<name>-api admin relink <username> --issuer <issuer> --subject <subject>": true,
		"<name>-api admin recheck":                                                 true, "<name>-api admin recheck <username>": false,
		"<name>-api admin held-pass list --ids": true, "<name>-api admin held-pass apply": true,
		"<name>-api admin held-pass apply --ids": false, "<name>-api admin held-pass drop": false,
		"<name>-api admin pending-cleanup list": true, "<name>-api admin pending-cleanup apply --all": true,
		"<name>-api admin pending-cleanup apply <username>": true, "<name>-api admin pending-cleanup cancel --all": true,
		"<name>-api admin pending-cleanup suspend": true, "<name>-api admin pending-cleanup resume": true,
		"<name>-api admin pending-cleanup frobnicate": false, "<name>-api admin pending-cleanup suspend --all": false,
	} {
		if cited, err := r.resolve(cmd, false); !cited || (err == nil) != ok {
			t.Errorf("%q: cited %t, err %v; want it resolved: %t", cmd, cited, err, ok)
		}
	}
	// The design system's documents are vendored into every tenant beside the skills, so they cite only what resolves.
	texts := skills(t)
	for name, text := range designDocs(t) {
		texts[name] = text
	}
	for name, text := range texts {
		block, inline, problems := skillCommands(text)
		for _, p := range problems {
			t.Errorf("%s: %s", name, p)
		}
		for _, cmd := range block {
			if cited, err := r.resolve(cmd, false); !cited {
				t.Errorf("%s: %q in a sh block starts with no program a skill may cite", name, cmd)
			} else if err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
		for _, cmd := range inline {
			if _, err := r.resolve(cmd, true); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
}

// Skills name no person, owner or host: the kit's owner appears only in its module path and codegen image.
func TestNoOwnerOrHostInSkills(t *testing.T) {
	kitOwner := strings.Split(KitModule, "/")[1]
	for name, text := range skills(t) {
		text = strings.ReplaceAll(strings.ReplaceAll(text, KitModule, ""), codegenRepository, "")
		if strings.Contains(text, kitOwner) {
			t.Errorf("%s names %s outside the kit's module path and codegen image", name, kitOwner)
		}
		for _, m := range ownerRef.FindAllString(text, -1) {
			t.Errorf("%s names an owner: %s", name, m)
		}
		for _, m := range literalURL.FindAllString(text, -1) {
			t.Errorf("%s names a host: %s…", name, m)
		}
	}
}

// vendored is a kit skill as tenantkit writes it into a tenant: the header goes inside the front matter, which must
// stay the file's first line for an agent to read it.
func vendored(skill string) string {
	return strings.Replace(skill, "---\n", "---\n# "+Header+"\n", 1)
}

// The scaffold's skill templates are the ones go generate writes from skills/: a stale, hand-edited or left-over
// template fails here.
func TestSkillTemplatesAreGenerated(t *testing.T) {
	const committed = "templates/base/kit/.agents/skills"
	fresh := filepath.Join(t.TempDir(), "skills")
	run(t, ".", "go", "run", "../internal/skilltemplates", fresh)
	for _, d := range diffTrees(snapshot(t, fresh), snapshot(t, committed)) {
		t.Errorf("%s is not what go generate ./scaffold writes from skills/, the first tree (%s)", committed, d)
	}
}

// tenantkit new vendors every kit skill into .agents/skills/ as a kit-owned file, links .claude/skills to it, and
// check treats a vendored skill like any other kit-owned file.
func TestNewVendorsTheKitSkills(t *testing.T) {
	dir := newRepo(t, baseConfig)
	tree := snapshot(t, dir)
	for name, text := range skills(t) {
		p := filepath.Join(".agents", "skills", name, "SKILL.md")
		if got, ok := tree[p]; !ok {
			t.Errorf("%s is not vendored", p)
		} else if got.data != vendored(text) {
			t.Errorf("%s differs from skills/%s/SKILL.md", p, name)
		}
	}
	link := filepath.Join(".claude", "skills")
	if e := tree[link]; e.mode != fs.ModeSymlink || e.data != "../.agents/skills" {
		t.Errorf("%s is %+v, want a symbolic link to ../.agents/skills", link, e)
	}
	if b, err := os.ReadFile(filepath.Join(dir, link, "release", "SKILL.md")); err != nil || !strings.HasPrefix(string(b), "---\n") {
		t.Errorf("the release skill does not read through %s with its front matter first: %v", link, err)
	}
	notes := tree[filepath.Join(".agents", "tenantkit.md")].data
	if !strings.Contains(notes, "`.agents/skills/`") {
		t.Error(".agents/tenantkit.md does not say where the skills are")
	}
	if !strings.Contains(notes, "`.agents/design-system/`") {
		t.Error(".agents/tenantkit.md does not say where the design system is")
	}
	edited := filepath.Join(".agents", "skills", "add-rpc", "SKILL.md")
	appendTo(t, filepath.Join(dir, edited), "An edit.\n")
	problems, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(problems, func(p string) bool { return strings.HasPrefix(p, edited+": edited") }) {
		t.Errorf("check does not name the edited %s: %v", edited, problems)
	}
}

// A kit bump replaces the vendored skills with the new version's, adds a skill the old kit lacked, and changes nothing
// tenant-owned (pass condition 7).
func TestUpgradeReplacesTheVendoredSkills(t *testing.T) {
	dir := newRepo(t, baseConfig)
	old := File{Path: ".agents/skills/release/SKILL.md", Data: []byte("---\n# " + Header + "\nname: release\n---\nAn older kit's text.\n")}
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(old.Path)), old.Data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, ".agents", "skills", "add-part")); err != nil {
		t.Fatal(err)
	}
	// tenantkit.sum as the older kit wrote it: the old release skill, and no add-part.
	sum := filepath.Join(dir, SumFile)
	b, err := os.ReadFile(sum)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, line := range strings.Split(string(b), "\n") {
		switch {
		case strings.HasSuffix(line, "  .agents/skills/add-part/SKILL.md"):
		case strings.HasSuffix(line, "  "+old.Path):
			lines = append(lines, digest(old)+"  "+old.Path)
		default:
			lines = append(lines, line)
		}
	}
	if err := os.WriteFile(sum, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)
	tenant := tenantFiles(t, dir)
	if err := Upgrade(context.Background(), dir, "v0.0.1"); err != nil {
		t.Fatal(err)
	}
	after := snapshot(t, dir)
	for name, text := range skills(t) {
		if got := after[filepath.Join(".agents", "skills", name, "SKILL.md")].data; got != vendored(text) {
			t.Errorf("after upgrade the vendored %s is not the kit's", name)
		}
	}
	for p, e := range tenant {
		if p != ConfigFile && p != "go.mod" && after[filepath.FromSlash(p)] != e {
			t.Errorf("upgrade changed tenant-owned %s", p)
		}
	}
	cfg, err := readConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	files, err := Render(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range diffTrees(before, after) {
		p := filepath.ToSlash(d[strings.Index(d, ": ")+2:])
		kit := slices.ContainsFunc(files, func(f File) bool { return f.Path == p && f.Owner == Kit })
		if !kit && p != ConfigFile && p != "go.mod" && p != "go.sum" {
			t.Errorf("upgrade changed %s, which is not kit-owned", d)
		}
	}
	if problems, err := Check(dir); err != nil || len(problems) > 0 {
		t.Fatalf("after upgrade: problems %v, err %v", problems, err)
	}
}
