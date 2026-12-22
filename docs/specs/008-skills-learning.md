# 008 — Skills & Learning: discovery and loading

Status: 8A/8B implemented. Both planned live trials met their criteria on 2026-12-22; the author confirmed local go fmt, go test, go test -race and go vet passed. The implementation workspace lacks the compiler and CI has not been run for this branch. See [observed results](../research/08-skills-learning.md#observed-live-results-2026-12-22).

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
