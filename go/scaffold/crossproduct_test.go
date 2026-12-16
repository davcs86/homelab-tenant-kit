package scaffold

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// crossProduct parses CrossProduct's output, leaving out the parts the tests register.
func crossProduct(t *testing.T) []Config {
	t.Helper()
	docs, err := CrossProduct(testParts)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]Config, 0, len(docs))
	for _, b := range docs {
		cfg, err := ParseConfig(b)
		if err != nil {
			t.Fatalf("a cross-product configuration is refused: %v\n%s", err, b)
		}
		out = append(out, cfg)
	}
	return out
}

// choiceKey identifies a configuration by its choices; external_accounts counts only with a directory source.
func choiceKey(c Config) string {
	accounts := ""
	if c.hasDirectorySource() {
		accounts = cmp.Or(c.ExternalAccounts, "provision")
	}
	parts, identity := slices.Sorted(slices.Values(c.Parts)), slices.Sorted(slices.Values(c.Identity))
	return fmt.Sprintf("%v %s %v %t %s %s %s", parts, c.Store, identity, c.ACL.ResourceGrants, c.ServiceAuth, c.Exposure, accounts)
}

// The full cross product (spec 6.12) is every distinct valid choice set; the covering set is part of it. Run with -v
// for its size: the release's cross-product gate needs that many configurations.
func TestCrossProduct(t *testing.T) {
	all := map[string]bool{}
	for _, c := range crossProduct(t) {
		key := choiceKey(c)
		if all[key] {
			t.Fatalf("the cross product lists %s twice", key)
		}
		all[key] = true
	}
	for name, b := range coveringSet(t) {
		cfg, err := ParseConfig(b)
		if err != nil {
			t.Fatal(err)
		}
		if !all[choiceKey(cfg)] {
			t.Errorf("covering configuration %s is not in the cross product", name)
		}
	}
	if len(all) != crossProductSize {
		t.Errorf("the full cross product is %d configurations, want %d: a new option must not join it (spec 2026-12-09 G10)",
			len(all), crossProductSize)
	}
}

// crossProductSize is the release gate's size; cross-product.yml runs it in the batches CrossProductPlan lists.
const crossProductSize = 416

// The release gate generates one tenant per document, by index: the order must not change between two calls.
func TestCrossProductIsOrderedAndComplete(t *testing.T) {
	first, err := CrossProduct(testParts)
	if err != nil {
		t.Fatal(err)
	}
	second, err := CrossProduct(testParts)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) == 0 || len(first) != len(second) {
		t.Fatalf("two calls gave %d and %d documents", len(first), len(second))
	}
	seen := map[string]bool{}
	for i := range first {
		if string(first[i]) != string(second[i]) {
			t.Fatalf("document %d differs between two calls", i)
		}
		if seen[string(first[i])] {
			t.Fatalf("document %d is listed twice", i)
		}
		seen[string(first[i])] = true
	}
	for _, b := range first {
		if strings.Contains(string(b), "testpart") || strings.Contains(string(b), "otherpart") {
			t.Fatalf("a test-only part is in the cross product:\n%s", b)
		}
	}
}

// The plan's batches cover every document once, in order, at about equal weight, and none ends between two documents
// that render the same code.
func TestCrossProductPlan(t *testing.T) {
	docs, err := CrossProduct(testParts)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := crossProductKeys(docs)
	if err != nil {
		t.Fatal(err)
	}
	weights := crossProductWeights(keys)
	weight := func(b Batch) int {
		w := 0
		for _, x := range weights[b.First : b.Last+1] {
			w += x
		}
		return w
	}
	// With more batches asked than there are places to end one, each batch is one block: the most that can be had.
	blocks := crossProductPlan(keys, 256)
	heaviest := 0
	for _, b := range blocks {
		heaviest = max(heaviest, weight(b))
	}
	if len(blocks) >= 256 || len(blocks) < 60 {
		t.Fatalf("%d blocks: cross-product.yml asks for 60 batches and a matrix holds 256", len(blocks))
	}
	for _, n := range []int{1, 2, 7, 40, 60, len(blocks), 256} {
		plan := crossProductPlan(keys, n)
		if len(plan) != min(n, len(blocks)) {
			t.Errorf("%d batches asked of %d blocks, %d planned", n, len(blocks), len(plan))
		}
		next, total := 0, 0
		batch := map[string]int{}
		for i, b := range plan {
			if b.First != next || b.Last < b.First {
				t.Fatalf("%d batches: batch %+v does not continue at %d", n, b, next)
			}
			next = b.Last + 1
			total += weight(b)
			for d := b.First; d <= b.Last; d++ {
				if at, ok := batch[keys[d].code]; ok && at != i {
					t.Fatalf("%d batches: document %d renders the code of a document in batch %d, and is in batch %d", n, d, at, i)
				}
				batch[keys[d].code] = i
			}
		}
		if next != len(docs) {
			t.Fatalf("%d batches end at %d of %d documents", n, next, len(docs))
		}
		for _, b := range plan {
			if d := weight(b)*len(plan) - total; d > heaviest*len(plan) || -d > heaviest*len(plan) {
				t.Errorf("%d batches: batch %+v weighs %d, the mean is %d, the heaviest block %d", n, b, weight(b), total/len(plan), heaviest)
			}
		}
	}
	if whole, err := CrossProductPlan(docs, 60); err != nil || !slices.Equal(whole, crossProductPlan(keys, 60)) {
		t.Errorf("CrossProductPlan(60): %v, %v", whole, err)
	}
	for _, n := range []int{-1, 0, 257} {
		if _, err := CrossProductPlan(docs[:3], n); err == nil {
			t.Errorf("a plan of %d batches is accepted", n)
		}
	}
	// Documents 0 and 1 are one tenant under its two exposures: the same code, so one block.
	if keys[0].code != keys[1].code || keys[1].code == keys[2].code {
		t.Fatalf("documents 0 and 1 are no longer the twins this test takes them for")
	}
	few, err := CrossProductPlan(docs[:3], 40)
	if err != nil || !slices.Equal(few, []Batch{{0, 1}, {2, 2}}) {
		t.Errorf("3 documents in 40 batches: %v, %v", few, err)
	}
}

