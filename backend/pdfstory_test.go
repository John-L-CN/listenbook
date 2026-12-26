package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"time"

	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/listenbook/backend/models"
)

type pdfTestTransport struct{}

func (pdfTestTransport) RoundTrip(*http.Request) (*http.Response, error) {
	// 100 ms 单声道静音，走真实的音频转换和写盘路径。
	header, _ := base64.StdEncoding.DecodeString("UklGRqQMAABXQVZFZm10IBAAAAABAAEAgD4AAAB9AAACABAAZGF0YYAMAAA=")
	wav := base64.StdEncoding.EncodeToString(append(header, make([]byte, 3200)...))
	body := `{"choices":[{"message":{"audio":{"data":"` + wav + `"}}}]}`
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestPDFTaskAfterDisconnect(t *testing.T) {
	setupMCPTestEnv(t)
	withSettingsCache(t, map[string]string{keyMimoAPIKey: "test", keyLLMAPIKey: "test"})
	original := http.DefaultTransport
	http.DefaultTransport = pdfTestTransport{}
	defer func() { http.DefaultTransport = original }()
	for _, fail := range []bool{false, true} {
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		file, err := w.CreateFormFile("file", "book.pdf")
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(file, "%PDF-1.4 test")
		w.WriteField("options", `{"model":"mimo-tts","voice":"test voice"}`)
		w.Close()
		ctx, cancel := context.WithCancel(context.Background())
		req := httptest.NewRequest("POST", "/pdf-task", &body).WithContext(ctx)
		req.Header.Set("Content-Type", w.FormDataContentType())
		if err := req.ParseMultipartForm(1); err != nil {
			cancel()
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = req
		handlePDF(c, true, func(path, name string, _ llmRuntimeConfig, _ string) (gin.H, int, error) {
			select {
			case <-ctx.Done():
			case <-time.After(5 * time.Second):
				return nil, 500, errors.New("blocked upload")
			}
			if _, err := os.ReadFile(path); err != nil {
				return nil, 500, err
			}
			if fail {
				return nil, 502, errors.New("test failure")
			}
			return gin.H{"text": "测试讲读稿"}, 200, nil
		})
		var result struct {
			ID uint `json:"task_id"`
		}
		json.Unmarshal(rec.Body.Bytes(), &result)
		var task models.TTSTask
		found := result.ID != 0 && db.First(&task, result.ID).Error == nil && task.Text == ""
		req.MultipartForm.RemoveAll()
		cancel()
		deadline := time.Now().Add(10 * time.Second)
		for len(ttsTaskSem) > 0 && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		if !found || len(ttsTaskSem) > 0 || db.First(&task, result.ID).Error != nil {
			t.Fatalf("task unavailable: %s", rec.Body.String())
		}
		if fail {
			if task.Status != "failed" || !strings.Contains(task.Error, "test failure") {
				t.Fatal(task.Status, task.Error)
			}
			continue
		}
		if task.Status != "completed" || task.Text != "测试讲读稿" || task.Title != "book" || task.Voice != "test voice" {
			t.Fatal(task.Status, task.Error)
		}
		var chapter models.Chapter
		if err := db.First(&chapter, task.ChapterID).Error; err != nil {
			t.Fatal(err)
		}
		if info, err := os.Stat(filepath.Join(audioDataDir, filepath.Base(chapter.FilePath))); err != nil || info.Size() == 0 {
			t.Fatal("missing audio")
		}
	}
}

func TestNormalizePDFText(t *testing.T) {
	raw := "第一页  \r\n\r\n\r\n\r\n第二页\f第三页   \n\n"
	got := normalizePDFText(raw)
	if strings.Contains(got, "\f") {
		t.Errorf("分页符应被替换，实际 %q", got)
	}
	if strings.Contains(got, "  \n") || strings.Contains(got, " \n") {
		t.Errorf("行尾空白应被清理，实际 %q", got)
	}
	if strings.Contains(got, "\r") {
		t.Errorf("CRLF 应被归一为 LF")
	}
	if strings.Contains(got, "\n\n\n") {
		t.Errorf("连续空行应被压缩，实际 %q", got)
	}
	for _, want := range []string{"第一页", "第二页", "第三页"} {
		if !strings.Contains(got, want) {
			t.Errorf("内容 %q 不应丢失", want)
		}
	}
	if got := normalizePDFText(""); got != "" {
		t.Errorf("空输入应返回空串，实际 %q", got)
	}
}

func TestPageIndex(t *testing.T) {
	cases := map[string]int{
		"page-1.jpg":   1,
		"page-9.jpg":   9,
		"page-10.jpg":  10,
		"page-002.jpg": 2,
		"page.jpg":     0,
	}
	for in, want := range cases {
		if got := pageIndex(in); got != want {
			t.Errorf("pageIndex(%q) 期望 %d，实际 %d", in, want, got)
		}
	}

	files := []string{"page-10.jpg", "page-2.jpg", "page-1.jpg"}
	sortPageFiles(files)
	if files[0] != "page-1.jpg" || files[1] != "page-2.jpg" || files[2] != "page-10.jpg" {
		t.Errorf("页面应按页码自然序排列，实际 %v", files)
	}
}

func TestStripMarkdownFence(t *testing.T) {
	in := "```text\n从前有座山。\n```"
	if got := stripMarkdownFence(in); got != "从前有座山。" {
		t.Errorf("代码围栏应被去掉，实际 %q", got)
	}
	plain := "从前有座山。"
	if got := stripMarkdownFence(plain); got != plain {
		t.Errorf("普通文本不应被改动，实际 %q", got)
	}
}

func TestExtractMessageText(t *testing.T) {
	if got := extractMessageText("纯文本"); got != "纯文本" {
		t.Errorf("字符串形态应原样返回，实际 %q", got)
	}
	parts := []interface{}{
		map[string]interface{}{"type": "text", "text": "第一段。"},
		map[string]interface{}{"type": "text", "text": "第二段。"},
		map[string]interface{}{"type": "image_url"},
	}
	if got := extractMessageText(parts); got != "第一段。第二段。" {
		t.Errorf("数组形态应拼接 text 字段，实际 %q", got)
	}
	if got := extractMessageText(nil); got != "" {
		t.Errorf("nil 应返回空串，实际 %q", got)
	}
}

func TestIsMissingBinary(t *testing.T) {
	if !isMissingBinary(&exec.Error{Name: "pdftotext", Err: exec.ErrNotFound}) {
		t.Errorf("*exec.Error 应判定为缺少可执行文件")
	}
	if !isMissingBinary(errors.New("exec: \"pdftoppm\": executable file not found in $PATH")) {
		t.Errorf("按错误文案也应判定为缺少可执行文件")
	}
	if isMissingBinary(errors.New("exit status 1")) {
		t.Errorf("普通执行失败不应判定为缺少可执行文件")
	}
	if isMissingBinary(nil) {
		t.Errorf("nil 不应判定为缺少可执行文件")
	}
}
