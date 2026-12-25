package llmreverse

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSignImageXCrossLanguageVectors(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	qp := [][2]string{
		{"Action", "ApplyImageUpload"}, {"Version", "2018-08-01"},
		{"ServiceId", "ik7evvg4ik"}, {"FileSize", "100"}, {"FileExtension", ".pdf"},
	}
	qs, h := signImageXRequest(http.MethodGet, qp, "AKTESTKEY", "SKSECRETKEY", "TOKENTOKEN", nil, now)
	wantQS := "Action=ApplyImageUpload&FileExtension=.pdf&FileSize=100&ServiceId=ik7evvg4ik&Version=2018-08-01"
	if qs != wantQS {
		t.Fatalf("GET canonical query 不符:\n got %s\nwant %s", qs, wantQS)
	}
	wantAuth := "AWS4-HMAC-SHA256 Credential=AKTESTKEY/20261225/cn-north-1/imagex/aws4_request, SignedHeaders=x-amz-date;x-amz-security-token, Signature=7fd87edacb1ffd7f36c96e026e23c6a5d1da9d3bae44451e6ef0365e72310d6b"
	if h.Get("Authorization") != wantAuth {
		t.Fatalf("GET Authorization 与 Python 不一致:\n got %s\nwant %s", h.Get("Authorization"), wantAuth)
	}
	if h.Get("x-amz-content-sha256") != "" || h.Get("Cookie") != "" {
		t.Fatal("GET 不应带 x-amz-content-sha256 或 Cookie")
	}

	body := []byte(`{"SessionKey":"sess-abc"}`)
	cqp := [][2]string{{"Action", "CommitImageUpload"}, {"Version", "2018-08-01"}, {"ServiceId", "ik7evvg4ik"}}
	cqs, ch := signImageXRequest(http.MethodPost, cqp, "AKTESTKEY", "SKSECRETKEY", "TOKENTOKEN", body, now)
	if cqs != "Action=CommitImageUpload&ServiceId=ik7evvg4ik&Version=2018-08-01" {
		t.Fatalf("POST canonical query 不符: %s", cqs)
	}
	wantPostAuth := "AWS4-HMAC-SHA256 Credential=AKTESTKEY/20261225/cn-north-1/imagex/aws4_request, SignedHeaders=x-amz-content-sha256;x-amz-date;x-amz-security-token, Signature=18b6fdc3b0384545dafd4d8c1796781fffe425be9b3bb9e3f3331bc31f5c546c"
	if ch.Get("Authorization") != wantPostAuth || ch.Get("x-amz-content-sha256") != "80f6ec998fe49c72bbb9ae362c01806b8e42401a5892f502b2e21770e034c12d" {
		t.Fatalf("POST SigV4 与 Python 不一致:\n%s\n%s", ch.Get("Authorization"), ch.Get("x-amz-content-sha256"))
	}
}

func TestTOSHostAndStoreURIValidation(t *testing.T) {
	for _, okHost := range []string{"tos-d-x-lf.snssdk.com", "tos-mya2lf.vodupload.com", "https://tos-lf-x.snssdk.com:443/"} {
		if _, err := validateTOSUploadHost(okHost); err != nil {
			t.Fatalf("合法主机被拒绝 %s: %v", okHost, err)
		}
	}
	for _, bad := range []string{"evil.example.com", "127.0.0.1", "[::1]", "https://evil.snssdk.com@evil.com/", "http://tos-x.snssdk.com", "localhost", "tos-x.snssdk.com:8080", "https://tos-x.snssdk.com/path"} {
		if _, err := validateTOSUploadHost(bad); err == nil {
			t.Fatalf("非法主机应被拒绝: %s", bad)
		}
	}
	if got, err := encodeStoreURIPath("tos-cn-i-abc/a b.pdf"); err != nil || got != "tos-cn-i-abc/a%20b.pdf" {
		t.Fatalf("StoreUri 编码不符: %s %v", got, err)
	}
	for _, badURI := range []string{"../x", "a//b", "a/b?x=1", `a\b`, "a/./b"} {
		if _, err := encodeStoreURIPath(badURI); err == nil {
			t.Fatalf("非法 StoreUri 应被拒绝: %s", badURI)
		}
	}
}

