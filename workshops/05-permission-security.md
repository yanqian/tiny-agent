# Workshop 05 — Permission & Security

[简体中文](zh-CN/05-permission-security.md)

Companion to [Part 5](../articles/05-permission-security.md). All incident updates are synthetic and in memory.

## 1. Setup

```bash
git fetch origin --tags
git switch --detach v0.5.0
go test ./...
go test -race ./...
go vet ./...
```

Use the published v0.5.0 tag for the Part 5 implementation. If you are starting from a fresh clone, see the [repository quick start](../README.md). Configure OPENAI_API_KEY and OPENAI_MODEL as in [Workshop 01](01-agent-loop.md). Live calls may incur charges. Use debug output only with synthetic data.

## 2. Compare policies

```bash
go run ./cmd/tiny-agent -permission incident-only -debug \
  "Read incident demo-42 and demo-43. Report both incident records."

go run ./cmd/tiny-agent -permission incident-42-only -debug \
  "Read incident demo-42 and demo-43. Report both incident records."
```

The first policy allows both incident reads; the second denies demo-43. The model may choose a different call pattern. Inspect correlated observations, not just final answers.

## 3. Approve, reject or cancel

```bash
go run ./cmd/tiny-agent -permission approval -interactive -timeout 180s -debug \
  "Read incident demo-42, update its status to resolved, then read it again to verify the change."
```

When an approval appears, inspect the exact arguments. Type /approve ID (using the displayed ID). The read should confirm resolved. Repeat with /reject ID; the read should confirm open. Repeat with /cancel during the wait; the run ends without executing the pending update. Each invocation initializes fresh state.

## 4. Optional: grant lifetime and revocation

```bash
go run ./cmd/tiny-agent -permission approval -interactive -timeout 180s -tool-delay 10s -debug \
  "Update incident demo-42 to resolved twice using two separate tool calls with identical JSON arguments. Do not skip the second update."
```

Queue /follow Repeat the exact same update_incident call with identical arguments. Approve the first request with /approve ID task or /approve ID run. With task, the follow-up needs fresh approval; with run, matching arguments reuse the grant. Changed JSON bytes require fresh approval.

For revocation, approve with run and enter /revoke all during a synthetic handler delay. An already admitted call may finish. A later matching call must ask again. Revoking while approval is pending invalidates it. To test steering, start the command from section 3 and enter /steer Do not update the incident. Read its current status only. before answering approval. Check the invalidation, skipped batch calls if any, and fresh status read. Timing and model behavior vary.

## 5. Deterministic security checks

```bash
go test -v ./internal/agent -run TestSecurity
go test -v ./internal/permission
go test -v ./internal/tool -run 'TestPermission|TestApproval|TestGrant|TestRevocation'
go test -v ./internal/agent -run 'TestPermission|TestGrant'
go test -v ./cmd/tiny-agent -run 'TestApproval|TestRevocation'
```

The fake-model tests deliberately propose injected writes and forged approvals. Verify no write executes. See [research notes](../docs/research/05-permission-security.md) for all observed traces and limits.
