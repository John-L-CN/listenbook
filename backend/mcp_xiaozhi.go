package main

// 小智 AI 官方云端 MCP 接入点（WSS 反向长连接桥接器）
//
// 作用：
//   小智官方控制台（xiaozhi.me）提供形如 wss://api.xiaozhi.me/mcp/?token=... 的 WebSocket 接入点。
//   本模块由后端直接建连并复用 handleMCPMessage，无需额外运行 Python 的 mcp_pipe.py。
//   支持：指数退避重连、Ping/Pong 心跳、后台热更新、优雅退出以及脱敏日志/状态观测。

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// XiaozhiMCPStatus 小智云端 MCP 长连接运行状态（用于设置页与 /health 展示）
type XiaozhiMCPStatus struct {
	State           string `json:"state"`
	EndpointPreview string `json:"endpoint_preview"`
	ConnectedAt     int64  `json:"connected_at,omitempty"`
	LastError       string `json:"last_error,omitempty"`
	ReconnectCount  int64  `json:"reconnect_count"`
	ToolCalls       int64  `json:"tool_calls"`
}

// XiaozhiMCPBridge 管理到小智 MCP 接入点的后台 WebSocket 会话
type XiaozhiMCPBridge struct {
	opMu sync.Mutex // 串行化 Start / Reconfigure / ReconnectNow / Stop

	mu             sync.RWMutex
	endpoint       string
	state          string
	connectedAt    int64
	lastError      string
	reconnectCount int64
	toolCalls      int64

	cancel context.CancelFunc
	done   chan struct{}
}

func newXiaozhiMCPBridge() *XiaozhiMCPBridge {
	return &XiaozhiMCPBridge{
		state: "disabled",
	}
}

var xiaozhiBridge = newXiaozhiMCPBridge()

// Start 启动时根据当前配置决定是否建立连接
func (b *XiaozhiMCPBridge) Start() {
	ep, _ := resolvedXiaozhiMCPEndpoint()
	b.Reconfigure(ep)
}

// Stop 优雅关闭长连接并等待后台协程退出
func (b *XiaozhiMCPBridge) Stop() {
	b.opMu.Lock()
	defer b.opMu.Unlock()
	b.stopLocked("disabled")
}

// Reconfigure 运行时热更新小智 MCP 接入点；传入空串时断开并置为 disabled
func (b *XiaozhiMCPBridge) Reconfigure(endpoint string) {
	b.opMu.Lock()
	defer b.opMu.Unlock()

	trimmed := strings.TrimSpace(endpoint)
	b.stopLocked("disabled")
	b.startLocked(trimmed)
}

// ReconnectNow 立即断开并按当前配置重建连接
func (b *XiaozhiMCPBridge) ReconnectNow() {
	b.opMu.Lock()
	defer b.opMu.Unlock()

	ep, _ := resolvedXiaozhiMCPEndpoint()
	b.stopLocked("disabled")
	b.startLocked(strings.TrimSpace(ep))
}

func (b *XiaozhiMCPBridge) stopLocked(nextState string) {
	b.mu.Lock()
	cancel := b.cancel
	done := b.done
	b.cancel = nil
	b.done = nil
	if nextState == "disabled" {
		b.endpoint = ""
		b.state = "disabled"
		b.connectedAt = 0
		b.lastError = ""
	}
	b.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

func (b *XiaozhiMCPBridge) startLocked(endpoint string) {
	if endpoint == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	b.mu.Lock()
	b.endpoint = endpoint
	b.state = "connecting"
	b.connectedAt = 0
	b.lastError = ""
	b.cancel = cancel
	b.done = done
	b.mu.Unlock()

	go b.runLoop(ctx, endpoint, done)
}

// Status 返回当前脱敏状态快照
func (b *XiaozhiMCPBridge) Status() XiaozhiMCPStatus {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return XiaozhiMCPStatus{
		State:           b.state,
		EndpointPreview: maskURLSecret(b.endpoint),
		ConnectedAt:     b.connectedAt,
		LastError:       b.lastError,
		ReconnectCount:  b.reconnectCount,
		ToolCalls:       b.toolCalls,
	}
}

// State 返回简洁状态枚举（供 /health 使用）
func (b *XiaozhiMCPBridge) State() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.state
}

