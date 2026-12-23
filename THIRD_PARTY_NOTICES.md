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
