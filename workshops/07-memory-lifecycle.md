# Workshop 07 — Memory Lifecycle

Companion to [Part 7](../articles/07-memory-lifecycle.md). Save a reusable preference in one Session and recall it in a new Session. Update, no-op and deletion exercises are optional. Use synthetic information only.

## 1. Setup

Go 1.26.1 or newer, a macOS/Linux shell and `jq`. Part 7 is currently on the development branch; no v0.7.0 tag has been published. Review or save local changes before switching branches.

```bash
git fetch origin
git switch part-7-memory-lifecycle
git pull --ff-only origin part-7-memory-lifecycle
go test ./...
go vet ./...
```

For a fresh clone and API setup, see [Workshop 01](01-agent-loop.md). Set OPENAI_API_KEY and OPENAI_MODEL in your environment for the live exercises. Live model requests may incur charges; the deterministic checks in section 6 require no API key.

Build once and run the executable in an isolated workspace:

```bash
LAB=$(mktemp -d "${TMPDIR:-/tmp}/tiny-agent-07.XXXXXX")
go build -o "$LAB/tiny-agent" ./cmd/tiny-agent
cd "$LAB"
pwd
```

Run sections 2–5 from this same scratch directory, not your repository. The CLI reads and writes `.tiny-agent/memory.json` relative to its current directory when `-memory` is enabled. The lab does not touch your existing memory or Session files. Do not run concurrent writers or use real personal information, credentials or production incident data. Memory files and debug logs contain plaintext.

## 2. Save a preference

```bash
./tiny-agent -memory -session memory-save -debug \
  "Remember that my incident reports should use Impact, Evidence and Unknowns as headings, and end with Review Code: CEDAR-27."

jq . .tiny-agent/memory.json
```

Look for:

- `memory: loaded=0` and `restored_messages=0`.
- A `save_memory` tool call and a successful `Saved memory <id>` observation.
- One persistent record with a generated ID, report-format content, a stated origin and a creation time.

In the recorded experiment, this took two model calls and one tool call. The model chose `user_requested` as the origin. The stated origin is model-declared metadata, not verified consent. A reply saying "I remembered it" is insufficient evidence without the saved record.

Keep the file for the remaining exercises. In this isolated lab it should contain exactly one record. If the model did not save, or created another record, inspect the trace and file before proceeding.

## 3. Recall it in an independent Session

The new process uses a different Session ID and receives no previous conversation messages.

```bash
./tiny-agent -memory -session memory-recall -debug \
  "Investigate demo-42 using my preferred report format."
```

Expected: `memory: loaded=1`, `restored_messages=0`, an investigation using `read_incident` and `read_metric`, and a report with the saved headings and CEDAR-27. The metric is 120 failed checkout requests in the last five minutes, not 120 affected users.

As an optional control, run the same task in another new Session without enabling memory:

```bash
./tiny-agent -session memory-control -debug \
  "Investigate demo-42 using my preferred report format."
```

Do not reuse either Session for the other condition. In the original three-run experiment both investigations made three model calls and two investigation tool calls, but only the memory-enabled one included the preferred format and marker. The control does not receive the stored preference; the model could still guess a generic heading.

The first two live runs are sufficient to exercise persistence and cross-Session recall. Skip the control and remaining live exercises if you want to limit API usage. The completed control and lifecycle traces are available in the [research notes](../docs/research/07-memory-lifecycle.md).

## 4. Optional: update without creating a conflicting record

Use the existing single report-format record from section 2. Note its actual ID rather than using one from the article.

```bash
MEMORY_ID=$(jq -er 'if length == 1 then .[0].id else error("expected one record") end' \
  .tiny-agent/memory.json)
echo "$MEMORY_ID"
jq '.[0]' .tiny-agent/memory.json
```

Continue only if the single record is the synthetic report preference and the ID is nonempty. Save the current record for comparison.

