package licences

import (
	"flag"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

var (
	update      = flag.Bool("update", false, "write licences.txt anew")
	licenceName = regexp.MustCompile(`(?i)^(licen[cs]e|copying|notice)(\.txt|\.md)?$`)
	newItem     = regexp.MustCompile(`^([*-]|\d+[.)]|\([a-z]\))`) // a list item or a ruler
)

const intro = `Licences of the software inside Open Bedrock Connect

Each part first names programs and their authors, then the terms they share. Most of them are in both the Debian program and the Android app.`

// The Android app's libraries, by hand: Go doesn't know them. All have the Apache License 2.0.
var androidLibraries = []string{
	"AndroidX with Jetpack Compose, Copyright The Android Open Source Project",
	"Kotlin standard library, Copyright 2010-2024 JetBrains s.r.o. and Kotlin Programming Language contributors",
	"kotlinx.coroutines, Copyright 2016-2024 JetBrains s.r.o and contributors",
	"kotlinx.serialization, Copyright 2017-2019 JetBrains s.r.o and respective authors and developers",
	"JetBrains annotations, Copyright 2000-2021 JetBrains s.r.o.",
	"Guava ListenableFuture, Copyright The Guava Authors",
	"JSpecify, Copyright 2018-2020 The JSpecify Authors",
}

// The Mozilla Public License asks to say where the source is.
const certificates = `List of trusted certificate authorities, in golang.org/x/crypto/x509roots/fallback

It is made from the file certdata.txt of Mozilla's NSS, which has the Mozilla Public License 2.0: https://mozilla.org/MPL/2.0/
Get the file here: https://raw.githubusercontent.com/mozilla/nss/refs/heads/master/lib/ckfw/builtins/certdata.txt`

// It fails when a library came, went or changed its licence.
func TestTextFitsTheLibraries(t *testing.T) {
	want := makeText(t)
	if *update {
		if err := os.WriteFile("licences.txt", []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	} else if Text != want {
		t.Fatal("licences.txt is out of date. Run: go test ./licences -update")
	}
}

func makeText(t *testing.T) string {
	type part struct {
		names []string
		terms string
	}
	var parts []*part
	add := func(name, licence string) {
		authors, terms := split(licence)
		i := slices.IndexFunc(parts, func(p *part) bool { return sameTerms(p.terms, terms) })
		if i < 0 {
			i = len(parts)
			parts = append(parts, &part{terms: terms})
		}
		parts[i].names = append(parts[i].names, strings.Join(append([]string{name}, authors...), ", "))
	}
	for _, f := range licenceFiles(t) {
		name, file, _ := strings.Cut(f, "\t")
		add(name, read(t, file))
	}
	add("Go", read(t, filepath.Join(goTool(t, nil, "env", "GOROOT"), "LICENSE")))
	add("DM Sans, the font", read(t, "../android/app/src/main/assets/dm-sans-LICENSE.txt"))
	apache := slices.IndexFunc(parts, func(p *part) bool { return strings.HasPrefix(p.terms, "Apache License") })
	parts[apache].names = append(parts[apache].names, androidLibraries...)

	line := "\n\n" + strings.Repeat("=", 40) + "\n\n"
	text := intro
	for _, p := range parts {
		text += line + strings.Join(p.names, "\n") + "\n\n" + unwrap(p.terms)
	}
	return text + line + certificates + "\n"
}

// licenceFiles finds the licence files of all libraries in the programs we publish, as "library\tfile".
func licenceFiles(t *testing.T) []string {
	var files []string
	for _, target := range []struct{ system, cgo, packages string }{
		{"linux", "0", "../cmd/obc"},
		{"android", "1", "../mobile golang.org/x/mobile/bind/java golang.org/x/mobile/bind/seq"}, // gomobile adds the last two
	} {
		args := append([]string{"list", "-deps", "-f", "{{with .Module}}{{.Path}}\t{{.Dir}}\t{{end}}{{.Dir}}"}, strings.Fields(target.packages)...)
		for _, line := range strings.Split(goTool(t, []string{"GOOS=" + target.system, "GOARCH=arm64", "CGO_ENABLED=" + target.cgo}, args...), "\n") {
			f := strings.Split(strings.TrimSpace(line), "\t")
			if len(f) != 3 {
				continue // a package of Go itself
			}
			for dir := f[2]; ; dir = filepath.Dir(dir) { // folders inside a library can have a licence of their own
				rel, err := filepath.Rel(f[1], dir)
				if err != nil {
					t.Fatal(err)
				}
				entries, err := os.ReadDir(dir)
				if err != nil {
					t.Fatal(err)
				}
				before := len(files)
				for _, e := range entries {
					if licenceName.MatchString(e.Name()) {
						files = append(files, path.Join(f[0], filepath.ToSlash(rel))+"\t"+filepath.Join(dir, e.Name()))
					}
				}
				if rel == "." {
					if len(files) == before {
						t.Errorf("%s has no licence file", f[0])
					}
					break
				}
			}
		}
	}
	slices.Sort(files)
	return slices.Compact(files)
}

// split takes the authors out of the top of a licence, so that libraries with the same terms can share them.
func split(licence string) (authors []string, terms string) {
	lines := strings.Split(strings.TrimSpace(licence), "\n")
	title := ""
	for i, line := range lines {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "Copyright"):
			authors = append(authors, line)
		case i == 0:
			title = line + "\n\n"
		case line != "":
			return authors, title + strings.Join(lines[i:], "\n")
		}
	}
	return authors, title
}

// unwrap joins lines that were only broken at a fixed width, so that the text fits every screen.
func unwrap(text string) string {
	out, last := "", ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if len(last) >= 50 && !strings.HasSuffix(last, "-") && line != "" && !newItem.MatchString(line) {
			out += " " + line
		} else {
			out += "\n" + line
		}
		last = line
	}
	return strings.TrimSpace(out)
}

func sameTerms(a, b string) bool {
	words := func(s string) string {
		s, _, _ = strings.Cut(strings.Join(strings.Fields(s), " "), "END OF TERMS") // after it, the Apache License has only a template
		return s
	}
	return words(a) == words(b)
}

func read(t *testing.T, file string) string {
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if utf8.Valid(b) {
		return strings.ReplaceAll(string(b), "\r\n", "\n")
	}
	latin1 := make([]rune, len(b)) // go-gl/mathgl
	for i, c := range b {
		latin1[i] = rune(c)
	}
	return string(latin1)
}

func goTool(t *testing.T, env []string, args ...string) string {
	cmd := exec.Command("go", args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}
