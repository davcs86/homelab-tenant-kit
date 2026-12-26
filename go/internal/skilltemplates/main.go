// Command skilltemplates writes the scaffold's templates of the kit's skills: each skills/<name>/SKILL.md becomes
// <name>/SKILL.md.tmpl, with the kit's module path as the template's field. go generate ./scaffold runs it in
// go/scaffold; an argument names another directory to write, which is how the scaffold's test finds a stale template.
package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/davcs86/homelab-tenant-kit/go/scaffold"
)

func main() {
	out := filepath.Join("templates", "base", "kit", ".agents", "skills")
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	if err := write(filepath.Join("..", "..", "skills"), out); err != nil {
		fmt.Fprintln(os.Stderr, "skilltemplates:", err)
		os.Exit(1)
	}
}

// write replaces out with the templates of the skills under src, so a skill that left src leaves out too. It reads
// every skill before it removes anything: a refused skill leaves out as it was.
func write(src, out string) error {
	skills, err := filepath.Glob(filepath.Join(src, "*", "SKILL.md"))
	if err != nil {
		return err
	}
	if len(skills) == 0 {
		return fmt.Errorf("no skill under %s", src)
	}
	templates := map[string][]byte{}
	for _, skill := range skills {
		b, err := os.ReadFile(skill)
		if err != nil {
			return err
		}
		// The scaffold renders with these delimiters: a skill that held one would be read as an action.
		if bytes.Contains(b, []byte("[[")) {
			return fmt.Errorf("%s holds [[, the scaffold's template delimiter", skill)
		}
		name := filepath.Base(filepath.Dir(skill))
		templates[name] = bytes.ReplaceAll(b, []byte(scaffold.KitModule), []byte("[[.KitModule]]"))
	}
	if err := os.RemoveAll(out); err != nil {
		return err
	}
	for name, b := range templates {
		dir := filepath.Join(out, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md.tmpl"), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}
