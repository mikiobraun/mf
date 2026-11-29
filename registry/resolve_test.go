package registry

import (
	"testing"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.PutEndpoint(Endpoint{Name: "anthropic", URL: "https://api.anthropic.com"})
	s.PutEndpoint(Endpoint{Name: "bifrost", URL: "https://bifrost.example/v1"})
	s.PutModel(Model{Name: "fast", Endpoint: "anthropic", Model: "claude-haiku-4-5", Tags: []string{"coding", "cheap"}})
	s.PutModel(Model{Name: "smart", Endpoint: "anthropic", Model: "claude-opus-4-6", Tags: []string{"research", "coding"}})
	return s
}

func TestResolveAlias(t *testing.T) {
	s := testStore(t)
	ref, err := Resolve(s, "fast")
	if err != nil {
		t.Fatal(err)
	}
	if ref.ModelID != "claude-haiku-4-5" || ref.Endpoint.Name != "anthropic" || !ref.Entry {
		t.Fatalf("got %+v", ref)
	}
}

func TestResolveEndpointSlashModel(t *testing.T) {
	s := testStore(t)
	// The model ID itself contains slashes; only the first one separates
	// the endpoint name.
	ref, err := Resolve(s, "bifrost/gemini/gemini-2.5-flash")
	if err != nil {
		t.Fatal(err)
	}
	if ref.ModelID != "gemini/gemini-2.5-flash" {
		t.Errorf("ModelID = %q, want gemini/gemini-2.5-flash", ref.ModelID)
	}
	if ref.Endpoint.Name != "bifrost" {
		t.Errorf("Endpoint = %q, want bifrost", ref.Endpoint.Name)
	}
	if ref.Entry {
		t.Error("direct reference should not be marked as a stored entry")
	}
}

func TestResolveTagPicksFirstAndReportsRest(t *testing.T) {
	s := testStore(t)
	ref, err := Resolve(s, "@coding")
	if err != nil {
		t.Fatal(err)
	}
	if ref.Name != "fast" {
		t.Errorf("Name = %q, want fast (first in file order)", ref.Name)
	}
	if len(ref.TagMatches) != 1 || ref.TagMatches[0] != "smart" {
		t.Errorf("TagMatches = %v, want [smart]", ref.TagMatches)
	}
}

func TestResolveErrors(t *testing.T) {
	s := testStore(t)
	for _, addr := range []string{"", "nope", "@nosuchtag", "unknownep/model", "bifrost/"} {
		if _, err := Resolve(s, addr); err == nil {
			t.Errorf("Resolve(%q) succeeded, want error", addr)
		}
	}
}

func TestAliasWinsOverEndpointSlashModel(t *testing.T) {
	s := testStore(t)
	s.PutModel(Model{Name: "bifrost/weird", Endpoint: "anthropic", Model: "aliased"})
	ref, err := Resolve(s, "bifrost/weird")
	if err != nil {
		t.Fatal(err)
	}
	if ref.ModelID != "aliased" {
		t.Errorf("ModelID = %q, want aliased (the alias should win)", ref.ModelID)
	}
}
