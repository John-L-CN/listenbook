// DeepSeek 网页版 LLM（deepseek_web）逆向客户端（含 userToken 规范化与 JSON-Patch SSE 解析）。
//
// 移植自私有仓库 John-L-CN/llm-web-reverse（MIT License, Copyright (c) 2026 John-L-CN）
// examples/deepseek_web_client.py，校准提交 c08f4f44d2fcca48d593b8e71b88efc05b609029。

package llmreverse

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	DeepSeekBaseURL          = "https://chat.deepseek.com"
	deepSeekTargetPath       = "/api/v0/chat/completion"
	deepSeekClientVersion    = "2.4.2"
	deepSeekUserAgent        = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36"
	deepSeekAuthInvalidMsg   = "DeepSeek 登录 Token 已失效，请重新获取 userToken"
	maxDeepSeekResponseBytes = 4 << 20
)

// DeepSeekOptions DeepSeek 网页对话参数。BaseURL 留空使用官方地址。
type DeepSeekOptions struct {
	Token    string
	Prompt   string
	Thinking bool
	Search   bool
	Timeout  time.Duration
	BaseURL  string
}

// NormalizeDeepSeekToken 兼容裸 token、JSON 字符串、localStorage {"value":...} JSON 与 Bearer 前缀。
func NormalizeDeepSeekToken(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	for i := 0; i < 3; i++ {
		if strings.HasPrefix(s, `"`) {
			var val string
			if err := json.Unmarshal([]byte(s), &val); err != nil {
				break
			}
			s = strings.TrimSpace(val)
			continue
		}
		if strings.HasPrefix(s, "{") {
			var obj map[string]any
			if err := json.Unmarshal([]byte(s), &obj); err != nil {
				break
			}
			if v, ok := obj["value"].(string); ok && strings.TrimSpace(v) != "" {
				s = strings.TrimSpace(v)
				continue
			}
			break
		}
		break
	}
	if len(s) > 7 && strings.EqualFold(s[:7], "bearer ") {
		s = strings.TrimSpace(s[7:])
	}
	return s
}

func checkDeepSeekAPIError(obj map[string]any) error {
	code := intVal(obj["code"])
	data := asMap(obj["data"])
	bizCode := intVal(data["biz_code"])
	if code != 0 || bizCode != 0 {
		msg := strVal(obj["msg"])
		if msg == "" {
			msg = strVal(data["biz_msg"])
		}
		if msg == "" {
			msg = strVal(obj["message"])
		}
		if msg == "" {
			msg = "接口错误"
		}
		switch code {
		case 40003, 401, 403, 40301:
			return errors.New(deepSeekAuthInvalidMsg)
		}
		if bizCode == 40301 {
			return errors.New(deepSeekAuthInvalidMsg)
		}
		return fmt.Errorf("DeepSeek 接口错误（code=%d biz_code=%d）：%s", code, bizCode, msg)
	}
	return nil
}

func isIntSegment(seg string) bool {
	_, err := strconv.Atoi(seg)
	return err == nil
}

func deepSeekArrIdx(seg string, length int) (int, bool) {
	idx, err := strconv.Atoi(seg)
	if err != nil {
		return 0, false
	}
	if idx < 0 {
		idx += length
	}
	if idx < 0 || idx >= length {
		return 0, false
	}
	return idx, true
}

func atDeepSeekPath(root any, path string) any {
	cur := root
	for _, seg := range strings.Split(path, "/") {
		if seg == "" {
			continue
		}
		if isIntSegment(seg) {
			arr, ok := cur.([]any)
			if !ok {
				return nil
			}
			idx, ok := deepSeekArrIdx(seg, len(arr))
			if !ok {
				return nil
			}
			cur = arr[idx]
		} else {
			m, ok := cur.(map[string]any)
			if !ok {
				return nil
			}
			v, exists := m[seg]
			if !exists {
				return nil
			}
			cur = v
		}
	}
	return cur
}

