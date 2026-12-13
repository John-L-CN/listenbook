package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/listenbook/backend/models"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	_ "modernc.org/sqlite"
)

type mcpTestEnv struct {
	chSnowID    uint
	chColdID    uint
	chPrincess  uint
	chHouseID   uint
	chDeletedID uint
	albumPeppa  uint
	albumHouse  uint
	audioBytes  []byte
}

func setupMCPTestEnv(t *testing.T) mcpTestEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)

	origDB := db
	origAudioDir := audioDataDir
	origDataDir := dataDir
	origAdminPW := AdminPassword

	settingsMu.Lock()
	origCache := make(map[string]string, len(settingsCache))
	for k, v := range settingsCache {
		origCache[k] = v
	}
	settingsCache = settingsDefaults()
	settingsMu.Unlock()

	tmpDir := t.TempDir()
	testAudioDir := filepath.Join(tmpDir, "audio")
	if err := os.MkdirAll(testAudioDir, 0755); err != nil {
		t.Fatalf("创建临时音频目录失败: %v", err)
	}

	sqlDB, err := sql.Open("sqlite", filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	testDB, err := gorm.Open(sqlite.Dialector{Conn: sqlDB}, &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("连接测试 GORM 失败: %v", err)
	}
	if err := testDB.AutoMigrate(&models.Album{}, &models.Chapter{}, &models.PlayProgress{}, &models.TTSTask{}, &models.Setting{}); err != nil {
		t.Fatalf("迁移测试表失败: %v", err)
	}

	db = testDB
	dataDir = tmpDir
	audioDataDir = testAudioDir
	AdminPassword = "admin-unit-test-password"

	t.Setenv("MCP_TOKEN", "")
	t.Setenv("PUBLIC_BASE_URL", "")
	t.Setenv("XIAOZHI_MCP_ENDPOINT", "")

	t.Cleanup(func() {
		xiaozhiBridge.Stop()
		_ = sqlDB.Close()
		db = origDB
		audioDataDir = origAudioDir
		dataDir = origDataDir
		AdminPassword = origAdminPW
		settingsMu.Lock()
		settingsCache = origCache
		settingsMu.Unlock()
	})

	loadSettings()

	snowAudio := []byte("0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz")
	mustWrite := func(name string, data []byte) {
		if err := os.WriteFile(filepath.Join(testAudioDir, name), data, 0644); err != nil {
			t.Fatalf("写入测试音频 %s 失败: %v", name, err)
		}
	}
	mustWrite("peppa-snow.mp3", snowAudio)
	mustWrite("peppa-cold.mp3", []byte("AABBCCDDEEFFGGHH"))
	mustWrite("peppa-princess.mp3", []byte("PRINCESS-AUDIO"))
	mustWrite("house-100.mp3", []byte("HOUSE-100-AUDIO"))
	mustWrite("deleted.mp3", []byte("SHOULD-NOT-BE-READ"))
	mustWrite("unlisted.mp3", []byte("UNLISTED-AUDIO"))

	now := time.Now().Unix()
	albumPeppa := models.Album{Title: "小猪佩奇故事", Description: "佩奇与乔治的快乐日常", CreatedAt: now, UpdatedAt: now}
	albumHouse := models.Album{Title: "100层的房子", Description: "地下与海底探险", CreatedAt: now - 10, UpdatedAt: now - 10}
	albumDeleted := models.Album{Title: "已删除绘本", Description: "不可见专辑", CreatedAt: now - 20, UpdatedAt: now - 20}
	if err := db.Create(&albumPeppa).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&albumHouse).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&albumDeleted).Error; err != nil {
		t.Fatal(err)
	}

	chSnow := models.Chapter{AlbumID: albumPeppa.ID, Title: "下雪了", FilePath: "/static/audio/peppa-snow.mp3", Duration: 120, SortOrder: 0, CreatedAt: now, UpdatedAt: now}
	chCold := models.Chapter{AlbumID: albumPeppa.ID, Title: "乔治感冒了", FilePath: "/static/audio/peppa-cold.mp3", Duration: 150, SortOrder: 1, CreatedAt: now, UpdatedAt: now}
	chPrincess := models.Chapter{AlbumID: albumPeppa.ID, Title: "佩奇公主", FilePath: "/static/audio/peppa-princess.mp3", Duration: 180, SortOrder: 2, CreatedAt: now, UpdatedAt: now}
	chHouse := models.Chapter{AlbumID: albumHouse.ID, Title: "地下100层的房子", FilePath: "/static/audio/house-100.mp3", Duration: 240, SortOrder: 0, CreatedAt: now, UpdatedAt: now}
	chDeleted := models.Chapter{AlbumID: albumDeleted.ID, Title: "已删除章节", FilePath: "/static/audio/deleted.mp3", Duration: 90, SortOrder: 0, CreatedAt: now, UpdatedAt: now}

	for _, ch := range []*models.Chapter{&chSnow, &chCold, &chPrincess, &chHouse, &chDeleted} {
		if err := db.Create(ch).Error; err != nil {
			t.Fatal(err)
		}
	}

	// 为第 2 集写一条播放进度，验证 resume=true 能定位到上次收听的集数
	if err := db.Create(&models.PlayProgress{ChapterID: chCold.ID, Progress: 66, CreatedAt: now, UpdatedAt: now}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&albumDeleted).Error; err != nil {
		t.Fatal(err)
	}

	return mcpTestEnv{
		chSnowID:    chSnow.ID,
		chColdID:    chCold.ID,
		chPrincess:  chPrincess.ID,
		chHouseID:   chHouse.ID,
		chDeletedID: chDeleted.ID,
		albumPeppa:  albumPeppa.ID,
		albumHouse:  albumHouse.ID,
		audioBytes:  snowAudio,
	}
}

