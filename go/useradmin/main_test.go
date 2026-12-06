package useradmin_test

import (
	"os"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
)

func TestMain(m *testing.M) { os.Exit(kittest.Main(m)) }
