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

- Omit `Files` for chat only. To let the model request a file, list up to 16 visible filenames directly inside the selected directory. Configure a workspace root. The model must support streamed function calls. Each read requires a separate **Allow once** decision. The approved file goes to the provider. Denial or timeout stops the turn. Only regular UTF-8 text files up to 16 KiB are supported. The worker permits up to three reads per turn. There is no shell or write tool.
- Each follow-up carries up to six preceding exchanges. Raw tool results stay within the current turn. Responses may quote them. Restarting clears context by default. [Encrypted transcript recovery](resume.md) can restore completed turns while the profile configuration still matches.
- Supply both `InputPerMillion` and `OutputPerMillion` in USD to estimate costs from reported usage. Review the model's pricing first. Caching, tiered charges and provider fees are outside this calculation. Missing usage is unknown. Estimates feed existing spending thresholds.
- Use the same worker and profile in a delegated assignment or review stage. For example, ask a CLI agent to implement a change and an API profile to review the supplied summary. Separate workers need an explicit handoff to see each other's project files.
