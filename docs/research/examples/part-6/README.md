# Part 6 — Observed execution records

[简体中文](../../../zh-CN/research/examples/part-6/README.md)

These are the original JSON file contents from the author's local synthetic Tiny Agent experiments, supplied on 2026-12-18 (Singapore time). The files were reviewed individually for credentials, private information, and real business data; none was found. Call IDs, Run IDs, and idempotency keys belong only to these demo operations. The files were copied without changing their JSON bytes or original base filenames. The live `.tiny-agent/` directory remains ignored by Git.

## Sessions

| Record | Experiment | Saved messages |
| --- | --- | ---: |
| [demo-6a.json](sessions/demo-6a.json) | 6A: two runs sharing one conversation | 8 |
| [fresh-6a.json](sessions/fresh-6a.json) | 6A: fresh-session control | 2 |
| [checkpoint-ok.json](sessions/checkpoint-ok.json) | 6C: normal successful run | 6 |
| [checkpoint-budget.json](sessions/checkpoint-budget.json) | 6D: budget recovery and session commit | 6 |

## Checkpoints

All five are **completed final snapshots**, at phase `model_returned`. Earlier interrupted snapshots were replaced as execution progressed; these files are not pre-recovery snapshots and cannot be resumed.

| Record | Experiment | Model calls used / maximum |
| --- | --- | --- |
| [5MKCHZMEFAQJ37GKG747EVMHMU.json](checkpoints/5MKCHZMEFAQJ37GKG747EVMHMU.json) | 6C: normal checkpointed run | 3/8 |
| [YKACZUR3KPUM7QI7XEZUKFZUJB.json](checkpoints/YKACZUR3KPUM7QI7XEZUKFZUJB.json) | 6D: resume with extra budget | 3/4 |
| [E7YVBKJ6WHBT45KRZGKCE3SUEQ.json](checkpoints/E7YVBKJ6WHBT45KRZGKCE3SUEQ.json) | 6D: resume interrupted read-only tool | 3/8 |
| [3YBIQILNSUI2RBVOUIHTJ2THET.json](checkpoints/3YBIQILNSUI2RBVOUIHTJ2THET.json) | 6E: resume before ticket write | 2/8 |
| [R3P46GHGRN23VO6QD23LDVPYZB.json](checkpoints/R3P46GHGRN23VO6QD23LDVPYZB.json) | 6E: resume after ticket write | 2/8 |

The two checkpoints associated with Sessions contain exactly the corresponding saved message history plus the system prompt. Both keyed recovery checkpoints have an empty in-flight idempotency key in their final phase, as expected.

## External side effects

[tickets.json](tickets.json) contains exactly the two synthetic tickets from the before-write and after-write experiments. The ticket IDs match the observations in the final checkpoints. Its SHA-256 matches the value recorded both before and after the second resume:

```text
5ea66b9c49ad5e8f878786776e97ab28e214c9bd307d63f20749fa6cacaff5e1
```

See the [research notes](../../06-session-state-management.md) for the original interrupted-run traces and observed recovery behavior. These end-state records corroborate the final results; they do not independently demonstrate earlier checkpoint phases or replace Go regression tests.
