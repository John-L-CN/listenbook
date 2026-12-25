package llmreverse

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDeepSeekHashAndPoWVectors(t *testing.T) {
	if got := fmt.Sprintf("%x", DeepSeekHashV1([]byte("abc"))); got != "f841106c601ce9be9bc38525e90d4178d47f21dd8eb9f238fc55ffaa4ca94506" {
		t.Fatalf("abc hash 不匹配: %s", got)
	}
	if got := fmt.Sprintf("%x", DeepSeekHashV1([]byte("hello deepseek"))); got != "c5a9877fee809af8e713d4ad0d23337af6dbf46cf1bbe65336ef8ad38d3a1d29" {
		t.Fatalf("hello deepseek hash 不匹配: %s", got)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ans1, err := SolvePoW(ctx, "54f0db7a246fef09c672274bc52951a8b8d87bf03f7bc3952ee824a5bdb0ecd0", "zhi-audio-test-salt", 1785000000123, 500)
	if err != nil || ans1 != 317 {
		t.Fatalf("PoW 向量1 期望 317，实际 %d, err=%v", ans1, err)
	}
	ans2, err := SolvePoW(ctx, "e65728cd2ba01f6149ff6e158c62e3e34a7745ae9e6cc1f33317465924d762d9", "zhi-audio-pow-vector", 1785000000999, 800)
	if err != nil || ans2 != 713 {
		t.Fatalf("PoW 向量2 期望 713，实际 %d, err=%v", ans2, err)
	}

	ch := PoWChallenge{
		Algorithm:  "DeepSeekHashV1",
		Challenge:  "54f0db7a246fef09c672274bc52951a8b8d87bf03f7bc3952ee824a5bdb0ecd0",
		Salt:       "zhi-audio-test-salt",
		ExpireAt:   1785000000123,
		Difficulty: 500,
		Signature:  "sig-placeholder",
	}
	header, err := BuildChatPoWHeader(ctx, ch, deepSeekTargetPath)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(header)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if intVal(decoded["answer"]) != 317 || decoded["signature"] != "sig-placeholder" || decoded["target_path"] != deepSeekTargetPath {
		t.Fatalf("PoW 头字段不符: %s", string(raw))
	}
	if _, err := SolvePoW(ctx, "abcd", "salt", 1, 10); err == nil {
		t.Fatal("非 64 位 hex challenge 应报错")
	}
}

func TestCleanDoubaoCookieAndProfile(t *testing.T) {
	norm, err := CleanDoubaoCookie("  Cookie: \"ttwid=abc; sessionid=s1; sessionid=s2; foo=null\"  ")
	if err != nil || norm != "sessionid=s2; ttwid=abc" {
		t.Fatalf("Cookie 清洗结果不符: %q, err=%v", norm, err)
	}
	if _, err := CleanDoubaoCookie("ttwid=only"); err == nil {
		t.Fatal("只有 ttwid 应判定缺少登录态")
	}
	if k, d := DoubaoModelProfile("doubao-turbo"); k != "3" || d != 0 {
		t.Fatalf("doubao-turbo 档位映射错误: %s %d", k, d)
	}
	if k, d := DoubaoModelProfile("doubao-lite"); k != "seed-lite-7b" || d != 0 {
		t.Fatalf("doubao-lite 映射错误: %s %d", k, d)
	}
	if k, d := DoubaoModelProfile("doubao-think"); k != "0" || d != 1 {
		t.Fatalf("doubao-think 映射错误: %s %d", k, d)
	}
	if k, d := DoubaoModelProfile("unknown"); k != "0" || d != 0 {
		t.Fatalf("unknown 应兜底 fast: %s %d", k, d)
	}

	u := doubaoCompletionURL(DoubaoBaseURL, "sessionid=x; web_id=123; msToken=mt", "tab-1")
	if !strings.Contains(u, "pc_version=2.31.4") || !strings.Contains(u, "web_id=123") || !strings.Contains(u, "msToken=mt") {
		t.Fatalf("query 参数缺失: %s", u)
	}
	h := buildDoubaoHeaders("sessionid=x")
	if _, hasOrigin := h["Origin"]; hasOrigin || h["Referer"] != "chrome://doubao-chat/" {
		t.Fatalf("豆包请求头不符: %+v", h)
	}
	if len(h["x-flow-trace"]) != 67 || strings.Count(h["x-flow-trace"], "-") != 1 {
		t.Fatalf("x-flow-trace 格式不符: %s", h["x-flow-trace"])
	}

	body := buildDoubaoBody("hi", "doubao-think")
	opt := asMap(body["option"])
	if asMap(opt["model_config"])["model_item_key"] != "0" || intVal(asMap(opt["model_config"])["reasoning_effort"]) != 3 {
		t.Fatal("model_config 参数不一致")
	}
	if intVal(opt["need_deep_think"]) != 1 || asMap(opt["aggregate_params"])["reasoning_effort"] != "3" || asMap(opt["aggregate_params"])["conversation_mode"] != "1" {
		t.Fatal("aggregate_params 参数不一致")
	}
	var convOpt map[string]any
	if err := json.Unmarshal([]byte(strVal(asMap(body["ext"])["conversation_init_option"])), &convOpt); err != nil || convOpt["need_ack_conversation"] != true {
		t.Fatalf("ext.conversation_init_option 字符串化 JSON 不符: %v", err)
	}
}

func TestDoubaoParserOffline(t *testing.T) {
	p := &DoubaoParser{}
	p.Feed("event: STREAM_MSG_NOTIFY")
	if got := p.Feed(`data: {"content":{"content_block":[{"block_type":10000,"content":{"text_block":{"text":"你好"}}}]}}`); got != "你好" {
		t.Fatalf("首帧输出 %q", got)
	}
	p.Feed("event: CHUNK_DELTA")
	if got := p.Feed(`data: {"text":"，世界"}`); got != "，世界" {
		t.Fatalf("CHUNK_DELTA 输出 %q", got)
	}
	p.Feed("event: STREAM_MSG_NOTIFY")
	if got := p.Feed(`data: {"content":{"content_block":[{"block_type":10000,"content":{"text_block":{"text":"你好，世界"}}}]}}`); got != "" {
		t.Fatalf("重复快照应去重，实际 %q", got)
	}
	if p.emitted != "你好，世界" {
		t.Fatalf("累计正文 %q", p.emitted)
	}

	p = &DoubaoParser{}
	p.Feed("event: STREAM_CHUNK")
	p.Feed(`data: {"content":{"content_block":[{"block_type":10040,"content":{"text_block":{"text":"思考"}}}]}}`)
	if got := p.Feed(`data: {"patch_op":[{"patch_value":{"content_block":[{"block_type":10000,"content":{"text_block":{"text":"正文"}}}]}}]}`); got != "" {
		t.Fatalf("思考中不应输出正文 %q", got)
	}
	p.Feed("event: STREAM_CHUNK")
	p.Feed(`data: {"content":{"content_block":[{"block_type":10040,"content":{"text_block":{"text":"思考完"}}}]}}`)
	if got := p.Feed(`data: {"patch_op":[{"patch_value":{"content_block":[{"block_type":10000,"content":{"text_block":{"text":"正文"}}}]}}]}`); got != "正文" {
		t.Fatalf("思考结束应输出正文 %q", got)
	}

	p = &DoubaoParser{}
	p.Feed(`data: {"code":710012001,"msg":"登录已过期"}`)
	if p.Error == "" || !strings.Contains(p.Error, "重新") || !p.Finished {
		t.Fatalf("登录错误码映射不符: %+v", p)
	}
	p = &DoubaoParser{}
	if got := p.Feed(`data: {"patch_op":[{"patch_value":{"content":"{\"text\":\"补丁\"}"}}]}`); got != "补丁" {
		t.Fatalf("patch_value.content 内嵌 JSON 解析失败: %q", got)
	}
}

func TestChatDoubaoHTTPStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completion" || r.Method != http.MethodPost {
			t.Errorf("请求路径异常: %s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("pc_version") != "2.31.4" || q.Get("web_tab_id") == "" || q.Get("msToken") != "mt-1" {
			t.Errorf("query 参数异常: %s", r.URL.RawQuery)
		}
		if r.Header.Get("User-Agent") != doubaoUserAgent || r.Header.Get("Referer") != "chrome://doubao-chat/" || r.Header.Get("Origin") != "" || r.Header.Get("agw-js-conv") != "str" {
			t.Errorf("桌面身份请求头异常: %+v", r.Header)
		}
		if r.Header.Get("Cookie") != "msToken=mt-1; sessionid=abc; ttwid=t1" {
			t.Errorf("Cookie 头异常: %s", r.Header.Get("Cookie"))
		}
		bodyBytes, _ := io.ReadAll(r.Body)
		var body map[string]any
		if err := json.Unmarshal(bodyBytes, &body); err != nil {
			t.Errorf("请求体非 JSON: %v", err)
		}
		opt := asMap(body["option"])
		if intVal(opt["need_deep_think"]) != 1 || strVal(asMap(opt["model_config"])["model_item_key"]) != "0" {
			t.Errorf("请求体思考参数异常")
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "event: STREAM_MSG_NOTIFY\ndata: {\"content\":{\"content_block\":[{\"block_type\":10040,\"content\":{\"text_block\":{\"text\":\"内心OS\"}}},{\"block_type\":10000,\"content\":{\"text_block\":{\"text\":\"你好\"}}}]}}\n\n")
		io.WriteString(w, "event: CHUNK_DELTA\ndata: {\"text\":\"，世界\"}\n\n")
		io.WriteString(w, "event: STREAM_MSG_NOTIFY\ndata: {\"content\":{\"content_block\":[{\"block_type\":10000,\"content\":{\"text_block\":{\"text\":\"你好，世界\"}}}]}}\n\n")
		io.WriteString(w, "event: SSE_REPLY_END\ndata: {}\n\n")
	}))
	defer srv.Close()

	got, err := ChatDoubao(context.Background(), DoubaoOptions{
		Cookie:  "sessionid=abc; ttwid=t1; msToken=mt-1",
		Model:   "doubao-think",
		Prompt:  "测试",
		Timeout: 10 * time.Second,
		BaseURL: srv.URL,
	})
	if err != nil {
		t.Fatalf("ChatDoubao 失败: %v", err)
	}
	if got != "你好，世界" {
		t.Fatalf("ChatDoubao 输出不符: %q", got)
	}
}

