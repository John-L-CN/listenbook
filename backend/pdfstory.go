package main

// PDF 绘本 → 讲读稿
//
// 目的：绘本 PDF 里大量信息在画面上、文字零散且常常没写清是谁在说话，
// 直接把 PDF 文字丢给 TTS 会念得很乱。这里先用 poppler 把文字和页面图片抽出来，
// 交给后台可配置的 OpenAI 兼容大模型（提示词/端点/模型/Key 都在设置页里），
// 由模型产出「XX 说：……」形态的完整讲读稿，供后台语音任务或单独的讲读稿接口使用。
//
// 依赖：容器内需有 poppler-utils（pdftotext / pdftoppm / pdfinfo）。缺失时返回可读的提示。

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/listenbook/backend/llmreverse"
)

const (
	maxPDFSize          = 60 << 20 // PDF ≤ 60MB
	maxPDFTextRunes     = 60000    // 送给模型的文字上限，超出截断（避免请求体失控）
	maxLLMResponseBytes = 4 << 20  // 模型响应上限
	maxLLMImages        = 40       // 单次最多附带的页面图片数
	maxLLMImageBytes    = 12 << 20 // 图片 base64 总预算
	pdfRenderDPI        = 110      // 页面渲染分辨率：A4 约 910×1287，足够看清画面又不至于超大
	llmHTTPTimeout      = 300 * time.Second
)

// pdfSystemPrompt 固定角色设定；具体讲读口径由后台提示词（keyLLMPrompt）决定
const pdfSystemPrompt = "你是一位给幼儿园孩子讲绘本的中文老师，擅长把零散的文字和画面讲成一个连贯、生动、适合学龄前儿童听的故事。" +
	"讲读稿要口语化、有画面感，所有对话都写清是谁在说，不要夹带解释性旁白（比如「图片显示」「本页写着」），不要用 markdown。"

func pdfStoryHandler(c *gin.Context) { handlePDF(c, false, readPDFStory) }
func pdfTaskHandler(c *gin.Context)  { handlePDF(c, true, readPDFStory) }

type pdfReader func(string, string, llmRuntimeConfig, string) (gin.H, int, error)

func handlePDF(c *gin.Context, background bool, readStory pdfReader) {
	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择要上传的 PDF 文件"})
		return
	}
	if err := validateUpload(file, map[string]bool{".pdf": true}, maxPDFSize); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "PDF 校验失败: " + err.Error()})
		return
	}

	cfg := resolvedLLMRuntimeConfig()
	switch cfg.Provider {
	case llmreverse.ProviderDoubaoWeb:
		if cfg.APIKey == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "豆包 Cookie 未配置：请到后台「设置」粘贴豆包 Cookie，或先在 TTS 页扫码登录豆包"})
			return
		}
	default:
		if cfg.Endpoint == "" || cfg.Model == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "讲读大模型未配置：请到后台「设置」填写端点与模型"})
			return
		}
		if cfg.APIKey == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "讲读大模型 API Key 未配置：请在后台「设置」或 MiMo 面板填写"})
			return
		}
	}

	prompt := resolvedPDFPrompt()
	if override := strings.TrimSpace(c.PostForm("prompt")); override != "" {
		prompt = truncateRunes(override, maxPromptRune)
	}

	tmpDir, err := os.MkdirTemp("", "pdf-story-*")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建临时目录失败: " + err.Error()})
		return
	}

	pdfPath := filepath.Join(tmpDir, "input.pdf")
	if err := saveMultipartFile(file, pdfPath); err != nil {
		os.RemoveAll(tmpDir)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存上传文件失败: " + err.Error()})
		return
	}

	title := strings.TrimSuffix(filepath.Base(file.Filename), filepath.Ext(file.Filename))
	title = truncateRunes(strings.TrimSpace(title), 60)
	if title == "" {
		title = "绘本讲读"
	}

	filename := filepath.Base(file.Filename)
	if background {
		var req speechRequest
		if err := json.Unmarshal([]byte(c.PostForm("options")), &req); err != nil {
			os.RemoveAll(tmpDir)
			c.JSON(http.StatusBadRequest, gin.H{"error": "语音参数无效"})
			return
		}
		req.Text = ""
		if strings.TrimSpace(req.Title) == "" {
			req.Title = title
		}
		// 捕获独立的文件路径和配置，不持有请求或 multipart 临时文件。
		createSpeechTask(c, req, &pdfJob{dir: tmpDir, generate: func() (string, error) {
			result, _, err := readStory(pdfPath, filename, cfg, prompt)
			if err != nil {
				return "", err
			}
			text, _ := result["text"].(string)
			return text, nil
		}})
		return
	}
	defer os.RemoveAll(tmpDir)
	result, status, err := readStory(pdfPath, filename, cfg, prompt)
	if err != nil {
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	result["title"] = title
	c.JSON(status, result)
}