func buildMCPTestRouter() *gin.Engine {
	r := gin.New()
	r.POST("/mcp", mcpAuthMiddleware, mcpHTTPPostHandler)
	r.GET("/mcp", mcpAuthMiddleware, mcpHTTPGetHandler)
	r.DELETE("/mcp", mcpAuthMiddleware, mcpHTTPDeleteHandler)

	api := r.Group("/api")
	open := api.Group("/open", mcpAuthMiddleware)
	{
		open.GET("/books", openListBooksHandler)
		open.GET("/books/:id", openGetBookHandler)
		open.GET("/search", openSearchHandler)
		open.GET("/play", openPlayHandler)
		open.GET("/chapters/:id", openGetChapterHandler)
		open.GET("/chapters/:id/stream", openStreamChapterHandler)
		open.HEAD("/chapters/:id/stream", openStreamChapterHandler)
		open.POST("/chapters/:id/progress", openSaveProgressHandler)
	}
	return r
}

func TestMaskURLSecret(t *testing.T) {
	if got := maskURLSecret(""); got != "" {
		t.Fatalf("空串应返回空串，实际 %q", got)
	}
	raw := "wss://api.xiaozhi.me/mcp/?token=sample-jwt-token-secret-9876&mode=prod"
	masked := maskURLSecret(raw)
	if !strings.HasPrefix(masked, "wss://api.xiaozhi.me/mcp/?token=") {
		t.Fatalf("应保留协议与路径前缀，实际 %q", masked)
	}
	if strings.Contains(masked, "sample-jwt-token-secret-9876") {
		t.Fatalf("不应泄露原始 token 明文，实际 %q", masked)
	}
	if !strings.Contains(masked, "******") {
		t.Fatalf("应包含掩码星号，实际 %q", masked)
	}
	if got := maskURLSecret("not a valid :// url"); !strings.Contains(got, "*") {
		t.Fatalf("非法 URL 应回落到掩码打码，实际 %q", got)
	}
}

