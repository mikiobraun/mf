# TODO

Where `mf` might go next. These are notes, not designs.

## More `mfc run` clients, and `mfc configure`

`mfc run opencode` exists. Each client is a subcommand with the same shape:
the main model is a positional, further models to offer are more positionals,
and the client's own optional roles are flags (`--small` for opencode; aider
would have `--weak` and `--editor`). Only the named models are configured,
never the whole registry.

Next clients: aider, Claude Code, pi. Each is Go code for now. A template or
data format for client configs should be extracted once a few exist and the
common shape is visible, not designed up front.

`mfc configure <client> <models...>` writes the same config to a file instead
of passing it at launch. Open questions:

- keys: a written file cannot rely on mf setting the environment, so either
  the key goes into the file, the user sets `MF_KEY_*` themselves, or it goes
  into the client's own secret store (opencode's `auth.json`)
- which file: merging into the user's global config means JSONC parsing and
  losing their comments; an mf-owned file needs the client to be pointed at it
- re-running must replace what mf wrote before without touching the user's
  own providers

## More endpoint types

Two separate pieces of work.

New wire formats: `anthropic`, Google Cloud, AWS Bedrock.

An endpoint picks its format with the `api` key in `models.toml`, set by
`mfc endpoint add --api`. Only `openai` has a client, so the key is undocumented
until a second format works. `anthropic` is the one value that parses today,
and `provider.New` returns a clear error for it.

Preconfigured OpenAI-compatible endpoints, so that `mfc endpoint add openrouter`
fills in the URL by itself: DigitalOcean, OpenRouter, and whichever others are
worth shipping a default for.

## Key command presets

`mfc key command <target> -- <argv...>` stores any command. Presets would be
flags that write the expanded argv, so the file still shows exactly what runs:
`--pass <path>` (`pass show <path>`), `--keychain <service>` (`security
find-generic-password -s <service> -w`), maybe `--secret-tool`, `--gopass`,
`--bw`, `--age`, `--systemd-cred`. Add the ones that turn out to be used.

aishell fetches its key once at startup, so a short-lived token from a key
command expires during a long session. It should call `ref.Key` per request.

## `mfc import` / `mfc export`

What each of these should do is still open.