func TestNormalizeDeepSeekTokenAndParser(t *testing.T) {
	cases := map[string]string{
		"  abc.def  ":                        "abc.def",
		`{"value":"tok123","__version":"0"}`: "tok123",
		`"tok123"`:                           "tok123",
		"Bearer tok123":                      "tok123",
		"bearer  tok123 ":                    "tok123",
		`"{\"value\":\"nested\"}"`:           "nested",
		"   ":                                "",
	}
	for in, want := range cases {
		if got := NormalizeDeepSeekToken(in); got != want {
			t.Errorf("NormalizeDeepSeekToken(%q) = %q, 期望 %q", in, got, want)
		}
	}

	p := &DeepSeekParser{}
	if got := p.Feed(`data: {"v":{"response":{"fragments":[{"type":"THINK","content":"思考"},{"type":"RESPONSE","content":"答案"}]}}}`); got != "答案" {
		t.Fatalf("快照输出 %q", got)
	}
	if got := p.Feed(`data: {"p":"response/fragments/-1/content","o":"APPEND","v":"继续"}`); got != "继续" || p.emitted != "答案继续" {
		t.Fatalf("APPEND 输出 %q emitted=%q", got, p.emitted)
	}
	p.Feed(`data: {"p":"response/status","o":"SET","v":"FINISHED"}`)
	if !p.Finished {
		t.Fatal("FINISHED 应置结束标记")
	}

	p = &DeepSeekParser{}
	p.Feed(`data: {"v":{"response":{"fragments":[{"type":"RESPONSE","content":"你好"}]}}}`)
	p.Feed(`data: {"p":"response/fragments/-1/content","o":"APPEND","v":"！"}`)
	if p.Feed(`data: {"v":"我是"}`) != "我是" || p.Feed(`data: {"v":" DeepSeek"}`) != " DeepSeek" || p.emitted != "你好！我是 DeepSeek" {
		t.Fatalf("裸 v 字符串追加失败: %q", p.emitted)
	}

	p = &DeepSeekParser{}
	p.Feed(`data: {"v":{"response":{"fragments":[{"type":"THINK","content":"想"}]}}}`)
	if p.emitted != "" {
		t.Fatalf("纯 THINK 不应输出: %q", p.emitted)
	}
	if got := p.Feed(`data: {"p":"response/fragments","v":[{"type":"THINK","content":"想完了"},{"type":"RESPONSE","content":"答案"}]}`); got != "答案" {
		t.Fatalf("省略 o 的 SET 替换输出 %q", got)
	}

	p = &DeepSeekParser{}
	p.Feed(`data: {"v":{"response":{"fragments":[{"type":"SEARCH","content":"搜索到 6 个网页"}]}}}`)
	if got := p.Feed(`data: {"p":"response/fragments","o":"APPEND","v":[{"type":"SEARCH","content":"搜索到 6 个网页"},{"type":"RESPONSE","content":"北京"}]}`); got != "北京" {
		t.Fatalf("SEARCH fragment 过滤失败: %q", got)
	}

	p = &DeepSeekParser{}
	p.Feed(`data: {"v":{"response":{"fragments":[{"type":"RESPONSE","content":"正文"}]}}}`)
	p.Feed(`data: {"p":"response/fragments/-1","o":"BATCH","v":[{"p":"status","v":"FINISHED"}]}`)
	if got := p.Feed(`data: {"v":[{"p":"content","v":"正文更新"}]}`); got != "更新" {
		t.Fatalf("裸数组 BATCH 输出 %q", got)
	}
	if strVal(asMap(asSlice(asMap(asMap(p.state)["response"])["fragments"])[0])["status"]) != "FINISHED" {
		t.Fatal("BATCH 子项 SET 未写入 status")
	}
	if got := p.Feed(`data: {"p":"response","o":"BATCH","v":[{"p":"quasi_status","v":"FINISHED"}]}`); got != "" {
		t.Fatalf("quasi_status BATCH 输出 %q", got)
	}

	p = &DeepSeekParser{}
	p.Feed(`data: {"p":"response/thinking_content","v":"想一想"}`)
	if p.Feed(`data: {"p":"response/content","o":"APPEND","v":"你好"}`) != "你好" || p.Feed(`data: {"o":"APPEND","v":"呀"}`) != "呀" || p.emitted != "你好呀" {
		t.Fatalf("旧版 legacy 协议解析失败: %q", p.emitted)
	}

	p = &DeepSeekParser{}
	if got := p.Feed(`data: {"code":401,"msg":"unauthorized"}`); got != "" || p.Error == "" || !strings.Contains(p.Error, "userToken") {
		t.Fatalf("鉴权错误映射失败: %+v", p)
	}
	p = &DeepSeekParser{}
	p.Feed("event: toast")
	p.Feed(`data: {"msg":"操作太频繁"}`)
	if p.Error != "操作太频繁" {
		t.Fatalf("toast 事件错误处理失败: %q", p.Error)
	}
}