func TestChatDoubaoWithPDFUploadMock(t *testing.T) {
	pdfA := []byte("%PDF-1.4\nCONTENT-OF-FILE-A\n%%EOF\n")
	pdfB := []byte("%PDF-1.4\nCONTENT-OF-FILE-B-SECOND\n%%EOF\n")

	var prepareCalls int
	var preHandleBodies []map[string]any
	tosBodies := map[string][]byte{}
	var chatBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON := func(v any) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(v)
		}
		switch {
		case r.URL.Path == doubaoPreparePath:
			prepareCalls++
			if !strings.Contains(r.Header.Get("User-Agent"), "SamanthaDoubao") || r.Header.Get("Referer") != "chrome://doubao-chat/" || r.Header.Get("Cookie") == "" {
				t.Errorf("prepare 桌面身份头不符: UA=%q Referer=%q CookieLen=%d", r.Header.Get("User-Agent"), r.Header.Get("Referer"), len(r.Header.Get("Cookie")))
			}
			if r.URL.Query().Get("a_bogus") != "" {
				t.Errorf("prepare 不应携带 a_bogus")
			}
			writeJSON(map[string]any{"code": 0, "data": map[string]any{
				"service_id":        "ik7evvg4ik",
				"upload_auth_token": map[string]any{"access_key": "AKMOCK", "secret_key": "SKMOCK", "session_token": "STSMOCK"},
			}})
		case r.URL.Path == doubaoTopPath && r.Method == http.MethodGet:
			if r.Header.Get("Cookie") != "" || !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256") {
				t.Errorf("ApplyImageUpload 不应带 Cookie 且必须带 SigV4 头")
			}
			if r.URL.Query().Get("Action") != "ApplyImageUpload" || r.URL.Query().Get("ServiceId") != "ik7evvg4ik" {
				t.Errorf("ApplyImageUpload query 不符: %s", r.URL.RawQuery)
			}
			n := len(tosBodies) + 1
			writeJSON(map[string]any{"Result": map[string]any{"UploadAddress": map[string]any{
				"StoreInfos":  []any{map[string]any{"StoreUri": fmt.Sprintf("tos-cn-i-ik7evvg4ik/mock%d.pdf", n), "Auth": "SpaceKey/mock-auth"}},
				"SessionKey":  fmt.Sprintf("sess-key-%d", n),
				"UploadHosts": []string{"tos-d-x-lf.snssdk.com"},
			}}})
		case strings.HasPrefix(r.URL.Path, "/upload/v1/"):
			if r.Header.Get("Authorization") != "SpaceKey/mock-auth" {
				t.Errorf("TOS Auth 头不符")
			}
			b, _ := io.ReadAll(r.Body)
			tosBodies[r.URL.Path] = b
			writeJSON(map[string]any{"code": 2000, "message": "Success"})
		case r.URL.Path == doubaoTopPath && r.Method == http.MethodPost:
			b, _ := io.ReadAll(r.Body)
			if r.Header.Get("Cookie") != "" || r.Header.Get("x-amz-content-sha256") != sha256HexOf(b) {
				t.Errorf("Commit 签名或 Cookie 异常")
			}
			writeJSON(map[string]any{"Result": map[string]any{"Results": []any{map[string]any{"UriStatus": 2000}}}})
		case r.URL.Path == doubaoPreHandlePath:
			b, _ := io.ReadAll(r.Body)
			var ph map[string]any
			_ = json.Unmarshal(b, &ph)
			preHandleBodies = append(preHandleBodies, ph)
			writeJSON(map[string]any{"code": 0, "data": map[string]any{"pre_generate_id": "pg-mock-1"}})
		case r.URL.Path == "/chat/completion":
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &chatBody)
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "event: CHUNK_DELTA\ndata: {\"text\":\"附件已读到\"}\n\nevent: CHUNK_DELTA\ndata: {\"text\":\"暗号\"}\n\nevent: SSE_REPLY_END\ndata: {}\n\n")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	got, err := ChatDoubao(context.Background(), DoubaoOptions{
		Cookie:             "sessionid=mock-session; ttwid=mock-t",
		Model:              "doubao-fast",
		Prompt:             "阅读附件 PDF",
		Files:              []FileInput{{Name: "a.pdf", Data: pdfA}, {Name: "b.pdf", Data: pdfB}},
		Timeout:            30 * time.Second,
		BaseURL:            srv.URL,
		tosBaseURLOverride: srv.URL,
	})
	if err != nil {
		t.Fatalf("ChatDoubao 附件对话失败: %v", err)
	}
	if got != "附件已读到暗号" {
		t.Fatalf("返回正文不符: %q", got)
	}
	if prepareCalls != 1 {
		t.Fatalf("同一类型两个文档应只调一次 prepare_upload，实际 %d", prepareCalls)
	}
	if string(tosBodies["/upload/v1/tos-cn-i-ik7evvg4ik/mock1.pdf"]) != string(pdfA) || string(tosBodies["/upload/v1/tos-cn-i-ik7evvg4ik/mock2.pdf"]) != string(pdfB) {
		t.Fatalf("TOS 上传字节与原文件不一致: %+v", tosBodies)
	}
	if len(preHandleBodies) != 2 {
		t.Fatalf("应有 2 次 pre_handle，实际 %d", len(preHandleBodies))
	}
	ph0File := asMap(asMap(asMap(preHandleBodies[0]["uplink_entity"])["entity_content"])["file"])
	if intVal(ph0File["file_type"]) != 1 || intVal(ph0File["size"]) != int64(len(pdfA)) || strVal(ph0File["md5"]) != md5HexOf(pdfA) {
		t.Fatalf("pre_handle file 字段不符: %+v", ph0File)
	}
	if strVal(preHandleBodies[1]["pre_generate_id"]) != "pg-mock-1" {
		t.Fatalf("第二个 pre_handle 应回传 pre_generate_id: %+v", preHandleBodies[1])
	}

	if len(asSlice(chatBody["messages"])) != 2 {
		t.Fatalf("附件 completion messages 应为 2 条: %+v", chatBody["messages"])
	}
	attMsg := asMap(asSlice(chatBody["messages"])[0])
	if strVal(attMsg["local_message_id"]) != strVal(preHandleBodies[0]["local_message_id"]) || strVal(attMsg["local_message_id"]) != strVal(preHandleBodies[1]["local_message_id"]) {
		t.Fatal("附件消息 local_message_id 必须与 pre_handle 一致")
	}
	blk := asMap(asSlice(attMsg["content_block"])[0])
	att := asMap(asSlice(asMap(asMap(blk["content"])["attachment_block"])["attachments"])[0])
	if intVal(blk["block_type"]) != 10052 || intVal(att["type"]) != 3 || intVal(asMap(att["file"])["file_type"]) != 0 || intVal(att["parse_state"]) != 1 {
		t.Fatalf("10052 附件块编号字段不符: %+v", att)
	}
	if strVal(asMap(chatBody["option"])["collect_id"]) == "" || strVal(asMap(chatBody["option"])["collect_id"]) != strVal(asMap(chatBody["ext"])["collection_id"]) {
		t.Fatal("collect_id 与 ext.collection_id 应同值且非空")
	}
}

