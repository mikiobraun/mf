package cmd

import (
	"reflect"
	"strings"
	"testing"

	"github.com/mikiobraun/mf/registry"
)

func secretsOf(t *testing.T, dir string) []registry.Secret {
	t.Helper()
	s, err := registry.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s.Secrets.Secrets
}

func TestKeyCommandOnEndpointReplacesTheStoredKey(t *testing.T) {
	dir := scriptingStore(t) // gw has key sk-secret

	out, err := runIn(t, "--config", dir, "key", "command", "gw", "--", "pass", "show", "llm/gw")
	if err != nil {
		t.Fatal(err)
	}
	if out != "set key command for endpoint gw: pass show llm/gw\n" {
		t.Errorf("printed %q", out)
	}
	want := []registry.Secret{{Endpoint: "gw", Command: []string{"pass", "show", "llm/gw"}}}
	if got := secretsOf(t, dir); !reflect.DeepEqual(got, want) {
		t.Errorf("secrets = %+v, want %+v", got, want)
	}
}

func TestKeyCommandOnAliasIsModelScoped(t *testing.T) {
	dir := scriptingStore(t)
	if _, err := runIn(t, "--config", dir, "key", "command", "fast", "--", "echo", "model-key"); err != nil {
		t.Fatal(err)
	}
	out, err := runIn(t, "--config", dir, "get", "fast", "key")
	if err != nil {
		t.Fatal(err)
	}
	if out != "model-key\n" {
		t.Errorf("get fast key = %q, want the command's output", out)
	}
	// The endpoint key is untouched.
	if got := secretsOf(t, dir); len(got) != 2 || got[0].Key != "sk-secret" {
		t.Errorf("secrets = %+v", got)
	}
}

func TestKeyCommandNeedsTheDash(t *testing.T) {
	dir := scriptingStore(t)
	for _, args := range [][]string{
		{"key", "command", "gw", "pass"},
		{"key", "command", "gw", "extra", "--", "pass"},
	} {
		_, err := runIn(t, append([]string{"--config", dir}, args...)...)
		if err == nil || !strings.Contains(err.Error(), "then -- and the command") {
			t.Errorf("%v: got %v", args, err)
		}
	}
}

func TestKeySetAndRemove(t *testing.T) {
	dir := scriptingStore(t)
	if _, err := runIn(t, "--config", dir, "key", "set", "local", "lk"); err != nil {
		t.Fatal(err)
	}
	if out, _ := runIn(t, "--config", dir, "get", "llama", "key"); out != "lk\n" {
		t.Errorf("get llama key = %q", out)
	}
	if _, err := runIn(t, "--config", dir, "key", "remove", "local"); err != nil {
		t.Fatal(err)
	}
	if _, err := runIn(t, "--config", dir, "key", "remove", "local"); err == nil || !strings.Contains(err.Error(), "no key stored for endpoint local") {
		t.Errorf("second remove: got %v", err)
	}
}

func TestKeyTargetMustExistAndBeUnambiguous(t *testing.T) {
	dir := scriptingStore(t)
	if _, err := runIn(t, "--config", dir, "key", "set", "nope", "k"); err == nil || !strings.Contains(err.Error(), "no endpoint or model alias") {
		t.Errorf("unknown target: got %v", err)
	}

	s, err := registry.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.PutModel(registry.Model{Name: "gw", Endpoint: "local", Model: "x"})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := runIn(t, "--config", dir, "key", "set", "gw", "k"); err == nil || !strings.Contains(err.Error(), "both an endpoint and a model alias") {
		t.Errorf("ambiguous target: got %v", err)
	}
}

func TestKeyCommandFailureStopsGet(t *testing.T) {
	dir := scriptingStore(t)
	if _, err := runIn(t, "--config", dir, "key", "command", "gw", "--", "false"); err != nil {
		t.Fatal(err)
	}
	if _, err := runIn(t, "--config", dir, "get", "fast", "key"); err == nil || !strings.Contains(err.Error(), `key command "false"`) {
		t.Errorf("got %v", err)
	}
	// Display never runs the command, so it still reports a key.
	out, err := runIn(t, "--config", dir, "get", "fast", "--json")
	if err != nil || !strings.Contains(out, `"has_key": true`) {
		t.Errorf("get --json: %q, %v", out, err)
	}
}
