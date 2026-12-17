package scaffold

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
)

// CrossProduct returns, in a fixed order, the tenantkit.yaml of every distinct valid choice set this kit generates
// (spec 6.12), leaving out the parts named in skipParts. external_accounts counts only with a directory source
// (sso or ldap), the only sources it governs. The release gate generates one tenant per document, by index, in the
// batches CrossProductPlan lists; CrossProductRoleSets lists the ones whose UI tests run under every role set.
func CrossProduct(skipParts []string) ([][]byte, error) {
	var optional []string
	for _, p := range AvailableParts() {
		if p != "api" && !slices.Contains(skipParts, p) {
			optional = append(optional, p)
		}
	}
	var out [][]byte
	for _, parts := range subsets(optional) {
		for _, identity := range subsets(AvailableIdentitySources)[1:] {
			for _, store := range AvailableStores {
				for _, grants := range []bool{false, true} {
					for _, auth := range serviceAuths {
						for _, exposure := range exposures {
							accounts := []string{""}
							if (Config{Identity: identity}).hasDirectorySource() {
								accounts = ExternalAccountChoices
							}
							for _, a := range accounts {
								doc := fmt.Sprintf("kit: v0.0.0\nname: reports\nrepository: github.com/example/reports\n"+
									"image: {registry: ghcr.io/example}\nparts: [%s]\nstore: %s\nidentity: [%s]\n"+
									"acl: {resource_grants: %t}\nservice_auth: %s\nexposure: %s\n",
									strings.Join(append([]string{"api"}, parts...), ", "), store, strings.Join(identity, ", "), grants, auth, exposure)
								if a != "" {
									doc += "external_accounts: " + a + "\n"
								}
								if _, err := ParseConfig([]byte(doc)); err != nil {
									return nil, fmt.Errorf("a cross-product configuration is refused: %w\n%s", err, doc)
								}
								out = append(out, []byte(doc))
							}
						}
					}
				}
			}
		}
	}
	return out, nil
}

// subsets returns every subset of values in order, the empty one first.
func subsets(values []string) [][]string {
	out := [][]string{{}}
	for _, v := range values {
		for _, s := range out {
			out = append(out, append(slices.Clone(s), v))
		}
	}
	return out
}

// Batch is one job of the release gate: the documents First to Last of CrossProduct, both included.
type Batch struct {
	First int `json:"first"`
	Last  int `json:"last"`
}

// What a document costs the gate, against one without the ui part (measured 2026-12-16 on a green run: a tenant's own
// steps take about 45 s, its UI under the generated role set about 3.5 minutes more, the four other role sets about
// 3 minutes more again). A document that renders the same code as an earlier one costs nothing: a batch runs only the
// steps that read tenantkit.yaml for it (generated-tenants.sh).
const (
	crossProductUIWeight       = 5
	crossProductRoleSetsWeight = 4
)

// crossProductKey is what the gate's steps can tell two documents apart by. code is every rendered file but
// tenantkit.yaml, and of tenantkit.yaml the identity and external_accounts choices, which the UI's test script reads:
// two documents with one code key generate the same tenant (today, a tenant and its twin under the other exposure).
// ui, empty without the ui part, is the rendered ui/ tree and the role set, which is all a role-set pass of the UI's
// tests can see beyond what the generated role set's pass already covered.
type crossProductKey struct{ code, ui string }

