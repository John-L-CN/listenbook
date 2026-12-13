package main

// MCP（Model Context Protocol）JSON-RPC 2.0 核心分发器（传输层无关）
//
// 同时服务：
//   1. Streamable HTTP（POST /mcp）
//   2. 小智官方云端 WSS 反向长连接（xiaozhi.me）
//
// 内置工具：
//   list_books / search_books / get_book_chapters / play_book / next_chapter / update_play_progress
// 内置资源（兼容小智音频流协议）：
//   resource://read_from_http 与 listenbook://chapter/{chapter_id}

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const (
	mcpErrParseError     = -32700
	mcpErrInvalidRequest = -32600
	mcpErrMethodNotFound = -32601
	mcpErrInvalidParams  = -32602
	mcpErrInternal       = -32603
)

const (
	mcpDefaultProtocolVersion = "2025-03-26"
	mcpDefaultReadChunk       = 102400  // 100KB：与小智硬件/云端默认分片大小一致
	mcpMaxReadChunk           = 2 << 20 // 单次分片上限 2MB，避免内存突刺
)

type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

func isNullOrEmptyJSON(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null"))
}

func makeRPCError(id json.RawMessage, code int, msg string) jsonRPCResponse {
	if len(bytes.TrimSpace(id)) == 0 {
		id = json.RawMessage("null")
	}
	return jsonRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error: &jsonRPCError{
			Code:    code,
			Message: msg,
		},
	}
}

func makeRPCResult(id json.RawMessage, result any) jsonRPCResponse {
	return jsonRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	}
}

// handleMCPMessage 处理单条或批量 JSON-RPC 2.0 消息；若为 Notification 则返回 (nil, true)
func handleMCPMessage(ctx context.Context, raw []byte, baseURL string) ([]byte, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		out, _ := json.Marshal(makeRPCError(nil, mcpErrInvalidRequest, "Empty JSON-RPC payload"))
		return out, false
	}

	if trimmed[0] == '[' {
		var batch []json.RawMessage
		if err := json.Unmarshal(trimmed, &batch); err != nil {
			out, _ := json.Marshal(makeRPCError(nil, mcpErrParseError, "Invalid JSON batch: "+err.Error()))
			return out, false
		}
		if len(batch) == 0 {
			out, _ := json.Marshal(makeRPCError(nil, mcpErrInvalidRequest, "Empty JSON-RPC batch"))
			return out, false
		}
		responses := make([]jsonRPCResponse, 0, len(batch))
		for _, item := range batch {
			resp, isNotif := handleSingleRPCObject(ctx, item, baseURL)
			if !isNotif {
				responses = append(responses, resp)
			}
		}
		if len(responses) == 0 {
			return nil, true
		}
		out, _ := json.Marshal(responses)
		return out, false
	}

	resp, isNotif := handleSingleRPCObject(ctx, trimmed, baseURL)
	if isNotif {
		return nil, true
	}
	out, _ := json.Marshal(resp)
	return out, false
}

func handleSingleRPCObject(ctx context.Context, raw []byte, baseURL string) (jsonRPCResponse, bool) {
	var req jsonRPCRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return makeRPCError(nil, mcpErrParseError, "Parse error: "+err.Error()), false
	}
	isNotif := isNullOrEmptyJSON(req.ID)
	if req.JSONRPC != "2.0" || strings.TrimSpace(req.Method) == "" {
		if isNotif {
			return jsonRPCResponse{}, true
		}
		return makeRPCError(req.ID, mcpErrInvalidRequest, "Invalid Request: jsonrpc must be \"2.0\" and method is required"), false
	}

	if strings.HasPrefix(req.Method, "notifications/") {
		if isNotif {
			return jsonRPCResponse{}, true
		}
		return makeRPCResult(req.ID, map[string]any{}), false
	}

	result, rpcErr := dispatchMCPMethod(ctx, req.Method, req.Params, baseURL)
	if isNotif {
		return jsonRPCResponse{}, true
	}
	if rpcErr != nil {
		return jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   rpcErr,
		}, false
	}
	return makeRPCResult(req.ID, result), false
}

