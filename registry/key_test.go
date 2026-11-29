package registry

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mustKey fetches ref's key and fails the test on a fetch error.
func mustKey(t *testing.T, s *Store, ref *Ref) (string, bool) {
	t.Helper()
	key, ok, err := ref.Key(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	return key, ok
}

func TestKeyPrecedence(t *testing.T) {
	s := testStore(t)
	s.PutSecret("anthropic", "", "endpoint-key")

	ref, _ := Resolve(s, "fast")
	if key, ok := mustKey(t, s, ref); !ok || key != "endpoint-key" {
		t.Fatalf("endpoint key: got %q, %v", key, ok)
	}

	// A model-scoped secret beats the endpoint-wide one.
	s.PutSecret("anthropic", "fast", "model-key")
	if key, _ := mustKey(t, s, ref); key != "model-key" {
		t.Errorf("model-scoped key should win, got %q", key)
	}

	// The environment beats both.
	t.Setenv("MF_KEY_ANTHROPIC", "env-key")
	if key, _ := mustKey(t, s, ref); key != "env-key" {
		t.Errorf("env key should win, got %q", key)
	}
}

func TestDirectRefIgnoresModelScopedSecret(t *testing.T) {
	s := testStore(t)
	s.PutSecret("anthropic", "", "endpoint-key")
	s.PutSecret("anthropic", "fast", "model-key")

	// Addressing by endpoint/model is not the "fast" entry, so the
	// model-scoped secret must not apply.
	ref, err := Resolve(s, "anthropic/claude-haiku-4-5")
	if err != nil {
		t.Fatal(err)
	}
	if key, _ := mustKey(t, s, ref); key != "endpoint-key" {
		t.Errorf("got %q, want endpoint-key", key)
	}
}

func TestNoKeyConfigured(t *testing.T) {
	s := testStore(t)
	ref, _ := Resolve(s, "fast")
	if key, ok := mustKey(t, s, ref); ok {
		t.Errorf("expected no key, got %q", key)
	}
}

func TestKeyEnvVar(t *testing.T) {
	cases := map[string]string{
		"anthropic":  "MF_KEY_ANTHROPIC",
		"my-gateway": "MF_KEY_MY_GATEWAY",
		"local.1":    "MF_KEY_LOCAL_1",
	}
	for in, want := range cases {
		if got := KeyEnvVar(in); got != want {
			t.Errorf("KeyEnvVar(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestKeyCommandFirstLineIsKey(t *testing.T) {
	s := testStore(t)
	s.PutSecretCommand("anthropic", "", []string{"sh", "-c", "printf '  cmd-key  \\nsecond line\\n'"})
	ref, _ := Resolve(s, "fast")
	if key, ok := mustKey(t, s, ref); !ok || key != "cmd-key" {
		t.Errorf("got %q, %v; want cmd-key", key, ok)
	}
}

func TestKeyCommandRunsEveryFetch(t *testing.T) {
	// A helper handing out short-lived tokens must be asked each time, so a
	// long-running caller never holds an expired one.
	counter := filepath.Join(t.TempDir(), "n")
	s := testStore(t)
	s.PutSecretCommand("anthropic", "", []string{"sh", "-c", `echo x >> "$0"; wc -l < "$0"`, counter})
	ref, _ := Resolve(s, "fast")
	first, _ := mustKey(t, s, ref)
	second, _ := mustKey(t, s, ref)
	if first != "1" || second != "2" {
		t.Errorf("got %q then %q, want 1 then 2", first, second)
	}
}

func TestFetchWithUsesCallersStdio(t *testing.T) {
	s := testStore(t)
	s.PutSecretCommand("anthropic", "", []string{"sh", "-c", `read line; echo note >&2; echo "key-$line"`})
	ref, _ := Resolve(s, "fast")
	src, _ := ref.KeySource(s)
	var stderr bytes.Buffer
	key, err := src.FetchWith(context.Background(), strings.NewReader("from-stdin\n"), &stderr)
	if err != nil || key != "key-from-stdin" {
		t.Errorf("got %q, %v; want key-from-stdin", key, err)
	}
	if stderr.String() != "note\n" {
		t.Errorf("stderr = %q, want the command's note", stderr.String())
	}
}

func TestFetchWithNilStdio(t *testing.T) {
	s := testStore(t)
	s.PutSecretCommand("anthropic", "", []string{"sh", "-c", `cat; echo noise >&2; echo nil-key`})
	ref, _ := Resolve(s, "fast")
	src, _ := ref.KeySource(s)
	if key, err := src.FetchWith(context.Background(), nil, nil); err != nil || key != "nil-key" {
		t.Errorf("got %q, %v; want nil-key", key, err)
	}
}

func TestModelScopedCommandBeatsEndpointKey(t *testing.T) {
	s := testStore(t)
	s.PutSecret("anthropic", "", "endpoint-key")
	s.PutSecretCommand("anthropic", "fast", []string{"echo", "model-cmd-key"})
	ref, _ := Resolve(s, "fast")
	if key, _ := mustKey(t, s, ref); key != "model-cmd-key" {
		t.Errorf("got %q, want model-cmd-key", key)
	}
}

func TestKeyCommandFailureIsAnError(t *testing.T) {
	s := testStore(t)
	s.PutSecretCommand("anthropic", "", []string{"sh", "-c", "exit 3"})
	ref, _ := Resolve(s, "fast")
	_, ok, err := ref.Key(context.Background(), s)
	if err == nil || ok {
		t.Fatalf("want an error and ok=false, got ok=%v err=%v", ok, err)
	}
	if !strings.Contains(err.Error(), "sh -c exit 3") || !strings.Contains(err.Error(), "endpoint anthropic") {
		t.Errorf("error should name the command and the scope: %v", err)
	}
}

func TestKeyCommandEmptyOutputIsAnError(t *testing.T) {
	s := testStore(t)
	s.PutSecretCommand("anthropic", "", []string{"true"})
	ref, _ := Resolve(s, "fast")
	if _, _, err := ref.Key(context.Background(), s); err == nil {
		t.Fatal("want an error for a command that prints nothing")
	}
}

func TestKeySourceDoesNotRunTheCommand(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	s := testStore(t)
	s.PutSecretCommand("anthropic", "", []string{"touch", marker})
	ref, _ := Resolve(s, "fast")

	src, ok := ref.KeySource(s)
	if !ok || src.String() != "command: touch "+marker {
		t.Errorf("KeySource = %q, %v", src.String(), ok)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("KeySource ran the command")
	}
}

func TestKeySourceString(t *testing.T) {
	s := testStore(t)
	s.PutSecret("anthropic", "", "sk-secret")
	ref, _ := Resolve(s, "fast")
	if src, _ := ref.KeySource(s); src.String() != "models.secrets" {
		t.Errorf("stored key: got %q", src.String())
	}
	t.Setenv("MF_KEY_ANTHROPIC", "env")
	if src, _ := ref.KeySource(s); src.String() != "MF_KEY_ANTHROPIC" {
		t.Errorf("env key: got %q", src.String())
	}
}

func TestEndpointKeyRunsCommand(t *testing.T) {
	s := testStore(t)
	s.PutSecretCommand("bifrost", "", []string{"echo", "ep-cmd-key"})
	key, ok, err := EndpointKey(context.Background(), s, "bifrost")
	if err != nil || !ok || key != "ep-cmd-key" {
		t.Errorf("got %q, %v, %v", key, ok, err)
	}
}

func TestOpenRejectsInvalidSecrets(t *testing.T) {
	cases := map[string]string{
		"both":    "[[secret]]\nendpoint = \"a\"\nkey = \"k\"\ncommand = [\"echo\", \"k\"]\n",
		"neither": "[[secret]]\nendpoint = \"a\"\n",
		"empty":   "[[secret]]\nendpoint = \"a\"\ncommand = [\"\"]\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "models.secrets"), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Open(dir); err == nil {
				t.Error("Open accepted an invalid secret")
			}
		})
	}
}

func TestPutSecretCommandReplacesKey(t *testing.T) {
	s := testStore(t)
	s.PutSecret("anthropic", "", "old")
	s.PutSecretCommand("anthropic", "", []string{"echo", "new"})
	if len(s.Secrets.Secrets) != 1 {
		t.Fatalf("want one secret, got %+v", s.Secrets.Secrets)
	}
	if sec := s.Secrets.Secrets[0]; sec.Key != "" || len(sec.Command) != 2 {
		t.Errorf("command did not replace the key: %+v", sec)
	}
}

func TestCommandRoundTrip(t *testing.T) {
	s := testStore(t)
	s.PutSecretCommand("anthropic", "fast", []string{"pass", "show", "llm/anthropic"})
	if err := s.SaveSecrets(); err != nil {
		t.Fatal(err)
	}
	got, err := Open(s.Dir())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Secrets.Secrets) != 1 || strings.Join(got.Secrets.Secrets[0].Command, " ") != "pass show llm/anthropic" {
		t.Errorf("round trip lost the command: %+v", got.Secrets.Secrets)
	}
}
