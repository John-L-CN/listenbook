// 豆包网页版 LLM（doubao_web）逆向客户端。
//
// 移植自私有仓库 John-L-CN/llm-web-reverse（MIT License, Copyright (c) 2026 John-L-CN）
// examples/doubao_web_client.py，校准提交 c08f4f44d2fcca48d593b8e71b88efc05b609029。

package llmreverse

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	ProviderOpenAI      = "openai"
	ProviderDoubaoWeb   = "doubao_web"
	ProviderDeepSeekWeb = "deepseek_web"

	DoubaoBaseURL         = "https://www.doubao.com"
	doubaoBotID           = "7338286299411103781"
	doubaoAID             = "582478"
	doubaoVersionCode     = "20800"
	doubaoVersion         = "2.31.4"
	doubaoRuntimeVersion  = "3.39.0"
	doubaoChromiumVersion = "147.0.7727.149"
	doubaoUserAgent       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/147.0.0.0 Safari/537.36 SamanthaDoubao/2.31.4"
)

var doubaoAuthKeys = map[string]bool{
	"sessionid": true, "sessionid_ss": true, "sid_tt": true,
	"sid_guard": true, "uid_tt": true, "uid_tt_ss": true,
}

// DoubaoOptions 豆包网页对话参数。BaseURL 留空使用官方地址（测试可指向 httptest）。
type DoubaoOptions struct {
	Cookie  string
	Model   string
	Prompt  string
	Timeout time.Duration
	BaseURL string
	// Files 可选：附带上传的 PDF / 文档附件（非空时走五步上传 + 10052 附件消息）。
	Files []FileInput
	// tosBaseURLOverride 仅同包单测注入本地 mock TOS 地址；线上留空走 Apply 返回的白名单主机。
	tosBaseURLOverride string
}

// CleanDoubaoCookie 清洗手动粘贴的 Cookie（兼容 Cookie: 前缀与外层引号），校验登录会话键并排序。
func CleanDoubaoCookie(raw string) (string, error) {
	s := strings.ReplaceAll(strings.ReplaceAll(raw, "\r", " "), "\n", " ")
	s = strings.TrimSpace(s)
	if len(s) >= 7 && strings.EqualFold(s[:7], "cookie:") {
		s = strings.TrimSpace(s[7:])
	}
	if len(s) >= 2 && s[0] == s[len(s)-1] && (s[0] == '\'' || s[0] == '"') {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	if s == "" {
		return "", errors.New("豆包 Cookie 不能为空")
	}
	pairs := map[string]string{}
	for _, part := range strings.Split(s, ";") {
		p := strings.TrimSpace(part)
		k, v, ok := strings.Cut(p, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if k == "" || v == "" || strings.EqualFold(v, "null") {
			continue
		}
		hasCtrl := false
		for _, r := range k + v {
			if r < 0x20 || r == 0x7f {
				hasCtrl = true
				break
			}
		}
		if hasCtrl {
			continue
		}
		pairs[k] = v
	}
	if len(pairs) == 0 {
		return "", errors.New("未解析到有效的豆包 Cookie 键值对")
	}
	hasAuth := false
	for k := range pairs {
		if doubaoAuthKeys[strings.ToLower(k)] {
			hasAuth = true
			break
		}
	}
	if !hasAuth {
		return "", errors.New("Cookie 缺少豆包登录会话字段（需包含 sessionid / sid_tt / uid_tt 之一）")
	}
	keys := make([]string, 0, len(pairs))
	for k := range pairs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+pairs[k])
	}
	return strings.Join(out, "; "), nil
}

