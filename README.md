# mf — Model File CLI

`mf` manages a local, file-based registry of LLM model configurations, so tools
can read a single source of truth instead of each keeping their own config.

    ~/.config/mf/models.toml      model definitions  (shareable)
    ~/.config/mf/models.secrets   API keys           (mode 0600, never shared)

## Install

    go install github.com/mikiobraun/mf@latest

## Quick start

    mf endpoint add bifrost https://gw.example.com/v1   # prompts for the key
                                                              # note: url includes /v1
    mf models bifrost                                         # what's available
    mf add fast bifrost gemini/gemini-2.5-flash --tags coding,cheap
    mf check
    mf ask fast "say hello"

## The files

Both files are TOML arrays of tables, and both are safe to hand-edit. `mf`
reads them on every command and rewrites them whenever a command changes
something.

### `models.toml`

```toml
[[endpoint]]
name = 'bifrost'                        # referenced by [[model]].endpoint
url  = 'https://gw.example.com/v1'  # API base, including any version prefix

[[model]]
name     = 'fast'                       # the alias you address
endpoint = 'bifrost'                    # must name an [[endpoint]]
model    = 'gemini/gemini-2.5-flash'    # the provider's own model ID
tags     = ['coding', 'cheap']          # omitted entirely when empty
context  = 1048576                      # token limits, as this endpoint serves the model
output   = 65536
vision   = true                         # takes images, as this endpoint serves the model
```