func dispatchMCPMethod(ctx context.Context, method string, params json.RawMessage, baseURL string) (any, *jsonRPCError) {
	_ = ctx
	switch method {
	case "initialize":
		return handleMCPInitialize(params), nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": mcpToolDefinitions()}, nil
	case "tools/call":
		return handleMCPToolsCall(params, baseURL)
	case "resources/list":
		return map[string]any{
			"resources": []map[string]any{
				{
					"uri":         "resource://read_from_http",
					"name":        "ListenBook Audio Stream",
					"description": "分页流式读取书库本地绘本音频（兼容小智 read_from_http 协议）",
					"mimeType":    "audio/mpeg",
				},
			},
		}, nil
	case "resources/templates/list":
		return map[string]any{
			"resourceTemplates": []map[string]any{
				{
					"uriTemplate": "listenbook://chapter/{chapter_id}",
					"name":        "Picture Book Chapter Audio",
					"description": "按章节 ID 读取本地绘本音频",
					"mimeType":    "audio/mpeg",
				},
			},
		}, nil
	case "resources/read":
		return handleMCPResourcesRead(params)
	default:
		return nil, &jsonRPCError{
			Code:    mcpErrMethodNotFound,
			Message: "Method not found: " + method,
		}
	}
}

func handleMCPInitialize(params json.RawMessage) map[string]any {
	var req struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(params) > 0 {
		_ = json.Unmarshal(params, &req)
	}
	negotiated := mcpDefaultProtocolVersion
	switch strings.TrimSpace(req.ProtocolVersion) {
	case "2025-06-18", "2025-03-26", "2024-11-05":
		negotiated = strings.TrimSpace(req.ProtocolVersion)
	}
	return map[string]any{
		"protocolVersion": negotiated,
		"capabilities": map[string]any{
			"tools":     map[string]any{},
			"resources": map[string]any{},
		},
		"serverInfo": map[string]any{
			"name":    "listenbook",
			"version": "1.0.0",
		},
		"instructions": "你是家庭有声绘本馆助手。收到找绘本、讲故事或听书需求时，优先调用 play_book、search_books、list_books、get_book_chapters、next_chapter 等工具检索并输出可播放的音频资源。",
	}
}

func mcpToolDefinitions() []map[string]any {
	return []map[string]any{
		{
			"name":        "list_books",
			"description": "列出书库中的绘本专辑（含专辑ID、标题、简介、章节数量与封面地址）。",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"limit": map[string]any{
						"type":        "integer",
						"description": "返回专辑数量上限，默认 50，最大 200",
					},
				},
			},
		},
		{
			"name":        "search_books",
			"description": "按绘本名称、故事标题或组合关键词搜索书库中的专辑与章节。",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "搜索关键词，如绘本名、故事名或专辑+故事组合词",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "返回条数上限，默认 20，最大 100",
					},
				},
				"required": []string{"query"},
			},
		},
		{
			"name":        "get_book_chapters",
			"description": "获取指定绘本专辑下的全部章节目录与顺序。支持传 album_id 或 album_title。",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"album_id": map[string]any{
						"type":        "integer",
						"description": "绘本专辑 ID",
					},
					"album_title": map[string]any{
						"type":        "string",
						"description": "绘本专辑名称（支持模糊匹配）",
					},
				},
			},
		},
		{
			"name":        "play_book",
			"description": "搜索并播放指定绘本或故事章节，返回小智兼容的音频 resource_link 以及播放地址和上下集信息。",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "绘本名、故事名或组合词，如「小猪佩奇下雪了」「100层的房子」",
					},
					"chapter_id": map[string]any{
						"type":        "integer",
						"description": "直接指定章节 ID",
					},
					"album_id": map[string]any{
						"type":        "integer",
						"description": "指定绘本专辑 ID（可配合 index/resume/random）",
					},
					"index": map[string]any{
						"type":        "integer",
						"description": "播放专辑第几集（从 1 开始）",
					},
					"random": map[string]any{
						"type":        "boolean",
						"description": "是否随机挑选一集播放",
					},
					"resume": map[string]any{
						"type":        "boolean",
						"description": "是否优先从上次播放记录继续播放",
					},
				},
			},
		},
		{
			"name":        "next_chapter",
			"description": "切换到同一本绘本专辑的下一集或上一集，并返回新的音频播放资源。",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"chapter_id": map[string]any{
						"type":        "integer",
						"description": "当前播放中的章节 ID",
					},
					"direction": map[string]any{
						"type":        "string",
						"enum":        []string{"next", "prev"},
						"description": "切换方向：next（下一集，默认）或 prev（上一集）",
					},
				},
				"required": []string{"chapter_id"},
			},
		},
		{
			"name":        "update_play_progress",
			"description": "保存某章节的当前播放秒数进度，方便后续或跨设备续播。",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"chapter_id": map[string]any{
						"type":        "integer",
						"description": "章节 ID",
					},
					"progress": map[string]any{
						"type":        "integer",
						"description": "已播放秒数（>= 0）",
					},
				},
				"required": []string{"chapter_id", "progress"},
			},
		},
	}
}