func crossProductKeys(docs [][]byte) ([]crossProductKey, error) {
	out := make([]crossProductKey, len(docs))
	for i, doc := range docs {
		cfg, err := ParseConfig(doc)
		if err != nil {
			return nil, fmt.Errorf("cross-product document %d: %w", i, err)
		}
		files, err := Render(cfg)
		if err != nil {
			return nil, fmt.Errorf("cross-product document %d: %w", i, err)
		}
		slices.SortFunc(files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
		code, ui := sha256.New(), sha256.New()
		hasUI := false
		for _, f := range files {
			if f.Path == ConfigFile {
				continue
			}
			line := fmt.Sprintf("%s\x00%s\x00%x\n", f.Path, f.Link, sha256.Sum256(f.Data))
			code.Write([]byte(line))
			if strings.HasPrefix(f.Path, "ui/") {
				hasUI = true
				ui.Write([]byte(line))
			} else if f.Path == RolesFile {
				ui.Write([]byte(line))
			}
		}
		fmt.Fprintf(code, "identity: %v\nexternal_accounts: %s\n", cfg.Identity, cfg.ExternalAccounts)
		out[i].code = hex.EncodeToString(code.Sum(nil))
		if hasUI {
			out[i].ui = hex.EncodeToString(ui.Sum(nil))
		}
	}
	return out, nil
}

// CrossProductRoleSets returns, in order, the indices of the documents whose UI tests run under every role set: for
// each distinct ui/ tree and role set, the first document that renders it. Every other document with the ui part
// runs them under the generated role set only (generated-tenants.sh). A role-set pass edits api/acl/roles.yaml and
// runs the same browser tests again, so what it adds to the generated role set's pass depends on those two alone;
// the store, the grants and the other parts stay covered by every tenant's own steps and its generated role set.
func CrossProductRoleSets(docs [][]byte) ([]int, error) {
	keys, err := crossProductKeys(docs)
	if err != nil {
		return nil, err
	}
	var out []int
	seen := map[string]bool{}
	for i, k := range keys {
		if k.ui != "" && !seen[k.ui] {
			seen[k.ui] = true
			out = append(out, i)
		}
	}
	return out, nil
}

// crossProductWeights is what each document costs the gate (see crossProductUIWeight).
func crossProductWeights(keys []crossProductKey) []int {
	weights := make([]int, len(keys))
	code, ui := map[string]bool{}, map[string]bool{}
	for i, k := range keys {
		if code[k.code] {
			continue
		}
		code[k.code] = true
		weights[i] = 1
		if k.ui != "" {
			weights[i] = crossProductUIWeight
			if !ui[k.ui] {
				ui[k.ui] = true
				weights[i] += crossProductRoleSetsWeight
			}
		}
	}
	return weights
}

// CrossProductPlan splits docs, in order, into at most batches contiguous Batches of about equal weight; contiguous
// documents share their parts, which is what a batch's warm caches rely on. A batch never ends between two documents
// that render the same code: a batch runs such code once, and only within itself, so a plan that parted them would
// run it twice. That leaves fewer places to end a batch than documents, so a plan can hold fewer batches than asked.
// A matrix holds 256 jobs.
func CrossProductPlan(docs [][]byte, batches int) ([]Batch, error) {
	if batches < 1 || batches > 256 {
		return nil, fmt.Errorf("a cross-product plan has 1 to 256 batches, not %d", batches)
	}
	keys, err := crossProductKeys(docs)
	if err != nil {
		return nil, err
	}
	return crossProductPlan(keys, batches), nil
}

func crossProductPlan(keys []crossProductKey, batches int) []Batch {
	weights := crossProductWeights(keys)
	// The blocks: the shortest runs of documents no code key leaves.
	last := map[string]int{}
	for i, k := range keys {
		last[k.code] = i
	}
	type block struct{ last, weight int }
	var blocks []block
	remaining := 0
	for i, reach, weight := 0, 0, 0; i < len(keys); i++ {
		reach = max(reach, last[keys[i].code])
		weight += weights[i]
		if reach == i {
			blocks = append(blocks, block{i, weight})
			remaining += weight
			weight = 0
		}
	}
	var out []Batch
	first, weight := 0, 0
	for i, b := range blocks {
		weight += b.weight
		if i == len(blocks)-1 {
			out = append(out, Batch{First: first, Last: b.last})
			break
		}
		left := batches - len(out)
		// Close where the next block would take this batch further from its share of what is left than it is now,
		// or when each later batch gets one block.
		if left > 1 && ((2*weight+blocks[i+1].weight)*left > 2*remaining || len(blocks)-1-i <= left-1) {
			out = append(out, Batch{First: first, Last: b.last})
			remaining -= weight
			first, weight = b.last+1, 0
		}
	}
	return out
}