func TestMCPSmartSearchAndPlay(t *testing.T) {
	env := setupMCPTestEnv(t)
	baseURL := "http://book.local:8080"

	for _, q := range []string{"小猪佩奇下雪了", "小猪佩奇 下雪了", "《下雪了》"} {
		res, err := mcpResolvePlay(baseURL, PlayQuery{Query: q})
		if err != nil {
			t.Fatalf("查询 %q 应命中，实际错误: %v", q, err)
		}
		if res.Chapter.ID != env.chSnowID {
			t.Fatalf("查询 %q 期望命中《下雪了》(id=%d)，实际命中 %q(id=%d)", q, env.chSnowID, res.Chapter.Title, res.Chapter.ID)
		}
		if res.Chapter.AudioURL != "http://book.local:8080/static/audio/peppa-snow.mp3" {
			t.Fatalf("AudioURL 不符: %q", res.Chapter.AudioURL)
		}
		if res.NextChapter == nil || res.NextChapter.ID != env.chColdID {
			t.Fatalf("下一集应指向乔治感冒了: %#v", res.NextChapter)
		}
	}

	// 按专辑名 + 集数
	resIdx, err := mcpResolvePlay(baseURL, PlayQuery{Query: "小猪佩奇故事", Index: 2})
	if err != nil || resIdx.Chapter.ID != env.chColdID {
		t.Fatalf("按集数播放失败: res=%+v err=%v", resIdx, err)
	}

	// 按专辑名 + 续播
	resResume, err := mcpResolvePlay(baseURL, PlayQuery{Query: "小猪佩奇故事", Resume: true})
	if err != nil || resResume.Chapter.ID != env.chColdID || resResume.Chapter.Progress != 66 {
		t.Fatalf("按续播播放失败: res=%+v err=%v", resResume, err)
	}

	// 随机播放
	resRand, err := mcpResolvePlay(baseURL, PlayQuery{Random: true})
	if err != nil || resRand.Chapter.ID == 0 || resRand.Chapter.ID == env.chDeletedID {
		t.Fatalf("随机播放不应命中空结果或已删除章节: res=%+v err=%v", resRand, err)
	}

	// 无匹配与软删除不可见
	for _, missing := range []string{"不存在的绘本", "已删除绘本", "已删除章节"} {
		if res, err := mcpResolvePlay(baseURL, PlayQuery{Query: missing}); err == nil {
			t.Fatalf("查询 %q 不应命中，却返回 %+v", missing, res)
		}
	}
}

func callRPCForTest(t *testing.T, payload any, baseURL string) (jsonRPCResponse, bool) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	respBytes, isNotif := handleMCPMessage(context.Background(), raw, baseURL)
	if isNotif {
		return jsonRPCResponse{}, true
	}
	var out jsonRPCResponse
	if err := json.Unmarshal(respBytes, &out); err != nil {
		t.Fatalf("反序列化 JSON-RPC 响应失败: %v, raw=%s", err, string(respBytes))
	}
	return out, false
}