func TestChatDeepSeekHTTPFlow(t *testing.T) {
	var sawAuth, sawPowHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v0/chat_session/create":
			io.WriteString(w, `{"code":0,"data":{"biz_code":0,"biz_data":{"chat_session":{"id":"sess-1"}}}}`)
		case "/api/v0/chat/create_pow_challenge":
			io.WriteString(w, `{"code":0,"data":{"biz_code":0,"biz_data":{"challenge":{"algorithm":"DeepSeekHashV1","challenge":"54f0db7a246fef09c672274bc52951a8b8d87bf03f7bc3952ee824a5bdb0ecd0","salt":"zhi-audio-test-salt","expire_at":1785000000123,"difficulty":500,"signature":"sig-x"}}}}`)
		case "/api/v0/chat/completion":
			sawPowHeader = r.Header.Get("x-ds-pow-response")
			if !strings.Contains(r.Header.Get("Referer"), "/a/chat/s/sess-1") {
				t.Errorf("Referer 未指向会话: %s", r.Header.Get("Referer"))
			}
			bodyBytes, _ := io.ReadAll(r.Body)
			var body map[string]any
			json.Unmarshal(bodyBytes, &body)
			if body["thinking_enabled"] != true || body["search_enabled"] != false || body["chat_session_id"] != "sess-1" {
				t.Errorf("completion body 参数不符: %v", body)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			io.WriteString(w, "data: {\"v\":{\"response\":{\"fragments\":[{\"type\":\"THINK\",\"content\":\"想一下\"},{\"type\":\"RESPONSE\",\"content\":\"讲读稿\"}]}}}\n\n")
			io.WriteString(w, "data: {\"p\":\"response/fragments/-1/content\"}\n\n")
			io.WriteString(w, "data: {\"v\":\"来了\"}\n\n")
			io.WriteString(w, "data: {\"p\":\"response/status\",\"v\":\"FINISHED\"}\n\n")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	got, err := ChatDeepSeek(context.Background(), DeepSeekOptions{
		Token:    `{"value":"ds-token-abc","__version":"0"}`,
		Prompt:   "讲个故事",
		Thinking: true,
		Search:   false,
		Timeout:  20 * time.Second,
		BaseURL:  srv.URL,
	})
	if err != nil {
		t.Fatalf("ChatDeepSeek 失败: %v", err)
	}
	if got != "讲读稿来了" {
		t.Fatalf("DeepSeek 正文不符: %q", got)
	}
	if sawAuth != "Bearer ds-token-abc" {
		t.Fatalf("Authorization 头不符: %s", sawAuth)
	}
	rawPow, err := base64.StdEncoding.DecodeString(sawPowHeader)
	if err != nil || !strings.Contains(string(rawPow), `"answer":317`) {
		t.Fatalf("PoW 头无效: %s err=%v", string(rawPow), err)
	}
}
