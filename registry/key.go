// Keys: where a reference's API key comes from, and fetching it.

package registry

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// KeySource says where a key comes from, without fetching it. Exactly one of
// EnvVar and Secret is set.
type KeySource struct {
	// EnvVar is the MF_KEY_<ENDPOINT> variable when the environment
	// supplies the key.
	EnvVar string
	// Secret is the models.secrets entry otherwise. It holds either a
	// literal Key or a Command that prints the key.
	Secret *Secret
}

// String describes the source for display: the variable name, the command
// line, or "models.secrets" for a stored key. It never contains the key.
func (k KeySource) String() string {
	switch {
	case k.EnvVar != "":
		return k.EnvVar
	case k.Secret != nil && len(k.Secret.Command) > 0:
		return "command: " + strings.Join(k.Secret.Command, " ")
	default:
		return "models.secrets"
	}
}

// Fetch returns the key. A stored or environment key is returned as is. A
// command is run every time, with stdin and stderr connected to this
// process's, so a helper can prompt or open a browser to log in; the first
// line of its stdout, trimmed, is the key. Helpers that hand out short-lived
// tokens do their own caching, which is why mf does not cache.
func (k KeySource) Fetch(ctx context.Context) (string, error) {
	return k.FetchWith(ctx, os.Stdin, os.Stderr)
}

// FetchWith is Fetch with the command's stdin and stderr given by the
// caller, for programs that own the terminal (a full-screen UI, a REPL
// reading stdin). A nil stdin gives the command an empty input; a nil
// stderr discards what it writes there.
func (k KeySource) FetchWith(ctx context.Context, stdin io.Reader, stderr io.Writer) (string, error) {
	if k.EnvVar != "" {
		return os.Getenv(k.EnvVar), nil
	}
	if len(k.Secret.Command) == 0 {
		return k.Secret.Key, nil
	}
	argv := k.Secret.Command
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	var out bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, &out, stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("key command %q for %s: %w", strings.Join(argv, " "), k.Secret.scope(), err)
	}
	line, _, _ := strings.Cut(out.String(), "\n")
	key := strings.TrimSpace(line)
	if key == "" {
		return "", fmt.Errorf("key command %q for %s printed nothing on its first line", strings.Join(argv, " "), k.Secret.scope())
	}
	return key, nil
}

// scope names the secret's scope in error messages.
func (sec *Secret) scope() string {
	if sec.Model != "" {
		return fmt.Sprintf("model %s on endpoint %s", sec.Model, sec.Endpoint)
	}
	return "endpoint " + sec.Endpoint
}

// validate rejects a secret that sets both a key and a command, or neither.
func (sec *Secret) validate() error {
	switch {
	case sec.Key != "" && len(sec.Command) > 0:
		return fmt.Errorf("secret for %s sets both key and command; keep one", sec.scope())
	case sec.Key == "" && len(sec.Command) == 0:
		return fmt.Errorf("secret for %s sets neither key nor command", sec.scope())
	case len(sec.Command) > 0 && sec.Command[0] == "":
		return fmt.Errorf("secret for %s has an empty command name", sec.scope())
	}
	return nil
}

// KeySource reports where the reference's key comes from, without running
// anything. Precedence, highest first:
//
//	MF_KEY_<ENDPOINT>   environment override, for CI and containers
//	model-scoped secret in models.secrets (key or command)
//	endpoint-scoped secret in models.secrets (key or command)
//
// Only entries addressed by alias pick up a model-scoped secret. It reports
// ok=false when no key is configured.
func (r *Ref) KeySource(s *Store) (src KeySource, ok bool) {
	if src, ok := envSource(r.Endpoint.Name); ok {
		return src, true
	}
	if r.Entry {
		if sec := s.secret(r.Endpoint.Name, r.Name); sec != nil {
			return KeySource{Secret: sec}, true
		}
	}
	if sec := s.secret(r.Endpoint.Name, ""); sec != nil {
		return KeySource{Secret: sec}, true
	}
	return KeySource{}, false
}

// Key resolves and fetches the key for the reference, following KeySource's
// precedence. It reports ok=false with a nil error when no key is
// configured; callers decide whether that is fatal (a local ollama needs no
// key). An error means a key command failed.
func (r *Ref) Key(ctx context.Context, s *Store) (key string, ok bool, err error) {
	src, ok := r.KeySource(s)
	return fetch(ctx, src, ok)
}

// EndpointKeySource reports where a bare endpoint's key comes from: the
// environment, then the endpoint-scoped secret.
func EndpointKeySource(s *Store, endpoint string) (KeySource, bool) {
	if src, ok := envSource(endpoint); ok {
		return src, true
	}
	if sec := s.secret(endpoint, ""); sec != nil {
		return KeySource{Secret: sec}, true
	}
	return KeySource{}, false
}

// EndpointKey resolves and fetches the key for a bare endpoint, used by
// commands that address an endpoint rather than a model (models, sync).
func EndpointKey(ctx context.Context, s *Store, endpoint string) (key string, ok bool, err error) {
	src, ok := EndpointKeySource(s, endpoint)
	return fetch(ctx, src, ok)
}

func fetch(ctx context.Context, src KeySource, ok bool) (string, bool, error) {
	if !ok {
		return "", false, nil
	}
	key, err := src.Fetch(ctx)
	if err != nil {
		return "", false, err
	}
	return key, true, nil
}

func envSource(endpoint string) (KeySource, bool) {
	name := KeyEnvVar(endpoint)
	if os.Getenv(name) == "" {
		return KeySource{}, false
	}
	return KeySource{EnvVar: name}, true
}

// secret returns the secret at exactly this scope, or nil.
func (s *Store) secret(endpoint, model string) *Secret {
	for i := range s.Secrets.Secrets {
		sec := &s.Secrets.Secrets[i]
		if sec.Endpoint == endpoint && sec.Model == model {
			return sec
		}
	}
	return nil
}

// KeyEnvVar is the environment variable that overrides an endpoint's key.
// Characters that cannot appear in a shell variable name become underscores.
func KeyEnvVar(endpoint string) string {
	var b strings.Builder
	b.WriteString("MF_KEY_")
	for _, r := range strings.ToUpper(endpoint) {
		switch {
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}
