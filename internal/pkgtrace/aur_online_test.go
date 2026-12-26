package pkgtrace

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestMatchAURCatalog(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query()["arg[]"]; !reflect.DeepEqual(got, []string{"matching", "stale", "missing"}) {
			t.Errorf("queried packages: %v", got)
		}
		io.WriteString(w, `{"type":"multiinfo","resultcount":2,"results":[{"Name":"matching","Version":"1-1"},{"Name":"stale","Version":"2-1"}]}`)
	}))
	defer server.Close()

	makePackage := func(name, source string) *Package {
		p := newPackage("pacman", "system", name, name)
		p.Source, p.Version = ptr(source), ptr("1-1")
		return p
	}
	packages := []*Package{
		makePackage("matching", "foreign"),
		makePackage("stale", "foreign"),
		makePackage("missing", "foreign"),
		makePackage("official", "extra"),
		makePackage("local-evidence", "AUR"),
	}
	if err := matchAURCatalog(context.Background(), server.Client(), server.URL, packages, false); err != nil {
		t.Fatal(err)
	}
	for i, source := range []string{"AUR", "foreign", "foreign", "extra", "AUR"} {
		if str(packages[i].Source) != source {
			t.Errorf("%s source is %q, want %q", packages[i].Name, str(packages[i].Source), source)
		}
	}
	if packages[0].Confidence != "inferred" || packages[0].Frontend != nil {
		t.Fatalf("unexpected provenance: %+v", packages[0])
	}
}

func TestAURCatalogFailurePreservesForeign(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	p := newPackage("pacman", "system", "example", "example")
	p.Source, p.Version = ptr("foreign"), ptr("1-1")
	if err := matchAURCatalog(context.Background(), server.Client(), server.URL, []*Package{p}, false); err == nil || str(p.Source) != "foreign" {
		t.Fatalf("error=%v source=%s", err, str(p.Source))
	}
}

func TestAURCatalogNameMatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"type":"multiinfo","resultcount":1,"results":[{"Name":"example","Version":"2-1"}]}`)
	}))
	defer server.Close()
	p := newPackage("pacman", "system", "example", "example")
	p.Source, p.Version = ptr("foreign"), ptr("1-1")
	if err := matchAURCatalogWithCompare(context.Background(), server.Client(), server.URL, []*Package{p}, true, func(a, b string) int {
		if a == "1-1" && b == "2-1" {
			return -1
		}
		return 0
	}); err != nil {
		t.Fatal(err)
	}
	if str(p.Source) != "AUR" || p.Confidence != "unknown" || str(p.Version) != "1-1" {
		t.Fatalf("unexpected package: %+v", p)
	}
	if len(p.Evidence) == 0 || p.Evidence[len(p.Evidence)-1] != "listed by name in the online AUR catalog at version 2-1 (newer than installed 1-1)" {
		t.Fatalf("unexpected version comparison evidence: %+v", p.Evidence)
	}
	if _, err := parseOptions([]string{"list", "--aur-match", "name"}); err == nil {
		t.Fatal("name match requires an online opt-in")
	}
}

func TestAURCatalogMatchDefaultsToName(t *testing.T) {
	defaults, err := parseOptions([]string{"list", "--aur-online"})
	if err != nil || !defaults.aurMatchName {
		t.Fatalf("default options=%+v, err=%v", defaults, err)
	}
	exact, err := parseOptions([]string{"list", "--aur-online", "--aur-match", "version"})
	if err != nil || exact.aurMatchName {
		t.Fatalf("exact options=%+v, err=%v", exact, err)
	}
}
