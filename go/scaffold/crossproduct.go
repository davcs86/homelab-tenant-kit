package scaffold

import (
	"fmt"
	"slices"
	"strings"
)

// CrossProduct returns, in a fixed order, the tenantkit.yaml of every distinct valid choice set this kit generates
// (spec 6.12), leaving out the parts named in skipParts. external_accounts counts only with a directory source
// (sso or ldap), the only sources it governs. The release gate generates one tenant per document, by index, in the
// batches CrossProductPlan lists.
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

// crossProductUIWeight is what a document with the ui part costs the gate against one without (measured: its UI
// passes take about twice the rest of its steps).
const crossProductUIWeight = 3

// CrossProductPlan splits docs, in order, into at most batches contiguous Batches of about equal weight; contiguous
// documents share their parts, which is what a batch's warm caches rely on. A matrix holds 256 jobs.
func CrossProductPlan(docs [][]byte, batches int) ([]Batch, error) {
	if batches < 1 || batches > 256 {
		return nil, fmt.Errorf("a cross-product plan has 1 to 256 batches, not %d", batches)
	}
	weights := make([]int, len(docs))
	remaining := 0
	for i, doc := range docs {
		cfg, err := ParseConfig(doc)
		if err != nil {
			return nil, fmt.Errorf("cross-product document %d: %w", i, err)
		}
		weights[i] = 1
		if slices.Contains(cfg.Parts, "ui") {
			weights[i] = crossProductUIWeight
		}
		remaining += weights[i]
	}
	var out []Batch
	first, weight := 0, 0
	for i, w := range weights {
		weight += w
		left := batches - len(out)
		// Close on reaching this batch's share of what is left, or when each later batch gets one document.
		if left > 1 && (weight*left >= remaining || len(docs)-1-i <= left-1) && i < len(docs)-1 {
			out = append(out, Batch{First: first, Last: i})
			remaining -= weight
			first, weight = i+1, 0
		}
	}
	if first < len(docs) {
		out = append(out, Batch{First: first, Last: len(docs) - 1})
	}
	return out, nil
}
