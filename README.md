# decide

Ask a yes/no question in a shell pipeline. Get `yes`, `no`, or `unknown` and an exit code your script can use.

[日本語の使い方](README.ja.md) · [Examples](examples) · [MIT license](LICENSE)

```sh
printf '%s\n' 'All 48 tests passed.' | decide 'Did every test pass?'
printf '%s\n' 'Cannot sign in' 'Add a dark theme' | decide filter 'Is this a bug report?'
decide image screenshot.png 'Is the submit button visible?'
```

Decide uses the [OpenAI Decisions API](https://developers.openai.com/api/docs/guides/decisions) with your own API key. You can also run it as a local MCP server or build the macOS menu bar app. The app, CLI help, built-in prompts and some diagnostics are in Japanese. You can write questions and rules in English.

## Install for AI agents

Use the [decide skill](skills/decide/SKILL.md) to help an agent choose a command, estimate API calls, and verify findings. The skill and CLI install separately. With Go 1.25+ and Node.js 22.20+ available, run these commands for Codex.

```sh
go install github.com/kazuki-oshino/decide/cmd/decide@latest
npx skills add kazuki-oshino/decide --skill decide -a codex -g
```

Make sure `decide` is on `PATH`. The second command installs the skill in `~/.agents/skills/decide/` across projects. Omit `-g` for the current project only. For Claude Code or Cursor, replace `codex` with `claude-code` or `cursor`. See the [skills CLI](https://github.com/vercel-labs/skills) for other agents.

Try this prompt in Codex from a project with screenshots. The preview needs no API key.

> $decide List the screenshots in ./screenshots that QA would check and estimate the number of calls. Do not send any files.

For live checks, set `OPENAI_API_KEY` or `OPENAI_API` in the agent's environment. Keep credentials out of the skill. Update the global skill with `npx skills update decide -g`. See the [worked examples](skills/decide/references/examples.md) for more workflows.

## Install

Use Go 1.25 or newer.

```sh
go install github.com/kazuki-oshino/decide/cmd/decide@latest
```

Make sure your Go binary directory is on `PATH`. To build from a checkout, run the following commands instead.

```sh
git clone https://github.com/kazuki-oshino/decide.git
cd decide
go build -o bin/decide ./cmd/decide
export PATH="$PWD/bin:$PATH"
```

Try a local preview first. This prints the planned request count to stderr without contacting OpenAI.

```sh
printf '%s\n' 'All tests passed.' | decide --dry-run 'Did the tests pass?'
```

For live requests, set `OPENAI_API_KEY` in your environment. If both are set, `OPENAI_API` takes precedence. Your API account pays for requests. Keep the key out of commands, rule files, and version control.

## Use the exit code

```sh
decide ask 'Does the report mention a failure?' < report.txt
case $? in
  0) echo 'Review the failure' ;;
  1) echo 'No failure reported' ;;
  2) echo 'Check the input, API status or uncertain result' ;;
esac
```

At the default threshold, a yes probability of at least 80% gives `yes`, and 20% or less gives `no`. In between, decide reports `unknown`. Treat the probability as a model estimate.

| Exit | Single question | `filter`, `search`, `lint` and `qa` |
| --- | --- | --- |
| 0 | Yes | At least one match or finding |
| 1 | No | No matches |
| 2 | Uncertain, refused or failed | At least one uncertain result, refusal or error |

**A lint or QA finding exits with 0.** Handle this explicitly in CI. For a multi-question `check`, any uncertainty takes precedence over a positive match.

## Choose a command

```sh
# Pick one label or score a passage from 0 to 100
printf '%s\n' 'The app crashes at launch.' | decide --json classify 'bug,request,question'
decide score 'How clearly does the message describe the next step?' < message.txt

# Preview the exact paths and line ranges before sending their contents
decide search --list src 'Does this code retry a network request?'
decide --max-calls 10 --usage search src 'Does this code retry a network request?'
decide search --images screenshots 'Is a retry button visible?'

# Check added lines or compare screenshot folders by relative path
git diff --cached -- src | decide lint --list
git diff --cached -- src | decide lint
decide qa --baseline previous current
```

`filter` checks each nonempty line in order. Text search checks up to 80 lines at a time. Image search checks one image at a time. No persistent search index is built. For screenshot comparisons the first image is the baseline. The built-in QA rules look for clipping, overlap and missing controls.

### Ask several questions in one request

Save the following as `review.yml`.

```yaml
rules:
  - name: repro
    question: "Does the report include steps to reproduce the issue?"
  - name: version
    question: "Does it specify an app version?"
```

```sh
decide --json check --rules review.yml < report.txt
```

`--json` writes one JSON object per result. You can also pass `--rules` to `lint` or `qa`. For these two commands, write questions where a yes answer identifies a problem. Custom rules replace the defaults.

### Monitor Codex runs

```sh
# From the checkout, replay a synthetic run without an API key
decide watch --id demo < examples/watch.jsonl

# On macOS, show the run in the menu bar and request a notification
codex exec --json 'Investigate the failing tests' | decide watch --id tests --menu --notify
```

`watch` consumes [Codex JSON events](https://learn.chatgpt.com/docs/non-interactive-mode). It uses local heuristics to flag repeated command failures, possible missing checks and requests for input. It exits with 0 on completion, 1 for review or attention, and 2 on failure or interruption. Add `--ai` to send the final message and counts to OpenAI for additional checks. An optional `--task` adds the supplied task description. The final message may itself quote sensitive data.

On macOS, `--menu` appends the run ID, timestamp, status and a short status label to `~/Library/Application Support/Decide/watch.jsonl`. Use a non-sensitive run ID.

### Run as an MCP server

`decide mcp` exposes `decide_ask`, `decide_classify` and `decide_score` over standard input and output. Each tool takes `text` and `question`. Classification also takes `choices`. The tools send these inputs to OpenAI and have no file or shell access.

Example [Codex configuration](https://learn.chatgpt.com/docs/extend/mcp?surface=cli) with an absolute executable path and the name of an environment variable.

```toml
[mcp_servers.decide]
command = "/absolute/path/to/decide"
args = ["mcp"]
env_vars = ["OPENAI_API_KEY"]
```

### Build the Mac app

Use macOS 26 or newer, Swift 6.2 or newer, and [just](https://just.systems/). Run `just run` from the repository root to build and launch the locally signed app. **Control + Option + Command + D** previews selected text. **Command + Return** sends the preview and questions. You can also paste text or open an image. Selection capture requires Accessibility permission, and screen capture requires Screen Recording permission. The app can store your key in the local Keychain. See the [Mac guide in Japanese](macos/README.md).

## Privacy and limits

- Live requests send the selected content, questions and labels to OpenAI. Inspect screenshots and text before sending. Images can include metadata. Avoid sending secrets or material you cannot share.
- Use `--list` with `lint`, `qa` or `search` to inspect the scope, then `--dry-run` before the command to count calls. Recursive scans in a Git working tree exclude ignored untracked files. Explicit file paths, diffs and baseline images do not use Git ignore rules. Automatic secret detection is partial.
- The default cap is 50 calls per process. Bulk scans stop before sending if the plan exceeds the cap. A streaming filter can send up to the cap before stopping. Restarting the process resets the count. There is no monthly spending limit in the tool.
- Global options go before the command. `--usage` reports calls, questions and returned input token counts on stderr. `--timeout` sets the per-request deadline, with a 15-second default and a 30-second maximum.
- The optional `dictation` command compares two Japanese transcript candidates supplied as JSON in `apple` and `cohere`. It sends text only and returns an existing candidate. When the API is unavailable or uncertain, it keeps the final Cohere candidate if present.

## Development

Run `go test ./...` for the CLI. On macOS, `just check` also runs dependency verification, Go vet, Go race tests, Swift tests and Git whitespace checks. The tests use local fixtures and require no API key.

## License

[MIT](LICENSE). See [third-party notices](THIRD_PARTY_NOTICES.txt) for dependency licenses.
