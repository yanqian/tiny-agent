# 008 — Skills & Learning: discovery and loading

[简体中文](../zh-CN/specs/008-skills-learning.md)

Status: 8A/8B implemented. Both planned live trials met their criteria on 2026-12-22; the author confirmed local go fmt, go test, go test -race and go vet passed. The implementation workspace lacked the compiler; subsequent PR and main CI passed for the v0.8.0 release. See [observed results](../research/08-skills-learning.md#observed-live-results-2026-12-22).

## Behavior

- Opt in with `-skills ./skills`. No special behavior when omitted.
- At process startup, read each immediate non-hidden directory's regular `SKILL.md` into a read-only catalog. The supported frontmatter subset is two nonempty single-line literal fields (`name`, `description`) between `---` delimiters, followed by nonempty instructions. Name is 1–64 lowercase ASCII letters/digits with optional separating hyphens, and equals the directory name. Duplicate/unknown fields, malformed files and missing files fail startup. This is not a general YAML parser or full Agent Skills compatibility. The caller selects a trusted local directory; symlinked child directories are not discovered and symlinked skill files are rejected. Do not modify files concurrently with discovery.
- Before each main model request, append the catalog's JSON name/description list and guidance to a temporary copy of the System Message after Memory injection, before existing context selection. Catalog instructions are not transmitted by discovery and the original history/checkpoint System Message is unchanged. The catalog is small; no ranking or retrieval.
- Register `load_skill` with a single required string argument `name`, resolved as read access to `skill/<name>`. Lookup uses the catalog, not a model-supplied path. Unknown names produce `SKILL_NOT_FOUND`. Existing argument validation and Runtime permission rules apply; the demo policy permits the tool only when enabled. Restricted/approval CLI policies are unchanged. Metadata is advertised even if execution is denied; this is not a confidentiality boundary.
- Successful loads return the instructions as normal tool observations, visible on later model requests subject to context selection and potentially persisted in Sessions and Checkpoints. The model receives guidance to load only relevant skills and avoid repeated loads, not a deterministic matching or deduplication guarantee.
- The handler is read-only and declared replay safe. A resumed run must supply the appropriate catalog and current permission to load a pending skill; the snapshot is not persisted, so edits between processes may change the returned instructions.
- Skill text is procedural guidance, never tool authorization. There is no bundled code execution; every subsequent tool call follows ordinary permission checking.

## Acceptance

Deterministic tests: catalog validation, metadata/body separation, exact-name lookup, non-file-path arguments, read-only permission checks, normal observation round trip, budget accounting, request-only metadata isolation, and disabled behavior. Run `go fmt ./...`, `go test ./...`, `go test -race ./...`, `go vet ./...` and `gofmt -l` on tracked Go files.

Two optional live runs are described in [research notes](../research/08-skills-learning.md). They are exploratory observations, not reliable semantic-selection benchmarks. No automatic skill generation, scripts, skill writes or separate Active Skills state yet.

## 8C — Create-only Skill Learning

Status: implemented. The two author-run live trials on 2026-12-22 demonstrated create-only learning and reuse in a fresh process, with an extra unsuccessful metric lookup and marker-format deviations. The author confirmed local go fmt, go test, go test -race and go vet passed. PR and main CI passed; the v0.8.0 tag was verified on 2026-12-22. See [8C results](../research/08-skills-learning.md#observed-8c-live-results-2026-12-22). The 8A/8B results above remain unchanged.

- `-learn-skills` requires `-skills DIR` (a pre-existing caller-selected directory). Without that flag, no `save_skill` tool is registered. Demo permission allows `save_skill` only when explicitly enabled; other CLI policies are unchanged.
- `save_skill(name, description, instructions)` creates a new `DIR/<name>/SKILL.md` using the existing name/description/instructions format. Required, exact JSON string fields only; reject unknown or duplicate fields, empty values, trailing JSON, invalid names, multiline descriptions, and invalid UTF-8 or NUL. Description and instructions are trimmed, and CRLF in the instructions is normalized. The model cannot select an arbitrary file path.
- Reuse Runtime authorization with action `create`, resource `skill/<name>`. The tool is not replay safe and has no keyed handler; existing recovery preflight rejects pending saves. Opt-in is trusted configuration, not per-skill approval or content validation.
- A pre-existing path, even an empty directory, is a conflict (`SKILL_ALREADY_EXISTS`); no overwrite, update or delete. Exclusive directory/file creation and best-effort cleanup of an ordinary failed write are sufficient for this demo. A crash can leave an incomplete directory requiring manual resolution; no concurrent discovery/write guarantee or distributed atomicity.
- The process-local catalog remains unchanged. The new file becomes discoverable in a later process with the same selected directory. Saving is independent of task success or Session commit; the generated procedure is not automatically verified.
- Model guidance encourages saving reusable procedures rather than transient results/secrets and gathering evidence before writing when needed. Neither semantic extraction nor content safety is guaranteed.

Acceptance: create/read round trip, snapshot isolation, create-only collision behavior, path/argument validation, denied writes, normal tool observation and cross-process rediscovery, read-only registry on the later run, unsafe resume refusal. The two live experiments below in the research notes test user-directed extraction and transfer, not autonomous learning.

## 8D — Lifecycle limits

Keep the scope unchanged: manual inspection, editing, versioning and removal of files; startup discovery of changes; no automatic validation, update or deletion tools, version pinning or additional paid trials. Historical observations may remain after file removal. The user confirmed this scope on 2026-12-22.