func doubaoCookieValue(cookie, key string) string {
	for _, part := range strings.Split(cookie, ";") {
		p := strings.TrimSpace(part)
		k, v, ok := strings.Cut(p, "=")
		if ok && strings.EqualFold(strings.TrimSpace(k), key) {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func fnv1a64(data string) uint64 {
	h := uint64(0xcbf29ce484222325)
	for i := 0; i < len(data); i++ {
		h ^= uint64(data[i])
		h *= 0x100000001b3
	}
	return h
}

// DoubaoModelProfile 返回底层 model_item_key 与 need_deep_think。
func DoubaoModelProfile(model string) (string, int) {
	switch strings.ToLower(strings.TrimSpace(model)) {
	case "doubao-turbo", "doubao-1.5-pro":
		return "3", 0
	case "doubao-pro":
		return "5", 0
	case "doubao-auto":
		return "9", 0
	case "doubao-lite", "doubao-1.5-lite":
		return "seed-lite-7b", 0
	case "doubao-think":
		return "0", 1
	default:
		return "0", 0
	}
}

func encodeRFC3986(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

func doubaoCompletionURL(baseURL, cookie, tabID string) string {
	deviceID := doubaoCookieValue(cookie, "device_id")
	if deviceID == "" {
		deviceID = fmt.Sprintf("%d", 7_000_000_000_000_000+fnv1a64("device:"+cookie)%2_000_000_000_000_000)
	}
	webID := doubaoCookieValue(cookie, "web_id")
	if webID == "" {
		webID = fmt.Sprintf("%d", 7_000_000_000_000_000_000+fnv1a64("web:"+cookie)%2_000_000_000_000_000_000)
	}
	teaUUID := doubaoCookieValue(cookie, "tea_uuid")
	if teaUUID == "" {
		teaUUID = deviceID
	}
	fp := doubaoCookieValue(cookie, "s_v_web_id")
	if fp == "" {
		fp = "verify_" + deviceID
	}
	pairs := [][2]string{
		{"aid", doubaoAID}, {"real_aid", doubaoAID}, {"version_code", doubaoVersionCode},
		{"pkg_type", "release_version"}, {"pc_version", doubaoVersion},
		{"chromium_version", doubaoChromiumVersion}, {"runtime_version", doubaoRuntimeVersion},
		{"client_platform", "pc_client"}, {"device_platform", "web"},
		{"doubao_device_platform", "desktop"}, {"web_platform", "desktop"},
		{"channel", "win"}, {"language", "zh"}, {"region", "CN"}, {"sys_region", "CN"},
		{"tz_name", "Asia/Shanghai"}, {"samantha_web", "1"}, {"use-olympus-account", "1"},
		{"device_id", deviceID}, {"tea_uuid", teaUUID}, {"web_id", webID},
		{"fp", fp}, {"web_tab_id", tabID},
	}
	if msToken := doubaoCookieValue(cookie, "msToken"); msToken != "" {
		pairs = append(pairs, [2]string{"msToken", msToken})
	}
	encoded := make([]string, 0, len(pairs))
	for _, kv := range pairs {
		encoded = append(encoded, encodeRFC3986(kv[0])+"="+encodeRFC3986(kv[1]))
	}
	return joinURL(baseURL, "/chat/completion") + "?" + strings.Join(encoded, "&")
}

func buildDoubaoBody(prompt, model string) map[string]any {
	itemKey, deepThink := DoubaoModelProfile(model)
	effortNum := 3
	if deepThink == 0 {
		effortNum = 0
	}
	effortStr := fmt.Sprintf("%d", effortNum)
	nowMS := time.Now().UnixMilli()
	convOpt := map[string]any{"need_ack_conversation": true}
	genTask := map[string]any{"server_do_compare": true}
	return map[string]any{
		"messages": []any{
			map[string]any{
				"local_message_id": uuid.NewString(),
				"content_block": []any{
					map[string]any{
						"block_type": 10000,
						"content": map[string]any{
							"text_block": map[string]any{
								"text": prompt, "icon_url": "", "icon_url_dark": "", "summary": "",
							},
							"pc_event_block": "",
						},
						"block_id":      uuid.NewString(),
						"parent_id":     "",
						"meta_info":     []any{},
						"append_fields": []any{},
					},
				},
				"message_status": 0,
			},
		},
		"option": map[string]any{
			"send_message_scene": "", "create_time_ms": nowMS, "collect_id": "",
			"is_audio": false, "answer_with_suggest": false, "agent_mode": 2,
			"tts_switch": false, "need_deep_think": deepThink, "click_clear_context": false,
			"from_suggest": false, "is_regen": false, "is_replace": false,
			"is_from_click_option": false, "is_from_click_softlink": false,
			"disable_sse_cache": false, "select_text_action": "", "is_select_text": false,
			"resend_for_regen": false, "scene_type": 0, "unique_key": uuid.NewString(),
			"start_seq": 0, "need_create_conversation": true,
			"conversation_init_option": convOpt,
			"conversation_init_ext": map[string]any{
				"model_item_key": itemKey, "reasoning_effort": effortStr, "mode_id": "1",
			},
			"regen_query_id": []any{}, "edit_query_id": []any{}, "regen_instruction": "",
			"no_replace_for_regen": false, "message_from": 0, "shared_app_name": "",
			"shared_app_id": "", "sse_recv_event_options": map[string]any{"support_chunk_delta": true},
			"support_lazy_fetch_stream": true, "is_ai_playground": false, "is_old_user": true,
			"general_task_param": genTask,
			"recovery_option": map[string]any{
				"is_recovery": false, "req_create_time_sec": nowMS / 1000, "append_sse_event_scene": 0,
			},
			"message_storage_type": 0, "related_deleted_message_ids": map[string]any{}, "connector_info_list": []any{},
			"model_config": map[string]any{"model_item_key": itemKey, "model_extra_params": map[string]any{}, "reasoning_effort": effortNum},
			"aggregate_params": map[string]any{
				"mention_skill_list": "[]", "mention_plugin_list": "[]", "mention_ext": "[{}]",
				"conversation_mode": func() string {
					if deepThink != 0 {
						return "1"
					}
					return ""
				}(), "mode_id": "1",
				"model_item_key": itemKey, "agent_mode": "2", "reasoning_effort": effortStr,
				"provider_id": "",
			},
		},
		"client_meta": map[string]any{
			"local_conversation_id": "local_" + uuid.NewString(), "conversation_id": "",
			"bot_id": doubaoBotID, "last_section_id": "", "last_message_index": nil,
			"local_permissions": []any{
				map[string]any{"permission_name": "ACCESS_COARSE_LOCATION", "status": 1},
				map[string]any{"permission_name": "ACCESS_FINE_LOCATION", "status": 1},
				map[string]any{"permission_name": "ACCESS_BACKGROUND_LOCATION", "status": 1},
			},
		},
		"user_context": []any{},
		"ext": map[string]any{
			"agent_mode": "2", "use_deep_think": fmt.Sprintf("%d", deepThink), "sub_conv_firstmet_type": "1",
			"general_task_param":            mustCompactJSON(genTask),
			"collection_id":                 "",
			"is_finish":                     "1",
			"conversation_init_option":      mustCompactJSON(convOpt),
			"commerce_credit_config_enable": "0",
		},
	}
}

func mustCompactJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func buildDoubaoHeaders(cookie string) map[string]string {
	return map[string]string{
		"Accept":             "text/event-stream",
		"Accept-Language":    "zh-CN,zh;q=0.9",
		"Content-Type":       "application/json",
		"Cache-Control":      "no-cache",
		"Referer":            "chrome://doubao-chat/",
		"User-Agent":         doubaoUserAgent,
		"sec-ch-ua":          `"Chromium";v="147", "Not.A/Brand";v="8"`,
		"sec-ch-ua-mobile":   "?0",
		"sec-ch-ua-platform": `"Windows"`,
		"sec-fetch-dest":     "empty",
		"sec-fetch-mode":     "cors",
		"sec-fetch-site":     "same-origin",
		"agw-js-conv":        "str",
		"x-flow-trace":       strings.ReplaceAll(uuid.NewString(), "-", "") + strings.ReplaceAll(uuid.NewString(), "-", "") + "-01",
		"last-event-id":      "undefined",
		"Cookie":             cookie,
	}
}

func doubaoLoginHint(code int64, msg string) string {
	msg = strings.TrimSpace(msg)
	switch code {
	case 710012000, 710012001, 710020202:
		return "豆包登录已过期或 Cookie 无效，请重新登录或更新 Cookie"
	case 710022002:
		if msg == "" {
			msg = "频控"
		}
		return "豆包请求过于频繁，请稍后再试（" + msg + "）"
	case 710022004:
		return "豆包触发账号安全验证，请核对桌面端身份参数或在网页端完成验证"
	default:
		if msg != "" {
			return fmt.Sprintf("豆包接口错误（%d）：%s", code, msg)
		}
		return fmt.Sprintf("豆包接口错误（%d）", code)
	}
}

func doubaoHTTPErrorMessage(status int, text string) string {
	var obj map[string]any
	if err := json.Unmarshal([]byte(text), &obj); err == nil {
		code := intVal(obj["error_code"])
		if code == 0 {
			code = intVal(obj["code"])
		}
		if code != 0 {
			msg := strVal(obj["error_msg"])
			if msg == "" {
				msg = strVal(obj["msg"])
			}
			if msg == "" {
				msg = strVal(obj["message"])
			}
			return doubaoLoginHint(code, msg)
		}
	}
	if status == 401 || status == 403 {
		return "豆包登录已过期或 Cookie 无效，请重新登录或更新 Cookie"
	}
	return fmt.Sprintf("豆包接口 HTTP %d：%s", status, shortenRunes(text, 180))
}

// DoubaoParser 解析豆包 SSE 事件流，过滤 10040 思考块并对快照去重。
type DoubaoParser struct {
	event          string
	emitted        string
	delta          string
	raw            strings.Builder
	Error          string
	Finished       bool
	thinkingBlocks int
	inThinking     bool
}

func (p *DoubaoParser) pushDelta(text string) {
	if text != "" {
		p.emitted += text
		p.delta += text
	}
}

func (p *DoubaoParser) absorbSnapshot(snapshot string) {
	if snapshot == "" {
		return
	}
	if strings.HasPrefix(snapshot, p.emitted) {
		suffix := snapshot[len(p.emitted):]
		p.pushDelta(suffix)
	} else if p.emitted == "" {
		p.pushDelta(snapshot)
	}
}

func doubaoBlocksFrom(obj map[string]any) []any {
	var blocks []any
	if content := asMap(obj["content"]); content != nil {
		blocks = append(blocks, asSlice(content["content_block"])...)
	}
	for _, opVal := range asSlice(obj["patch_op"]) {
		op := asMap(opVal)
		if op == nil {
			continue
		}
		pv := asMap(op["patch_value"])
		if pv != nil {
			blocks = append(blocks, asSlice(pv["content_block"])...)
		}
	}
	return blocks
}

func (p *DoubaoParser) textFromBlocks(obj map[string]any, snapshot bool) string {
	var out strings.Builder
	for _, bVal := range doubaoBlocksFrom(obj) {
		b := asMap(bVal)
		if b == nil {
			continue
		}
		bt := intVal(b["block_type"])
		if bt == 10040 {
			p.thinkingBlocks++
			p.inThinking = p.thinkingBlocks == 1
		} else if bt == 10000 {
			text := strVal(asMap(asMap(b["content"])["text_block"])["text"])
			if text != "" && (snapshot || !p.inThinking) {
				out.WriteString(text)
			}
		}
	}
	joined := out.String()
	if snapshot {
		p.absorbSnapshot(joined)
		return ""
	}
	return joined
}

func (p *DoubaoParser) handlePatchContent(obj map[string]any) string {
	var out strings.Builder
	for _, opVal := range asSlice(obj["patch_op"]) {
		op := asMap(opVal)
		if op == nil {
			continue
		}
		pv := asMap(op["patch_value"])
		if pv == nil {
			continue
		}
		raw, ok := pv["content"].(string)
		if !ok {
			continue
		}
		var inner map[string]any
		if err := json.Unmarshal([]byte(raw), &inner); err != nil {
			continue
		}
		t := strVal(inner["text"])
		if t != "" && !p.inThinking {
			out.WriteString(t)
		}
	}
	return out.String()
}

func (p *DoubaoParser) handleValue(obj map[string]any) {
	code := int64(0)
	if v, ok := obj["error_code"].(float64); ok {
		code = int64(v)
	} else {
		code = intVal(obj["code"])
	}
	if code != 0 {
		msg := strVal(obj["error_msg"])
		if msg == "" {
			msg = strVal(obj["msg"])
		}
		if msg == "" {
			msg = strVal(obj["message"])
		}
		p.Error = doubaoLoginHint(code, msg)
		p.Finished = true
		return
	}
	ev := strings.ToUpper(p.event)
	switch ev {
	case "STREAM_ERROR", "ERROR", "GATEWAY-ERROR":
		msg := strVal(obj["error_msg"])
		if msg == "" {
			msg = strVal(obj["message"])
		}
		if msg == "" {
			msg = strVal(obj["msg"])
		}
		if msg == "" {
			msg = "豆包流式响应失败"
		}
		p.Error = msg
		p.Finished = true
		return
	case "SSE_REPLY_END", "STREAM_END":
		p.Finished = true
		return
	case "STREAM_MSG_NOTIFY":
		p.textFromBlocks(obj, true)
		return
	case "STREAM_CHUNK", "CHUNK_DELTA":
		if t, ok := obj["text"].(string); ok && !p.inThinking {
			p.pushDelta(t)
		}
		p.pushDelta(p.textFromBlocks(obj, false))
		p.pushDelta(p.handlePatchContent(obj))
		return
	}
	if t, ok := obj["text"].(string); ok {
		if !p.inThinking {
			p.pushDelta(t)
		}
		return
	}
	if content := asMap(obj["content"]); content != nil {
		if _, hasBlocks := content["content_block"]; hasBlocks {
			p.textFromBlocks(obj, true)
			return
		}
	}
	p.pushDelta(p.textFromBlocks(obj, false))
	p.pushDelta(p.handlePatchContent(obj))
}

func (p *DoubaoParser) Feed(line string) string {
	p.delta = ""
	if line == "" {
		p.event = ""
		return ""
	}
	if strings.HasPrefix(line, "event:") {
		p.event = strings.TrimSpace(line[len("event:"):])
		return ""
	}
	if !strings.HasPrefix(line, "data:") {
		return ""
	}
	data := strings.TrimSpace(line[len("data:"):])
	if data == "" {
		return ""
	}
	if data == "[DONE]" {
		p.Finished = true
		return ""
	}
	if p.raw.Len() < 4096 {
		p.raw.WriteString(data + "\n")
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(data), &obj); err != nil || obj == nil {
		return ""
	}
	p.handleValue(obj)
	out := p.delta
	p.delta = ""
	return out
}

// ChatDoubao 调用豆包网页版 /chat/completion（可携带 PDF/文档附件），返回过滤思考后的完整正文。
func ChatDoubao(ctx context.Context, opts DoubaoOptions) (string, error) {
	cookie, err := CleanDoubaoCookie(opts.Cookie)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(opts.Prompt) == "" {
		return "", errors.New("prompt 不能为空")
	}
	baseURL := opts.BaseURL
	if baseURL == "" {
		baseURL = strings.TrimRight(strings.TrimSpace(os.Getenv("DOUBAO_WEB_BASE_URL")), "/")
	}
	if baseURL == "" {
		baseURL = DoubaoBaseURL
	}
	timeout := opts.Timeout
	if timeout < 60*time.Second {
		timeout = 60 * time.Second
	}

	body := buildDoubaoBody(opts.Prompt, opts.Model)
	if len(opts.Files) > 0 {
		tosOverride := opts.tosBaseURLOverride
		if tosOverride == "" {
			tosOverride = strings.TrimRight(strings.TrimSpace(os.Getenv("DOUBAO_WEB_TOS_BASE_URL")), "/")
		}
		batch, err := uploadDoubaoDocuments(ctx, cookie, baseURL, opts.Files, tosOverride)
		if err != nil {
			return "", fmt.Errorf("豆包附件上传失败: %w", err)
		}
		body = buildDoubaoBodyWithFiles(opts.Prompt, opts.Model, batch)
	}
	return runDoubaoStream(ctx, baseURL, cookie, body, timeout)
}

func runDoubaoStream(ctx context.Context, baseURL, cookie string, body map[string]any, timeout time.Duration) (string, error) {
	bodyBytes, err := json.Marshal(body)
	if err != nil {
		return "", fmt.Errorf("序列化豆包请求失败: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, doubaoCompletionURL(baseURL, cookie, uuid.NewString()), bytes.NewReader(bodyBytes))
	if err != nil {
		return "", fmt.Errorf("构造豆包请求失败: %w", err)
	}
	for k, v := range buildDoubaoHeaders(cookie) {
		req.Header.Set(k, v)
	}

	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("豆包请求失败: %w", err)
	}
	defer resp.Body.Close()

	ctype := resp.Header.Get("Content-Type")
	isSSE := strings.Contains(strings.ToLower(ctype), "text/event-stream")
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		text := readLimitedBody(resp.Body, 64*1024)
		return "", errors.New(doubaoHTTPErrorMessage(resp.StatusCode, text))
	}

	parser := &DoubaoParser{}
	var nonSSE strings.Builder
	streamErr := readSSELines(resp.Body, func(line string) bool {
		if !isSSE && !strings.HasPrefix(line, "data:") && !strings.HasPrefix(line, "event:") {
			appendCapped(&nonSSE, line, 180)
		}
		parser.Feed(line)
		return !(parser.Finished || parser.Error != "")
	})
	if parser.Error != "" {
		return "", errors.New(parser.Error)
	}
	if strings.TrimSpace(parser.emitted) == "" {
		extra := strings.TrimSpace(nonSSE.String())
		if extra == "" {
			extra = shortenRunes(parser.raw.String(), 120)
		}
		if extra != "" {
			if jsonErr := json.Unmarshal([]byte(extra), new(map[string]any)); jsonErr == nil {
				msg := doubaoHTTPErrorMessage(200, extra)
				if !strings.HasPrefix(msg, "豆包接口 HTTP") {
					return "", errors.New(msg)
				}
			}
			return "", fmt.Errorf("豆包没有返回正文：%s", shortenRunes(extra, 180))
		}
		if streamErr != nil {
			return "", fmt.Errorf("豆包读取响应流中断: %w", streamErr)
		}
		return "", errors.New("豆包没有返回内容")
	}
	return parser.emitted, nil
}