func readPDFStory(pdfPath, filename string, cfg llmRuntimeConfig, prompt string) (gin.H, int, error) {
	tmpDir := filepath.Dir(pdfPath)
	var err error
	pdfPages := pdfPageCount(pdfPath)

	// 豆包网页逆向渠道直接把 PDF 作为附件上传，由服务端解析文字与图画（含零文字层绘本），跳过本地抽字与渲染
	doubaoAttach := cfg.Provider == llmreverse.ProviderDoubaoWeb
	var pdfAttachment *llmreverse.FileInput
	var text string
	textRunes := 0
	truncated := false

	if doubaoAttach {
		pdfData, readErr := os.ReadFile(pdfPath)
		if readErr != nil {
			return nil, http.StatusInternalServerError, fmt.Errorf("读取 PDF 文件失败: %w", readErr)
		}
		pdfAttachment = &llmreverse.FileInput{Name: filename, Data: pdfData}
	} else {
		extracted, extractErr := extractPDFText(pdfPath)
		if extractErr != nil {
			if isMissingBinary(extractErr) {
				return nil, http.StatusInternalServerError, fmt.Errorf("服务端缺少 PDF 解析工具（poppler-utils），请确认镜像已安装 poppler-utils 后重启后端")
			}
			log.Printf("[pdf-story] pdftotext 失败: %v", extractErr)
		}
		text = normalizePDFText(extracted)
		textRunes = len([]rune(text))
		if textRunes > maxPDFTextRunes {
			text = string([]rune(text)[:maxPDFTextRunes])
			truncated = true
		}
	}

	// 网页逆向通道只发送文本 prompt，不发送页面图片
	vision := settingBool(keyLLMVision) && cfg.Provider == llmreverse.ProviderOpenAI
	maxPages := settingInt(keyLLMMaxPages, defaultLLMMaxPages)
	if maxPages > maxLLMImages {
		maxPages = maxLLMImages
	}

	var images []string
	if vision {
		images, err = renderPDFPages(pdfPath, tmpDir, maxPages)
		if err != nil {
			if isMissingBinary(err) {
				return nil, http.StatusInternalServerError, fmt.Errorf("服务端缺少 PDF 渲染工具（poppler-utils），请确认镜像已安装 poppler-utils 后重启后端")
			}
			log.Printf("[pdf-story] 页面渲染失败: %v", err)
		}
	}

	if text == "" && len(images) == 0 && pdfAttachment == nil {
		return nil, http.StatusBadRequest, fmt.Errorf("这个 PDF 没有可提取的文字，也没能渲染页面图片，无法生成讲读稿（可能是空文件或加密 PDF）")
	}

	story, llmErr := callLLMChat(cfg, prompt, text, images, pdfAttachment)
	if llmErr != nil {
		log.Printf("[pdf-story] 大模型调用失败: %v", llmErr)
		return nil, http.StatusBadGateway, fmt.Errorf("大模型调用失败: %w", llmErr)
	}

	return gin.H{
		"text": story,

		"pdf_pages":    pdfPages,
		"source_chars": textRunes,
		"truncated":    truncated,
		"images_used":  len(images),
		"vision":       vision,
		"model":        cfg.Model,
		"endpoint":     cfg.Endpoint,
		"key_source":   cfg.KeySource,
		"llm_provider": cfg.Provider,
		"pdf_attached": pdfAttachment != nil,
	}, http.StatusOK, nil
}

// saveMultipartFile 手动落盘（c.SaveUploadedFile 也可，但这里统一走 io.Copy 便于控制权限）
func saveMultipartFile(fh *multipart.FileHeader, dst string) error {
	src, err := fh.Open()
	if err != nil {
		return err
	}
	defer src.Close()

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, src)
	return err
}

// runBinary 执行外部命令并返回 stdout（stderr 一并收集，便于报错定位）
func runBinary(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("%s 执行失败: %w（%s）", name, err, truncateRunes(msg, 400))
		}
		return nil, fmt.Errorf("%s 执行失败: %w", name, err)
	}
	return stdout.Bytes(), nil
}

func isMissingBinary(err error) bool {
	if err == nil {
		return false
	}
	if _, ok := err.(*exec.Error); ok {
		return true
	}
	return strings.Contains(err.Error(), "executable file not found")
}

