// Command renderdigests writes <out-dir>/<config>.digests for each tenantkit.yaml given: one line per rendered file,
// "<sha256>  <kit|tenant>  <path>". render-digests.sh runs it inside a kit worktree, so it renders with that ref.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/davcs86/homelab-tenant-kit/go/scaffold"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: renderdigests <out-dir> <tenantkit.yaml>...")
		os.Exit(2)
	}
	for _, p := range os.Args[2:] {
		if err := write(os.Args[1], p); err != nil {
			fmt.Fprintf(os.Stderr, "renderdigests: %s: %v\n", p, err)
			os.Exit(1)
		}
	}
}

func write(outDir, configPath string) error {
	b, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}
	cfg, err := scaffold.ParseConfig(b)
	if err != nil {
		return err
	}
	files, err := scaffold.Render(cfg)
	if err != nil {
		return err
	}
	var out strings.Builder
	for _, f := range files {
		h := sha256.New()
		if f.Link != "" {
			h.Write([]byte("symlink:" + f.Link))
		} else {
			h.Write(f.Data)
		}
		owner := "tenant"
		if f.Owner == scaffold.Kit {
			owner = "kit"
		}
		fmt.Fprintf(&out, "%s  %s  %s\n", hex.EncodeToString(h.Sum(nil)), owner, f.Path)
	}
	name := strings.TrimSuffix(filepath.Base(configPath), filepath.Ext(configPath)) + ".digests"
	return os.WriteFile(filepath.Join(outDir, name), []byte(out.String()), 0o644)
}
