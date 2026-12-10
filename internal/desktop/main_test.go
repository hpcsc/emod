//go:build unit

package desktop_test

import (
	"os"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestMain(m *testing.M) {
	// tests must not read or write the OS credential store of the developer
	keyring.MockInit()
	os.Exit(m.Run())
}