func mcpToolText(data any, isErr bool) map[string]any {
	raw, _ := json.Marshal(data)
	out := map[string]any{
		"content": []map[string]any{
			{
				"type": "text",
				"text": string(raw),
			},
		},
	}
	if isErr {
		out["isError"] = true
	}
	return out
}

func mcpToolPlayResponse(res *OpenPlayResult) map[string]any {
	resLinkDesc := res.Chapter.AudioURL
	if resLinkDesc == "" || (!strings.HasPrefix(resLinkDesc, "http://") && !strings.HasPrefix(resLinkDesc, "https://")) {
		resLinkDesc = fmt.Sprintf("listenbook://chapter/%d", res.Chapter.ID)
	}
	payload := map[string]any{
		"status":       "ok",
		"message":      fmt.Sprintf("正在准备播放《%s》第 %d/%d 集：%s", res.Album.Title, res.Chapter.Index, res.Chapter.TotalChapters, res.Chapter.Title),
		"album":        res.Album,
		"chapter":      res.Chapter,
		"prev_chapter": res.PrevChapter,
		"next_chapter": res.NextChapter,
		"candidates":   res.Candidates,
	}
	raw, _ := json.Marshal(payload)
	return map[string]any{
		"content": []map[string]any{
			{
				"type":        "resource_link",
				"uri":         "resource://read_from_http",
				"name":        fmt.Sprintf("%s - %s", res.Album.Title, res.Chapter.Title),
				"description": resLinkDesc,
				"mimeType":    res.Chapter.MimeType,
			},
			{
				"type": "text",
				"text": string(raw),
			},
		},
	}
}