func setDeepSeekPath(root any, segs []string, value any) any {
	if len(segs) == 0 {
		return deepCopyAny(value)
	}
	seg := segs[0]
	if isIntSegment(seg) {
		arr, ok := root.([]any)
		if !ok {
			return root
		}
		idx, ok := deepSeekArrIdx(seg, len(arr))
		if !ok {
			return root
		}
		arr[idx] = setDeepSeekPath(arr[idx], segs[1:], value)
		return arr
	}
	m, ok := root.(map[string]any)
	if !ok {
		return root
	}
	if len(segs) == 1 {
		m[seg] = deepCopyAny(value)
	} else {
		child := m[seg]
		switch child.(type) {
		case map[string]any, []any:
		default:
			child = map[string]any{}
		}
		m[seg] = setDeepSeekPath(child, segs[1:], value)
	}
	return m
}

func setDeepSeekValue(root any, path string, value any) any {
	segs := make([]string, 0)
	for _, s := range strings.Split(path, "/") {
		if s != "" {
			segs = append(segs, s)
		}
	}
	return setDeepSeekPath(root, segs, value)
}

func applyDeepSeekAppendValue(target, value any) any {
	switch v := value.(type) {
	case string:
		switch t := target.(type) {
		case string:
			return t + v
		case nil:
			return v
		case []any:
			return append(append([]any{}, t...), v)
		default:
			return target
		}
	case []any:
		switch t := target.(type) {
		case []any:
			out := append([]any{}, t...)
			for _, item := range v {
				out = append(out, deepCopyAny(item))
			}
			return out
		case nil:
			return deepCopyAny(value)
		default:
			return target
		}
	default:
		switch t := target.(type) {
		case nil:
			return deepCopyAny(value)
		case []any:
			return append(append([]any{}, t...), deepCopyAny(value))
		default:
			return target
		}
	}
}

func appendAtDeepSeekPath(root any, path string, value any) any {
	var segs []string
	for _, s := range strings.Split(path, "/") {
		if s != "" {
			segs = append(segs, s)
		}
	}
	if len(segs) == 0 {
		return applyDeepSeekAppendValue(root, value)
	}
	var parent any = root
	if len(segs) > 1 {
		parent = atDeepSeekPath(root, strings.Join(segs[:len(segs)-1], "/"))
	}
	last := segs[len(segs)-1]
	if m, ok := parent.(map[string]any); ok && !isIntSegment(last) {
		if _, exists := m[last]; exists {
			m[last] = applyDeepSeekAppendValue(m[last], value)
		}
		return root
	}
	if arr, ok := parent.([]any); ok && isIntSegment(last) {
		if idx, ok := deepSeekArrIdx(last, len(arr)); ok {
			arr[idx] = applyDeepSeekAppendValue(arr[idx], value)
		}
	}
	return root
}

func applyDeepSeekPatch(state any, path, op string, value any, rootPath string) any {
	switch strings.ToUpper(op) {
	case "APPEND":
		updated := appendAtDeepSeekPath(state, path, value)
		if path == "response/fragments" {
			if _, isList := value.([]any); isList {
				if sm, ok := state.(map[string]any); ok {
					if resp, ok := sm["response"].(map[string]any); ok {
						if _, exists := resp["fragments"]; !exists {
							resp["fragments"] = deepCopyAny(value)
						}
					}
				}
			}
		}
		return updated
	case "SET", "REPLACE":
		return setDeepSeekValue(state, path, value)
	case "BATCH":
		items, ok := value.([]any)
		if !ok {
			return state
		}
		base := path
		if base == "" {
			base = rootPath
			if base == "" {
				base = "response"
			}
		}
		for _, itemVal := range items {
			item := asMap(itemVal)
			if item == nil {
				continue
			}
			pv, hasP := item["p"]
			vv, hasV := item["v"]
			p, pIsStr := pv.(string)
			if !hasP || !hasV || !pIsStr {
				continue
			}
			iop := strVal(item["o"])
			if iop == "" {
				iop = "SET"
			}
			full := p
			if !(strings.HasPrefix(p, "response/") || p == "response") {
				full = strings.TrimRight(base, "/") + "/" + p
			}
			state = applyDeepSeekPatch(state, full, iop, vv, rootPath)
		}
		return state
	}
	return state
}

