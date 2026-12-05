package update

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serveRelease(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	old := LatestReleaseURL
	LatestReleaseURL = srv.URL
	t.Cleanup(func() { LatestReleaseURL = old })
}

// The page address in the answer goes to the system's browser opener: only a
// page of the releases is passed on.
func TestLatestReleasePageAddress(t *testing.T) {
	const own = ReleasesPage + "/tag/v99.0.0"
	for addr, want := range map[string]string{
		own:                                    own,
		"file:///C:/Windows/System32/calc.exe": ReleasesPage + "/latest",
		"javascript:alert(1)":                  ReleasesPage + "/latest",
		"http://github.com/chobocho/choboterm/releases/tag/v1":        ReleasesPage + "/latest",
		"https://github.com.evil.example/chobocho/choboterm/releases": ReleasesPage + "/latest",
		"https://github.com@evil.example/chobocho/choboterm/releases": ReleasesPage + "/latest",
		"https://github.com/someone/else/releases/tag/v1":             ReleasesPage + "/latest",
		"": ReleasesPage + "/latest",
	} {
		serveRelease(t, func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintf(w, `{"tag_name":"v99.0.0","html_url":%q}`, addr)
		})
		latest, page, err := LatestRelease()
		if err != nil || latest != "99.0.0" || page != want {
			t.Errorf("%q: latest %q, page %q, err %v", addr, latest, page, err)
		}
	}
}

// The answer was read to its end, however long.
func TestLatestReleaseAnswerIsLimited(t *testing.T) {
	serveRelease(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"body":"`)
		chunk := strings.Repeat("a", 1<<20)
		for i := 0; i < 16; i++ {
			if _, err := fmt.Fprint(w, chunk); err != nil {
				return
			}
		}
		fmt.Fprint(w, `","tag_name":"v1.0.0"}`)
	})
	if latest, _, err := LatestRelease(); err == nil {
		t.Errorf("a 16 MB answer was read to the end: %q", latest)
	}
}
