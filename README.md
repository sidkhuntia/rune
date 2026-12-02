<p align="center">
  <img src="rune_icon.png" alt="Rune Logo" width="200" height="200">
</p>


# Rune 🚀

**Rune** is an AI-powered CLI tool that generates descriptive Git commit messages by analyzing your code changes. It works with OpenRouter, Google Gemini, and any OpenAI-format API: OpenAI, Ollama, LM Studio, Groq, or your own gateway.

## Features

- **Any model**: OpenRouter (every `vendor/model` slug), Google Gemini, or any OpenAI-format endpoint
- **Follows the guidelines**: every message is checked for length, a valid Conventional Commits type and imperative mood. If one breaks a rule, Rune asks the model to fix it before you see it
- **Matches your repo**: detects Conventional Commits vs plain history and writes in the same style
- **Several candidates**: pick one, edit one, or regenerate with a hint
- **Safe by default**: lockfiles and generated files are dropped from the diff, keys live in your OS keychain
- **Scriptable**: `--yes`, `--dry-run`, environment-variable keys for CI

## Installation

```bash
brew install sidkhuntia/tap/rune          # Homebrew
go install github.com/sidkhuntia/rune/cmd/rune@latest
rune --update                             # update later (or: brew upgrade rune)
```

## Setup

```bash
rune --setup
```

Pick a provider, give it a key, and choose how staging should work. Or skip setup and export a key:

| Provider | Environment | Notes |
| --- | --- | --- |
| OpenRouter | `OPENROUTER_API_KEY` | Any model slug: `rune -m anthropic/claude-sonnet-4` |
| OpenAI-compatible | `OPENAI_API_KEY`, `OPENAI_BASE_URL` | Base defaults to `https://api.openai.com/v1`; any model name your endpoint serves |
| Google Gemini | `GEMINI_API_KEY` | |

### OpenAI-format APIs

```bash
# OpenAI
export OPENAI_API_KEY=sk-...
rune -m gpt-4o-mini

# Ollama or LM Studio: no key needed for a local server
export OPENAI_BASE_URL=http://localhost:11434/v1
rune -m llama3.1

# Groq, Together, a company gateway: anything that speaks /chat/completions
export OPENAI_BASE_URL=https://api.groq.com/openai/v1 OPENAI_API_KEY=gsk_...
rune -m llama-3.3-70b-versatile
```

`rune --setup` (option 3) saves the base URL and model so you do not need the variables. Rune adapts to newer OpenAI models on its own (`max_completion_tokens`, no custom temperature) and retries rate limits and upstream errors.

## How it works

Rune sends the model more than a raw diff: your branch name, your last few commit subjects (so it matches your style, Conventional Commits or plain), a `--stat` summary, and a diff with lockfiles and generated files removed and each file size-bounded.

It proposes several candidates at once:

```
1  feat(client): add exponential backoff retries to Do
2  feat(client): implement retry with exponential backoff
   Do now accepts a function and retries it up to three times ...

1-2 commit   e edit   r regenerate (add a hint: r shorter)   q quit
>
```

- `1`..`N` commit that message; `e` / `e2` edit one first
- `r` regenerates (never repeating earlier subjects); `r mention the cache` steers it
- `rune --hint "focus on the auth change"` steers the first round
- `rune -n 1` for a single candidate, `rune --style plain|conventional` to override detection
- `rune --dry-run` previews without committing; `rune -y` commits non-interactively (CI/scripts)
- Set `OPENROUTER_API_KEY`, `OPENAI_API_KEY` or `GEMINI_API_KEY` to run without `rune --setup`

## Usage

```bash
rune                      # message for staged changes, then choose
rune --all                # include unstaged changes
rune --dry-run            # preview, commit nothing
rune -y                   # commit the first message without asking
rune -m <model>           # short name, full ID, or any model your provider serves
rune --set-default-model <model>
rune --list-models
rune --hint "focus on the auth change"
rune --style plain        # or conventional; default matches your history
rune -n 1                 # one candidate instead of several
rune --edit=false         # skip the editor
rune -v                   # verbose
```

## Configuration

`~/.config/rune/config.json` (API keys are in your OS keychain, never in this file):

```json
{
  "provider": "openai",
  "model": "gpt-4o-mini",
  "base_url": "https://api.openai.com/v1",
  "staged_only": true,
  "auto_stage_all": false
}
```

## The rules Rune enforces

- Subject: imperative mood, under 50 characters (never over 72), no trailing period
- Conventional Commits style: `type(scope): description` with type one of `feat fix docs style refactor perf test build ci chore revert`
- Plain style: no prefix, capitalized verb
- Body: blank line after the subject, wrapped at 72, bullet lists kept as lists
- Nothing the diff does not show

A message that breaks a rule is sent back to the model once with the exact problems. If it is still too long it is cut at 72 characters, and anything still off is flagged before you commit.

## Troubleshooting

- **No changes to commit**: stage with `git add`, or use `--all`
- **API key not found**: run `rune --setup`, or export the provider's key variable
- **Model not found**: with OpenRouter use the full `vendor/model` slug; with an OpenAI-format endpoint any name it serves works
- **Editor**: set `EDITOR`; the default is `vi`
- Use `rune -v --dry-run` to see what is sent

## Contributing

```bash
go vet ./... && go test -race ./...
```

Releases are automatic on merge to `main` ([RELEASE_STEPS.md](RELEASE_STEPS.md)); use Conventional Commit subjects.

## License

MIT, see [LICENSE](LICENSE).
