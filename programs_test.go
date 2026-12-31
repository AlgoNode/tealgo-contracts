// SPDX-License-Identifier: MIT

// Package contracts has tests for all translated contracts, see README.md.
package contracts

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	_ "github.com/AlgoNode/tealgo-contracts/internal/nofallback"
	"github.com/AlgoNode/tealgo/compiler"
)

var write = flag.Bool("write", false, "give the READMEs the digests of this compiler")

// A line of the table in a README: a link to the source, the options, and the
// digest of the approval program or of a program that signs.
var program = regexp.MustCompile("(?m)^\\| \\[[^\\]]*\\]\\(([\\w./]+\\.go)\\) \\| (?:none|`([^`]*)`) \\| `([0-9a-f]{64})` \\|")

// contractFile has the marker of a contract. Other files are packages.
var contractFile = regexp.MustCompile(`(?m)^//tealgo:(app|lsig)\b`)

// TestPrograms builds every contract for AVM 14 and compares the digest with the
// README of its project. No contract may be missing there.
func TestPrograms(t *testing.T) {
	if testing.Short() {
		t.Skip("builds all contracts")
	}
	readmes, err := filepath.Glob("*/*/README.md")
	if err != nil || len(readmes) == 0 {
		t.Fatalf("%d READMEs, %v", len(readmes), err)
	}
	for _, readme := range readmes {
		t.Run(filepath.Dir(readme), func(t *testing.T) {
			t.Parallel()
			text, err := os.ReadFile(readme)
			if err != nil {
				t.Fatal(err)
			}
			listed, now := map[string]bool{}, string(text)
			for _, m := range program.FindAllStringSubmatch(string(text), -1) {
				file := path.Join(filepath.ToSlash(filepath.Dir(readme)), m[1])
				listed[file] = true
				if got := digest(t, file, m[2]); got != m[3] {
					now = strings.Replace(now, m[0], strings.Replace(m[0], m[3], got, 1), 1)
					if !*write {
						t.Errorf("%s %s: the program is %s, the README says %s", file, m[2], got, m[3])
					}
				}
			}
			if *write && now != string(text) {
				if err := os.WriteFile(readme, []byte(now), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			for _, pattern := range []string{"*.go", "*/*.go"} {
				files, _ := filepath.Glob(filepath.Join(filepath.Dir(readme), pattern))
				for _, file := range files {
					source, err := os.ReadFile(file)
					if err != nil {
						t.Fatal(err)
					}
					if contractFile.Match(source) && !listed[filepath.ToSlash(file)] && !helper(file) {
						t.Errorf("%s has no line for %s", readme, file)
					}
				}
			}
		})
	}
}

// helper tells whether a contract only serves the tests of its project.
func helper(file string) bool { return strings.Contains(filepath.ToSlash(file), "/fixtures/") }

func digest(t *testing.T, file, options string) string {
	t.Helper()
	source, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	for _, option := range strings.Fields(strings.ReplaceAll(options, "-D ", "")) {
		name, value, _ := strings.Cut(option, "=")
		values[name] = value
	}
	built, err := compiler.BuildWith(file, source, compiler.Options{Templates: values, Module: compiler.ModuleOf(file)})
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	code, ok := built.Files["approval.bin"]
	if !ok {
		code = built.Files["program.bin"]
	}
	if len(code) == 0 {
		t.Fatalf("%s: no program among %d files", file, len(built.Files))
	}
	sum := sha256.Sum256(code)
	return hex.EncodeToString(sum[:])
}