// Two documents share a code key exactly when they differ in nothing but the exposure, which no generated file but
// tenantkit.yaml and the manifest's steps read. A new choice that changes no file would join them: generated-tenants.sh
// would then run its tenants' code once, so this test must be told why that is right.
func TestCrossProductCodeKeys(t *testing.T) {
	docs, err := CrossProduct(testParts)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := crossProductKeys(docs)
	if err != nil {
		t.Fatal(err)
	}
	withoutExposure := func(c Config) string {
		c.Exposure = ""
		return choiceKey(c)
	}
	byCode := map[string]string{}
	for i, c := range crossProduct(t) {
		choices := withoutExposure(c)
		if was, ok := byCode[keys[i].code]; ok && was != choices {
			t.Errorf("document %d (%s) renders the same code as %s", i, choices, was)
		}
		byCode[keys[i].code] = choices
		if (keys[i].ui != "") != slices.Contains(c.Parts, "ui") {
			t.Errorf("document %d: a ui key exactly with the ui part, got %q for parts %v", i, keys[i].ui, c.Parts)
		}
	}
	if len(byCode)*2 != len(docs) {
		t.Errorf("%d code keys for %d documents, want half: each tenant and its twin under the other exposure", len(byCode), len(docs))
	}
}

// Every role set runs once per distinct ui/ tree and role set, on the first document that renders it; such a document
// is never the same code as an earlier one, so its batch runs its UI steps.
func TestCrossProductRoleSets(t *testing.T) {
	docs, err := CrossProduct(testParts)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := crossProductKeys(docs)
	if err != nil {
		t.Fatal(err)
	}
	all, err := CrossProductRoleSets(docs)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.IsSorted(all) || len(all) == 0 {
		t.Fatalf("the role-set documents are %v", all)
	}
	covered := map[string]bool{}
	for _, i := range all {
		if keys[i].ui == "" || covered[keys[i].ui] {
			t.Errorf("document %d runs every role set without the ui part, or for a ui/ tree and role set already covered", i)
		}
		covered[keys[i].ui] = true
		for j := range i {
			if keys[j].code == keys[i].code || keys[j].ui == keys[i].ui {
				t.Errorf("document %d runs every role set, but the earlier %d renders the same", i, j)
			}
		}
	}
	for i, k := range keys {
		if k.ui != "" && !covered[k.ui] {
			t.Errorf("document %d's ui/ tree and role set run under no document's every role set", i)
		}
	}
	// What tells two of them apart is the UI a tenant's sign-in choices generate, not its store, grants or other parts.
	byUI := map[string]string{}
	for i, c := range crossProduct(t) {
		if keys[i].ui == "" {
			continue
		}
		accounts := ""
		if slices.Contains(c.Identity, "sso") {
			accounts = cmp.Or(c.ExternalAccounts, "provision")
		}
		signIn := fmt.Sprintf("%v %s", slices.Sorted(slices.Values(c.Identity)), accounts)
		if was, ok := byUI[keys[i].ui]; ok && was != signIn {
			t.Errorf("document %d (%s) renders the ui/ tree and role set of %s", i, signIn, was)
		}
		byUI[keys[i].ui] = signIn
	}
	if len(byUI) != len(all) {
		t.Errorf("%d documents run every role set for %d distinct ui/ trees and role sets", len(all), len(byUI))
	}
}