func (b *XiaozhiMCPBridge) setConnecting(countReconnect bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.state = "connecting"
	b.connectedAt = 0
	if countReconnect {
		b.reconnectCount++
	}
}

func (b *XiaozhiMCPBridge) setConnected() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.state = "connected"
	b.connectedAt = time.Now().Unix()
	b.lastError = ""
}

func (b *XiaozhiMCPBridge) setError(errMsg string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.state = "error"
	b.connectedAt = 0
	b.lastError = truncateRunes(errMsg, 240)
}

func (b *XiaozhiMCPBridge) incToolCalls() {
	b.mu.Lock()
	b.toolCalls++
	b.mu.Unlock()
}

func (b *XiaozhiMCPBridge) runLoop(ctx context.Context, endpoint string, done chan struct{}) {
	defer close(done)

	backoff := time.Second
	const maxBackoff = 60 * time.Second
	attempt := 0

	for {
		if ctx.Err() != nil {
			return
		}
		b.setConnecting(attempt > 0)
		started := time.Now()

		err := b.runSession(ctx, endpoint)
		if ctx.Err() != nil {
			return
		}
		attempt++
		if time.Since(started) > 10*time.Second {
			backoff = time.Second
		}

		errMsg := "connection closed"
		if err != nil {
			errMsg = err.Error()
		}
		b.setError(errMsg)
		log.Printf("[XiaozhiMCP] 连接中断 (%s): %s；%v 后重连", maskURLSecret(endpoint), errMsg, backoff)

		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

func (b *XiaozhiMCPBridge) runSession(ctx context.Context, endpoint string) error {
	dialer := websocket.Dialer{
		HandshakeTimeout: 15 * time.Second,
		Proxy:            http.ProxyFromEnvironment,
	}
	conn, resp, err := dialer.DialContext(ctx, endpoint, nil)
	if resp != nil && resp.Body != nil {
		resp.Body.Close()
	}
	if err != nil {
		return err
	}

	b.setConnected()
	log.Printf("[XiaozhiMCP] 已连接到小智 MCP 接入点: %s", maskURLSecret(endpoint))

	sessCtx, sessCancel := context.WithCancel(ctx)
	var writeMu sync.Mutex

	writeText := func(data []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
		return conn.WriteMessage(websocket.TextMessage, data)
	}

	conn.SetReadLimit(4 << 20)
	_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		return nil
	})

	closeDone := make(chan struct{})
	go func() {
		defer close(closeDone)
		<-sessCtx.Done()
		writeMu.Lock()
		_ = conn.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
			time.Now().Add(2*time.Second),
		)
		writeMu.Unlock()
		_ = conn.Close()
	}()

	var wg sync.WaitGroup
	defer func() {
		sessCancel()
		wg.Wait()
		<-closeDone
	}()

	// 定时 Ping 保活，防止中间 NAT / 网关静默断开空闲长连接
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-sessCtx.Done():
				return
			case <-ticker.C:
				writeMu.Lock()
				err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(10*time.Second))
				writeMu.Unlock()
				if err != nil {
					sessCancel()
					return
				}
			}
		}
	}()

	sem := make(chan struct{}, 4)
	for {
		msgType, msg, err := conn.ReadMessage()
		if err != nil {
			return err
		}
		_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		if msgType != websocket.TextMessage && msgType != websocket.BinaryMessage {
			continue
		}

		select {
		case sem <- struct{}{}:
		case <-sessCtx.Done():
			return sessCtx.Err()
		}

		payload := append([]byte(nil), msg...)
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()

			if isToolsCallPayload(payload) {
				b.incToolCalls()
			}
			baseURL, _ := resolvedMCPPublicBaseURL()
			respBytes, isNotif := handleMCPMessage(sessCtx, payload, baseURL)
			if isNotif || len(respBytes) == 0 {
				return
			}
			if err := writeText(respBytes); err != nil {
				sessCancel()
			}
		}()
	}
}

func isToolsCallPayload(raw []byte) bool {
	var msg struct {
		Method string `json:"method"`
	}
	return json.Unmarshal(raw, &msg) == nil && msg.Method == "tools/call"
}
