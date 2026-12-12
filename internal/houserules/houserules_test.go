package houserules

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/risadams/inkling/internal/about"
)

// root is the repository's top folder, as seen from this package.
var root = filepath.Join("..", "..")

func read(t *testing.T, path ...string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(append([]string{root}, path...)...))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// find returns the first capture of pattern in the named file.
func find(t *testing.T, pattern string, path ...string) string {
	t.Helper()
	match := regexp.MustCompile(pattern).FindStringSubmatch(read(t, path...))
	if match == nil {
		t.Fatalf("%s: nothing matches %s", filepath.Join(path...), pattern)
	}
	return match[1]
}

// The line of go.mod that says which Wails this is.
const wailsInGoMod = `(?m)^(?:require\s+)?\s*github\.com/wailsapp/wails/v3\s+(v\S+)`

// Wails is pinned to an exact version (ADR 0001), and it comes in two halves: the Go module
// and the npm package the page talks to it with. The two are released together under one
// version number, and one updated without the other is a mismatch nothing else would catch.
func TestWailsIsOneVersionOnBothSides(t *testing.T) {
	module := find(t, wailsInGoMod, "go.mod")

	var manifest struct {
		Dependencies map[string]string `json:"dependencies"`
	}
	if err := json.Unmarshal([]byte(read(t, "frontend", "package.json")), &manifest); err != nil {
		t.Fatal(err)
	}
	// An exact version, so no "^" or "~": a range would let the two drift apart.
	if got := "v" + manifest.Dependencies["@wailsio/runtime"]; got != module {
		t.Errorf("frontend/package.json has @wailsio/runtime %q, but go.mod has Wails %s: they must be the same exact version",
			manifest.Dependencies["@wailsio/runtime"], module)
	}

	var lock struct {
		Packages map[string]struct {
			Version string `json:"version"`
		} `json:"packages"`
	}
	if err := json.Unmarshal([]byte(read(t, "frontend", "package-lock.json")), &lock); err != nil {
		t.Fatal(err)
	}
	if got := "v" + lock.Packages["node_modules/@wailsio/runtime"].Version; got != module {
		t.Errorf("frontend/package-lock.json installs @wailsio/runtime %s, but go.mod has Wails %s: run npm install in frontend/",
			strings.TrimPrefix(got, "v"), module)
	}
}