func handleMCPToolsCall(params json.RawMessage, baseURL string) (any, *jsonRPCError) {
	var call struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if len(params) == 0 || json.Unmarshal(params, &call) != nil || strings.TrimSpace(call.Name) == "" {
		return nil, &jsonRPCError{Code: mcpErrInvalidParams, Message: "Invalid tools/call params: tool name is required"}
	}
	args := call.Arguments
	if args == nil {
		args = map[string]any{}
	}

	switch call.Name {
	case "list_books":
		limit := argInt(args, "limit", 50)
		books, err := mcpListBooks(baseURL, limit)
		if err != nil {
			return mcpToolText(map[string]any{"status": "error", "message": err.Error()}, true), nil
		}
		return mcpToolText(map[string]any{
			"status": "ok",
			"count":  len(books),
			"books":  books,
		}, false), nil

	case "search_books":
		query := argString(args, "query")
		if query == "" {
			return mcpToolText(map[string]any{"status": "error", "message": "query 参数不能为空"}, true), nil
		}
		limit := argInt(args, "limit", 20)
		albums, chapters, err := mcpSearch(baseURL, query, limit)
		if err != nil {
			return mcpToolText(map[string]any{"status": "error", "message": err.Error()}, true), nil
		}
		return mcpToolText(map[string]any{
			"status":   "ok",
			"query":    query,
			"albums":   albums,
			"chapters": chapters,
		}, false), nil

	case "get_book_chapters":
		albumID := argUint(args, "album_id")
		albumTitle := argString(args, "album_title")
		if albumID == 0 && albumTitle == "" {
			return mcpToolText(map[string]any{"status": "error", "message": "请提供 album_id 或 album_title"}, true), nil
		}
		album, chapters, err := mcpGetBookChapters(baseURL, albumID, albumTitle)
		if err != nil {
			return mcpToolText(map[string]any{"status": "not_found", "message": err.Error()}, false), nil
		}
		return mcpToolText(map[string]any{
			"status":   "ok",
			"album":    album,
			"chapters": chapters,
		}, false), nil

	case "play_book":
		pq := PlayQuery{
			Query:        argString(args, "query"),
			ChapterID:    argUint(args, "chapter_id"),
			AlbumID:      argUint(args, "album_id"),
			AlbumTitle:   argString(args, "album_title"),
			ChapterTitle: argString(args, "chapter_title"),
			Index:        argInt(args, "index", 0),
			Random:       argBool(args, "random"),
			Resume:       argBool(args, "resume"),
		}
		res, err := mcpResolvePlay(baseURL, pq)
		if err != nil {
			return mcpToolText(map[string]any{"status": "not_found", "message": err.Error()}, false), nil
		}
		return mcpToolPlayResponse(res), nil

	case "next_chapter":
		chapterID := argUint(args, "chapter_id")
		if chapterID == 0 {
			return mcpToolText(map[string]any{"status": "error", "message": "chapter_id 参数不能为空"}, true), nil
		}
		direction := argString(args, "direction")
		res, err := mcpAdjacentChapter(baseURL, chapterID, direction)
		if err != nil {
			return mcpToolText(map[string]any{"status": "not_found", "message": err.Error()}, false), nil
		}
		return mcpToolPlayResponse(res), nil

	case "update_play_progress":
		chapterID := argUint(args, "chapter_id")
		if chapterID == 0 {
			return mcpToolText(map[string]any{"status": "error", "message": "chapter_id 参数不能为空"}, true), nil
		}
		progress, ok := argIntPresent(args, "progress")
		if !ok {
			return mcpToolText(map[string]any{"status": "error", "message": "progress 参数不能为空"}, true), nil
		}
		saved, err := mcpUpdateProgress(chapterID, progress)
		if err != nil {
			return mcpToolText(map[string]any{"status": "error", "message": err.Error()}, true), nil
		}
		return mcpToolText(map[string]any{
			"status":     "ok",
			"chapter_id": chapterID,
			"progress":   saved,
		}, false), nil

	default:
		return nil, &jsonRPCError{
			Code:    mcpErrInvalidParams,
			Message: "未知工具: " + call.Name,
		}
	}
}

