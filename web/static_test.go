package web

import (
	"html"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/gamingbalha/OpenBedrockConnect/core"
)

func TestStaticFilesServed(t *testing.T) {
	e := newTestEnv(t)
	page := e.do("GET", "/", "")
	if page.Code != 200 || !strings.HasPrefix(page.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("GET /: %d %s", page.Code, page.Header().Get("Content-Type"))
	}
	html := page.Body.String()
	if !strings.Contains(html, `<script src="/app.js"`) || !strings.Contains(html, `href="/style.css"`) {
		t.Fatal("page does not load app.js and style.css")
	}
	if !strings.Contains(html, `<link rel="icon" href="/favicon.svg"`) {
		t.Error("page has no icon for the browser tab")
	}
	// The CSP blocks inline code and styles, and the page must work offline.
	if regexp.MustCompile(`<script>|<script [^>]*>[^<]`).MatchString(html) || strings.Contains(html, `style="`) || strings.Contains(html, "<style") {
		t.Fatal("inline script or style in index.html")
	}
	loads := regexp.MustCompile(`<a [^>]*>|<pre[^>]*>[^<]*</pre>`).ReplaceAllString(html, "") // links and commands may lead out, but nothing is loaded from there
	if strings.Contains(loads, "http://") || strings.Contains(loads, "https://") {
		t.Fatal("index.html loads something from outside")
	}
	for path, ctype := range map[string]string{"/app.js": "javascript", "/style.css": "text/css", "/favicon.svg": "image/svg+xml"} {
		w := e.do("GET", path, "")
		if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), ctype) {
			t.Errorf("%s: %d %s", path, w.Code, w.Header().Get("Content-Type"))
		}
	}
	css := e.do("GET", "/style.css", "").Body.String()
	for _, bad := range []string{"http", "data:", "@import"} {
		if strings.Contains(css, bad) {
			t.Errorf("style.css contains %q, which the CSP blocks", bad)
		}
	}
	// The page shows text from other servers, so nothing may turn text into code.
	js := e.do("GET", "/app.js", "").Body.String()
	if strings.Contains(js, "innerHTML") || strings.Contains(js, "eval(") {
		t.Fatal("app.js uses innerHTML or eval")
	}
}

func TestFontShipsWithLicense(t *testing.T) {
	e := newTestEnv(t)
	if w := e.do("GET", "/dm-sans-latin-wght-normal.woff2", ""); w.Code != 200 || !strings.HasPrefix(w.Body.String(), "wOF2") {
		t.Errorf("font: %d", w.Code)
	}
	if w := e.do("GET", "/dm-sans-LICENSE.txt", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "SIL Open Font License") {
		t.Errorf("font license: %d", w.Code)
	}
}

// Most libraries ask that their licence comes with the program.
func TestLicencesServedWithoutLogin(t *testing.T) {
	e := newTestEnv(t)
	w := e.do("GET", "/licences.txt", "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatalf("%d %s", w.Code, w.Header().Get("Content-Type"))
	}
	if !strings.Contains(w.Body.String(), "The Pion community") {
		t.Error("the text does not name the libraries")
	}
	if !strings.Contains(e.do("GET", "/", "").Body.String(), `href="/licences.txt"`) {
		t.Error("the page has no link to the licences")
	}
}

// There is no build step that would notice a typo, so check that app.js only
// asks for elements index.html has.
func TestScriptFindsItsElements(t *testing.T) {
	e := newTestEnv(t)
	html, js := e.do("GET", "/", "").Body.String(), e.do("GET", "/app.js", "").Body.String()
	for _, c := range []struct{ kind, use, def string }{
		{"id", `\$\("([\w-]+)"\)`, `\bid="%s"`},
		{"class", `\bq\("\.([\w-]+)"\)`, `\bclass="([^"]* )?%s[ "]`},
	} {
		used := regexp.MustCompile(c.use).FindAllStringSubmatch(js, -1)
		if len(used) < 5 {
			t.Fatalf("found only %d uses of a %s in app.js, is the pattern outdated?", len(used), c.kind)
		}
		for _, m := range used {
			if !regexp.MustCompile(strings.Replace(c.def, "%s", m[1], 1)).MatchString(html) {
				t.Errorf("app.js uses %s %q, but index.html has none", c.kind, m[1])
			}
		}
	}
}

// The window "How to update" must give the same commands as the guide.
func TestUpdateCommandsAreThoseOfTheGuide(t *testing.T) {
	readme, err := os.ReadFile("../README.md")
	if err != nil {
		t.Fatal(err)
	}
	guide := regexp.MustCompile("(?s)```bash\n(mkdir -p /root/obc .*?)\n```").FindStringSubmatch(string(readme))
	page := regexp.MustCompile(`<pre id="update-command">([^<]*)</pre>`).FindStringSubmatch(newTestEnv(t).do("GET", "/", "").Body.String())
	if guide == nil || page == nil {
		t.Fatalf("commands found in the guide: %v, in the page: %v", guide != nil, page != nil)
	}
	if got := html.UnescapeString(page[1]); got != guide[1] {
		t.Errorf("page:\n%s\nguide:\n%s", got, guide[1])
	}
}

// A row says what is wrong. Whether an update helps is only known to the banner above.
func TestScriptKnowsTheHintAboutNewerConsoles(t *testing.T) {
	m := regexp.MustCompile(`HINT_NEWER = "([^"]+)"`).FindStringSubmatch(newTestEnv(t).do("GET", "/app.js", "").Body.String())
	if m == nil || !strings.Contains(core.HintConsoleNewer, m[1]) {
		t.Errorf("app.js looks for %q in %q", m, core.HintConsoleNewer)
	}
	if strings.Contains(core.HintConsoleNewer, "Update") {
		t.Errorf("the hint promises an update: %q", core.HintConsoleNewer)
	}
}
