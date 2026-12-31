//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
)

// compilerRoot sets TEALGO_ROOT to the module of the compiler that go.mod names.
var compilerRoot = sync.OnceValue(func() error {
	cmd := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/AlgoNode/tealgo")
	cmd.Dir = os.Getenv("GOAVM_ROOT")
	out, err := cmd.Output()
	if err != nil {
		return err
	}
	return os.Setenv("TEALGO_ROOT", strings.TrimSpace(string(out)))
})

// imported reads a package that a contract imports: one of the standard library
// from the module of the compiler, any other from this repository.
func imported(t *testing.T, name, digest string) []byte {
	t.Helper()
	if !strings.HasPrefix(name, "stdlib/") {
		return read(t, "GOAVM_ROOT", name, digest)
	}
	check(t, compilerRoot())
	return read(t, "TEALGO_ROOT", name, digest)
}
