---
title: AI
weight: 6
---

emod can call a language model. AI is opt-in: with no AI setting, emod makes no model call, and every
command works as it does with no AI.

The check of emod controls each answer of the model. The parser, the validator, the linter and the CUE
schema check the source that the model writes. When they report a diagnostic, emod sends the diagnostics
back to the model and asks again, up to a fixed number of attempts.

These commands use AI:

| Command | What it does |
| --- | --- |
| `emod ai status` | Shows the AI settings and the source of the API key, but not the key. It calls no model. |
| `emod ai` | Checks the setup with one round of model calls: the model writes a small model, and the check of emod repairs it. |
| `emod ai specs` | Asks the model for the specs that the slices of a model lack, and prints them as a diff. With `--apply`, it writes them into the file. |

## Choose a provider

| Provider | Servers | API key | Model |
| --- | --- | --- | --- |
| `anthropic`, the default | Claude through the Anthropic API, or a proxy that speaks the Messages API | Required | `claude-opus-4-8` by default |
| `openai` | OpenAI, Azure OpenAI, Gemini, OpenRouter, LiteLLM, Ollama, LM Studio, vLLM | Optional | Required |

### Claude through the Anthropic API

```sh
export EMOD_AI_API_KEY=<your Anthropic API key>
emod ai
```

If `ANTHROPIC_API_KEY` already holds your key, set the provider instead:

```sh
export EMOD_AI_PROVIDER=anthropic
emod ai
```

### OpenAI

```sh
export EMOD_AI_PROVIDER=openai
export EMOD_AI_MODEL=<a model of your OpenAI account>
export EMOD_AI_API_KEY=<your OpenAI API key>
emod ai
```

If `OPENAI_API_KEY` already holds your key, you do not need `EMOD_AI_API_KEY`.

### A local server, such as Ollama

```sh
export EMOD_AI_PROVIDER=openai
export EMOD_AI_MODEL=llama3.1
export EMOD_AI_ENDPOINT=http://localhost:11434/v1
emod ai
```

A local server needs no API key, and the model source does not leave your machine.

### AWS Bedrock, Google Vertex AI and other platforms

emod has no provider for each cloud platform. Run a gateway, such as LiteLLM, in front of the platform:

1. Set `EMOD_AI_ENDPOINT` to the URL of the gateway. See the table below for the path.
2. Set `EMOD_AI_API_KEY` to the key of the gateway.
3. Set `EMOD_AI_MODEL` to a model name from the configuration of the gateway.

Use the provider that matches the API of the gateway:

| API of the gateway | Provider | `EMOD_AI_ENDPOINT` | emod adds |
| --- | --- | --- | --- |
| The Messages API | `anthropic` | `http://localhost:4000`, with no `/v1` | `/v1/messages` |
| The OpenAI-compatible API | `openai` | `http://localhost:4000/v1` | `/chat/completions` |

## Settings

