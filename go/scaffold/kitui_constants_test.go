package scaffold

import (
	"os"
	"regexp"
	"strconv"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/identity/local"
)

// The set-password form's floor in kit-ui is the local identity source's, so the browser refuses what the API would.
func TestKitUIConstantsMatchGo(t *testing.T) {
	const path = "../../ui/packages/tenant-kit-ui/src/lib/patterns/password.ts"
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	m := regexp.MustCompile(`(?m)^export const MIN_PASSWORD_LENGTH = (\d+);$`).FindSubmatch(src)
	if m == nil {
		t.Fatalf("%s: no `export const MIN_PASSWORD_LENGTH = <n>;`", path)
	}
	n, err := strconv.Atoi(string(m[1]))
	if err != nil {
		t.Fatal(err)
	}
	if n != local.MinPasswordLen {
		t.Errorf("MIN_PASSWORD_LENGTH = %d in %s, local.MinPasswordLen = %d", n, path, local.MinPasswordLen)
	}
}
