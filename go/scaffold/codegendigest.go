package scaffold

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// codegenDigestKey is the tenantkit.yaml key holding the codegen image's digest at kit:. New and Upgrade write what
// the registry serves for the tag at that moment, so a tenant's CI and tenantkit gen run that image and not whatever
// the tag names later. Nothing ties the digest to the kit module go.sum verifies: it is trusted on first use.
const codegenDigestKey = "codegen_digest"

var digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// codegenRegistry is the registry's base URL; the image's path in it follows codegenRepository's host.
var codegenRegistry = "https://" + strings.SplitN(codegenRepository, "/", 2)[0]

// resolveCodegenDigest returns the digest the registry serves for the codegen image at a kit version.
var resolveCodegenDigest = registryDigest

// manifestTypes are the manifest forms a registry may hold an image under; the digest is of the one it serves.
var manifestTypes = []string{
	"application/vnd.oci.image.index.v1+json",
	"application/vnd.docker.distribution.manifest.list.v2+json",
	"application/vnd.oci.image.manifest.v1+json",
	"application/vnd.docker.distribution.manifest.v2+json",
}

func registryDigest(ctx context.Context, version string) (string, error) {
	image := CodegenImage(version, "")
	fail := func(format string, args ...any) (string, error) {
		return "", fmt.Errorf("scaffold: the digest of %s: %s", image, fmt.Sprintf(format, args...))
	}
	path := strings.SplitN(codegenRepository, "/", 2)[1]
	client := &http.Client{Timeout: 30 * time.Second}
	get := func(method, url, bearer string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, method, url, nil)
		if err != nil {
			return nil, err
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
			for _, t := range manifestTypes {
				req.Header.Add("Accept", t)
			}
		}
		return client.Do(req)
	}
	res, err := get(http.MethodGet, codegenRegistry+"/token?scope=repository:"+path+":pull", "")
	if err != nil {
		return fail("%v", err)
	}
	defer res.Body.Close()
	var grant struct {
		Token string `json:"token"`
	}
	if res.StatusCode != http.StatusOK {
		return fail("the registry's token endpoint answered %s", res.Status)
	}
	if err := json.NewDecoder(res.Body).Decode(&grant); err != nil || grant.Token == "" {
		return fail("the registry's token endpoint gave no token")
	}
	res, err = get(http.MethodHead, codegenRegistry+"/v2/"+path+"/manifests/"+version, grant.Token)
	if err != nil {
		return fail("%v", err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return fail("the registry has no such image; a kit version is released once its image and its tags exist")
	case res.StatusCode != http.StatusOK:
		return fail("the registry answered %s", res.Status)
	}
	digest := res.Header.Get("Docker-Content-Digest")
	if !digestPattern.MatchString(digest) {
		return fail("the registry answered with the digest %q", digest)
	}
	return digest, nil
}

var replaceLine = regexp.MustCompile(`(?m)^\s*(?:replace\s+)?` + regexp.QuoteMeta(KitModule) + `(?:\s+v\S+)?\s+=>`)

// kitReplaced reports whether the tenant's go.mod replaces the kit module: it then runs a kit no release pushed.
func kitReplaced(dir string) (bool, error) {
	b, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return false, err
	}
	return replaceLine.Match(b), nil
}

// pinCodegen sets the document's codegen_digest to the image's digest at version, the kit version the document moves
// to from the version from; a digest already there for an unchanged version stays, with no lookup. With the kit
// module replaced there is no released image to name, and it removes the key.
func pinCodegen(ctx context.Context, dir string, doc *yaml.Node, from, version string) error {
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("scaffold: %s is not a mapping", ConfigFile)
	}
	m := doc.Content[0]
	at := -1
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == codegenDigestKey {
			at = i
		}
	}
	replaced, err := kitReplaced(dir)
	if err != nil {
		return err
	}
	if replaced {
		if at >= 0 {
			m.Content = append(m.Content[:at], m.Content[at+2:]...)
		}
		return nil
	}
	if at >= 0 && from == version {
		return nil
	}
	digest, err := resolveCodegenDigest(ctx, version)
	if err != nil {
		return err
	}
	value := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: digest}
	if at >= 0 {
		m.Content[at+1] = value
		return nil
	}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: codegenDigestKey}, value)
	return nil
}

// withCodegenDigest returns a new tenant's configuration with the codegen image's digest at its kit version added
// as its last key, the rest of the file as given. A configuration that names a digest keeps it.
func withCodegenDigest(ctx context.Context, config []byte, cfg Config) ([]byte, Config, error) {
	if cfg.CodegenDigest != "" {
		return config, cfg, nil
	}
	digest, err := resolveCodegenDigest(ctx, cfg.Kit)
	if err != nil {
		return nil, Config{}, err
	}
	// A new slice: appending to config's own array would change the caller's bytes.
	out := slices.Concat(bytes.TrimRight(config, "\n"), []byte("\n"+codegenDigestKey+": "+digest+"\n"))
	pinned, err := ParseConfig(out)
	if err != nil {
		return nil, Config{}, fmt.Errorf("scaffold: adding %s to the configuration: %w", codegenDigestKey, err)
	}
	return out, pinned, nil
}