// DeepSeekParser 解析 DeepSeek 网页 SSE（快照 + JSON-Patch 混合，只输出 RESPONSE 正文）。
type DeepSeekParser struct {
	state        any
	hasState     bool
	emitted      string
	delta        strings.Builder
	legacyAnswer string
	legacyMode   string
	lastPath     string
	event        string
	Error        string
	Finished     bool
	raw          strings.Builder
}

func (p *DeepSeekParser) currentText() string {
	if p.hasState {
		if stateMap, ok := p.state.(map[string]any); ok {
			if resp := asMap(stateMap["response"]); resp != nil {
				if frags, ok := resp["fragments"].([]any); ok {
					var out strings.Builder
					for _, fVal := range frags {
						f := asMap(fVal)
						if f == nil {
							continue
						}
						ty := strVal(f["type"])
						if ty != "" && strings.ToUpper(ty) != "RESPONSE" {
							continue
						}
						if c, ok := f["content"].(string); ok {
							out.WriteString(c)
						}
					}
					if joined := out.String(); joined != "" {
						return joined
					}
				}
				if c, ok := resp["content"].(string); ok && c != "" {
					return c
				}
			}
		}
	}
	return p.legacyAnswer
}

func (p *DeepSeekParser) emitIfNew() {
	cur := p.currentText()
	if cur == "" {
		return
	}
	if strings.HasPrefix(cur, p.emitted) {
		suffix := cur[len(p.emitted):]
		if suffix != "" {
			p.delta.WriteString(suffix)
			p.emitted = cur
		}
	} else if p.emitted == "" {
		p.emitted = cur
		p.delta.WriteString(cur)
	}
}

func (p *DeepSeekParser) setError(msg string) {
	p.Error = msg
	p.Finished = true
}

func (p *DeepSeekParser) handleStateChunk(obj map[string]any) {
	v, hasV := obj["v"]
	if vMap, ok := v.(map[string]any); ok {
		if _, hasResp := vMap["response"]; hasResp {
			p.state = deepCopyAny(v)
			p.hasState = true
			p.emitIfNew()
			return
		}
	}
	path := strVal(obj["p"])
	op := ""
	if opVal, ok := obj["o"].(string); ok {
		op = opVal
	} else if path != "" {
		op = "SET"
	}
	if path != "" {
		p.lastPath = path
	}
	if !hasV {
		return
	}

	if path == "" && op == "" {
		if vs, ok := v.(string); ok {
			if p.hasState {
				if p.lastPath != "" && strings.HasSuffix(p.lastPath, "/content") {
					p.state = applyDeepSeekPatch(p.state, p.lastPath, "APPEND", vs, "response")
					p.emitIfNew()
				}
			} else if p.legacyMode == "content" {
				p.legacyAnswer += vs
				p.emitIfNew()
			}
			return
		}
		if _, isList := v.([]any); isList && p.hasState && p.lastPath != "" {
			p.state = applyDeepSeekPatch(p.state, p.lastPath, "BATCH", v, p.lastPath)
			p.emitIfNew()
			return
		}
	}

	if !p.hasState {
		if path == "response/content" || path == "response/thinking_content" {
			if strings.HasSuffix(path, "thinking_content") {
				p.legacyMode = "thinking"
			} else {
				p.legacyMode = "content"
			}
			if p.legacyMode == "content" {
				if vs, ok := v.(string); ok {
					p.legacyAnswer += vs
					p.emitIfNew()
				}
			}
			return
		}
		if path == "" && strings.ToUpper(op) == "APPEND" {
			if p.legacyMode == "content" {
				if vs, ok := v.(string); ok {
					p.legacyAnswer += vs
					p.emitIfNew()
				}
			}
			return
		}
	}

	targetPath := path
	if targetPath == "" {
		targetPath = p.lastPath
	}
	if targetPath != "" {
		p.state = applyDeepSeekPatch(p.state, targetPath, op, v, "response")
		p.emitIfNew()
	}
}

