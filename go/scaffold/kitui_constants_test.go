package scaffold

import (
	"os"
	"regexp"
	"strconv"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/identity/local"
)

// The password limits in kit-ui are the local identity source's, so the browser refuses what the API would.
func TestKitUIConstantsMatchGo(t *testing.T) {
	const path = "../../ui/packages/tenant-kit-ui/src/lib/patterns/password.ts"
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	for name, want := range map[string]int{
		"MIN_PASSWORD_LENGTH": local.MinPasswordLen,
		"MAX_PASSWORD_BYTES":  local.MaxPasswordLen,
	} {
		m := regexp.MustCompile(`(?m)^(?:export )?const ` + name + ` = (\d+);$`).FindSubmatch(src)
		if m == nil {
			t.Errorf("%s: no `const %s = <n>;`", path, name)
			continue
		}
		n, err := strconv.Atoi(string(m[1]))
		if err != nil {
			t.Fatal(err)
		}
		if n != want {
			t.Errorf("%s = %d in %s, the local source has %d", name, n, path, want)
		}
	}
}
