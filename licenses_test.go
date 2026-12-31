package contracts

import (
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

// TestLicenses keeps LICENSES.tsv complete: every file and every Go module has a
// row, and the row of a file has the license that its first line names.
func TestLicenses(t *testing.T) {
	for _, problem := range unlicensed(t, os.DirFS(".")) {
		t.Error(problem)
	}

	// Planted gaps.
	for name, c := range map[string]struct{ file, text, want string }{
		"complete":        {"a/x.go", "// SPDX-License-Identifier: MIT\n\npackage x\n", ""},
		"unknown file":    {"b.go", "package x\n", "b.go: no license"},
		"another license": {"a/x.go", "// SPDX-License-Identifier: GPL-3.0-only\n\npackage x\n", "a/x.go: is under GPL-3.0-only, and LICENSES.tsv says MIT"},
		"other work":      {"a/x.go", "// SPDX-License-Identifier: MIT\n// Derived from X.\n\npackage x\n", "a/x.go: derives from other work and has our license"},
		"no such text":    {"LICENSES.tsv", "*\tMIT\tNONE\n", "LICENSES.tsv: no text NONE"},
		"unknown module":  {"go.mod", "module x\n\nrequire example.com/m v1.0.0\n", "go.mod: no license for example.com/m"},
	} {
		tree := fstest.MapFS{"LICENSE": {}, "go.mod": {}, "a/x.go": {}, "LICENSES.tsv": {Data: []byte("LICENSES.tsv\tMIT\tLICENSE\nLICENSE\tMIT\tLICENSE\ngo.mod\tMIT\tLICENSE\na/x.go\tMIT\tLICENSE\n")}}
		tree[c.file] = &fstest.MapFile{Data: []byte(c.text)}
		if got := strings.Join(unlicensed(t, tree), "; "); (got == "") != (c.want == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

var (
	spdx    = regexp.MustCompile(`(?m)^(?://|#) SPDX-License-Identifier: (.*)$`)
	derives = regexp.MustCompile(`(?m)^(?://|#) (?:Derived from|Quotes) `)
	modules = regexp.MustCompile(`(?m)^(?:require )?\s*([a-z0-9.-]+\.[a-z]+/\S+) v\S+`)
)

func unlicensed(t *testing.T, tree fs.FS) (problems []string) {
	t.Helper()
	list, err := fs.ReadFile(tree, "LICENSES.tsv")
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string][]string{}
	for line := range strings.Lines(string(list)) {
		if strings.HasPrefix(line, "#") {
			continue
		}
		cells := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(cells) != 3 || cells[1] == "" {
			t.Fatalf("LICENSES.tsv: %q", line)
		}
		rows[cells[0]] = cells
		if strings.HasPrefix(cells[0], "go ") {
			continue
		}
		for _, name := range []string{cells[0], cells[2]} {
			if _, err := fs.Stat(tree, name); err != nil && !strings.Contains(name, "*") {
				problems = append(problems, "LICENSES.tsv: no text "+name)
			}
		}
	}
	err = fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == ".git" || name == "out" || name == "originals" { // what .gitignore names
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		row := rows[name]
		if row == nil && rows["*"] == nil {
			problems = append(problems, name+": no license")
			return nil
		}
		data, err := fs.ReadFile(tree, name)
		if err != nil {
			return err
		}
		if m := spdx.FindStringSubmatch(string(data)); m != nil && path.Base(name) != "licenses_test.go" {
			if m[1] != row[1] {
				problems = append(problems, name+": is under "+m[1]+", and LICENSES.tsv says "+row[1])
			} else if derives.Match(data) && row[2] == "LICENSE" {
				problems = append(problems, name+": derives from other work and has our license")
			}
		}
		if path.Base(name) == "go.mod" {
			for _, m := range modules.FindAllStringSubmatch(string(data), -1) {
				if !strings.HasPrefix(m[1], "github.com/AlgoNode/tealgo") && rows["go "+m[1]] == nil {
					problems = append(problems, name+": no license for "+m[1])
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return problems
}
