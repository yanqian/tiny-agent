# 第 6 章 · 实验留下的执行记录

[原文](../../../../research/examples/part-6/README.md) · [第 6 章](../../../../../articles/zh-CN/06-session-state-management.md) · [动手实验](../../../../../workshops/zh-CN/06-session-state-management.md) · [研究笔记](../../06-session-state-management.md) · [配套资料](../../../README.md)

作者于 2026 年 12 月 18 日（新加坡时间）提供了这些文件。它们来自在本地使用模拟数据进行的 Tiny Agent 实验。归档前逐一检查了文件，没发现凭据、隐私信息或真实业务数据。调用 ID、运行 ID 和幂等键只属于这些演示操作。归档保留了原始文件名和 JSON 的每个字节。Git 仍会忽略日常运行产生的 `.tiny-agent/` 目录。

## 会话

| 记录 | 实验 | 保存的消息数 |
| --- | --- | ---: |
| [demo-6a.json](../../../../research/examples/part-6/sessions/demo-6a.json) | 6A · 两次运行共用一段对话 | 8 |
| [fresh-6a.json](../../../../research/examples/part-6/sessions/fresh-6a.json) | 6A · 用新会话做对照 | 2 |
| [checkpoint-ok.json](../../../../research/examples/part-6/sessions/checkpoint-ok.json) | 6C · 正常完成任务 | 6 |
| [checkpoint-budget.json](../../../../research/examples/part-6/sessions/checkpoint-budget.json) | 6D · 追加预算并恢复，成功后保存会话 | 6 |

## 检查点

五份文件都是**运行完成后的最终快照**，阶段均为 `model_returned`。执行继续后，新的检查点覆盖了中断时的快照。这些归档文件只能用来核对结果，无法拿来恢复中断的任务。

| 记录 | 实验 | 模型调用次数（已用 / 上限） |
| --- | --- | --- |
| [5MKCHZMEFAQJ37GKG747EVMHMU.json](../../../../research/examples/part-6/checkpoints/5MKCHZMEFAQJ37GKG747EVMHMU.json) | 6C · 开启检查点后正常完成 | 3/8 |
| [YKACZUR3KPUM7QI7XEZUKFZUJB.json](../../../../research/examples/part-6/checkpoints/YKACZUR3KPUM7QI7XEZUKFZUJB.json) | 6D · 追加预算后恢复 | 3/4 |
| [E7YVBKJ6WHBT45KRZGKCE3SUEQ.json](../../../../research/examples/part-6/checkpoints/E7YVBKJ6WHBT45KRZGKCE3SUEQ.json) | 6D · 恢复中断的只读工具调用 | 3/8 |
| [3YBIQILNSUI2RBVOUIHTJ2THET.json](../../../../research/examples/part-6/checkpoints/3YBIQILNSUI2RBVOUIHTJ2THET.json) | 6E · 从写工单前的中断恢复 | 2/8 |
| [R3P46GHGRN23VO6QD23LDVPYZB.json](../../../../research/examples/part-6/checkpoints/R3P46GHGRN23VO6QD23LDVPYZB.json) | 6E · 从写工单后的中断恢复 | 2/8 |

其中两个检查点关联了会话。它们的消息历史恰好等于各自保存的会话历史加上系统提示词。另两份使用幂等键恢复的检查点到了最终阶段后，记录执行中调用的幂等键字段均已清空，符合预期。

## 外部写入

[tickets.json](../../../../research/examples/part-6/tickets.json) 里只有两张模拟工单，分别来自写入前和写入后中断的两次实验。工单 ID 与最终检查点里的工具结果一致。文件的 SHA-256 与第二次恢复前后记录的值也一致。

```text
5ea66b9c49ad5e8f878786776e97ab28e214c9bd307d63f20749fa6cacaff5e1
```

中断时的原始日志和实际恢复过程见[研究笔记](../../06-session-state-management.md)。这些文件能印证最终结果，单靠它们无法还原早先的检查点阶段，也不能替代 Go 回归测试。