func handleMCPResourcesRead(params json.RawMessage) (any, *jsonRPCError) {
	var req struct {
		URI       string         `json:"uri"`
		URL       string         `json:"url"`
		Arguments map[string]any `json:"arguments"`
	}
	if len(params) == 0 || json.Unmarshal(params, &req) != nil || strings.TrimSpace(req.URI) == "" {
		return nil, &jsonRPCError{Code: mcpErrInvalidParams, Message: "uri is required"}
	}
	args := req.Arguments
	if args == nil {
		args = map[string]any{}
	}

	urlArg := argString(args, "url")
	if urlArg == "" {
		urlArg = strings.TrimSpace(req.URL)
	}
	start, startOK := argIntPresent(args, "start")
	end, endOK := argIntPresent(args, "end")

	// 兼容通过 URI query 传入参数
	if parsed, err := url.Parse(req.URI); err == nil && parsed.RawQuery != "" {
		q := parsed.Query()
		if urlArg == "" {
			urlArg = strings.TrimSpace(q.Get("url"))
		}
		if !startOK {
			if rawS := strings.TrimSpace(q.Get("start")); rawS != "" {
				if v, err := strconv.Atoi(rawS); err == nil {
					start = v
					startOK = true
				}
			}
		}
		if !endOK {
			if rawE := strings.TrimSpace(q.Get("end")); rawE != "" {
				if v, err := strconv.Atoi(rawE); err == nil {
					end = v
					endOK = true
				}
			}
		}
	}

	if !startOK {
		start = 0
	}
	if !endOK {
		end = 0
	}
	if start < 0 {
		return nil, &jsonRPCError{Code: mcpErrInvalidParams, Message: "start 不能为负数"}
	}
	if end > 0 && end < start {
		return nil, &jsonRPCError{Code: mcpErrInvalidParams, Message: "end 不能小于 start"}
	}

	fullPath, mimeType, fileSize, err := resolveLocalAudioFromRef(req.URI, urlArg)
	if err != nil {
		return nil, &jsonRPCError{Code: mcpErrInvalidParams, Message: err.Error()}
	}

	var chunk []byte
	if int64(start) >= fileSize {
		chunk = []byte("[DONE]")
	} else {
		var want int64
		if end > start {
			want = int64(end - start)
			if want > mcpMaxReadChunk {
				want = mcpMaxReadChunk
			}
		} else {
			want = mcpDefaultReadChunk
		}
		if remaining := fileSize - int64(start); want > remaining {
			want = remaining
		}

		f, err := os.Open(fullPath)
		if err != nil {
			return nil, &jsonRPCError{Code: mcpErrInternal, Message: "读取音频文件失败: " + err.Error()}
		}
		defer f.Close()

		if _, err := f.Seek(int64(start), io.SeekStart); err != nil {
			return nil, &jsonRPCError{Code: mcpErrInternal, Message: "定位音频偏移失败: " + err.Error()}
		}
		chunk, err = io.ReadAll(io.LimitReader(f, want))
		if err != nil {
			return nil, &jsonRPCError{Code: mcpErrInternal, Message: "读取音频分片失败: " + err.Error()}
		}
		if len(chunk) == 0 {
			chunk = []byte("[DONE]")
		}
	}

	return map[string]any{
		"contents": []map[string]any{
			{
				"uri":      req.URI,
				"mimeType": mimeType,
				"blob":     base64.StdEncoding.EncodeToString(chunk),
			},
		},
	}, nil
}

// ---- 工具参数宽松解析 ----

func argString(args map[string]any, key string) string {
	v, ok := args[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.FormatInt(int64(t), 10)
	case int:
		return strconv.Itoa(t)
	default:
		return strings.TrimSpace(fmt.Sprintf("%v", t))
	}
}

func argIntPresent(args map[string]any, key string) (int, bool) {
	v, ok := args[key]
	if !ok || v == nil {
		return 0, false
	}
	switch t := v.(type) {
	case float64:
		return int(t), true
	case int:
		return t, true
	case int64:
		return int(t), true
	case json.Number:
		if n, err := t.Int64(); err == nil {
			return int(n), true
		}
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return 0, false
		}
		if n, err := strconv.Atoi(s); err == nil {
			return n, true
		}
	}
	return 0, false
}

func argInt(args map[string]any, key string, fallback int) int {
	if n, ok := argIntPresent(args, key); ok {
		return n
	}
	return fallback
}

func argUint(args map[string]any, key string) uint {
	if n, ok := argIntPresent(args, key); ok && n > 0 {
		return uint(n)
	}
	return 0
}

func argBool(args map[string]any, key string) bool {
	v, ok := args[key]
	if !ok || v == nil {
		return false
	}
	switch t := v.(type) {
	case bool:
		return t
	case string:
		s := strings.ToLower(strings.TrimSpace(t))
		return s == "true" || s == "1" || s == "yes"
	case float64:
		return t != 0
	case int:
		return t != 0
	}
	return false
}
