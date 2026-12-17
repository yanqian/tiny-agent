# Part 6A — Conversation sessions

Status: implementation draft; Go checks and live experiments not yet run.

- A CLI run without `-session` preserves the v0.5.0 behavior: no persistent history.
- `-session ID` loads or creates a local session in `.tiny-agent/sessions/ID.json`. IDs use 1–64 lowercase ASCII letters, digits, hyphens or underscores, starting with a letter or digit. A missing file starts a new session; invalid or unreadable existing files fail rather than silently resetting history.
- The snapshot contains ID and original conversation history (user, assistant, tool messages), including tool-call correlation IDs. The current run supplies its own system prompt. Saved history must start with a user message, contain complete tool batches, and end with a nonempty tool-free assistant reply.
- Agent updates the supplied session only on successful completion of the entire run, including any follow-up tasks. CLI saves that snapshot after Run returns successfully. A failed run does not replace the preceding snapshot. A save error is reported separately from task execution; external effects are not rolled back.
- Save uses a private temporary file and rename; this is not a power-loss durability guarantee. The directory is gitignored; files are plaintext, not encrypted. Use only synthetic data. The working directory and local files are trusted; this is not a multi-user security boundary.
- Model-call budget, steering/follow-up queues, compaction state, grants and pending approval remain run-local (model-call budget resets per task). No previous tool call is replayed. Prior tool observations can still be visible as historical data even if the current permission policy denies a new read.
- Existing ContextManager still builds the model-facing context from original history. Its user-message pinning can eventually exhaust the context budget; compaction may be repeated across runs.
- No concurrent writes to the same session, schema migration, checkpointing, crash recovery, external effect reconciliation, or session-scoped grants.

## Planned validation

Deterministic tests: store round-trip including tool correlation, replacement, isolation, invalid IDs and snapshots; restore into a new Agent with a fresh budget and current system prompt; no-session compatibility; failed run leaves history unchanged.

Live experiments (sequential, using synthetic demo records):

```bash
go run ./cmd/tiny-agent -session demo-6a -debug \
  "Investigate demo-42. Look up its related metric and report how many requests failed."
go run ./cmd/tiny-agent -session demo-6a -debug \
  "How many requests failed? Answer using only the prior conversation, without calling tools."
go run ./cmd/tiny-agent -session fresh-6a -debug \
  "How many requests failed? Answer using only the prior conversation, without calling tools."
go run ./cmd/tiny-agent -debug \
  "How many requests failed? Answer using only the prior conversation, without calling tools."
```

Use unused IDs for a clean experiment. Compare restored/saved message counts, JSON history, model answers and tool-call traces. The same-session answer should reflect prior evidence (120 failed requests); controls lack that evidence, and should report uncertainty. Model output is probabilistic; verify the actual restored messages, not just the answer.
