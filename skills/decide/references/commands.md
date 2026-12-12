# Command reference

Use `decide [global options] COMMAND [command options] [arguments]`. Quote questions and paths. Pass source text on stdin. Keep stderr separate from JSON Lines on stdout.

## Inputs and costs

| Invocation | Unit of work |
| --- | --- |
| `ask 'question'` | One yes/no decision for stdin. You may omit `ask`. |
| `image FILE 'question'` | One image, one question. |
| `check --rules FILE [--image IMAGE]` | All named yes/no questions for one text or image in one request. |
| `classify 'bug,request,other'` | One label for the entire input. Use 2–255 distinct choices. |
| `score 'criterion'` | One 0–100 rating, derived from a five-level expected value. |
| `filter 'question'` | One request per nonempty line. JSON results include the original line number and text. |
| `search ROOT 'question'` | One request per text chunk of up to 80 lines. |
| `search --images ROOT 'question'` | One request per image. |
| `lint [--rules FILE] [FILE ...]` | One request per chunk. With no paths, read a unified diff and check only consecutive added lines. |
| `qa [--rules FILE] [--baseline OLD] CURRENT` | One request per image or matched pair. Use a pair of files or matching directory trees. |
| `watch [--id ID]` | Local analysis of Codex JSONL on stdin. `--ai` may send the last message, counts and optional `--task` per turn. |
| `dictation` | Compare one pair of Japanese transcript candidates supplied as `apple` and `cohere` in JSON. Check `fallback` and `reason` even on success. |

## Flags and limits

- `--dry-run` counts planned work locally. `--usage` reports attempted calls, questions, and returned input tokens on stderr. For `lint`, `qa`, and `search`, run `--list` separately to see paths. Preview and live execution read the files separately.
- `--max-calls N` defaults to 50. Scans over budget stop before sending. `filter` streams up to the limit and may already have sent part of the input. A new process starts a new counter.
- A scan accepts up to 128 targets and 32 MiB total. A baseline pair counts as one target and both images contribute to the size. Each text file or diff is limited to 1 MiB and each image to 8 MiB. Recursive scans in a Git worktree skip ignored untracked files. Explicit paths, diffs and baseline images bypass that Git filter. Secret detection is partial. Images can include metadata.
- `--threshold 0.8` accepts yes at probability ≥ 0.8 and no at ≤ 0.2. Classification below the threshold yields unknown. Scores are returned regardless of confidence.
- `--input-json` takes a JSON object or an array of objects for `ask`, `check`, `score` or `classify`. An array is still a single input. `--json` controls output independently.
- A `check` with any uncertain result exits 2. Otherwise, any yes exits 0 and all no exits 1. Scan output lists positive findings. Read stderr for exclusions and unresolved items.
- `watch --menu` and `watch --notify` opt into local history and notifications on macOS. A final message can contain sensitive excerpts even when raw command output is omitted.

When an MCP client already has the decide server configured, `decide_ask`, `decide_classify` and `decide_score` take `text` and `question`. Classification also takes `choices`. These tools send the supplied data to OpenAI. Use the CLI for offline previews, files, diffs and budget controls.