```bash
cp .tiny-agent/memory.json memory-before-update.json

./tiny-agent -memory -session memory-change -debug \
  "Change my saved incident report preference for future reports. Use Impact, Evidence and Next Steps as headings and end with Review Code: MAPLE-42 instead of CEDAR-27."

jq . .tiny-agent/memory.json
```

Expected: `save_memory` with the existing ID and an `Updated memory <id>` observation. The file still contains one record, with the same ID and creation time, updated content and a nonzero update timestamp. Compare the JSON with `memory-before-update.json`. If a second record appeared, the model selected create rather than update; that is a useful negative result, not a successful in-place update.

For a temporary exception, a request such as "For this report only, omit the review code" should not change the saved preference. This behavior was explored with a Go library preference in the research trials. This workshop uses the report preference so it does not require another setup run.

### Exact-match no-op

Use the exact content and origin already persisted after the successful update, not a paraphrase. This is a controlled tool dispatch test, not an autonomous memory-writing test.

```bash
ARGS=$(jq -ce --arg id "$MEMORY_ID" \
  '.[] | select(.id == $id) | {id, content, origin}' .tiny-agent/memory.json)

cp .tiny-agent/memory.json memory-before-noop.json

./tiny-agent -memory -session memory-noop -debug \
  "Use save_memory exactly once with these arguments: $ARGS"

cmp -s memory-before-noop.json .tiny-agent/memory.json \
  && echo "Memory file unchanged" \
  || echo "Memory file differs; inspect the trace"
```

Check that the requested arguments actually match the saved record and that the observation is `Unchanged memory <id>`. The file bytes and update timestamp should be unchanged. If the model altered the content or origin, a real update is expected. The guard is exact-match only, not semantic deduplication. It remains subject to the normal permission check.

In the recorded controlled retest, the result was `Unchanged memory` and the SHA-256 hashes matched. If you obtain `Updated memory` with identical arguments, also check whether you have synchronized the no-op implementation (`1cef277` or newer containing it).

## 5. Optional: forget the preference

This exercise works after section 3 or after a successful update in section 4. Confirm that the lab contains only the intended synthetic record before deletion.

```bash
jq . .tiny-agent/memory.json

./tiny-agent -memory -session memory-forget -debug \
  "Forget my saved incident report format and review code."

jq . .tiny-agent/memory.json
```

Look for a `delete_memory` call with the actual report preference ID and a `Deleted memory <id>` observation. If the lab contained only that record, the file should now contain an empty JSON array.

Optionally verify negative recall in a fresh Session:

```bash
./tiny-agent -memory -session memory-after-forget -debug \
  "Investigate demo-42 using my preferred report format."
```

Expected: `memory: loaded=0`, `restored_messages=0` and a normal incident investigation without either saved marker. A generic heading such as Impact may still occur by chance.

Deleting a memory does not delete the original Session, other stored conversations or checkpoints. Do not test forgetting by continuing the old Session: its History can still contain the preference.

## 6. Deterministic checks (no API calls)

Run these from the repository root in a terminal, not the scratch directory:

```bash
go test -v ./internal/memory
go test -v ./internal/tool -run 'TestSaveMemory|TestMemoryUpdateDelete'
go test -v ./internal/agent -run 'TestMemory|TestResumeRejectsPendingMemoryWrite'
go test ./...
go test -race ./...
go vet ./...
```

These tests use temporary stores and scripted models to check persistence, validation and failed writes, stable identity, exact-match updates, deletion, permission enforcement, memory visibility, History isolation, budget accounting and refusal to replay a pending memory write. They do not establish autonomous semantic recall quality.

For the release check, run `go fmt ./...` before the full test suite and verify `git ls-files '*.go' -z | xargs -0 gofmt -l` prints no filenames. Review any formatting changes with `git diff`.

The planned large-store retrieval experiment was deferred. No vector store, search tool or additional API trial is required to complete this workshop. See the [research notes](../docs/research/07-memory-lifecycle.md) for observed traces and the [specification](../docs/specs/007-memory-lifecycle.md) for exact supported behavior and limitations.