func TestMCPJSONRPCProtocolAndResourcesRead(t *testing.T) {
	env := setupMCPTestEnv(t)
	baseURL := "http://192.168.1.15:8080"

	// 1. initialize 版本协商（已知版本与未知版本回落）
	initResp, _ := callRPCForTest(t, map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params":  map[string]any{"protocolVersion": "2025-06-18"},
	}, baseURL)
	if initResp.Error != nil {
		t.Fatalf("initialize 返回错误: %+v", initResp.Error)
	}
	initRes := initResp.Result.(map[string]any)
	if initRes["protocolVersion"] != "2025-06-18" {
		t.Fatalf("版本协商不符: %v", initRes["protocolVersion"])
	}

	fallbackResp, _ := callRPCForTest(t, map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "initialize",
		"params":  map[string]any{"protocolVersion": "1999-01-01"},
	}, baseURL)
	if fallbackResp.Result.(map[string]any)["protocolVersion"] != mcpDefaultProtocolVersion {
		t.Fatalf("未知版本应回落默认版本 %s", mcpDefaultProtocolVersion)
	}

	// 2. notifications/initialized 不回包
	_, isNotif := callRPCForTest(t, map[string]any{
		"jsonrpc": "2.0",
		"method":  "notifications/initialized",
	}, baseURL)
	if !isNotif {
		t.Fatalf("notifications/initialized 应判定为 notification")
	}

	// 3. ping & tools/list
	pingResp, _ := callRPCForTest(t, map[string]any{"jsonrpc": "2.0", "id": 3, "method": "ping"}, baseURL)
	if pingResp.Error != nil {
		t.Fatalf("ping 失败: %+v", pingResp.Error)
	}
	listResp, _ := callRPCForTest(t, map[string]any{"jsonrpc": "2.0", "id": 4, "method": "tools/list"}, baseURL)
	tools := listResp.Result.(map[string]any)["tools"].([]any)
	if len(tools) != 6 {
		t.Fatalf("期望 6 个工具，实际 %d", len(tools))
	}

	// 4. tools/call: list_books / search_books / get_book_chapters / play_book / next_chapter / update_play_progress
	lbResp, _ := callRPCForTest(t, map[string]any{
		"jsonrpc": "2.0", "id": 5, "method": "tools/call",
		"params": map[string]any{"name": "list_books", "arguments": map[string]any{"limit": 10}},
	}, baseURL)
	lbText := lbResp.Result.(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(lbText, "小猪佩奇故事") || strings.Contains(lbText, "已删除绘本") {
		t.Fatalf("list_books 输出不符合预期: %s", lbText)
	}

	sbResp, _ := callRPCForTest(t, map[string]any{
		"jsonrpc": "2.0", "id": 6, "method": "tools/call",
		"params": map[string]any{"name": "search_books", "arguments": map[string]any{"query": "100层的房子"}},
	}, baseURL)
	sbText := sbResp.Result.(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(sbText, "地下100层的房子") {
		t.Fatalf("search_books 未命中目标章节: %s", sbText)
	}

	gcResp, _ := callRPCForTest(t, map[string]any{
		"jsonrpc": "2.0", "id": 7, "method": "tools/call",
		"params": map[string]any{"name": "get_book_chapters", "arguments": map[string]any{"album_id": env.albumPeppa}},
	}, baseURL)
	gcText := gcResp.Result.(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(gcText, "佩奇公主") {
		t.Fatalf("get_book_chapters 缺少章节: %s", gcText)
	}

	playResp, _ := callRPCForTest(t, map[string]any{
		"jsonrpc": "2.0", "id": 8, "method": "tools/call",
		"params": map[string]any{"name": "play_book", "arguments": map[string]any{"query": "小猪佩奇下雪了"}},
	}, baseURL)
	playContent := playResp.Result.(map[string]any)["content"].([]any)
	if len(playContent) != 2 {
		t.Fatalf("play_book 应返回 resource_link + text 共 2 项，实际 %d", len(playContent))
	}
	resLink := playContent[0].(map[string]any)
	if resLink["type"] != "resource_link" || resLink["uri"] != "resource://read_from_http" || resLink["mimeType"] != "audio/mpeg" {
		t.Fatalf("resource_link 结构异常: %+v", resLink)
	}
	audioURL := resLink["description"].(string)
	if audioURL != "http://192.168.1.15:8080/static/audio/peppa-snow.mp3" {
		t.Fatalf("resource_link description 异常: %q", audioURL)
	}

	// 空 baseURL 时回落 listenbook://chapter/<id>
	playNoBase, _ := callRPCForTest(t, map[string]any{
		"jsonrpc": "2.0", "id": 81, "method": "tools/call",
		"params": map[string]any{"name": "play_book", "arguments": map[string]any{"chapter_id": env.chSnowID}},
	}, "")
	linkNoBase := playNoBase.Result.(map[string]any)["content"].([]any)[0].(map[string]any)
	if linkNoBase["description"] != fmt.Sprintf("listenbook://chapter/%d", env.chSnowID) {
		t.Fatalf("空 baseURL 时应回落 listenbook://chapter/<id>，实际 %v", linkNoBase["description"])
	}

	// next_chapter 正反切换与边界
	nextResp, _ := callRPCForTest(t, map[string]any{
		"jsonrpc": "2.0", "id": 9, "method": "tools/call",
		"params": map[string]any{"name": "next_chapter", "arguments": map[string]any{"chapter_id": env.chSnowID, "direction": "next"}},
	}, baseURL)
	nextText := nextResp.Result.(map[string]any)["content"].([]any)[1].(map[string]any)["text"].(string)
	if !strings.Contains(nextText, "乔治感冒了") {
		t.Fatalf("next_chapter 应切换到第 2 集，实际: %s", nextText)
	}

	prevBoundaryResp, _ := callRPCForTest(t, map[string]any{
		"jsonrpc": "2.0", "id": 10, "method": "tools/call",
		"params": map[string]any{"name": "next_chapter", "arguments": map[string]any{"chapter_id": env.chSnowID, "direction": "prev"}},
	}, baseURL)
	if !strings.Contains(prevBoundaryResp.Result.(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string), "第一集") {
		t.Fatalf("首集切上一集应提示边界信息")
	}

	// update_play_progress
	progResp, _ := callRPCForTest(t, map[string]any{
		"jsonrpc": "2.0", "id": 11, "method": "tools/call",
		"params": map[string]any{"name": "update_play_progress", "arguments": map[string]any{"chapter_id": env.chPrincess, "progress": 88}},
	}, baseURL)
	if progResp.Error != nil || chapterProgressValue(env.chPrincess) != 88 {
		t.Fatalf("update_play_progress 未落库: err=%+v val=%d", progResp.Error, chapterProgressValue(env.chPrincess))
	}

	// 未知工具返回 -32602
	unknownToolResp, _ := callRPCForTest(t, map[string]any{
		"jsonrpc": "2.0", "id": 12, "method": "tools/call",
		"params": map[string]any{"name": "nonexistent_tool"},
	}, baseURL)
	if unknownToolResp.Error == nil || unknownToolResp.Error.Code != mcpErrInvalidParams {
		t.Fatalf("未知工具应返回 -32602 错误: %+v", unknownToolResp)
	}

	// 5. resources/list & resources/templates/list
	rlResp, _ := callRPCForTest(t, map[string]any{"jsonrpc": "2.0", "id": 13, "method": "resources/list"}, baseURL)
	if len(rlResp.Result.(map[string]any)["resources"].([]any)) == 0 {
		t.Fatalf("resources/list 不应为空")
	}
	rtResp, _ := callRPCForTest(t, map[string]any{"jsonrpc": "2.0", "id": 14, "method": "resources/templates/list"}, baseURL)
	if len(rtResp.Result.(map[string]any)["resourceTemplates"].([]any)) == 0 {
		t.Fatalf("resources/templates/list 不应为空")
	}

	// 6. resources/read 分块读取与 [DONE]
	readSlice := func(uri, urlArg string, start, end int) []byte {
		t.Helper()
		resp, _ := callRPCForTest(t, map[string]any{
			"jsonrpc": "2.0", "id": 15, "method": "resources/read",
			"params": map[string]any{
				"uri": uri,
				"arguments": map[string]any{
					"url": urlArg, "start": start, "end": end,
				},
			},
		}, baseURL)
		if resp.Error != nil {
			t.Fatalf("resources/read(%s, %d..%d) 失败: %+v", urlArg, start, end, resp.Error)
		}
		blob := resp.Result.(map[string]any)["contents"].([]any)[0].(map[string]any)["blob"].(string)
		decoded, err := base64.StdEncoding.DecodeString(blob)
		if err != nil {
			t.Fatalf("base64 解码失败: %v", err)
		}
		return decoded
	}

	if got := string(readSlice("resource://read_from_http", audioURL, 0, 10)); got != "0123456789" {
		t.Fatalf("第 1 片内容不符: %q", got)
	}
	if got := string(readSlice("resource://read_from_http", audioURL, 10, 20)); got != "ABCDEFGHIJ" {
		t.Fatalf("第 2 片内容不符: %q", got)
	}
	if got := string(readSlice("resource://read_from_http", audioURL, len(env.audioBytes), len(env.audioBytes)+100)); got != "[DONE]" {
		t.Fatalf("越过文件末尾应返回 [DONE]，实际 %q", got)
	}
	if got := string(readSlice(fmt.Sprintf("listenbook://chapter/%d", env.chHouseID), "", 0, 100)); got != "HOUSE-100-AUDIO" {
		t.Fatalf("listenbook://chapter/<id> 读取失败: %q", got)
	}

	// 7. 安全测试：外链 / 路径穿越 / 未入库文件 / 已软删除章节一律拒绝
	badRefs := []struct {
		uri    string
		urlArg string
	}{
		{"resource://read_from_http", "https://example.com/evil.mp3"},
		{"resource://read_from_http", "../../etc/passwd"},
		{"resource://read_from_http", "/static/audio/../../etc/passwd"},
		{"resource://read_from_http", "/static/audio/unlisted.mp3"},
		{"resource://read_from_http", "/static/audio/deleted.mp3"},
		{fmt.Sprintf("listenbook://chapter/%d", env.chDeletedID), ""},
	}
	for _, tc := range badRefs {
		resp, _ := callRPCForTest(t, map[string]any{
			"jsonrpc": "2.0", "id": 99, "method": "resources/read",
			"params": map[string]any{
				"uri":       tc.uri,
				"arguments": map[string]any{"url": tc.urlArg, "start": 0, "end": 64},
			},
		}, baseURL)
		if resp.Error == nil {
			t.Fatalf("非法或未授权音频路径应被拒绝: %+v", tc)
		}
	}
}

func TestMCPTokenAuthAndHTTP(t *testing.T) {
	setupMCPTestEnv(t)
	r := buildMCPTestRouter()

	// 未配置 Token 时放行
	req := httptest.NewRequest(http.MethodGet, "/api/open/books", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("免鉴权时应返回 200，实际 %d", w.Code)
	}

	// 配置 mcp_token 后严格鉴权且与 AdminPassword 隔离
	const testMCPToken = "lb-mcp-unit-test-token-value"
	if err := setSetting(keyMCPToken, testMCPToken); err != nil {
		t.Fatal(err)
	}

	checkCode := func(method, target string, headers map[string]string, body []byte, wantCode int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, target, bytes.NewReader(body))
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != wantCode {
			t.Fatalf("%s %s 期望状态码 %d，实际 %d (body=%s)", method, target, wantCode, w.Code, w.Body.String())
		}
		return w
	}

	checkCode(http.MethodGet, "/api/open/books", nil, nil, http.StatusUnauthorized)
	checkCode(http.MethodGet, "/api/open/books", map[string]string{"Authorization": "Bearer wrong-token"}, nil, http.StatusUnauthorized)
	checkCode(http.MethodGet, "/api/open/books", map[string]string{"Authorization": "Bearer " + AdminPassword}, nil, http.StatusUnauthorized)

	checkCode(http.MethodGet, "/api/open/books", map[string]string{"Authorization": "Bearer " + testMCPToken}, nil, http.StatusOK)
	checkCode(http.MethodGet, "/api/open/books", map[string]string{"X-MCP-Token": testMCPToken}, nil, http.StatusOK)
	checkCode(http.MethodGet, "/api/open/books?token="+testMCPToken, nil, nil, http.StatusOK)

	// /mcp 传输语义验证
	initBody, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{"protocolVersion": "2025-03-26"},
	})
	wInit := checkCode(http.MethodPost, "/mcp", map[string]string{
		"Authorization": "Bearer " + testMCPToken,
		"Content-Type":  "application/json",
	}, initBody, http.StatusOK)
	if wInit.Header().Get("Mcp-Session-Id") == "" {
		t.Fatalf("initialize 成功响应应附带 Mcp-Session-Id 头")
	}

	notifBody, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	checkCode(http.MethodPost, "/mcp", map[string]string{"X-MCP-Token": testMCPToken}, notifBody, http.StatusAccepted)
	checkCode(http.MethodGet, "/mcp", map[string]string{"X-MCP-Token": testMCPToken}, nil, http.StatusMethodNotAllowed)
	checkCode(http.MethodDelete, "/mcp", map[string]string{"X-MCP-Token": testMCPToken}, nil, http.StatusNoContent)
}

