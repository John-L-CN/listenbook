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

### 豆包 PDF / 文档附件上传（2026-12-25 新增）

- 直接来源：`John-L-CN/llm-web-reverse`（MIT License, Copyright (c) 2026 John-L-CN），校准提交 `ce83dffefbbeb8b8defb7c4a7618906694750812`，文件 `docs/05-doubao-pdf-upload.md` 与 `examples/doubao_file_upload.py` → 移植为 `backend/llmreverse/upload.go` 并扩展 `doubao.go`。
- 该协议与实现的上游协议参考来源（独立 Go 实现，未复制其源码；版权与许可证声明保留如下）：
  - `WeeZHnMin/nibchat`（MIT License，`Copyright (c) 2026 WeeZHnMin`，commit `4475573a8119b7c83a2140439c2dd53270f05dc9`）—— 五步链路、三套编号与 `pre_handle` 字段结构参考。MIT 全文与上文 John-L-CN 的 MIT 文本相同。
  - `iJetLi/dsh-providers-hub`（MIT License，`Copyright (c) 2026 Jet`，commit `124dd7e399b37aec96ee820786981f2fb1272c7d`）—— SigV4 请求头处理与上传主机后缀白名单思路参考。MIT 全文与上文相同。
  - `sanshidi/doubao-web-mcp`（Apache-2.0，`Copyright 2026 sanshidi`，commit `c8f2c15532709469f7c1fb8ac077ea5b9a9f94a6`）及上游 `doubao2api`（Apache-2.0，`Copyright the doubao2api contributors`，commit `a33787d5421ec8bf4b9c6cab0be24e95e4433486`）—— ImageX 流程字段与扩展名对照（Apache License 2.0 全文见 <https://www.apache.org/licenses/LICENSE-2.0> 及 `llm-web-reverse/THIRD_PARTY_NOTICES.md` 收录原文）。
  - 上游 `sanshidi/doubao-web-mcp` 的 NOTICE 原文照录如下（按 Apache-2.0 第 4(d) 条保留）：

```text
# NOTICE

doubao-web-mcp
Copyright 2026 sanshidi

本项目包含来自 doubao2api 项目的衍生代码，特此声明：

  doubao2api
  https://github.com/SeiShonagon520/doubao2api
  Copyright the doubao2api contributors
  Licensed under the Apache License, Version 2.0 (见本仓库 LICENSE 文件)

## 衍生文件：doubao_client.py

该文件是 doubao2api 中 `doubao2api/client.py` 的 vendored 副本，并经过以下修改：

1. **修复** `upload_image` 中 `file_info` 未定义导致的 `NameError`（改为 `file_info = file_urls[0]`）。
2. **内联相对导入**：`CHROMIUM_BUILD`、`iter_sse_events`、`resolve_memory_type` 三个依赖改为文件内直接定义，使 `doubao_client.py` 可作为独立模块运行，无需 doubao2api 包结构。
3. **新增签名器能力（2026-10-19 已默认停用）**：新增 `_signed_url()` 方法与 `_XSigner` 类。`_XSigner` 常驻一个 headless Chromium 页面，通过 `evaluate()` 调用豆包页面内的 `window.bdms.frontierSign(query_string)` 生成 `X-Bogus` 签名。
   **实测结论：加签名反而触发风控** —— 同一账号同一端点，普通对话带签名返回 `710022004`（`shark_admin` 人机验证），免签名正常返回。故 `_signed_url()` 默认走免签名（新增 `force_x_bogus=True` 可强制启用，仅供回滚与对照实验）；`generate_video()` 改用新增的 `_plain_url()`。
4. **新增视频链路逆向成果（2026-10-19，全链路实测打通）**：
   - 官方参数来自 `POST /alice/slot/action_bar_v3/get_item_conf`（视频项 `item_id=45337547893174274`）：
     `video-model` / `video-duration` / `video-ratio`，以及 `reply_message_format = "帮我生成一个视频：%s"`。
   - `completion_option.launch_stage` 必须为 `2` 才会真正进入生成；`1`/`0` 时 agent 反复追问参数、任务不落地。
   - 参数必须同时写进 `content.text` 自然语言，否则 agent 回应「时长未指定」并反问。
   - `completion_option.memory_type` 必须为 `0`（保存云端）：阅后即焚（`2`）的会话不落库，
     成品推送无处落地，任务孤儿化（线程列表不出现、`query_video_gen_info` 无记录）。
   - 新增 `_parse_sse_agent_meta()`：豆包 SSE 是**双层转义 JSON**，正则会被转义层挡住，改为逐层 `json.loads` 正规解析。
   - 新增会话轮询取回：`POST /alice/conversation/latest_messagelist`
     （`request_list[].conversation_id` 必须传**字符串**）→ 找 `block_type=2074` 的 creations 视频卡片
     → `video_model.video_list.video_1.main_url`（base64）即 720p 完整 mp4；
     卡片里的 `download_url` 只能拿到截断文件，仅作兜底。
   - `VideoGenerationResult` 新增 `conversation_id` / `agent_reply` / `task_id` 字段。
   - 额度结论：免费体验套餐在扣费环节被拦（「不可用于创作使用」）；有每日免费额度的账号
     （如 ipone，Seedance 2.0 每日 10 次）可正常出片。详见 README「视频生成协议」章节。
5. **新增新统一端点协议 chat_ability（2026-10-19，模型选择的关键）**：
   - 真实前端（PC 网页版 3.41.4）走 `POST /chat/completion`（`aid=497858`，**免签名**），
     与 samantha 的 skill content 字典是两套协议；模型/比例/时长/风格选择挂在
     `chat_ability.ability_param` 里（图片 ability_type=3 嵌套包装，视频 ability_type=17 扁平结构）。
   - 新增方法组：`_new_endpoint_params()` / `_build_ability_payload()` / `_post_ability()` /
     `_parse_image_ability_sse()` / `_parse_ability_ack()` / `_parse_ability_ack_full()` /
     `_is_video_confirm_card()` / `_send_ability_followup()` /
     `_generate_image_ability()` / `_generate_video_ability()`。
   - 官方模型/风格清单（`IMAGE_MODELS` / `VIDEO_MODELS` / `IMAGE_STYLES` 常量）挖自
     `POST /alice/slot/action_bar_v3/get_item_conf`（选择器是双层嵌套 JSON，需递归解析）。
   - 视频是两步流程：提交 → 服务端回「参数确认卡」（界面无按钮，靠文字回复推进）→
     带会话上下文发「确认」→ 任务真正提交（响应出现 `block_type=10040`
     thinking_block「视频生成已提交」）。
   - samantha 旧协议实证：content 被服务端剥成纯文本走 agent 通道，`image-model` /
     `video-model` 键被丢弃，模型选择无效（请求付费档仍正常出图 = 被忽略）。
6. **降级** `captcha_handler` 为 no-op（原实现依赖 doubao2api 的浏览器上下文）。
6. 移除对 doubao2api 会话文件格式的运行期依赖：凭证改由本项目自带的 `login.py` 抓取，
   写入 `~/.doubao-mcp/accounts.json`（原实现读 `~/.doubao_browser/accounts.json`）。

## 独立文件

`direct_server.py`、`login.py`、`README.md` 为本项目原创。

历史上曾有一个 `server.py`（把本机 doubao2api 的 127.0.0.1:9090 包装成 MCP），
现已删除——本项目不再以任何形式依赖 doubao2api 运行时。
```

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
