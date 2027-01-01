[Manual](../README.md#everyday-use) / Everyday use

# Chat through a model API

Use **Synaxis API** for a model exposed through a streaming Chat Completions endpoint. The control plane schedules sessions, records reported usage and handles approvals. The selected worker runs the conversation and makes the HTTP requests. A CLI subscription or login does not configure API access.

## Configure a worker

Create a file outside the workspace such as `/private/synaxis/profiles.json`. Use an absolute path and owner-only permissions (0600). Each name identifies one endpoint and model. This example assumes a compatible local server and an installed model.

```json
{
  "local": {
    "Endpoint": "http://127.0.0.1:11434/v1/chat/completions",
    "Model": "model-name",
    "System": "Review the supplied work and flag missing tests.",
    "Files": ["README.md"]
  }
}
```

Replace the model name. Add a `Key` field for a provider that expects a bearer token. Keys require HTTPS. Use the complete request URL without query parameters, embedded credentials or fragments. Redirects are rejected. In Docker, loopback refers to the container itself.

```sh
export SYNAXIS_API_PROFILES=/private/synaxis/profiles.json
export SYNAXIS_WORKSPACE_ROOT=/absolute/path/to/projects
export SYNAXIS_WORKSPACE_STRICT=1
synaxis doctor
synaxis -client reviewer -server http://control-plane.local:8080
```

The doctor checks configuration offline. Restart the worker after editing the file. Service installation preserves the file path. For containers, see [Mount API profiles](../install/workers.md#mount-api-profiles).

Open **New session → Synaxis API**, choose a profile and enter a prompt. The dashboard shows the model configured for that profile. The profile file stays on the worker. Keep secrets out of model names, endpoints, prompts and shared files. Anyone able to dispatch work to this profile can incur charges.

## Compatibility

The adapter sends a streaming request with `stream_options.include_usage` and reads server-sent JSON events. Use a model that accepts this format and ends a completed text response with `finish_reason: "stop"`. CLI session attachment, interactive terminals and provider-specific reasoning controls are unavailable in this mode.

| Provider | Example endpoint |
| --- | --- |
| [OpenAI](https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create) | `https://api.openai.com/v1/chat/completions` |
| [Anthropic compatibility API](https://platform.claude.com/docs/en/api/openai-sdk) | `https://api.anthropic.com/v1/chat/completions` |
| [Gemini compatibility API](https://ai.google.dev/gemini-api/docs/openai) | `https://generativelanguage.googleapis.com/v1beta/openai/chat/completions` |
| [OpenRouter](https://openrouter.ai/docs/api/reference/overview) | `https://openrouter.ai/api/v1/chat/completions` |
| [Ollama](https://docs.ollama.com/api/openai-compatibility) | `http://127.0.0.1:11434/v1/chat/completions` |

These are configuration examples. Compatibility varies by model and provider. Start without files and confirm a short reply before enabling tools. Automated tests use a local provider fixture.

## Sharing, context and cost

- Omit `Files`, `EditFiles` and `Tests` for chat only. To let the model request a file, list up to 16 visible filenames directly inside the selected directory. Configure a workspace root. The model must support streamed function calls. Each read requires a separate **Allow once** decision. The approved file goes to the provider. Denial or timeout stops the turn. Only regular UTF-8 text files up to 16 KiB are supported. Read access alone grants no permission to edit or run tests.
- Each follow-up carries up to six preceding exchanges. Raw tool results stay within the current turn. Responses may quote them. Restarting clears context by default. [Encrypted transcript recovery](resume.md) can restore completed turns while the profile configuration still matches.
- Supply both `InputPerMillion` and `OutputPerMillion` in USD to estimate costs from reported usage. Review the model's pricing first. Caching, tiered charges and provider fees are outside this calculation. Missing usage is unknown. Estimates feed existing spending thresholds.
- Use the same worker and profile in a delegated assignment or review stage. For example, ask a CLI agent to implement a change and an API profile to review the supplied summary. Separate workers need an explicit handoff to see each other's project files.

## Approve edits and tests

Start with a trusted disposable checkout. Configure `SYNAXIS_WORKSPACE_STRICT=1` and an absolute `SYNAXIS_WORKSPACE_ROOT` on the worker. The following profile allows the model to request one file and propose replacements in it. The test command is an example for a worker with Go installed at the indicated path.

```json
{
  "development": {
    "Endpoint": "http://127.0.0.1:11434/v1/chat/completions",
    "Model": "model-name",
    "Files": ["parser.go"],
    "EditFiles": ["parser.go"],
    "Tests": {
      "unit": ["/usr/local/go/bin/go", "test", "./..."]
    }
  }
}
```

1. Select the checkout as the working directory. Ask the agent to explain a change, propose an edit and run the named suite.
2. Review each request separately. **Allow once** shares the requested file with the model. **Apply edit** replaces a unique text fragment after you review the diff. Deny the request to leave the file untouched. The worker rejects stale contents and refuses links, read-only files and files owned by a different user.
3. **Run tests** executes the configured argument list directly in the workspace. The model selects a suite name. Only the outcome goes back to the model. A run times out after two minutes.

Keep command arguments free of secrets. The approval card shows the executable and arguments. Tests execute project code as the worker user, even if a previous step changed that code. Use a dedicated worker with minimal filesystem and network access for untrusted workloads. Test processes receive the worker's PATH and HOME and CI=1.

The profile accepts up to 16 editable direct filenames and 12 test suites. Each command needs an absolute executable path and accepts up to 32 entries including the executable. The original and replacement together must fit the 32 KiB approval envelope after JSON encoding. The model can make three sequential tool requests per turn. Denying a request ends the turn. Review the checkout before retrying because earlier approved changes remain in place.