func TestOpenHTTPPlayAndStream(t *testing.T) {
	env := setupMCPTestEnv(t)
	r := buildMCPTestRouter()

	// 1. /api/open/play
	req := httptest.NewRequest(http.MethodGet, "/api/open/play?q=%E5%B0%8F%E7%8C%AA%E4%BD%A9%E5%A5%87%20%E4%B8%8B%E9%9B%AA%E4%BA%86", nil)
	req.Host = "192.168.1.15:8080"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("/api/open/play 期望 200，实际 %d: %s", w.Code, w.Body.String())
	}
	var playOut struct {
		Status  string            `json:"status"`
		Chapter OpenChapterDetail `json:"chapter"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &playOut); err != nil {
		t.Fatal(err)
	}
	if playOut.Chapter.ID != env.chSnowID || !strings.HasPrefix(playOut.Chapter.StreamURL, "http://192.168.1.15:8080/api/open/chapters/") {
		t.Fatalf("play 输出异常: %+v", playOut)
	}

	// 2. /api/open/chapters/:id/stream Range 请求
	streamReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/open/chapters/%d/stream", env.chSnowID), nil)
	streamReq.Header.Set("Range", "bytes=0-9")
	sw := httptest.NewRecorder()
	r.ServeHTTP(sw, streamReq)
	if sw.Code != http.StatusPartialContent {
		t.Fatalf("Range 流式请求期望 206，实际 %d", sw.Code)
	}
	if sw.Header().Get("Content-Type") != "audio/mpeg" {
		t.Fatalf("期望 audio/mpeg，实际 %q", sw.Header().Get("Content-Type"))
	}
	if got := sw.Body.String(); got != "0123456789" {
		t.Fatalf("Range 返回字节不符: %q", got)
	}

	// 3. /api/open/chapters/:id/progress 支持传 0 与正整数
	for _, val := range []int{0, 45} {
		body := []byte(fmt.Sprintf(`{"progress": %d}`, val))
		preq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/open/chapters/%d/progress", env.chSnowID), bytes.NewReader(body))
		preq.Header.Set("Content-Type", "application/json")
		pw := httptest.NewRecorder()
		r.ServeHTTP(pw, preq)
		if pw.Code != http.StatusOK || chapterProgressValue(env.chSnowID) != val {
			t.Fatalf("保存进度 %d 失败: code=%d body=%s", val, pw.Code, pw.Body.String())
		}
	}
}

func TestXiaozhiWSSBridgeEndToEnd(t *testing.T) {
	env := setupMCPTestEnv(t)
	if err := setSetting(keyMCPPublicBaseURL, "https://book.example.com"); err != nil {
		t.Fatal(err)
	}

	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	doneCh := make(chan error, 1)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			doneCh <- err
			return
		}
		defer conn.Close()

		sendAndRecv := func(req map[string]any) jsonRPCResponse {
			if err := conn.WriteJSON(req); err != nil {
				t.Errorf("写入 WSS 请求失败: %v", err)
				return jsonRPCResponse{}
			}
			_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			_, msg, err := conn.ReadMessage()
			if err != nil {
				t.Errorf("读取 WSS 响应失败: %v", err)
				return jsonRPCResponse{}
			}
			var out jsonRPCResponse
			if err := json.Unmarshal(msg, &out); err != nil {
				t.Errorf("解析 WSS 响应失败: %v", err)
			}
			return out
		}

		// 1. initialize
		r1 := sendAndRecv(map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "initialize",
			"params": map[string]any{"protocolVersion": "2025-03-26"},
		})
		if r1.Error != nil {
			doneCh <- fmt.Errorf("initialize failed: %+v", r1.Error)
			return
		}

		// 2. tools/list
		r2 := sendAndRecv(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
		if r2.Error != nil || len(r2.Result.(map[string]any)["tools"].([]any)) != 6 {
			doneCh <- fmt.Errorf("tools/list failed: %+v", r2)
			return
		}

		// 3. tools/call play_book
		r3 := sendAndRecv(map[string]any{
			"jsonrpc": "2.0", "id": 3, "method": "tools/call",
			"params": map[string]any{"name": "play_book", "arguments": map[string]any{"query": "小猪佩奇下雪了"}},
		})
		if r3.Error != nil {
			doneCh <- fmt.Errorf("play_book failed: %+v", r3.Error)
			return
		}
		link := r3.Result.(map[string]any)["content"].([]any)[0].(map[string]any)
		audioURL := link["description"].(string)
		if audioURL != "https://book.example.com/static/audio/peppa-snow.mp3" {
			doneCh <- fmt.Errorf("unexpected audio url: %s", audioURL)
			return
		}

		// 4. resources/read 分块 + [DONE]
		r4 := sendAndRecv(map[string]any{
			"jsonrpc": "2.0", "id": 4, "method": "resources/read",
			"params": map[string]any{
				"uri":       "resource://read_from_http",
				"arguments": map[string]any{"url": audioURL, "start": 0, "end": 10},
			},
		})
		b4, _ := base64.StdEncoding.DecodeString(r4.Result.(map[string]any)["contents"].([]any)[0].(map[string]any)["blob"].(string))
		if string(b4) != "0123456789" {
			doneCh <- fmt.Errorf("unexpected chunk: %q", string(b4))
			return
		}

		r5 := sendAndRecv(map[string]any{
			"jsonrpc": "2.0", "id": 5, "method": "resources/read",
			"params": map[string]any{
				"uri":       "resource://read_from_http",
				"arguments": map[string]any{"url": audioURL, "start": len(env.audioBytes), "end": len(env.audioBytes) + 64},
			},
		})
		b5, _ := base64.StdEncoding.DecodeString(r5.Result.(map[string]any)["contents"].([]any)[0].(map[string]any)["blob"].(string))
		if string(b5) != "[DONE]" {
			doneCh <- fmt.Errorf("expected [DONE], got %q", string(b5))
			return
		}

		doneCh <- nil
		// 等待客户端主动关闭
		for {
			_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/mcp?token=unit-test-ws-token"
	xiaozhiBridge.Reconfigure(wsURL)

	select {
	case err := <-doneCh:
		if err != nil {
			t.Fatalf("WSS 端到端交互失败: %v", err)
		}
	case <-time.After(8 * time.Second):
		t.Fatalf("等待 WSS 端到端测试超时")
	}

	st := xiaozhiBridge.Status()
	if st.State != "connected" || st.ToolCalls < 1 {
		t.Fatalf("期望已连接且 tool_calls >= 1，实际 %+v", st)
	}
	if strings.Contains(st.EndpointPreview, "unit-test-ws-token") {
		t.Fatalf("Status 不应泄露原始接入点 token: %+v", st)
	}

	xiaozhiBridge.Reconfigure("")
	if st := xiaozhiBridge.Status(); st.State != "disabled" {
		t.Fatalf("清空接入点后应回到 disabled，实际 %+v", st)
	}
}