// The work lives in plain packages under internal/, and only the shell in main.go knows about
// Wails (ADR 0001). That is what keeps the shell replaceable.
func TestInternalPackagesDoNotImportWails(t *testing.T) {
	internal := filepath.Join(root, "internal")
	err := filepath.WalkDir(internal, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if strings.HasPrefix(imported, "github.com/wailsapp/wails/") {
				name, _ := filepath.Rel(root, path)
				t.Errorf("%s imports %s: packages under internal/ stay independent of the shell", filepath.ToSlash(name), imported)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The identifier is hard to change once anyone has run a build: the keychain, notifications
// and the data folder all hang off it (docs/PLAN.md, House rules). The Go code has it in
// about.Identifier, and the bundles and installers get it from the build assets.
func TestIdentifierIsTheSameEverywhere(t *testing.T) {
	bundle := `<key>CFBundleIdentifier</key>\s*<string>([^<]*)</string>`
	places := map[string]string{
		"build/config.yml":                 find(t, `(?m)^\s*productIdentifier:\s*"([^"]*)"`, "build", "config.yml"),
		"build/darwin/Info.plist":          find(t, bundle, "build", "darwin", "Info.plist"),
		"build/darwin/Info.dev.plist":      find(t, bundle, "build", "darwin", "Info.dev.plist"),
		"build/windows/wails.exe.manifest": find(t, `<assemblyIdentity type="win32" name="([^"]*)" version=`, "build", "windows", "wails.exe.manifest"),
	}
	for place, got := range places {
		if got != about.Identifier {
			t.Errorf("%s has the identifier %q, but about.Identifier is %q", place, got, about.Identifier)
		}
	}
}

// `wails3 task common:update:build-assets` rewrites the Linux package's description from its
// own template, which has the packager fill in the maintainer from the committer's name and
// email address, and names another project's licence and site. No address goes into anything
// Inkling publishes (docs/PLAN.md, House rules).
func TestLinuxPackageNamesNoAddress(t *testing.T) {
	for line := range strings.Lines(read(t, "build", "linux", "nfpm", "nfpm.yaml")) {
		key, value, found := strings.Cut(line, ":")
		if !found || strings.HasPrefix(strings.TrimSpace(key), "#") {
			continue
		}
		value = strings.TrimSpace(value)
		switch key {
		case "maintainer":
			if strings.ContainsAny(value, "@$") {
				t.Errorf("build/linux/nfpm/nfpm.yaml: maintainer is %s: it must be a name, with no address and nothing read from the environment", value)
			}
		case "license":
			if value != `"Apache-2.0"` {
				t.Errorf("build/linux/nfpm/nfpm.yaml: license is %s, and Inkling's is Apache-2.0", value)
			}
		case "homepage":
			if value != `"https://github.com/risadams/inkling"` {
				t.Errorf("build/linux/nfpm/nfpm.yaml: homepage is %s, not Inkling's repository", value)
			}
		}
	}
}

// requiredModules returns the path of every module go.mod requires, directly or not.
func requiredModules(t *testing.T) []string {
	t.Helper()
	var modules []string
	block := false
	for line := range strings.Lines(read(t, "go.mod")) {
		line = strings.TrimSpace(line)
		switch {
		case line == "require (":
			block = true
			continue
		case line == ")":
			block = false
			continue
		case !block && !strings.HasPrefix(line, "require "):
			continue
		}
		fields := strings.Fields(strings.TrimPrefix(line, "require "))
		if len(fields) >= 2 && fields[0] != "//" {
			modules = append(modules, fields[0])
		}
	}
	if len(modules) == 0 {
		t.Fatal("go.mod: found no required modules")
	}
	return modules
}

// A row of a table in THIRD-PARTY-NOTICES.md: a link whose text is the name, then the
// licence's SPDX name, then the copyright line. The frontend's build reads the same rows
// (frontend/src/lib/licenceRecord.ts).
var noticeRow = regexp.MustCompile(`^\| \[([^\]]+)\]\([^)]+\) \| ([^|]+) \| [^|]+ \|`)

// recorded returns what the table under one heading of THIRD-PARTY-NOTICES.md names, with the
// licence it gives for each.
func recorded(t *testing.T, heading string) map[string]string {
	t.Helper()
	_, section, found := strings.Cut(read(t, "THIRD-PARTY-NOTICES.md"), "\n## "+heading+"\n")
	if !found {
		t.Fatalf("THIRD-PARTY-NOTICES.md has no section headed %q", heading)
	}
	section, _, _ = strings.Cut(section, "\n## ")

	rows := map[string]string{}
	lines := 0
	for line := range strings.Lines(section) {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		// A table's first two lines are its column names and the rule under them.
		if lines++; lines <= 2 {
			continue
		}
		row := noticeRow.FindStringSubmatch(line)
		if row == nil {
			t.Errorf("THIRD-PARTY-NOTICES.md, %s: a row must be a link, a licence and a copyright line, or nothing can check it:\n%s", heading, line)
			continue
		}
		name, licence := row[1], strings.TrimSpace(row[2])
		if _, twice := rows[name]; twice {
			t.Errorf("THIRD-PARTY-NOTICES.md, %s: %s has two rows", heading, name)
		}
		rows[name] = licence
	}
	if len(rows) == 0 {
		t.Fatalf("THIRD-PARTY-NOTICES.md: the table under %q has no rows", heading)
	}
	return rows
}

// Every module in go.mod is compiled into some build of Inkling, so each has its licence on
// record (docs/PLAN.md, House rules), and the record names no module Inkling has stopped
// using. The frontend's build does the same for the packages in the page.
func TestEveryGoModuleHasItsLicenceOnRecord(t *testing.T) {
	rows := recorded(t, "Go modules")
	required := requiredModules(t)
	for _, module := range required {
		if _, found := rows[module]; !found {
			t.Errorf("go.mod requires %s, and THIRD-PARTY-NOTICES.md has no row for it under Go modules: read its licence file and add one", module)
		}
	}
	for module := range rows {
		if !slices.Contains(required, module) {
			t.Errorf("THIRD-PARTY-NOTICES.md has a row for %s under Go modules, and go.mod doesn't require it: remove the row", module)
		}
	}
}

// Inkling is given out under Apache-2.0 with other people's work inside it. These licences
// allow that and ask at most that their notice comes along: MIT-0 and the public domain,
// where SQLite is, ask for nothing. A dependency under any other one is a decision to make
// before it goes in: whether Inkling can carry it, and what it asks.
//
// OFL-1.1 is for fonts, accepted for the brand canvas's typefaces (2026-12-11): a font under it
// may go out inside software with its copyright and licence, as long as the font isn't sold on
// its own and a changed one doesn't keep the font's reserved name.
var acceptedLicences = []string{"Apache-2.0", "BSD-2-Clause", "BSD-3-Clause", "ISC", "MIT", "MIT-0", "OFL-1.1", "Public domain"}

func TestEveryRecordedLicenceIsOneInklingAccepts(t *testing.T) {
	notices := read(t, "THIRD-PARTY-NOTICES.md")
	for _, heading := range []string{"Go modules", "Packages in the page", "Work inside those"} {
		for name, licence := range recorded(t, heading) {
			if !slices.Contains(acceptedLicences, licence) {
				t.Errorf("THIRD-PARTY-NOTICES.md, %s: %s is under %q, which isn't a licence Inkling accepts (%s)",
					heading, name, licence, strings.Join(acceptedLicences, ", "))
				continue
			}
			// The notice a licence asks for includes its own words.
			if !strings.Contains(notices, "\n### "+licence+"\n") {
				t.Errorf("THIRD-PARTY-NOTICES.md, %s: %s is under %s, and the file has no \"### %s\" with that licence's words",
					heading, name, licence, licence)
			}
		}
	}
}

// Wails carries work by others under notices of its own, on both of its sides. Only a person
// reading the two packages can list that, so the record says which Wails was read, and a new
// Wails means reading again.
func TestWorkInsideWailsWasReadAtThisVersion(t *testing.T) {
	module := find(t, wailsInGoMod, "go.mod")
	readAt := find(t, `last read at Wails (v[0-9]+\.[0-9]+\.[0-9]+)`, "THIRD-PARTY-NOTICES.md")
	if readAt != module {
		t.Errorf("THIRD-PARTY-NOTICES.md lists the work inside Wails as last read at %s, and go.mod has Wails %s: "+
			"look for licence files and copyright comments inside the module and inside @wailsio/runtime, "+
			"bring \"Work inside those\" up to date, and change the version it names", readAt, module)
	}
}