func TestTOSNon2000BusinessCodeFailsEarly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON := func(v any) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(v)
		}
		switch {
		case r.URL.Path == doubaoPreparePath:
			writeJSON(map[string]any{"code": 0, "data": map[string]any{
				"service_id":        "ik7evvg4ik",
				"upload_auth_token": map[string]any{"access_key": "AK", "secret_key": "SK", "session_token": "ST"},
			}})
		case r.URL.Path == doubaoTopPath:
			writeJSON(map[string]any{"Result": map[string]any{"UploadAddress": map[string]any{
				"StoreInfos": []any{map[string]any{"StoreUri": "tos-cn-i-x/1.pdf", "Auth": "Auth"}},
				"SessionKey": "sk1", "UploadHosts": []string{"tos-d-x-lf.snssdk.com"},
			}}})
		case strings.HasPrefix(r.URL.Path, "/upload/v1/"):
			// 典型坑：HTTP 200 但业务码 4007（CRC 不匹配）
			writeJSON(map[string]any{"code": 4007, "message": "Mismatch CRC32"})
		}
	}))
	defer srv.Close()

	_, err := ChatDoubao(context.Background(), DoubaoOptions{
		Cookie: "sessionid=abc", Model: "doubao-fast", Prompt: "hi",
		Files:   []FileInput{{Name: "a.pdf", Data: []byte("data")}},
		BaseURL: srv.URL, tosBaseURLOverride: srv.URL, Timeout: 30 * time.Second,
	})
	if err == nil || !strings.Contains(err.Error(), "4007") || !strings.Contains(err.Error(), "TOS") {
		t.Fatalf("应明确报出 TOS 4007 错误，实际 err=%v", err)
	}
}
