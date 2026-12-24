package scaffold

import (
	"os"
	"regexp"
	"testing"
)

// The generated create actions know a taken name by the sentence of kit-server's errors.ts: a 409 can also be a
// conflict that is not about the name. A reworded sentence would move the refusal away from its field.
func TestNameTakenIsKitServersSentence(t *testing.T) {
	const errorsTS = "../../ui/packages/tenant-kit-server/src/errors.ts"
	src, err := os.ReadFile(errorsTS)
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`\[Code\.AlreadyExists\]: \[409, '([^']+)'\]`).FindSubmatch(src)
	if m == nil {
		t.Fatalf("%s: no sentence for Code.AlreadyExists", errorsTS)
	}
	for _, p := range []string{
		"templates/ui/kit/ui/src/routes/(app)/account/tokens/new/+page.server.ts.tmpl",
		"templates/ui-local/kit/ui/src/routes/(app)/admin/users/new/+page.server.ts.tmpl",
	} {
		page, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		got := regexp.MustCompile(`(?m)^const NAME_TAKEN = '([^']+)';$`).FindSubmatch(page)
		if got == nil || string(got[1]) != string(m[1]) {
			t.Errorf("%s: NAME_TAKEN is not %q", p, m[1])
		}
	}
}