| Table | Key | Required | Notes |
|---|---|---|---|
| `[[endpoint]]` | `name` | yes | no slashes; a slash would be ambiguous with `endpoint/model` addressing |
| | `url` | yes | see [What `url` means](#what-url-means) |
| `[[model]]` | `name` | yes | the alias; wins over an `endpoint/model` reading of the same string |
| | `endpoint` | yes | an `[[endpoint]]` `name` |
| | `model` | yes | the provider's model ID, which may itself contain slashes |
| | `tags` | no | addressable as `@tag`, filterable with `--tags` |
| | `context` | no | context window in tokens |
| | `output` | no | maximum tokens in one reply |
| | `vision` | no | `true` if the model takes images as input |

An absent optional key means the default, never a broken file. `tags` is
written only when the entry has any, the limits only when set, and `vision`
only when true.

The limits and `vision` describe the model as this endpoint serves it, which
can differ from what the model supports: a local ollama may run with a smaller
context, a gateway may cap replies or drop images. Clients that need them, like
opencode or ofc, get them from here.

### `models.secrets`

Same shape, one table, written with mode 0600. The scope of a key is decided by
whether `model` is present:

```toml
[[secret]]
endpoint = 'bifrost'
key      = 'sk-endpoint-wide'   # no `model` key: used by every model on bifrost

[[secret]]
endpoint = 'bifrost'
model    = 'smart'              # with `model`: used by that entry only
key      = 'sk-just-for-smart'
```

`model` names a `[[model]]` `name`, not a provider model ID. Which of the two
scopes applies to a given request is covered under
[Key resolution](#key-resolution).

Instead of `key`, a secret can hold a `command` that prints the key, so the key
itself lives in a password manager or comes from a login helper:

```toml
[[secret]]
endpoint = 'openai'
command  = ['pass', 'show', 'llm/openai']
```

`command` is an argv and runs without a shell; wrap it in `sh -c` for pipes or
variables. It runs every time mf needs the key, and mf caches nothing, so a
helper that hands out short-lived tokens is asked each time and does its own
caching. Its stdin and stderr stay on the terminal, so it can prompt for a
passphrase or open a browser to log in. The first line it prints on stdout,
trimmed, is the key. A non-zero exit or an empty first line is an error. A
secret sets `key` or `command`, never both; mf refuses to open a file that sets
both or neither.

Commands that only report whether a key is configured (`mf endpoint list`,
`has_key` in `mf get --json`) never run it.

### Hand-editing

Writes are atomic — `mf` writes a temp file in the same directory and renames it
over the target, so an interrupted command cannot truncate a good config.

Rewrites are **not** lossless. The file is re-marshalled from memory, so
comments, key order, and hand-applied formatting are dropped the next time any
command writes. Keep notes you want to survive outside these files.

## Addressing models

Three forms, tried in this order:

| Form | Example | Notes |
|---|---|---|
| alias | `fast` | matches a `[[model]]` `name` |
| endpoint/model | `bifrost/gemini/gemini-2.5-flash` | splits on the **first** slash, so model IDs may contain slashes |
| tag | `@coding` | resolves to the first match; others are noted on stderr |

## Commands

| Command | Purpose |
|---|---|
| `mf list [--tags a,b] [--json]` | list configured models (`--tags` requires *all* listed tags) |
| `mf endpoint add <name> <url> [--key K]` | add an endpoint; prompts for the key |
| `mf endpoint remove <name> [-f]` | remove an endpoint, its models, and its secrets |
| `mf endpoint list` | list endpoints, model counts, and whether a key is set |
| `mf add <name> <endpoint> [<model>] [--tags a,b] [--key K]` | add a model entry; omit the ID to [pick one](#picking-a-model-id) |
| `mf remove <name>` | remove a model entry, leaving the endpoint |
| `mf get <name> <field>` | print `endpoint`, `url`, `api`, `key`, `model`, `tags`, `context`, `output`, or `vision` |
| `mf get <name> --json` | print the whole entry as [JSON](#json-output), without the key |
| `mf set <name> <field> [<value>]` | update `endpoint`, `model`, `tags`, `key`, `context`, `output` (`0` removes a limit), or `vision` (`true`/`false`) |
| `mf tag add <name> <tag>...` | add tags to an entry, keeping the ones it has |
| `mf tag remove <name> <tag>...` | remove tags from an entry; a tag it doesn't have is noted, not an error |
| `mf tag swap <name> <tag>` | move a tag to an entry from the one entry that has it; a tag nobody has is added with a warning, a tag on several entries is refused |
| `mf key set <target> [<key>]` | store a key for an endpoint, or for one model alias; prompts if omitted |
| `mf key command <target> -- <cmd>...` | store a [command that prints the key](#modelssecrets) instead; it is not run now |
| `mf key remove <target>` | drop the stored key or command at that scope |
| `mf models <endpoint>` | model IDs the endpoint reports |
| `mf sync <endpoint> [--tags a,b]` | upsert every reported model into `models.toml` |
| `mf check [<name>] [--all]` | endpoint reachable and key accepted; exits non-zero on failure |
| `mf ask <name> <message>` | one-shot message, for smoke-testing |
| `mf exec <name> [--prefix P] -- <cmd>...` | run a command with the model's [settings in its environment](#mf-exec) |
| `mf run opencode <model> [<more>...] [--small <name>] [-- <args>]` | run [opencode](#mf-run-opencode) with the named models |

### Picking a model ID

Leave the model ID out and `mf` asks the endpoint what it serves, then opens a
picker. This works on `mf add <name> <endpoint>` and on `mf set <name> model`.

The list filters as you type, matching case-insensitively anywhere in the ID.
`↑` and `↓` move the `>` cursor and scroll the window, enter takes whatever the
cursor is on, and backspace deletes the last character of the filter. The
window holds between five and ten entries, following the terminal height.

```
$ mf add fast bifrost
43 models on bifrost
↑↓ move · enter selects · esc cancels · type to filter

> anthropic/claude-opus-4
  anthropic/claude-sonnet-4
  deepseek/deepseek-v3
  gemini/gemini-2.0-flash
  gemini/gemini-2.1-flash

>
```

After typing `gem` and pressing `↓` once:

```
5 of 43 models on bifrost
↑↓ move · enter selects · esc cancels · type to filter

  gemini/gemini-2.0-flash
> gemini/gemini-2.1-flash
  gemini/gemini-2.2-flash
  gemini/gemini-2.3-flash
  gemini/gemini-2.4-flash

> gem
```

Escape and ctrl-C leave without picking. Both print `mf: no model selected`
and exit non-zero, and nothing is written.

The picker draws on stderr, so a piped stdout stays clean. It needs a terminal
and says so rather than half-drawing into a pipe:

```
$ mf add fast bifrost < /dev/null
mf: picking a model needs a terminal; pass the model ID as an argument instead
```

### What `url` means

An endpoint's `url` is the API base. mf appends only the spec paths `/models`
and `/chat/completions`, and strips a trailing slash. It adds no version
segment, so a `/v1` must be part of the configured URL, and a gateway can
serve the API under `/openai/v1` or `/api`.

```toml
url = "https://gw.example.com/v1"   # correct
url = "https://gw.example.com"      # 404s: no /models at the root
```

If the prefix is missing, requests 404 and mf names the URL it tried.

### Key resolution

Highest precedence first:

1. `MF_KEY_<ENDPOINT>` — endpoint name uppercased, non-alphanumerics become `_`
   (`my-gateway` → `MF_KEY_MY_GATEWAY`)
2. a model-scoped secret in `models.secrets`, its `key` or its `command`
3. an endpoint-scoped secret in `models.secrets`, its `key` or its `command`

Only entries addressed by alias can pick up a model-scoped secret; an
`endpoint/model` reference falls straight through to the endpoint key.

### `mf sync`

Entries are named after the provider's model ID. Sync is idempotent: it adds
what is missing, merges `--tags` into entries it already owns, and **never
rewrites an entry whose name is an alias for something else** — those are
reported as skipped on stderr. Models that disappear upstream are not deleted.

### `mf exec`

`mf exec fast -- ofc run` replaces mf with `ofc run`, with three variables set:

| Variable | Value |
|---|---|
| `OPENAI_BASE_URL` | the endpoint URL |
| `OPENAI_MODEL` | the model ID |
| `OPENAI_API_KEY` | the key |

Inherited values of these variables are dropped. When no key is configured,
`OPENAI_API_KEY` is removed from the environment, so a key from the shell
cannot reach the wrong endpoint. `--prefix SMOKE_` replaces `OPENAI_`, and
sets `SMOKE_BASE_URL`, `SMOKE_MODEL`, and `SMOKE_API_KEY`. Only endpoints with
the `openai` api are accepted.

### `mf run opencode`

```
mf run opencode groq/qwen38 local/qwen35 --small local/qwen35 -- run "say hello"
```

Runs opencode with only the named models, and nothing is written to disk.
The config goes into `OPENCODE_CONFIG_CONTENT`, which opencode merges over its
own config files:

- each endpoint becomes a provider, with only the named models in it and each
  model's alias as its display name
- the first model becomes `model`, and `--small` sets `small_model`
- `context` and `output` become the model's `limit`; opencode needs both or
  neither, so mf refuses an entry with only one
- the key is passed as `MF_KEY_<ENDPOINT>` and referenced as
  `{env:MF_KEY_<ENDPOINT>}`, so it never appears in the config

Everything after `--` goes to opencode. Two named models on the same endpoint
with different model-scoped keys are refused, since opencode has one key per
provider.

### JSON output

`mf list --json` prints an array, and `mf get <name> --json` prints one object:

```json
{
  "name": "fast",
  "endpoint": "bifrost",
  "url": "https://gw.example.com/v1",
  "api": "openai",
  "model": "gemini/gemini-2.5-flash",
  "tags": ["cheap"],
  "context": 1048576,
  "output": 65536,
  "vision": true,
  "has_key": true
}
```

The key is never included. Use `mf get <name> key` or `mf exec` for it.
`context` and `output` are left out when unset, `vision` when false.

## Argument conventions

A value that is always required is a positional argument. Flags are reserved
for values you can omit:

```
mf endpoint add <name> <url> [--key K]
mf add <name> <endpoint> [<model>] [--tags a,b] [--key K]
```

`<model>` is bracketed because omitting it is a real alternative rather than a
mistake: `mf` then [asks the endpoint](#picking-a-model-id) and prompts.

Supplying the wrong number of arguments prints what each one is, plus an
example, rather than a count:

```
$ mf ask fast
mf: ask takes 2 arguments, you gave 1 argument

usage:
  mf ask <name> <message>

  <name>     model to address: an alias (fast), an endpoint/model reference
             (bifrost/gemini/gemini-2.5-flash), or a @tag (@coding)
  <message>  the message to send, as a single argument
             (quote it if it contains spaces)

example:
  mf ask fast "say hello"
```

## Environment

| Variable | Effect |
|---|---|
| `MF_CONFIG_DIR` | override the config directory |
| `XDG_CONFIG_HOME` | used as `$XDG_CONFIG_HOME/mf` when `MF_CONFIG_DIR` is unset |
| `MF_KEY_<ENDPOINT>` | override an endpoint's API key |

`--config <dir>` overrides both.

## Reading the registry from Go

The point of a shared registry is that other tools read it. Import
`github.com/mikiobraun/mf/registry` rather than parsing the files yourself, and
you get the addressing forms and the key precedence for free:

```go
import "github.com/mikiobraun/mf/registry"

dir, err := registry.DefaultDir()          // MF_CONFIG_DIR, XDG, ~/.config/mf
s, err := registry.Open(dir)               // missing files yield an empty store
ref, err := registry.Resolve(s, "fast")    // alias, endpoint/model, or @tag
key, ok, err := ref.Key(ctx, s)            // env override, then model, then endpoint

// ref.Endpoint.URL is the API base, ref.ModelID the provider's model ID.
```

`registry` is the only package outside `internal/`; everything else is mf's own
business. It does no network I/O, so a client that only wants "which URL, which
key, which model ID" pays for a TOML parser and nothing else. The one thing it
runs is a secret's key `command`, and only when a key is fetched.

### Resolving an address

`Resolve(s, addr)` applies the [addressing rules](#addressing-models) and
returns an error for an address that matches nothing. The `Ref` it returns
carries:

| Field | Meaning |
|---|---|
| `Name` | the alias, or `endpoint/model` when addressed directly |
| `ModelID` | the provider's model ID, to send on the wire |
| `Endpoint` | the endpoint: `Name`, `URL` (the API base), `API` (use `Dialect()` for the default) |
| `Tags` | the entry's tags |
| `Context`, `Output` | token limits; `0` means unset |
| `Vision` | the model takes images, as this endpoint serves it |
| `Entry` | a `[[model]]` entry backs the reference |
| `TagMatches` | for `@tag`, the other entries that also matched |

For a direct `endpoint/model` reference there is no entry, so `Tags`,
`Context`, `Output` and `Vision` are zero and `Entry` is false.

When `TagMatches` is non-empty, mf itself notes the other candidates on stderr.
A client should do the same, so that `@coding` silently picking one of three
entries doesn't surprise anyone.

### Keys

`ref.Key(ctx, s)` follows the [key precedence](#key-resolution). `ok` is false
when no key is configured. That is not an error, since a local ollama needs no
key, so the caller decides whether to refuse or send no auth. `err` is set when
a key `command` fails; it names the command and the scope.

A key `command` runs on every call. Call `Key` before each request, not once at
startup, so a short-lived token from a login helper is never held past its
expiry.

`ref.KeySource(s)` says where the key would come from (`String()` gives the
variable name, `models.secrets`, or the command line) without running anything.
Use it to show whether a key is configured.

`src.Fetch(ctx)` fetches the key from a source, running a key command with this
process's stdin and stderr, so a login helper can prompt. A program that owns
the terminal, such as a full-screen UI or a REPL reading stdin, calls
`src.FetchWith(ctx, stdin, stderr)` with its own: a nil stdin gives the command
an empty input, a nil stderr discards what it writes there.

For code that addresses an endpoint, not a model (listing what it serves, for
example), `EndpointKey(ctx, s, name)` and `EndpointKeySource(s, name)` skip the
model-scoped step.
`KeyEnvVar(name)` returns the `MF_KEY_<ENDPOINT>` name, for passing a key to a
child process without writing it anywhere.

### Reading and changing entries

`Store` exposes the loaded files as `s.Config` and `s.Secrets`, plus lookups:

| Method | Does |
|---|---|
| `Model(name)`, `Endpoint(name)` | one entry by name, with an `ok` |
| `ModelsWithTag(tag)` | every entry carrying the tag, in file order |
| `PutModel(m)`, `PutEndpoint(e)` | insert, or replace by name |
| `PutSecret(endpoint, model, key)` | store a key, replacing a key or command at that scope; empty `model` means endpoint-wide |
| `PutSecretCommand(endpoint, model, argv)` | store a key command, replacing a key or command at that scope |
| `RemoveSecret(endpoint, model)` | drop the secret at exactly that scope |
| `RemoveModel(name)` | drop the entry and its model-scoped secrets |
| `RemoveEndpoint(name)` | drop the endpoint, every model on it, and its secrets |
| `Save()`, `SaveSecrets()` | write `models.toml` and `models.secrets` |

Changes stay in memory until saved. The two saves are separate, so code that
changes both files must call both. `Save` has the same [caveat as any mf
write](#hand-editing): it re-marshals the config and drops comments and
formatting.

### Users

aishell and [ofc](https://github.com/openfloorcontrol/ofc) resolve their models through
`registry`. Both only read the registry.

## Status

The network commands (`models`, `sync`, `check`, `ask`) speak to
**OpenAI-compatible** endpoints: `GET {url}/models`,
`POST {url}/chat/completions`, bearer auth.

## Development

    go test ./...
    go build -o mf .

Tests are hermetic: the store and resolver run against temp dirs, and the
provider runs against `httptest` servers. Nothing in the suite needs a network
or a real API key.