| Key | Flag | Default | Meaning |
| --- | --- | --- | --- |
| `EMOD_AI_PROVIDER` | `--ai-provider` | `anthropic` | `anthropic` or `openai` |
| `EMOD_AI_API_KEY` | none | none | The API key. See [The API key](#the-api-key). |
| `EMOD_AI_CREDENTIAL_COMMAND` | none | none | A command whose stdout becomes the API key, for example `op read op://Private/anthropic-api-key`. See [The credential command](#the-credential-command). |
| `EMOD_AI_MODEL` | `--ai-model` | `claude-opus-4-8` for `anthropic`. No default for `openai`. | The main model |
| `EMOD_AI_MODEL_CHEAP` | `--ai-model-cheap` | `claude-haiku-4-5` for `anthropic`. The main model for `openai`. | The model for small passes |
| `EMOD_AI_EFFORT` | `--ai-effort` | `medium` | `low`, `medium`, `high` or `xhigh` |
| `EMOD_AI_ENDPOINT` | `--ai-endpoint` | The Anthropic API, or `https://api.openai.com/v1` for `openai` | The base URL of the server or the gateway. For `anthropic`, give it with no `/v1`. For `openai`, give it with `/v1`. |

emod takes each setting from the first source that sets it: the flag, then the environment variable, then
the config file, then the default.

AI is on when one key of this table is set, when the key store holds a key under
`anthropic/api.anthropic.com`, or when `EMOD_AI_CREDENTIAL_COMMAND` is set. See
[The key store](#the-key-store) and [The credential command](#the-credential-command). `ANTHROPIC_API_KEY` or
`OPENAI_API_KEY` alone does not turn AI on, because you can hold it for another tool.

### The config file

The file `~/.config/emod/config` holds one `KEY=VALUE` line for each setting. A line that starts with `#`
is a comment.

```sh
# ~/.config/emod/config
EMOD_AI_PROVIDER=openai
EMOD_AI_MODEL=llama3.1
EMOD_AI_ENDPOINT=http://localhost:11434/v1
EMOD_AI_EFFORT=high
```

emod removes the spaces around the key and the value, and a pair of quotes of the same kind, `"` or `'`,
around the value. A `#` after a value is part of the value, not a comment.

The file must not hold the API key. If it holds `EMOD_AI_API_KEY`, emod stops and tells you to remove
the line.

### The API key

emod takes the API key from the first source that gives one:

| Provider | Order of the sources |
| --- | --- |
| `anthropic` | `EMOD_AI_API_KEY`, then `ANTHROPIC_API_KEY`, then the key store under `anthropic/<host>`, then `EMOD_AI_CREDENTIAL_COMMAND` |
| `openai` | `EMOD_AI_API_KEY`, then `OPENAI_API_KEY`, then the key store under `openai/<host>`, then `EMOD_AI_CREDENTIAL_COMMAND` |

The `emod` command and the desktop app use this order.

- The key has no flag, because a flag shows in the process list and in the shell history.
- emod sends `EMOD_AI_API_KEY` to the provider that is set. It does not send `ANTHROPIC_API_KEY` to an
  `openai` server, or `OPENAI_API_KEY` to the Anthropic API.
- emod reads no other variable of the Anthropic SDK. `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_BASE_URL` and the
  profiles of `ant auth login` have no effect on emod.

#### The key store

The key store is the credential store of your operating system, with a file beside it. emod reads the
OS credential store first, then the credentials file:

| Part | Where emod reads the key |
| --- | --- |
| The OS credential store | On macOS, the Keychain: a password with the service `emod` and the name as its account. On Windows, the Credential Manager: a generic credential with the target `emod:<name>`. On Linux, the Secret Service: an item with the attributes `service` `emod` and `username` `<name>`. |
| The credentials file | `~/.config/emod/credentials.json`: a JSON object from each name to its key. emod reads it when the OS credential store holds no key under the name, or when the OS credential store fails. |

The key store keeps one key for each provider and host, under the name `<provider>/<host>`, for example
`anthropic/api.anthropic.com` or `openai/openrouter.ai`:

- The host is the host of the endpoint and its port, in lower case: `https://Gateway.example.com:8443/v1`
  gives `gateway.example.com:8443`.
- With no endpoint, the host is `api.anthropic.com` for `anthropic` and `api.openai.com` for `openai`.
- An endpoint with no host, such as `localhost:11434/v1` with no `http://`, has no key in the key store.

emod takes from the key store only the key of the provider and the host of the endpoint. A key of one
host never goes to another host: when you change the endpoint to another host, emod does not send the
key of the old host to the new host.

A key in the key store turns AI on, as `EMOD_AI_API_KEY` does, because you gave that key to emod. With no
other setting, emod looks for the key under `anthropic/api.anthropic.com`.

The `emod` command does not write to the key store. Save a key in the
[desktop app](#the-api-key-field), or add it with the tools of your operating system, for example on
macOS:

```sh
security add-generic-password -s emod -a anthropic/api.anthropic.com -w
```

With `-w` at the end, `security` asks for the key, so the key does not go into the shell history.

Or write the credentials file, and give it mode `0600`, so that only you can read it:

```json
{
  "anthropic/api.anthropic.com": "<your Anthropic API key>",
  "openai/openrouter.ai": "<your OpenRouter API key>"
}
```

Set `EMOD_AI_KEY_STORE=file` in the environment to keep emod to the credentials file. emod then never
opens the OS credential store. emod accepts no other value of `EMOD_AI_KEY_STORE`, and it reads this
key only from the environment.

#### The credential command

Set `EMOD_AI_CREDENTIAL_COMMAND` to a command that prints an API key:

```sh
export EMOD_AI_CREDENTIAL_COMMAND="op read op://Private/anthropic-api-key"
```

Or in the config file:

```sh
# ~/.config/emod/config
EMOD_AI_CREDENTIAL_COMMAND=op read op://Private/anthropic-api-key
```

emod runs the command with `sh -c`. The first line of the output, with the spaces around it trimmed,
becomes the API key. The command must print exactly the key. emod sends the standard error of the
command to the terminal, so the command can print a prompt without the prompt becoming the key.

The command runs only when no environment variable and no key store gives a key, and after the key
store. A typed key in the desktop app wins over the command.

With no key from any source and no other AI setting, emod tells you how to set each source,
`EMOD_AI_CREDENTIAL_COMMAND` included.

## Check the setup

`emod ai status` shows the settings. It does not show the key, and it calls no model:

```text
AI is configured.
  Provider:    anthropic
  Model:       claude-opus-4-8
  Cheap model: claude-haiku-4-5
  Effort:      medium
  Endpoint:    the Anthropic API
  API key:     from EMOD_AI_API_KEY
```

When the key comes from the key store, the last line is `API key:     from the OS credential store`,
or `from` and the path of the credentials file. When it comes from the credential command, the line is
`API key:     from the credential command`.

`emod ai` shows the same settings, then calls the model. Each attempt can take many seconds, so emod
prints a line when each attempt ends. For example:

```text
emod asks the model for an emod source. Each attempt can take many seconds.
Attempt 1 of 3: the source has 2 diagnostics. emod asks the model again. Tokens: 1210 input, 380 output.
Attempt 2 of 3: the source passes the oracle. Tokens: 1650 input, 350 output.
The source passed the oracle on attempt 2 of 3.
Tokens: 2860 input, 730 output
```

| Exit code | When |
| --- | --- |
| 0 | An answer passes the check, or AI is not configured. With no configuration, `emod ai` prints the setup steps. |
| 1 | No answer passes the check after 3 attempts, a setting is not valid, or a model call fails |

## Suggest specs

`emod ai specs <file>` finds the specs that each slice of a model lacks, and asks the model to write them.
A slice has a gap when the lint reports one of these findings for it:

- `flow/rejection-without-spec`: the flow of the slice says that an invariant rejects a command, and no spec
  of the slice shows that rejection.
- `spec/invariant-never-exercised`: no rejection spec of the scope of the slice names an invariant of
  that scope.
- `spec/no-rejection-path`: specs exercise a command of the slice, and none of them states a rejection.
  A scope that declares no invariant gets no gap for this finding, because no rejection spec can name an
  invariant there.
- `spec/outcome-without-spec`: a spec of the slice names a command in its `when`, and no spec of the slice
  states an event that a `command -> event:` entry of the slice gives that command. This is an outcome gap:
  its spec names the command in `when`, and its `then` is a list of events that holds the event. The list
  names only the outcome events of the gap, the events of the `command -> event:` entries of that command in
  the slice.
- `spec/command-without-spec`: no spec of the model names a command of the slice in its `when`. The
  command gets an outcome gap for each of its outcome events in the slice, so that its first specs state
  each event that it can produce. When the command has no `command -> event:` entry in the slice, its
  outcome event is the event of the translation of the slice that issues it.

In a model with no specs, the lint reports no `spec/command-without-spec` finding, because the rule waits
for the first spec of the model. Each command of such a model still gets these outcome gaps, so
`emod ai specs` suggests the first specs of each command. A command that no spec of its slice exercises
also gets these outcome gaps when a spec of another slice exercises it, though the lint then reports no
finding for them. A command with no outcome event, no rejection entry and no invariant gap in its slice
gets no gap. Any spec of a command closes the finding of each gap
of that command, so the check cannot show that one of its outcome gaps is still open. An answer that gives
such an outcome gap no spec is also a failed attempt.

A `command -> rejected:` or `command -> event:` entry gets no gap when the context of its slice does not
declare its command or its event, or when the scope of the slice does not declare its invariant. A
declaration in another context does not count, because a name is unique only inside one context.

A slice that holds no spec also has a gap for each of its views and for each of its automations. No lint
rule reports these gaps, so the check cannot show that such a gap is open. An answer that gives one of
them no spec is a failed attempt, and emod sends the reason back to the model.

- The spec of a view gap has no `when`, and its `then` is `view(<view>)`. Its `given` names only events
  that the view subscribes to.
- The spec of an automation gap names the `on` event of the automation in `when`. An automation on an
  `every` schedule has no `on` event, so its spec has no `when`. The `then` is `command(<command>)`, with
  the command that the automation issues. The `given` names only events that the view it `reads`
  subscribes to.

In a slice of an aggregate, the `given` of these specs names only events of that aggregate. An automation
gets no gap when it states neither `on` nor `every`, or both, or when the model does not declare its `on`
event or its command.

emod sends one call for each slice with a gap. It checks the file with the specs of the answer added, as
the check of emod checks each answer. A suggestion counts only when it closes each gap of its slice and
adds no diagnostic. When an attempt fails, emod sends the diagnostics back to the model and asks again.

Three findings that the first specs of a command cause do not stop a slice. Each other new diagnostic
stops it.

- The first specs of a model make the lint report `spec/command-without-spec` for each command of the
  other slices. This is also true with `--slice`.
- When none of the first specs of a command states a rejection, the lint reports
  `spec/no-rejection-path` for that command. In a scope with an invariant, the next run of `emod ai specs`
  gives the command a gap for this finding, and its spec states a rejection.
- A `command -> event:` entry of the command gets no gap when the context of the slice does not declare
  its event. The first specs of the command then make the lint report `spec/outcome-without-spec` for
  that entry, and the finding stays in the file.

| Flag | Default | Meaning |
| --- | --- | --- |
| `--slice <name>` | Each slice with a gap | Asks only for this slice. Give the flag again for each other slice. |
| `--attempts <n>` | `3` | The most attempts for each slice |
| `--effort <level>` | `EMOD_AI_EFFORT`, then `medium` | `low`, `medium`, `high` or `xhigh`. It wins over `--ai-effort` and `EMOD_AI_EFFORT`. |
| `--apply` | Off | Writes the suggestions of each slice that converges into the file. The file must be formatted. |
| `--format <format>` | `text` | `text` or `json`. With `json`, the command prints one JSON document. See [Read the suggestions as JSON](#read-the-suggestions-as-json). |

The command also takes the `--ai-*` flags of `emod ai`. These cases stop the command before any call:

- A `--format` other than `text` or `json` stops the command, also with no AI configured.
- With no AI configured, the command prints the setup steps of `emod ai`.
- A file that does not exist or does not parse stops the command with the error or the diagnostics of the
  parse.
- With `--apply`, a file that is not formatted stops the command.
- A `--slice` that names no slice of the model stops the command, and the error names the slice.
- A model with no gap gets no call. The command says so in one line.

While the calls run, the command prints a line for each slice with its gaps, and a line for each attempt:
the gaps that the attempt closes and the diagnostics that it adds, or the reason why emod cannot use the
answer. Then it prints the diff of the specs of each slice that converges, the tokens of the calls, the
number of suggestions and the next step. For example:

```text
slice "Borrow a Copy": 3 gaps
  attempt 1: closes 3 gaps, adds no diagnostic

@@ -47,6 +47,24 @@
         when = BorrowCopy({ memberId = "M-1042", copyId = "C-93204", dueOn = "2026-12-04" })
         then = [CopyBorrowed({ memberId = "M-1042", copyId = "C-93204", dueOn = "2026-12-04" })]
       }
+
+      spec "refuses a copy already on loan" {
+        given = [CopyBorrowed({ memberId = "M-2207", copyId = "C-93204" })]
+        when  = BorrowCopy({ memberId = "M-1042", copyId = "C-93204", dueOn = "2026-12-04" })
+        then  = rejected(OneLoanPerCopy)
+      }
+
+      spec "refuses a sixth copy to one member" {
+        given = [CopyBorrowed({ memberId = "M-1042" }), CopyBorrowed({ memberId = "M-1042" }), CopyBorrowed({ memberId = "M-1042" }), CopyBorrowed({ memberId = "M-1042" }), CopyBorrowed({ memberId = "M-1042" })]
+        when  = BorrowCopy({ memberId = "M-1042", copyId = "C-10006", dueOn = "2026-12-04" })
+        then  = rejected(FiveLoansPerMember)
+      }
+
+      spec "collects a copy the member reserved" {
+        given = [CopyReserved({ reservationId = "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40", memberId = "M-1042", copyId = "C-93204" })]
+        when  = BorrowCopy({ memberId = "M-1042", copyId = "C-93204", dueOn = "2026-12-04" })
+        then  = [CopyBorrowed({ memberId = "M-1042", copyId = "C-93204", dueOn = "2026-12-04" }), ReservationCollected({ reservationId = "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40", memberId = "M-1042", copyId = "C-93204" })]
+      }
     }

     slice "Reserve a Copy" {

Tokens: 3120 input, 840 output
3 suggestions.
Run again with --apply to write them.
```

With no `--apply`, the command does not change the file. Copy the specs that you want from the diff into
the file, or run the command again with `--apply`. The diff holds the file as `emod fmt` writes it, so on a
formatted file the diff holds only the new `spec` blocks.

With `--apply`, the command writes the specs of each slice that converges into the file. The file must be
formatted. When it is not, the command makes no call and asks you to run `emod fmt` first. The command
makes its own calls, so the specs that it writes can differ from the diff of an earlier run with no
`--apply`. The write adds only the new `spec` blocks. The command writes nothing when the file changed
after emod read it, for example when you save the file in an editor during the calls. Then run the command
again. After the write, `emod validate` reports no diagnostic that the file did not have before, and no
finding of a gap that a suggestion closed. The first specs of a model are the exception. The lint can then
report `spec/command-without-spec` for each command of the other slices. It can also report
`spec/no-rejection-path` for a command whose first specs state no rejection.

A slice that does not converge gets no suggestion. The command prints the diagnostics of its last attempt,
and the other slices still get their suggestions. The line numbers of these diagnostics count the lines of
your file as `emod fmt` writes it, with only the specs of the last answer for that slice added. The command
does not print that file, so a line number can point at other text in your file and in the diff. With the
`openai` provider, the command prints the notice of the [tested tier](#tested-and-compatible-models) that
`emod ai` prints.

When a model call fails, the command still prints the suggestions of the slices that end before that call:
the diagnostics of each slice that does not converge, the diff of the specs of each slice that converges,
the tokens of each call and the number of suggestions. The tokens include the failed call. With `--apply`,
the command writes the specs of the slices that converge before the call. Then it stops with the error.

| Exit code | When |
| --- | --- |
| 0 | Each slice with a gap converges, the model has no gap, or AI is not configured |
| 1 | A slice does not converge, the file does not exist or does not parse, a `--slice` names no slice of the model, `--attempts` is below 1, `--format` names a format other than `text` or `json`, `--apply` gets a file that is not formatted, that changed after emod read it or that emod cannot write, a setting is not valid, or a model call fails |

### Read the suggestions as JSON

With `--format json`, the command makes the same calls as with no `--format`, and prints the result as one
JSON document. Stdout holds the document and nothing else. The command prints no line for a slice or an
attempt and no notice line, so a script can read stdout with no parse of the text output.

The document has these keys:

| Key | Value |
| --- | --- |
| `configured` | `true` |
| `notice` | The notice of the [tested tier](#tested-and-compatible-models) that `emod ai` prints. Only a model outside the tested tier gets this key. |
| `slices` | A slice result for each slice with a gap, in the order of the text output. An empty list when the model has no gap. |
| `source` | The whole file as `emod fmt` writes it, with the specs of each slice that converges. Empty when no slice converges. |
| `diff` | The diff of `source` against the file, as the text output prints it. Empty when no slice converges. |
| `usage` | The tokens of all calls, in `input_tokens` and `output_tokens` |
| `written` | `true` when `--apply` wrote the file. Only a run that wrote the file has this key. |
| `error` | The message of the error of a model call that fails, or of the write of `--apply`. Only a run with such an error has this key. |

Each slice result has these keys:

| Key | Value |
| --- | --- |
| `name` | The name of the slice |
| `gaps` | The gaps of the slice, in the order that the call numbers them |
| `specs` | A spec record for each suggestion of the slice, in the order of the answer. An empty list for a slice that does not converge. |
| `converged` | `true` when a suggestion closes each gap of the slice and adds no diagnostic |
| `attempts` | The number of attempts for the slice |
| `diagnostics` | The diagnostics of the last attempt of a slice that does not converge, as the records of `emod lint --format json`, in the order of the text output. An empty list for a slice that converges. |
| `usage` | The tokens of the calls for the slice, in `input_tokens` and `output_tokens` |

Each gap has these keys:

| Key | Value |
| --- | --- |
| `kind` | `rejection-without-spec`, `invariant-never-exercised`, `no-rejection-path`, `outcome-without-spec`, `view-without-spec` or `automation-without-spec` |
| `slice` | The name of the slice |
| `context` | The name of the context of the slice |
| `aggregate` | The name of the aggregate of the slice. Empty for a slice that a context declares directly. |
| `command` | The command that the spec names in `when`. Only a gap of the kinds `rejection-without-spec`, `invariant-never-exercised`, `no-rejection-path` and `outcome-without-spec` has this key. |
| `invariants` | The invariants that the spec can name in `rejected(...)`. Only a gap of the kinds `rejection-without-spec`, `invariant-never-exercised` and `no-rejection-path` has this key. |
| `event` | The event that the `then` of the spec holds. Only a gap of the kind `outcome-without-spec` has this key. |
| `outcome_events` | The events that the `then` of the spec can name. Only a gap of the kind `outcome-without-spec` has this key. |
| `view` | The view that the spec names in `then`. Only a gap of the kind `view-without-spec` has this key. |
| `automation` | The automation whose command the spec names in `then`. Only a gap of the kind `automation-without-spec` has this key. |
| `on_event` | The `on` event of the automation, which the spec names in `when`. An automation on an `every` schedule has no `on` event, so its gap has no `on_event`. |
| `boundary` | The events that the `given` of the spec can name |
| `findings` | The findings that the gap closes, as the records of `emod lint --format json`. An empty list for a gap that no lint rule reports, such as a view gap or an automation gap. |

Each spec record has these keys:

| Key | Value |
| --- | --- |
| `spec` | The spec as data: the object that `emod export --format json` writes for a spec, with `name`, `given`, `when` and `then`. A suggestion has no position, so the object has no position key. |
| `source` | The `spec` block as `emod fmt` writes it, at column 0 |

The first suggestion of the [example](#suggest-specs) has this spec record:

```json
{
  "spec": {
    "name": "refuses a copy already on loan",
    "given": [
      {
        "name": "CopyBorrowed",
        "payload": [
          {"name": "memberId", "value": "M-2207"},
          {"name": "copyId", "value": "C-93204"}
        ]
      }
    ],
    "when": {
      "name": "BorrowCopy",
      "payload": [
        {"name": "memberId", "value": "M-1042"},
        {"name": "copyId", "value": "C-93204"},
        {"name": "dueOn", "value": "2026-12-04"}
      ]
    },
    "then": {"rejected": "OneLoanPerCopy"}
  },
  "source": "spec \"refuses a copy already on loan\" {\n  given = [CopyBorrowed({ memberId = \"M-2207\", copyId = \"C-93204\" })]\n  when  = BorrowCopy({ memberId = \"M-1042\", copyId = \"C-93204\", dueOn = \"2026-12-04\" })\n  then  = rejected(OneLoanPerCopy)\n}\n"
}
```

The line of each diagnostic counts the lines of your file as `emod fmt` writes it, with the specs of the last
attempt added, as the text output prints it. The `file` of each diagnostic is the path of your file. A line
can point at other text in your file, so a script matches a diagnostic by its `rule` and its `message`, as the
check of emod does.

After a model call that fails, the document still holds the slices that end before that call, the `source`
and the `diff` of their specs, and the `usage` of each call, the failed call included. `error` holds the
message of the error, and the command also prints the error on stderr. The exit codes are the exit codes of
the text output.

`--apply` with `--format json` writes the file as with the text output, and the command prints the document
after the write. The document holds `written` as `true` when the command wrote the file. When the file
changed after emod read it, or emod cannot write it, the document has no `written`, and `error` holds the
message. Stdout holds no line about the write.

With no AI configured, the document holds `configured` as `false` and `setup`, the setup steps that
`emod ai` prints, and the exit code is 0:

```json
{"configured":false,"setup":"AI is not configured, so emod runs without it.\n..."}
```

A model with no gap gets no call, and the document holds no slice:

```json
{"configured":true,"slices":[],"source":"","diff":"","usage":{"input_tokens":0,"output_tokens":0}}
```

## Set up AI in the desktop app

In the desktop app, **AI ▸ Settings…** opens a dialog with the provider, the endpoint, the model, the
cheap model, the effort and the API key. The dialog shows the settings that the app uses, from the same
sources and in the same order as `emod ai status`.

- A setting that an environment variable gives is read-only in the dialog, and the dialog names the
  variable. The variable wins over the config file, so Save does not change that setting.
- **Check** sends one small request with the values of the dialog, also before you save them. The dialog
  shows the answer of the model and its tokens, or the error of the provider. Check changes no field and
  writes no file.
- While a check runs, the dialog shows **Cancel**. Cancel stops the check and its request to the provider,
  and the dialog says `The check stopped.` **Check** works again at once. A close of the dialog also stops
  the check: **Close**, Escape, or a Save that writes the file.
- **Save** writes the settings to `~/.config/emod/config` with mode `0600`, so that only you can read the
  file. It keeps the other lines of the file and its comments. When the configuration refuses a value, for
  example an unknown provider, the dialog shows the reason and the file does not change.

### The API key field

The **API key** field is empty each time the dialog opens. The dialog never shows a key: the field hides
what you type, and the app gives no key back to the dialog.

Below the field, the dialog names the source of the key for the provider and the endpoint in the dialog,
for example `from ANTHROPIC_API_KEY`, `from the OS credential store`, or `from` and the path of the
credentials file. When no source gives a key, the dialog asks for the key of the host, for example
`Type the API key for gateway.example.com.`

A key belongs to one provider and one host, as in the [key store](#the-key-store). When you change the
endpoint to another host, the dialog asks for a key for the new host. emod does not copy a key from one
host to another.

| Action | What happens to the key |
| --- | --- |
| **Save** with a key in the field | Save puts the key in the OS credential store under the name `<provider>/<host>` of the provider and the endpoint that you save: the Keychain on macOS, the Credential Manager on Windows, the Secret Service on Linux. The config file never holds the key. Save removes the spaces and the line breaks around the key. |
| **Save** when the OS credential store fails | Save writes the key to `~/.config/emod/credentials.json` with mode `0600`, for example on a Linux machine with no Secret Service. At the next open, the dialog names that file as the source. |
| **Save** with an empty field | Save keeps the key that the key store holds. When the key is in the credentials file and the OS credential store works again, Save moves the key into the OS credential store and removes it from the file. |
| **Clear** | Clear removes the key of the provider and the endpoint in the dialog from the OS credential store and from the credentials file. It changes no setting. |
| **Check** | Check sends the key in the field when no variable gives a key, so you can check a key before you save it. |

- When an environment variable gives the key, the field is read-only and the dialog names the variable.
  The variable wins over the key store, so Save puts no key in the key store and moves none.
- Save refuses a key for an endpoint with no host, such as `localhost:11434/v1` with no `http://`,
  because the key store has no name for that key.
- With `EMOD_AI_KEY_STORE=file`, Save and Clear change only the credentials file.

An app that you start from the Finder or the Dock does not get the variables of your shell, so a key in
your shell profile does not reach the app. Save the key in the dialog instead. A local server through the
`openai` provider needs no key:

| Field | Value |
| --- | --- |
| Provider | `openai` |
| Endpoint | `http://localhost:11434/v1` |
| Model | A model of the server, for example `llama3.1` |

## The AI panel

In the desktop app, **AI ▸ Show AI Panel** opens the AI panel beside the diagram. The same item closes it
again.

With no AI configured, the app hides the panel, **AI ▸ Show AI Panel** and **AI ▸ Undo AI Change**. Only
**AI ▸ Settings…** stays in the AI menu. The Save in the settings dialog that configures AI opens the panel
and shows the menu items, with no restart.

The header of the panel names the provider, the model and the host of the endpoint, for example
`openai · llama3.1 · localhost:11434`. With no endpoint, the host is the API of the provider, for example
`the Anthropic API`. For a model outside the [tested tier](#tested-and-compatible-models), the header also
shows the notice that `emod ai` prints. Below the header, the panel states that each AI call sends the
model source to that host.

After a Save in the settings dialog, the header shows the new settings. When another program changes the
config file, the header shows the change the next time **AI ▸ Show AI Panel** opens the panel.

## Change the model with an instruction

The AI panel starts in **Change**, the mode for an instruction. Type what to change in the model, for
example `Add the currency of the payment.` Then click **Send**, or press Cmd-Enter or Ctrl-Enter. The panel
sends the instruction with the text that the source panel holds at the Send.

When the detail panel of a node is open at the Send, that node is the focus of the instruction. The model
reads the instruction as one about that element, and the result names the focus, for example
`Focus: event PaymentTaken`.

When the model has a context in mode `dcb` or `mixed`, the prompt of the change also holds a brief on DCB
modelling, with the rules of the DCB check and the source of each such context.

While the model works, the panel shows a line for each attempt of the repair loop. A line gives the number
of the attempt, the limit, and the number of findings that the attempt adds, with each finding. Or it says
that the attempt passes the check:

```text
attempt 1 of 4: adds 1 finding
Line 9 · warning · command-past-tense: command "PaymentProcessed" appears to be past tense; commands should use imperative form (e.g. PlaceOrder, not OrderPlaced)
attempt 2 of 4: passes the check
```

While a call runs, the panel shows **Cancel**. Cancel stops the call and its request to the provider.
Escape in the AI panel stops the call too. The panel then says
`The call stopped. The model did not change.`, and **Send** works again at once. Nothing in the model
changes, and the panel shows no result. The tokens of a stopped call do not count in the tokens of the
session, because the app gets no answer for a stopped call.

The lines stay above the result until the next Send. The result has four parts:

| Part | What it shows |
| --- | --- |
| **Notes** | The assumptions of the model, and the questions that the instruction leaves open |
| **Changes** | Each element that the result adds, removes or changes, for example `added slice "Extend a Hold"`. With a focus, the heading counts the changes outside the focus, and the list marks each of them `(outside the focus)`. A change is in the focus when its element is in the context of the focus element. |
| **Check** | The result of the check, with Accept or Try Again, and Reject |
| **Diff** | The lines of the source that the result adds and removes |

The check compares the result with the text before the change. A finding that the text before the change
already has is not a new finding.

| Check result | The panel shows | Buttons |
| --- | --- | --- |
| No new finding | `Passes the check.` | **Accept**, **Reject** |
| New findings and no new error | `New findings:` and each new finding | **Accept with N new findings**, **Reject** |
| New errors | Each new error, and that the result cannot be accepted | **Try Again**, **Reject** |

- **Accept** puts the text of the result in the source panel as an unsaved edit, and the diagram shows it.
  The AI never writes the file: **File ▸ Save** writes it, as it writes an edit that you type.
- **Reject** removes the result and changes nothing.
- **Try Again** sends the instruction again with the text that the source panel holds now.

A result is out of date when the text of the source panel changes after the Send, or when another file
opens. The panel then says so and turns Accept off. **Run again on the current text** sends the
instruction again with the text that the source panel holds now. A Save of the file does not make the
result out of date.

While the diagram holds an edit that the source panel does not hold, Send, Accept and Try Again are off,
and the panel tells you to resolve the diagram edit first.

The header counts the tokens of the session, for example
`This session: 14210 input tokens, 5120 output tokens`. The statement below the header, about the host
that gets the model source, shows until the first call.

### Undo an accepted change

**AI ▸ Undo AI Change** puts back the text that the source panel held before the last accepted change. The
text is an unsaved edit, and the diagram shows it, as after **Accept**. Each Undo goes back one accepted
change, so a series of Undo goes back through the accepted changes of the session in reverse order. The
item works also while the AI panel is closed.

Undo AI Change is on only while the source panel holds the text that the last accepted change wrote. These
events turn it off:

- A typed edit, an applied diagram edit, or a reload of the file from disk. Undo AI Change is on again
  when the source panel holds the text of the last accepted change again.
- A diagram edit that the source panel does not hold. Undo AI Change is on again when you resolve the
  diagram edit.
- An open of another file. The open ends every accepted change, so Undo AI Change stays off, also when the
  first file opens again.

A Save, the first save of pasted source and a Save As keep Undo AI Change on. A change that you undo does
not come back: Undo AI Change has no redo, and the next Accept goes on top of the accepted changes that
remain. Undo never writes the file: **File ▸ Save** writes it.

### Convert a context to DCB

**Convert to DCB** asks the model to convert one context from aggregate mode to mode `dcb`. A context is in
aggregate mode when it declares no `mode`, or `mode = aggregate`.

In the desktop app, right-click the band or the label of a context in aggregate mode, or the row or the
label of one of its aggregates. The menu shows **Convert to DCB** after **Add Slice**. These show no
Convert to DCB:

- A context in mode `dcb` or `mixed`. A context in mode `mixed` already accepts tags and `decides_on`.
- The web viewer.
- The desktop app with no AI configured.

A click on **Convert to DCB** opens the AI panel and sends one change, with that context as the focus. The
instruction is, for example, `Convert context "Reservations" to mode dcb.` The panel switches to
**Change**, and the text that you typed in the field stays. The change shows the attempt lines, and
**Cancel** and Escape stop it, as they stop a change that you send. Its tokens count in the tokens of the
session. While a call runs, or while the diagram holds an edit that the source panel does not hold, the
click opens the panel and sends nothing.

The result is a proposal, as for each change: the focus, for example `Focus: context Reservations`, the
notes, the changes, the check and the diff, with Accept or Try Again, and Reject. Read the tags and the
`decides_on` clauses in the diff, then accept or reject the conversion as one change. An element that moves
from an aggregate to its context shows in the changes as removed and added. **AI ▸ Undo AI Change** takes
back an accepted conversion, as it takes back each accepted change.

The prompt of a conversion holds the DCB brief: how to write tags and `decides_on` clauses, how to choose
the boundary of a command, and how to convert a context. The prompt also names the rules of the DCB check:
the rules whose names start with `dcb/`, the mode rules `dcb-in-aggregate-mode` and
`aggregate-in-dcb-mode`, and `spec/given-outside-boundary`. The check of the result applies these rules,
so an `aggregate` block that stays in the converted context is a finding of `aggregate-in-dcb-mode`.

**Try Again** and **Run again on the current text** send the conversion again, with the same context as the
focus, also when another node is selected.

## Ask a question about the model

In the AI panel, choose **Ask** above the field. The panel keeps the mode until you choose **Change** again.
Type a question about the model, for example `What happens after RoomHeld?` Then click **Send**, or press
Cmd-Enter or Ctrl-Enter. The panel sends the question with the text that the source panel holds at the Send.

The facts of the answer come from the exact queries of emod. For each name of the model that the question
holds, as the model writes it, the question sends the answers of `emod references` and `emod trace`: what
references the element, what follows from it and what leads to it. The model only orders and phrases these
facts. A question about the paths between two names gets the tree of what follows from the first name and
the tree of what leads to the second name.

The panel shows the answer under the heading **Answer**. An answer has no Accept, no Reject, no check and no
diff. When the model gives no text, the panel says `The model gave no answer.`

Each element that the answer names is a link. A click on a link, or Enter on it, selects the node of the
element on the diagram. The diagram highlights the node and the nodes that it touches, and moves to the
node. In a hidden slice, the link selects the copy of the element that the diagram draws. The answer gives
a context, an aggregate or a slice as text, with no link.

The diagram cannot select an element in these cases:

- The element is in a slice or a context that the visibility tree hides, and the diagram draws no copy of
  it.
- The diagram draws no node for the kind of the element: an invariant or an external system.
- A field of the open field editor holds the focus.

The panel then shows a line such as `The diagram cannot select invariant HoldReleasedOnce now.`, and the
selection stays as it was. The line goes away at the next click that selects, and at the next Send.

A name that the model does not declare gets the mark `(not in the model)`, for example
`RoomCleaned (not in the model)`. It is not a link. The mark comes from the model source that the question
sent, not from the diagram.

While a question runs, the panel shows **Cancel**. Cancel and Escape in the AI panel stop a question as they
stop a change by instruction, and the panel says `The call stopped. The model did not change.` The tokens of
an answer count in the tokens of the session.

A question never changes the text of the model. The source panel, the diagram and **AI ▸ Undo AI Change**
stay as they were before the Send. Each Send, in either mode, replaces the result that the panel shows: a
proposal or an answer.

## Data that leaves your machine

`emod ai` sends a fixed prompt: an instruction, a small example model, and a request for a model of a
library. It sends none of your files.

With a remote provider, the prompt goes to the host of the endpoint. `emod ai status` names that host,
and in the desktop app the header of the [AI panel](#the-ai-panel) names it too. With a local server, no
data leaves your machine.

Check in the desktop app sends a short fixed prompt and none of your files. It sends the prompt, and the
API key that the configuration finds for the provider and the host of the endpoint in the dialog, to that
endpoint. The key comes from the environment, or from the key store under that provider and that host.
That endpoint can differ from the endpoint in the config file, and Check never sends the key that the key
store keeps for another host.

A [change by instruction](#change-the-model-with-an-instruction) sends the model source, its JSON export
with the diagnostics of the checks, the instruction and the focus to the host that the header of the AI
panel names. It sends them with the API key for that host. When an attempt adds findings, the request of
the next attempt also sends each earlier answer and its findings.

A [conversion to DCB](#convert-a-context-to-dcb) sends what a change by instruction sends, and its prompt
also holds the DCB brief and the rules of the DCB check. The brief and the rules are fixed text. The prompt
also prints the source of the context again, which is part of the model source.

A [question](#ask-a-question-about-the-model) sends the model source, its JSON export with the diagnostics
of the checks, the facts of the exact queries for each name that the question holds, and the question to
the host that the header of the AI panel names. It sends them with the API key for that host.

`emod ai specs` sends one request for each attempt of each slice with a gap, to the host of the endpoint,
with the API key for that host. A request holds the names of the context and the aggregate of the slice,
and the source of the slice as the file writes it: its description, its comments and the specs that the
slice already has. It also holds its gaps, with the lint findings that each gap closes and the path of the
file in each finding, each invariant in scope with its statement, the boundary of each gap, the event and
the outcome events of each outcome gap, the view of each view gap, and the automation of each automation
gap with its on event or its schedule and the command that it issues. From the other slices, it holds the
whole declaration of each event and command that the slice can name, as the file writes it: its
description, the comments inside it, its declared fields, and the tags of each event in a DCB context.
From the other slices, it holds no declaration of the view that an automation reads, and the declaration of
the command that an automation issues only when a gap of the slice names that command in its `when`. The
schema of the answer names these events and commands, their fields, the invariants in scope,
the views of the view gaps and the commands that the automations issue. When an attempt fails, the request
of the next attempt also holds each earlier answer and its diagnostics. A request holds no other slice and
no spec of another slice.

## Tested and compatible models

| Tier | Models | What emod promises |
| --- | --- | --- |
| Tested | Claude through the `anthropic` provider | emod tests its AI features on these models and sets their defaults. |
| Compatible | Any model behind the `openai` provider that supports JSON Schema output | The check of emod applies to each answer. emod does not measure the quality of the judgement. |

With the `openai` provider, `emod ai` prints a notice about the tier on each run, and the desktop app
shows the notice in the header of the [AI panel](#the-ai-panel).
