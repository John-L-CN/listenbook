# Third-Party Notices / 第三方代码与出处说明

本文件记录 ListenBook 中涉及第三方实现的来源、参考范围与许可证信息。

## callmerio/doubao-tts（当前豆包 TTS 直连协议参考）

- 仓库：<https://github.com/callmerio/doubao-tts>
- 核对提交：`a525dd283ca52f4ab92685c9641dd24e6eec7ec2`（2025-11-25）
- 许可证：仓库未包含 LICENSE 文件，未声明许可证（No license declared）
- 参考文件与范围：`doubao_tts.py` 中的 WebSocket 端点、连接参数（`aid`、`version_code`、`pc_version`、`speech_rate` 等）以及文本/音频事件处理流程
- 本项目落点：`backend/doubao/tts.go`（改写为 Go，并扩展设备参数轮换、重试、AAC→MP3 转码、Cookie 管理等）
- 说明：本项目依据其公开实现改写为 Go；上游 Python 源码文件未随本项目分发

## DoBao-TTS / DoBao-TTS-Win v1.0.6（早期桥接方案，已弃用）

- 上游仓库：<https://github.com/2532316972/DoBao-TTS>
- 早期使用版本：DoBao-TTS-Win v1.0.6（Windows 打包版；`package.json` 版本 `v1.0.6`，构建时间 2026-05-07）
- 获取来源：B 站 UP 主「夜雨扰心弦」；上游仓库设置页署名 `@夜雨扰心弦`
- 核对上游提交：`e3131c4c0828557d76bc9d0ac65b88f7ff1a9b9f`（2026-11-05）
- 许可证：ISC License

```text
ISC License

Copyright (c) 2026 DoBao TTS Service contributors

Permission to use, copy, modify, and/or distribute this software for any
purpose with or without fee is hereby granted, provided that the above
copyright notice and this permission notice appear in all copies.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES
WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF
MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR
ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN
ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF
OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.
```

- 历史使用方式：早期 ListenBook 通过 HTTP `/api/tts` 桥接该服务完成豆包语音合成
- 现状：后来替换为上面的 callmerio/doubao-tts 协议实现改写版（Go 直连），不再使用 DoBao-TTS-Win 桥接；旧副本和反混淆分析产物已从版本库移除。此处保留署名与许可证文本，仅用于历史出处说明

## 网页版逆向 LLM（豆包 `doubao_web` 与 DeepSeek `deepseek_web`）

- 直接来源仓库（私有）：<https://github.com/John-L-CN/llm-web-reverse>
- 核对提交：`c08f4f44d2fcca48d593b8e71b88efc05b609029`（2026-12-25）
- 上游校准来源：`John-L-CN/xiaozhi-speaker`（MIT License）的 `rust/core/src/net/doubao_llm.rs`、`deepseek_web.rs`、`deepseek_pow.rs`、`reverse_llm.rs`，校准提交 `8d42b575a62e4b54c4251a2dc07b78d12e8359ae`
- 许可证：MIT License（`llm-web-reverse` 自带 LICENSE）

```text
MIT License

Copyright (c) 2026 John-L-CN

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

- 参考文件与范围：
  - `examples/doubao_web_client.py` → 移植为 `backend/llmreverse/doubao.go`（Cookie 清洗校验、桌面端 query/Header 身份参数、`model_item_key` 档位映射、请求体与 SSE 状态机/快照去重/思考块过滤）。
  - `examples/deepseek_web_client.py` → 移植为 `backend/llmreverse/deepseek.go`（`userToken` 规范化、三步对话流程、JSON-Patch 混合 SSE 七种形态解析与 `RESPONSE` fragment 过滤）。
  - `examples/deepseek_pow.py` → 移植为 `backend/llmreverse/pow.go`（跳过第 0 轮的 Keccak-f[1600] 23 轮实现、`DeepSeekHashV1`、PoW 枚举与 `x-ds-pow-response` 编码）。
  - `docs/03-tool-calling-and-integration.md` → 参考多轮/角色扁平化为单段 prompt 的标签格式（`backend/pdfstory.go` 的 `buildReversePrompt`）。
- 修改说明：按 MIT 许可改写为 Go，新增 `context` 超时取消、`bufio.Reader` 超长行读取、非 SSE 错误体兜底解析、快照帧显式正文块提取，以及指向本地 `httptest` 的 `BaseURL` 测试注入点。

### 逆向协议事实参考来源（仅协议字段/算法说明对照，未复制源码）

| 项目 | 仓库地址 | 许可证 | 核对版本 |
|---|---|---|---|
| SeiShonagon520/doubao2api | https://github.com/SeiShonagon520/doubao2api | Apache-2.0 | `a33787d` |
| wangchuxiaoji-oss/doubao2api | https://github.com/wangchuxiaoji-oss/doubao2api | Apache-2.0 | `95beb07` |
| Hu410/Doubao2api | https://github.com/Hu410/Doubao2api | 无 LICENSE（仅协议字段对照） | `b8f108b` |
| Chsw-CC/dsh-connect-doubao-plus | https://github.com/Chsw-CC/dsh-connect-doubao-plus | MIT | `a1fa483` |
| sanshidi/doubao-web-mcp | https://github.com/sanshidi/doubao-web-mcp | Apache-2.0 | `c8f2c15` |
| yeeqen00111/DS-Direct-Proxy | https://github.com/yeeqen00111/DS-Direct-Proxy | MIT | `fcb32eb` |
| shaohuahuawww/deepseek-pow | https://github.com/shaohuahuawww/deepseek-pow | MIT | 2026-12-23 核对 |
| Fly143/deepseek-free-api | https://github.com/Fly143/deepseek-free-api | 无 LICENSE（仅字段对照） | `5219002` |

完整算法向量与协议核对细节见上游 `llm-web-reverse/docs/04-reverse-playbook-and-references.md`。网页内部接口非官方开放平台 API，无可用性承诺，凭据（Cookie / `userToken`）等同于账号控制权，请妥善保管。