func (p *DeepSeekParser) handleValue(obj map[string]any) {
	if p.Finished {
		return
	}
	switch strings.ToLower(p.event) {
	case "toast":
		msg := strVal(obj["msg"])
		if msg == "" {
			msg = strVal(obj["message"])
		}
		if msg == "" {
			msg = "DeepSeek 提示"
		}
		p.setError(msg)
		return
	case "error":
		msg := strVal(obj["msg"])
		if msg == "" {
			msg = strVal(obj["message"])
		}
		if msg == "" {
			msg = "DeepSeek 返回错误事件"
		}
		p.setError(msg)
		return
	}
	if err := checkDeepSeekAPIError(obj); err != nil {
		p.setError(err.Error())
		return
	}
	if strVal(obj["p"]) == "response/status" && strVal(obj["v"]) == "FINISHED" {
		p.Finished = true
	}
	if strVal(obj["p"]) == "response/quasi_status" {
		switch strVal(obj["v"]) {
		case "FINISHED":
			p.Finished = true
		case "ABORTED":
			p.Finished = true
			return
		}
	}
	p.handleStateChunk(obj)
}

func (p *DeepSeekParser) Feed(line string) string {
	p.delta.Reset()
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
	out := p.delta.String()
	p.delta.Reset()
	return out
}

func buildDeepSeekHeaders(token string) map[string]string {
	return map[string]string{
		"Accept":                   "application/json",
		"Content-Type":             "application/json",
		"Origin":                   DeepSeekBaseURL,
		"Referer":                  DeepSeekBaseURL + "/",
		"User-Agent":               deepSeekUserAgent,
		"Authorization":            "Bearer " + token,
		"x-client-version":         deepSeekClientVersion,
		"x-client-platform":        "web",
		"x-client-locale":          "zh_CN",
		"x-client-timezone-offset": "28800",
		"x-client-bundle-id":       "com.deepseek.chat",
	}
}

func postDeepSeekJSON(ctx context.Context, baseURL, path, token string, body map[string]any, timeout time.Duration) (map[string]any, error) {
	if timeout < 15*time.Second {
		timeout = 15 * time.Second
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, joinURL(baseURL, path), bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	for k, v := range buildDeepSeekHeaders(token) {
		req.Header.Set(k, v)
	}
	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	text := readLimitedBody(resp.Body, maxDeepSeekResponseBytes)
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, errors.New(deepSeekAuthInvalidMsg)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, ensure2xxJSONError("DeepSeek", resp.StatusCode, text)
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(text), &obj); err != nil {
		return nil, fmt.Errorf("DeepSeek 响应解析失败: %w", err)
	}
	if err := checkDeepSeekAPIError(obj); err != nil {
		return nil, err
	}
	return obj, nil
}

