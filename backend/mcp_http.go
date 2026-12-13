package main

// MCP Streamable HTTP 传输层 + 精简公开 HTTP 播放 API（/api/open/*） + MCP Token 可选鉴权

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const mcpMaxHTTPBody = 1 << 20 // 单次 MCP HTTP 请求体上限 1MB

// mcpAuthMiddleware 可选 MCP Token 鉴权：
//   - 未配置 mcp_token（设置页及 MCP_TOKEN 均为空）时放行只读；
//   - 已配置时要求携带 Authorization: Bearer <token>、X-MCP-Token 或 ?token=，且与后台管理密码严格隔离。
func mcpAuthMiddleware(c *gin.Context) {
	token, _ := resolvedMCPToken()
	if token == "" {
		c.Next()
		return
	}

	candidate := extractBearer(c)
	if candidate == "" {
		candidate = strings.TrimSpace(c.GetHeader("X-MCP-Token"))
	}
	if candidate == "" {
		candidate = strings.TrimSpace(c.Query("token"))
	}

	if candidate == "" || subtle.ConstantTimeCompare([]byte(candidate), []byte(token)) != 1 {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"error": "Invalid or missing MCP token",
		})
		return
	}
	c.Next()
}

// ---- Streamable HTTP (/mcp) ----

func mcpHTTPPostHandler(c *gin.Context) {
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, mcpMaxHTTPBody+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "读取请求体失败: " + err.Error()})
		return
	}
	if len(body) > mcpMaxHTTPBody {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "MCP 请求体过大"})
		return
	}

	resp, isNotif := handleMCPMessage(c.Request.Context(), body, requestBaseURL(c))
	if isNotif {
		c.Status(http.StatusAccepted)
		return
	}
	if isInitializeSuccess(body, resp) {
		c.Header("Mcp-Session-Id", uuid.New().String())
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", resp)
}

func mcpHTTPGetHandler(c *gin.Context) {
	c.Header("Allow", "POST, DELETE, OPTIONS")
	c.JSON(http.StatusMethodNotAllowed, gin.H{
		"error": "Stateless Streamable HTTP MCP endpoint only accepts POST requests",
	})
}

func mcpHTTPDeleteHandler(c *gin.Context) {
	c.Status(http.StatusNoContent)
}

func isInitializeSuccess(reqBody, respBody []byte) bool {
	var req struct {
		Method string `json:"method"`
	}
	if json.Unmarshal(bytes.TrimSpace(reqBody), &req) != nil || req.Method != "initialize" {
		return false
	}
	var resp struct {
		Result json.RawMessage `json:"result"`
		Error  *jsonRPCError   `json:"error"`
	}
	return json.Unmarshal(respBody, &resp) == nil && resp.Error == nil && len(resp.Result) > 0
}

// ---- 精简公开 HTTP 播放 API (/api/open/*) ----

func openListBooksHandler(c *gin.Context) {
	baseURL := requestBaseURL(c)
	limit, _ := strconv.Atoi(strings.TrimSpace(c.Query("limit")))
	q := strings.TrimSpace(c.Query("q"))
	if q != "" {
		albums, _, err := mcpSearch(baseURL, q, clampLimit(limit, 50, 200))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"books": albums,
			"count": len(albums),
		})
		return
	}

	books, err := mcpListBooks(baseURL, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"books": books,
		"count": len(books),
	})
}

func openGetBookHandler(c *gin.Context) {
	id64, err := strconv.ParseUint(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id64 == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的专辑 ID"})
		return
	}
	album, chapters, err := mcpGetBookChapters(requestBaseURL(c), uint(id64), "")
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"album":    album,
		"chapters": chapters,
	})
}

func openSearchHandler(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	if q == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "q 参数不能为空"})
		return
	}
	limit, _ := strconv.Atoi(strings.TrimSpace(c.Query("limit")))
	albums, chapters, err := mcpSearch(requestBaseURL(c), q, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"query":    q,
		"albums":   albums,
		"chapters": chapters,
	})
}

func openPlayHandler(c *gin.Context) {
	albumID, _ := strconv.ParseUint(strings.TrimSpace(c.Query("album_id")), 10, 64)
	chapterID, _ := strconv.ParseUint(strings.TrimSpace(c.Query("chapter_id")), 10, 64)
	index, _ := strconv.Atoi(strings.TrimSpace(c.Query("index")))

	albumTitle := strings.TrimSpace(c.Query("album"))
	if albumTitle == "" {
		albumTitle = strings.TrimSpace(c.Query("album_title"))
	}
	chapterTitle := strings.TrimSpace(c.Query("chapter"))
	if chapterTitle == "" {
		chapterTitle = strings.TrimSpace(c.Query("chapter_title"))
	}

	pq := PlayQuery{
		Query:        strings.TrimSpace(c.Query("q")),
		ChapterID:    uint(chapterID),
		AlbumID:      uint(albumID),
		AlbumTitle:   albumTitle,
		ChapterTitle: chapterTitle,
		Index:        index,
		Random:       parseBoolQuery(c.Query("random")),
		Resume:       parseBoolQuery(c.Query("resume")),
	}
	if pq.Query == "" && pq.ChapterID == 0 && pq.AlbumID == 0 && pq.AlbumTitle == "" && pq.ChapterTitle == "" && !pq.Random {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请至少提供 q、album_id、chapter_id、album 或 random=true"})
		return
	}

	res, err := mcpResolvePlay(requestBaseURL(c), pq)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":       "ok",
		"album":        res.Album,
		"chapter":      res.Chapter,
		"prev_chapter": res.PrevChapter,
		"next_chapter": res.NextChapter,
		"candidates":   res.Candidates,
	})
}

func openGetChapterHandler(c *gin.Context) {
	id64, err := strconv.ParseUint(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id64 == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的章节 ID"})
		return
	}
	res, err := mcpResolvePlay(requestBaseURL(c), PlayQuery{ChapterID: uint(id64)})
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"album":        res.Album,
		"chapter":      res.Chapter,
		"prev_chapter": res.PrevChapter,
		"next_chapter": res.NextChapter,
	})
}

func openStreamChapterHandler(c *gin.Context) {
	id64, err := strconv.ParseUint(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id64 == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的章节 ID"})
		return
	}
	ch, fullPath, mimeType, _, err := resolveLocalAudioForChapter(uint(id64))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	file, err := os.Open(fullPath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "打开音频文件失败"})
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取音频元信息失败"})
		return
	}

	ext := filepath.Ext(fullPath)
	inlineName := fmt.Sprintf("%s%s", sanitizeFilename(ch.Title), ext)
	c.Header("Content-Type", mimeType)
	c.Header("Content-Disposition", "inline")
	http.ServeContent(c.Writer, c.Request, inlineName, info.ModTime(), file)
}

func openSaveProgressHandler(c *gin.Context) {
	id64, err := strconv.ParseUint(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id64 == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的章节 ID"})
		return
	}
	var req struct {
		Progress *int `json:"progress"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Progress == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "progress 字段不能为空"})
		return
	}
	saved, err := mcpUpdateProgress(uint(id64), *req.Progress)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"chapter_id": uint(id64),
		"progress":   saved,
	})
}

func parseBoolQuery(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