// extractPDFText 用 pdftotext 抽取文字层（-layout 尽量保留版面顺序，对话行不容易串行）
func extractPDFText(pdfPath string) (string, error) {
	out, err := runBinary("pdftotext", "-q", "-layout", "-enc", "UTF-8", pdfPath, "-")
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// normalizePDFText 清理分页符、连续空行与行尾空白
func normalizePDFText(raw string) string {
	if raw == "" {
		return ""
	}
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\f", "\n\n")

	var b strings.Builder
	blank := 0
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, " \t")
		if strings.TrimSpace(line) == "" {
			blank++
			// 保留一个空行做段落间距，更多连续空行直接吃掉
			if blank > 1 {
				continue
			}
			b.WriteString("\n")
			continue
		}
		blank = 0
		b.WriteString(line)
		b.WriteString("\n")
	}
	return strings.TrimSpace(b.String())
}

// pdfPageCount 读 pdfinfo 的 Pages；取不到时返回 0（只影响展示，不阻塞流程）
func pdfPageCount(pdfPath string) int {
	out, err := runBinary("pdfinfo", pdfPath)
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "Pages:") {
			n, _ := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "Pages:")))
			return n
		}
	}
	return 0
}

// renderPDFPages 把前 maxPages 页渲染成 JPEG 并 base64 编码（绘本的故事有一半在画面里）
func renderPDFPages(pdfPath, tmpDir string, maxPages int) ([]string, error) {
	if maxPages < 1 {
		return nil, nil
	}
	prefix := filepath.Join(tmpDir, "page")
	if _, err := runBinary("pdftoppm",
		"-q", "-jpeg", "-r", strconv.Itoa(pdfRenderDPI),
		"-f", "1", "-l", strconv.Itoa(maxPages),
		pdfPath, prefix,
	); err != nil {
		return nil, err
	}

	files, err := filepath.Glob(prefix + "*.jpg")
	if err != nil {
		return nil, err
	}
	// pdftoppm 的文件名是 page-1.jpg / page-01.jpg，按页码自然序排列
	sortPageFiles(files)

	var images []string
	total := 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			log.Printf("[pdf-story] 读取页面图片失败 %s: %v", f, err)
			continue
		}
		if total+len(data)*4/3 > maxLLMImageBytes {
			log.Printf("[pdf-story] 图片预算已满，跳过后续 %d 页", len(files)-len(images))
			break
		}
		total += len(data) * 4 / 3
		images = append(images, base64.StdEncoding.EncodeToString(data))
	}
	return images, nil
}

// sortPageFiles 按文件名里的数字排序（page-10.jpg 要排在 page-9.jpg 之后）
func sortPageFiles(files []string) {
	for i := 1; i < len(files); i++ {
		for j := i; j > 0 && pageIndex(files[j]) < pageIndex(files[j-1]); j-- {
			files[j], files[j-1] = files[j-1], files[j]
		}
	}
}

func pageIndex(path string) int {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	for i := len(base) - 1; i >= 0; i-- {
		if base[i] < '0' || base[i] > '9' {
			n, _ := strconv.Atoi(base[i+1:])
			return n
		}
	}
	n, _ := strconv.Atoi(base)
	return n
}