// ChatDeepSeek 执行「创建会话 → 申请并求解 PoW → SSE completion」完整流程，返回 RESPONSE 正文。
func ChatDeepSeek(ctx context.Context, opts DeepSeekOptions) (string, error) {
	token := NormalizeDeepSeekToken(opts.Token)
	if token == "" {
		return "", errors.New("未填写 DeepSeek userToken")
	}
	if strings.TrimSpace(opts.Prompt) == "" {
		return "", errors.New("prompt 不能为空")
	}
	baseURL := opts.BaseURL
	if baseURL == "" {
		baseURL = strings.TrimRight(strings.TrimSpace(os.Getenv("DEEPSEEK_WEB_BASE_URL")), "/")
	}
	if baseURL == "" {
		baseURL = DeepSeekBaseURL
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 300 * time.Second
	}

	preTimeout := timeout
	if preTimeout > 30*time.Second {
		preTimeout = 30 * time.Second
	}
	sess, err := postDeepSeekJSON(ctx, baseURL, "/api/v0/chat_session/create", token, map[string]any{}, preTimeout)
	if err != nil {
		return "", err
	}
	sessionID := ""
	if biz := asMap(asMap(sess["data"])["biz_data"]); biz != nil {
		sessionID = strings.TrimSpace(strVal(asMap(biz["chat_session"])["id"]))
		if sessionID == "" {
			sessionID = strings.TrimSpace(strVal(biz["id"]))
		}
	}
	if sessionID == "" {
		return "", errors.New("DeepSeek 创建会话没有返回 chat_session_id")
	}

	chResp, err := postDeepSeekJSON(ctx, baseURL, "/api/v0/chat/create_pow_challenge", token, map[string]any{"target_path": deepSeekTargetPath}, preTimeout)
	if err != nil {
		return "", err
	}
	chMap := asMap(asMap(asMap(chResp["data"])["biz_data"])["challenge"])
	if chMap == nil {
		return "", errors.New("DeepSeek PoW 响应缺少 challenge")
	}
	chBytes, _ := json.Marshal(chMap)
	var challenge PoWChallenge
	if err := json.Unmarshal(chBytes, &challenge); err != nil {
		return "", fmt.Errorf("DeepSeek PoW challenge 解析失败: %w", err)
	}
	powHeader, err := BuildChatPoWHeader(ctx, challenge, deepSeekTargetPath)
	if err != nil {
		return "", err
	}

	body := map[string]any{
		"chat_session_id":   sessionID,
		"parent_message_id": nil,
		"model_type":        "default",
		"prompt":            opts.Prompt,
		"ref_file_ids":      []any{},
		"thinking_enabled":  opts.Thinking,
		"search_enabled":    opts.Search,
		"action":            nil,
		"preempt":           false,
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, joinURL(baseURL, deepSeekTargetPath), bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	for k, v := range buildDeepSeekHeaders(token) {
		req.Header.Set(k, v)
	}
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Origin", baseURL)
	req.Header.Set("Referer", strings.TrimRight(baseURL, "/")+"/a/chat/s/"+sessionID)
	req.Header.Set("x-ds-pow-response", powHeader)

	streamTimeout := timeout
	if streamTimeout < 90*time.Second {
		streamTimeout = 90 * time.Second
	}
	client := &http.Client{Timeout: streamTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("DeepSeek completion 请求失败: %w", err)
	}
	defer resp.Body.Close()

	parser := &DeepSeekParser{}
	var nonSSE strings.Builder
	isSSE := strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream")
	readErr := readSSELines(resp.Body, func(line string) bool {
		if !isSSE && !strings.HasPrefix(line, "data:") && !strings.HasPrefix(line, "event:") {
			appendCapped(&nonSSE, line, 180)
		}
		parser.Feed(line)
		return !(parser.Error != "" || parser.Finished)
	})
	if parser.Error == "" && resp.StatusCode == http.StatusUnauthorized {
		parser.Error = deepSeekAuthInvalidMsg
	}
	if parser.Error == "" && (resp.StatusCode < 200 || resp.StatusCode >= 300) {
		summary := strings.TrimSpace(nonSSE.String())
		if summary == "" {
			summary = parser.raw.String()
		}
		parser.Error = fmt.Sprintf("DeepSeek completion HTTP %d：%s", resp.StatusCode, shortenRunes(summary, 180))
	}
	if parser.Error != "" {
		return "", errors.New(parser.Error)
	}
	if strings.TrimSpace(parser.emitted) == "" {
		if strings.TrimSpace(parser.raw.String()) == "" && strings.TrimSpace(nonSSE.String()) != "" {
			return "", fmt.Errorf("DeepSeek 没有返回正文：%s", shortenRunes(nonSSE.String(), 180))
		}
		if readErr != nil {
			return "", fmt.Errorf("DeepSeek 读取响应流中断: %w", readErr)
		}
		if strings.TrimSpace(parser.raw.String()) == "" {
			return "", errors.New("DeepSeek 没有返回内容")
		}
		return "", fmt.Errorf("DeepSeek 没有返回正文：%s", shortenRunes(parser.raw.String(), 180))
	}
	return parser.emitted, nil
}
