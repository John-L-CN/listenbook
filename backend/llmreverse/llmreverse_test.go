package llmreverse

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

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