// callLLMChat 按所选渠道生成讲读稿：OpenAI 兼容端点（支持图片）或豆包网页逆向（支持 PDF 附件）
func callLLMChat(cfg llmRuntimeConfig, prompt, text string, images []string, attachment *llmreverse.FileInput) (string, error) {
	if cfg.Provider == llmreverse.ProviderDoubaoWeb {
		return callDoubaoWebLLM(cfg, prompt, text, attachment)
	}

	endpoint, model, apiKey := cfg.Endpoint, cfg.Model, cfg.APIKey
	userContent := make([]map[string]interface{}, 0, len(images)+2)
	userContent = append(userContent, map[string]interface{}{"type": "text", "text": prompt})
	if text != "" {
		userContent = append(userContent, map[string]interface{}{
			"type": "text",
			"text": "下面是绘本 PDF 里提取到的文字（顺序与页面一致，可能缺少说话人标注）：\n" + text,
		})
	}
	for _, img := range images {
		userContent = append(userContent, map[string]interface{}{
			"type":      "image_url",
			"image_url": map[string]string{"url": "data:image/jpeg;base64," + img},
		})
	}

	payload := map[string]interface{}{
		"model": model,
		"messages": []map[string]interface{}{
			{"role": "system", "content": pdfSystemPrompt},
			{"role": "user", "content": userContent},
		},
		"temperature": 0.6,
		"max_tokens":  8192,
		"stream":      false,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("序列化请求失败: %w", err)
	}

	url := endpoint
	if !strings.HasSuffix(url, "/chat/completions") {
		url = strings.TrimRight(url, "/") + "/chat/completions"
	}

	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("构造请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	// 部分网关只认 api-key 头（MiMo 为例），两种都给，兼容性最好
	req.Header.Set("api-key", apiKey)

	client := &http.Client{Timeout: llmHTTPTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("请求 %s 失败: %w", url, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxLLMResponseBytes))
	if err != nil {
		return "", fmt.Errorf("读取响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncateRunes(strings.TrimSpace(string(respBody)), 600))
	}

	var result map[string]interface{}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("解析响应失败: %w", err)
	}
	if apiErr, ok := result["error"].(map[string]interface{}); ok {
		msg, _ := apiErr["message"].(string)
		return "", fmt.Errorf("%s", msg)
	}

	choices, ok := result["choices"].([]interface{})
	if !ok || len(choices) == 0 {
		return "", fmt.Errorf("模型没有返回 choices")
	}
	choice, _ := choices[0].(map[string]interface{})
	message, _ := choice["message"].(map[string]interface{})
	if message == nil {
		return "", fmt.Errorf("模型返回格式异常")
	}

	content := strings.TrimSpace(extractMessageText(message["content"]))
	if content == "" {
		return "", fmt.Errorf("模型返回内容为空")
	}
	return stripMarkdownFence(content), nil
}

// buildReversePrompt 按逆向网页通道约定把系统角色与绘本文字扁平化成单段 prompt
func buildReversePrompt(prompt, text string) string {
	var user strings.Builder
	user.WriteString(prompt)
	if text != "" {
		user.WriteString("\n\n下面是绘本 PDF 里提取到的文字（顺序与页面一致，可能缺少说话人标注）：\n")
		user.WriteString(text)
	}
	return "【系统设定】\n" + pdfSystemPrompt + "\n\n用户：" + user.String() + "\n\n请根据以上全部对话继续回复。"
}

func buildDoubaoAttachmentPrompt(prompt string) string {
	return "【系统设定】\n" + pdfSystemPrompt +
		"\n\n用户：请直接阅读随本条消息上传的 PDF 附件（结合每一页的图画画面与文字内容），按照以下要求生成完整讲读稿。\n\n具体要求：\n" +
		prompt + "\n\n只输出完整讲读稿正文，不要输出解释说明或 Markdown 代码块。\n\n请根据以上要求与附件 PDF 回复。"
}

func callDoubaoWebLLM(cfg llmRuntimeConfig, prompt, text string, attachment *llmreverse.FileInput) (string, error) {
	flat := buildReversePrompt(prompt, text)
	var files []llmreverse.FileInput
	if attachment != nil && len(attachment.Data) > 0 {
		flat = buildDoubaoAttachmentPrompt(prompt)
		name := attachment.Name
		if strings.ToLower(filepath.Ext(name)) != ".pdf" {
			name = "story.pdf"
		}
		files = []llmreverse.FileInput{{Name: name, Data: attachment.Data}}
	}
	reply, err := llmreverse.ChatDoubao(context.Background(), llmreverse.DoubaoOptions{
		Cookie: cfg.APIKey, Model: cfg.Model, Prompt: flat, Timeout: llmHTTPTimeout, Files: files,
	})
	if err != nil {
		return "", err
	}
	content := stripMarkdownFence(strings.TrimSpace(reply))
	if content == "" {
		return "", fmt.Errorf("模型返回内容为空")
	}
	return content, nil
}

// extractMessageText 兼容 content 为字符串或 [{type:text,text:...}] 两种返回形态
func extractMessageText(v interface{}) string {
	switch val := v.(type) {
	case string:
		return val
	case []interface{}:
		var b strings.Builder
		for _, part := range val {
			m, ok := part.(map[string]interface{})
			if !ok {
				continue
			}
			if t, ok := m["text"].(string); ok {
				b.WriteString(t)
			}
		}
		return b.String()
	}
	return ""
}

// stripMarkdownFence 去掉模型偶尔自带的 ``` 代码围栏
func stripMarkdownFence(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	lines := strings.Split(s, "\n")
	if len(lines) < 2 {
		return s
	}
	lines = lines[1:]
	if strings.HasPrefix(strings.TrimSpace(lines[len(lines)-1]), "```") {
		lines = lines[:len(lines)-1]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}
