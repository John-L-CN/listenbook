// Provenance:
//   - The Doubao TTS WebSocket protocol (endpoint, connection parameters and
//     message/event flow) is adapted from callmerio/doubao-tts
//     (https://github.com/callmerio/doubao-tts, commit a525dd283ca52f4ab92685c9641dd24e6eec7ec2).
//     That repository declares no license (no LICENSE file).
//   - The Go rewrite, retries, transcoding and cookie handling are
//     ListenBook-specific work based on that reference.
//
// Earlier versions bridged DoBao-TTS-Win v1.0.6 (from Bilibili creator
// 夜雨扰心弦; upstream https://github.com/2532316972/DoBao-TTS, ISC License);
// that bridge has been replaced and is no longer used by this package.
// See THIRD_PARTY_NOTICES.md for the full attribution.

package doubao

import (
	"bytes"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

const (
	DefaultWSURL    = "wss://ws-samantha.doubao.com/samantha/audio/tts"
	DefaultAid      = 497858
	DefaultVersion  = "3.11.1"
	DefaultPlatform = "web"
	DefaultLanguage = "zh"
	DefaultRegion   = "CN"
	DefaultVoice    = "zh_female_wenroutaozi_uranus_bigtts"
	DefaultSpeed    = 0.9
	DefaultPitch    = 0

	// 当前豆包 TTS WebSocket 需要携带的参数（TT Account SDK 4.1.x 协议）
	DefaultFormat      = "aac"
	DefaultVersionCode = 20800
	DefaultPCVersion   = "2.46.3"

	MaxRetries       = 2
	BaseTimeoutMs    = 30000
	TimeoutPerCharMs = 100
)

// doubaoDebug 逐帧调试日志开关（DOUBAO_DEBUG=1 开启），
// 默认关闭：每次合成几十条事件日志会把容器 stdout 冲爆
var doubaoDebug = os.Getenv("DOUBAO_DEBUG") == "1"

func debugf(format string, args ...interface{}) {
	if doubaoDebug {
		log.Printf(format, args...)
	}
}

type Voice struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Language     string   `json:"language"`
	LanguageCode string   `json:"language_code"`
	StyleID      string   `json:"style_id"`
	Gender       string   `json:"gender"`
	Age          string   `json:"age"`
	Tags         []string `json:"tags"`
}

type DeviceParams struct {
	DeviceID  string `json:"deviceId"`
	WebID     string `json:"webId"`
	IsBlocked bool   `json:"isBlocked"`
}

type CookieEntry struct {
	Name       string `json:"name"`
	Value      string `json:"value"`
	IsActive   bool   `json:"isActive"`
	IsDisabled bool   `json:"isDisabled"`
}

type TTSError struct {
	Type    string `json:"type"`
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *TTSError) Error() string {
	return fmt.Sprintf("TTSError[%s]: %s (code=%d)", e.Type, e.Message, e.Code)
}

type TTSConfig struct {
	WSURL            string `json:"ws_url"`
	Aid              int    `json:"aid"`
	Version          string `json:"version"`
	Platform         string `json:"platform"`
	Language         string `json:"language"`
	Region           string `json:"region"`
	Cookie           string `json:"cookie"`
	DeviceID         string `json:"device_id"`
	WebID            string `json:"web_id"`
	OutputDir        string `json:"output_dir"`
	FFmpegPath       string `json:"ffmpeg_path"`
	MaxRetries       int    `json:"max_retries"`
	BaseTimeoutMs    int    `json:"base_timeout_ms"`
	TimeoutPerCharMs int    `json:"timeout_per_char_ms"`
}

type DoubaoTTS struct {
	config       TTSConfig
	voices       []Voice
	deviceParams *DeviceParams
	mu           sync.Mutex
}

func NewDoubaoTTS(config TTSConfig) *DoubaoTTS {
	if config.WSURL == "" {
		config.WSURL = DefaultWSURL
	}
	if config.Aid == 0 {
		config.Aid = DefaultAid
	}
	if config.Version == "" {
		config.Version = DefaultVersion
	}
	if config.Platform == "" {
		config.Platform = DefaultPlatform
	}
	if config.Language == "" {
		config.Language = DefaultLanguage
	}
	if config.Region == "" {
		config.Region = DefaultRegion
	}
	if config.MaxRetries == 0 {
		config.MaxRetries = MaxRetries
	}
	if config.BaseTimeoutMs == 0 {
		config.BaseTimeoutMs = BaseTimeoutMs
	}
	if config.TimeoutPerCharMs == 0 {
		config.TimeoutPerCharMs = TimeoutPerCharMs
	}

	tts := &DoubaoTTS{
		config: config,
		voices: DefaultVoices(),
	}

	if config.DeviceID == "" || config.WebID == "" {
		tts.deviceParams = tts.generateDeviceParams()
	} else {
		tts.deviceParams = &DeviceParams{
			DeviceID: config.DeviceID,
			WebID:    config.WebID,
		}
	}

	return tts
}

func DefaultVoices() []Voice {
	return []Voice{
		{ID: "104", Name: "温柔桃子（升级版）", LanguageCode: "zh", StyleID: "zh_female_wenroutaozi_uranus_bigtts", Gender: "女", Tags: []string{"温柔"}},
		{ID: "92865679864322", Name: "磁性俊宇（升级版）", LanguageCode: "zh", StyleID: "zh_male_nuanxinshizhe_mars_bigtts", Gender: "男", Tags: []string{"帅气"}},
		{ID: "5238154621186", Name: "阳光甜妹（升级版）", LanguageCode: "zh", StyleID: "zh_female_xiaohe_conversation_wvae_bigtts", Gender: "女", Tags: []string{"温柔"}},
		{ID: "29798555618523394", Name: "温柔桃子（经典版）", LanguageCode: "zh", StyleID: "zh_female_wenroutaozi_v2_mars_bigtts", Gender: "女", Tags: []string{"温柔"}},
		{ID: "2", Name: "邻家女孩", LanguageCode: "zh", StyleID: "zh_female_f261_conversation_wvae_bigtts", Gender: "女", Tags: []string{"耐心"}},
		{ID: "28", Name: "魅力苏菲", LanguageCode: "zh", StyleID: "zh_female_sophie_conversation_wvae_bigtts", Gender: "女", Tags: []string{"温柔"}},
		{ID: "18770280826114", Name: "撒娇学妹", LanguageCode: "zh", StyleID: "zh_female_yuanqinvyou_wvae_bigtts", Gender: "女", Tags: []string{"娇气"}},
		{ID: "76", Name: "邻家男孩", LanguageCode: "zh", StyleID: "zh_male_linjiananhai_moon_bigtts", Gender: "男", Tags: []string{"自信"}},
		{ID: "31", Name: "悠悠君子", LanguageCode: "zh", StyleID: "zh_male_M100_conversation_wvae_bigtts", Gender: "男", Tags: []string{"谦虚"}},
		{ID: "2341563809026", Name: "温暖阿虎", LanguageCode: "zh", StyleID: "zh_male_ahu_conversation_wvae_bigtts", Gender: "男", Tags: []string{"阳光"}},
		{ID: "2339979394818", Name: "少年梓辛", LanguageCode: "zh", StyleID: "zh_male_m286_conversation_wvae_bigtts", Gender: "男", Tags: []string{"温柔"}},
		{ID: "92790090331138", Name: "阳光阿辰", LanguageCode: "zh", StyleID: "zh_male_qingyiyuxuan_mars_bigtts", Gender: "男", Tags: []string{"阳光"}},
		{ID: "3971344832695810", Name: "腹黑霸总", LanguageCode: "zh", StyleID: "ICL_c021bc19bf92", Gender: "男", Tags: []string{"磁性"}},
		{ID: "3091791067128578", Name: "冷酷霸总", LanguageCode: "zh", StyleID: "ICL_e0b9b93ee322", Gender: "男", Tags: []string{"磁性"}},
		{ID: "15811456332290", Name: "傲娇霸总", LanguageCode: "zh", StyleID: "zh_male_aojiaobazong_wvae_bigtts", Gender: "男", Tags: []string{"深情"}},
		{ID: "18633266128130", Name: "霸道总裁", LanguageCode: "zh", StyleID: "ICL_d4d40acd33dd", Gender: "男", Tags: []string{"霸道"}},
		{ID: "20644528308581890", Name: "温柔子言", LanguageCode: "zh", StyleID: "zh_male_cheng_mars_bigtts", Gender: "男", Tags: []string{"温柔"}},
		{ID: "20633949137530626", Name: "率性阿哲", LanguageCode: "zh", StyleID: "zh_male_litiebanzi_mars_bigtts", Gender: "男", Tags: []string{"直率"}},
		{ID: "4305611392398338", Name: "温柔陆辰", LanguageCode: "zh", StyleID: "ICL_df4fc4d1ce4b", Gender: "男", Tags: []string{"奶狗"}},
		{ID: "15998292245506", Name: "深夜播客", LanguageCode: "zh", StyleID: "zh_male_shenyeboke_wvae_bigtts", Gender: "男", Tags: []string{"潇洒"}},
		{ID: "3092232558775554", Name: "甜美小雪", LanguageCode: "zh", StyleID: "ICL_6acf86286e24", Gender: "女", Tags: []string{"可爱"}},
		{ID: "3092321416028418", Name: "清冷阿梦", LanguageCode: "zh", StyleID: "ICL_16cd9a58768e", Gender: "女", Tags: []string{"成熟"}},
		{ID: "1704007725058", Name: "东方浩然", LanguageCode: "zh", StyleID: "zh_male_dongfanghaoran_moon_bigtts", Gender: "男", Tags: []string{"坚定"}},
		{ID: "3092232804622850", Name: "病娇少爷", LanguageCode: "zh", StyleID: "ICL_72afa6c5dc07", Gender: "男", Tags: []string{"疯批"}},
		{ID: "92617757524738", Name: "清爽男大", LanguageCode: "zh", StyleID: "zh_male_junlangxize_mars_bigtts", Gender: "男", Tags: []string{"温柔"}},
		{ID: "1551728731854082", Name: "清朗宇澄", LanguageCode: "zh", StyleID: "ICL_9b3bc6941076", Gender: "男", Tags: []string{"帅气"}},
		{ID: "1615285353850626", Name: "奶音俊少", LanguageCode: "zh", StyleID: "ICL_932b3f52bf3d", Gender: "男", Tags: []string{"奶声奶气"}},
		{ID: "870127902216450", Name: "沉稳皓轩", LanguageCode: "zh", StyleID: "ICL_5a413fbc14fc", Gender: "男", Tags: []string{"磁性"}},
		{ID: "1551957662395650", Name: "温柔俊彦", LanguageCode: "zh", StyleID: "ICL_0ce6ef379e73", Gender: "男", Tags: []string{"善良"}},
	}
}

func (t *DoubaoTTS) GetVoices() []Voice {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]Voice, len(t.voices))
	copy(out, t.voices)
	return out
}

// FindVoiceByID 返回副本指针，避免调用方持有切片内部元素的引用（LoadVoices 可能整体替换切片）
func (t *DoubaoTTS) FindVoiceByID(styleID string) *Voice {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i := range t.voices {
		if t.voices[i].StyleID == styleID || t.voices[i].ID == styleID {
			v := t.voices[i]
			return &v
		}
	}
	return nil
}

func (t *DoubaoTTS) generateDeviceParams() *DeviceParams {
	deviceID := generateRandomID(32)
	webID := generateRandomID(32)
	return &DeviceParams{
		DeviceID: deviceID,
		WebID:    webID,
	}
}

func (t *DoubaoTTS) RotateDeviceParams() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.deviceParams = t.generateDeviceParams()
	log.Printf("[DoubaoTTS] 设备参数已轮换: deviceId=%s, webId=%s", t.deviceParams.DeviceID[:8], t.deviceParams.WebID[:8])
}

func (t *DoubaoTTS) GetDeviceParams() *DeviceParams {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.deviceParams
}

func (t *DoubaoTTS) buildWSURL(speaker string, speechRate float64, pitch float64) string {
	params := url.Values{}
	params.Set("speaker", speaker)
	params.Set("format", DefaultFormat)
	params.Set("speech_rate", strconv.Itoa(int(math.Round(speechRate*100))))
	params.Set("pitch", strconv.Itoa(int(math.Round(pitch*100))))
	params.Set("version_code", strconv.Itoa(DefaultVersionCode))
	params.Set("language", t.config.Language)
	params.Set("device_platform", t.config.Platform)
	params.Set("aid", fmt.Sprintf("%d", t.config.Aid))
	params.Set("real_aid", fmt.Sprintf("%d", t.config.Aid))
	params.Set("pkg_type", "release_version")
	params.Set("pc_version", DefaultPCVersion)
	params.Set("samantha_web", "1")
	params.Set("use-olympus-account", "1")
	params.Set("region", t.config.Region)
	params.Set("sys_region", t.config.Region)

	dp := t.GetDeviceParams()
	if dp != nil {
		params.Set("device_id", dp.DeviceID)
		params.Set("web_id", dp.WebID)
		params.Set("tea_uuid", dp.WebID)
	}
	params.Set("web_tab_id", uuid.New().String())

	return t.config.WSURL + "?" + params.Encode()
}

func (t *DoubaoTTS) buildHeaders() http.Header {
	headers := http.Header{}
	headers.Set("Origin", "https://www.doubao.com")
	headers.Set("Referer", "https://www.doubao.com/")
	headers.Set("Accept-Language", "zh,zh-CN;q=0.9")
	headers.Set("Accept-Encoding", "gzip, deflate")
	headers.Set("Cache-Control", "no-cache")
	headers.Set("User-Agent", t.generateUserAgent())
	if c := t.cookie(); c != "" {
		headers.Set("Cookie", c)
	}
	return headers
}

func (t *DoubaoTTS) generateUserAgent() string {
	chromeVersion := 120 + randomInt(0, 20)
	return fmt.Sprintf("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/%d.0.0.0 Safari/537.36", chromeVersion)
}

type TTSRequest struct {
	Text       string  `json:"text"`
	Speaker    string  `json:"speaker"`
	SpeechRate float64 `json:"speech_rate"`
	Pitch      float64 `json:"pitch"`
}

type TTSResult struct {
	AudioData []byte `json:"audio_data"`
	FilePath  string `json:"file_path"`
	URL       string `json:"url"`
	Duration  int    `json:"duration"`
	Format    string `json:"format"`
}

type wsEvent struct {
	Event   string          `json:"event"`
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Error   string          `json:"error"`
	Data    json.RawMessage `json:"data"`
}

type wsRequest struct {
	Event string `json:"event"`
	Text  string `json:"event_text,omitempty"`
}

func (t *DoubaoTTS) GenerateSpeech(text string, speaker string, speed float64, pitch float64) (*TTSResult, error) {
	if speaker == "" {
		speaker = DefaultVoice
	}
	if speed == 0 {
		speed = DefaultSpeed
	}
	if pitch == 0 {
		pitch = DefaultPitch
	}

	voice := t.FindVoiceByID(speaker)
	styleID := speaker
	if voice != nil {
		styleID = voice.StyleID
	} else {
		if !isValidStyleID(speaker) {
			return nil, &TTSError{Type: "INVALID_VOICE", Message: fmt.Sprintf("无效的发音人ID: %s", speaker)}
		}
	}

	var lastErr error
	for attempt := 0; attempt <= t.config.MaxRetries; attempt++ {
		if attempt > 0 {
			log.Printf("[DoubaoTTS] TTS流生成尝试 %d/%d", attempt+1, t.config.MaxRetries+1)
			t.RotateDeviceParams()
			time.Sleep(time.Duration(attempt*2) * time.Second)
		}

		result, err := t.generateSpeechOnce(text, styleID, speed, pitch)
		if err == nil {
			return result, nil
		}

		lastErr = err
		log.Printf("[DoubaoTTS] 尝试 %d 失败: %v", attempt+1, err)

		if ttsErr, ok := err.(*TTSError); ok {
			if ttsErr.Type == "BLOCKED" {
				log.Printf("[DoubaoTTS] 检测到BLOCK错误，轮换设备参数")
				t.RotateDeviceParams()
			}
			if ttsErr.Type == "RATE_LIMIT" {
				waitTime := time.Duration(attempt+1) * 5 * time.Second
				log.Printf("[DoubaoTTS] 请求频率限制，等待 %v 后重试", waitTime)
				time.Sleep(waitTime)
			}
		}
	}

	return nil, fmt.Errorf("TTS流生成失败，已重试 %d 次: %w", t.config.MaxRetries, lastErr)
}

func (t *DoubaoTTS) generateSpeechOnce(text string, speaker string, speed float64, pitch float64) (*TTSResult, error) {
	if strings.TrimSpace(text) == "" {
		return t.generateSilentAudio()
	}

	timeoutMs := t.config.BaseTimeoutMs + len([]rune(text))*t.config.TimeoutPerCharMs
	timeout := time.Duration(timeoutMs) * time.Millisecond

	doubaoSpeed := mapSpeedToDoubao(speed)

	wsURL := t.buildWSURL(speaker, doubaoSpeed, 0)
	headers := t.buildHeaders()

	log.Printf("[DoubaoTTS] 开始生成语音流: text=%d字, speaker=%s, speed=%.1f, doubaoSpeed=%.2f", len([]rune(text)), speaker, speed, doubaoSpeed)

	dialer := websocket.Dialer{
		HandshakeTimeout: 15 * time.Second,
	}

	conn, resp, err := dialer.Dial(wsURL, headers)
	if err != nil {
		if resp != nil {
			body := ""
			if resp.Body != nil {
				buf := make([]byte, 1024)
				n, _ := resp.Body.Read(buf)
				if n > 0 {
					body = string(buf[:n])
				}
				resp.Body.Close()
			}
			bodyPreview := body
			if len(bodyPreview) > 200 {
				bodyPreview = bodyPreview[:200]
			}
			log.Printf("[DoubaoTTS] WebSocket握手失败: status=%d, body=%s, url=%s", resp.StatusCode, bodyPreview, wsURL[:min(80, len(wsURL))])
		} else {
			log.Printf("[DoubaoTTS] WebSocket连接失败(无HTTP响应): %v, url=%s", err, wsURL[:min(80, len(wsURL))])
		}
		return nil, &TTSError{Type: "CONNECTION_ERROR", Message: fmt.Sprintf("WebSocket连接失败: %v", err)}
	}
	defer conn.Close()

	conn.SetReadLimit(10 * 1024 * 1024)

	// 当前协议：音色/语速通过 URL 参数传递，文本消息只需 event+text
	textReq := map[string]interface{}{
		"event": "text",
		"text":  text,
	}

	var textBuf bytes.Buffer
	textEncoder := json.NewEncoder(&textBuf)
	textEncoder.SetEscapeHTML(false)
	if err := textEncoder.Encode(textReq); err != nil {
		return nil, fmt.Errorf("序列化文本请求失败: %w", err)
	}
	textData := bytes.TrimRight(textBuf.Bytes(), "\n")

	finishReq := map[string]string{"event": "finish"}
	var finishBuf bytes.Buffer
	finishEncoder := json.NewEncoder(&finishBuf)
	finishEncoder.SetEscapeHTML(false)
	if err := finishEncoder.Encode(finishReq); err != nil {
		return nil, fmt.Errorf("序列化完成请求失败: %w", err)
	}
	finishData := bytes.TrimRight(finishBuf.Bytes(), "\n")

	log.Printf("[DoubaoTTS] 发送TTS请求: text=%d字, speaker=%s, speed=%.1f", len([]rune(text)), speaker, speed)

	if err := conn.WriteMessage(websocket.TextMessage, textData); err != nil {
		return nil, &TTSError{Type: "CONNECTION_ERROR", Message: fmt.Sprintf("发送文本请求失败: %v", err)}
	}

	if err := conn.WriteMessage(websocket.TextMessage, finishData); err != nil {
		return nil, &TTSError{Type: "CONNECTION_ERROR", Message: fmt.Sprintf("发送完成请求失败: %v", err)}
	}

	log.Printf("[DoubaoTTS] 发送TTS请求成功，等待响应...")

	// audioChunks 由读协程写入、主协程读取：用互斥锁避免 data race
	// （超时提前返回时读协程可能仍在追加，必须串行化）
	var audioChunks [][]byte
	var audioMu sync.Mutex
	done := make(chan struct{})
	errChan := make(chan error, 1)

	snapshotAudio := func() (chunks [][]byte) {
		audioMu.Lock()
		defer audioMu.Unlock()
		out := make([][]byte, len(audioChunks))
		copy(out, audioChunks)
		return out
	}

	// handleEvent 处理 JSON 事件；返回 true 表示应结束接收（finish/error）
	handleEvent := func(msgData []byte) bool {
		debugf("[DoubaoTTS] 收到事件消息: %s", string(msgData))
		var event wsEvent
		if err := json.Unmarshal(msgData, &event); err != nil {
			log.Printf("[DoubaoTTS] 解析事件失败: %v", err)
			return false
		}

		debugf("[DoubaoTTS] 事件类型=%s, code=%d, msg=%s", event.Event, event.Code, event.Message)

		switch event.Event {
		case "open_success":
			log.Printf("[DoubaoTTS] WebSocket连接成功")
		case "sentence_start":
			log.Printf("[DoubaoTTS] 开始处理句子")
		case "finish":
			log.Printf("[DoubaoTTS] TTS流转换完成")
			return true
		case "synthesis_started":
			log.Printf("[DoubaoTTS] 语音合成开始")
		case "error":
			errCode := event.Code
			errMsg := event.Message
			if event.Error != "" {
				errMsg = event.Error
			}
			log.Printf("[DoubaoTTS] 豆包API错误: code=%d, msg=%s", errCode, errMsg)
			errType := "API_ERROR"
			if errCode == 4001 || strings.Contains(errMsg, "block") || strings.Contains(errMsg, "BLOCK") {
				errType = "BLOCKED"
			} else if errCode == 429 || strings.Contains(errMsg, "rate") || strings.Contains(errMsg, "limit") {
				errType = "RATE_LIMIT"
			}
			select {
			case errChan <- &TTSError{Type: errType, Code: errCode, Message: errMsg}:
			default:
			}
			return true
		default:
			if event.Code != 0 && event.Code != 200 {
				errMsg := event.Message
				if event.Error != "" {
					errMsg = event.Error
				}
				log.Printf("[DoubaoTTS] 收到错误事件: event=%s, code=%d, msg=%s", event.Event, event.Code, errMsg)
				select {
				case errChan <- &TTSError{Type: "API_ERROR", Code: event.Code, Message: errMsg}:
				default:
				}
				return true
			}
			log.Printf("[DoubaoTTS] 收到未知事件: %s", event.Event)
		}
		return false
	}

	go func() {
		defer close(done)
		for {
			msgType, msgData, err := conn.ReadMessage()
			if err != nil {
				if websocket.IsCloseError(err, websocket.CloseNormalClosure) {
					return
				}
				select {
				case errChan <- fmt.Errorf("读取WebSocket消息失败: %w", err):
				default:
				}
				return
			}

			if msgType == websocket.TextMessage {
				if handleEvent(msgData) {
					return
				}
			} else if msgType == websocket.BinaryMessage {
				// 兼容：极少数情况下服务端会把 JSON 事件以二进制帧下发
				if len(msgData) > 0 && msgData[0] == '{' {
					var probe wsEvent
					if err := json.Unmarshal(msgData, &probe); err == nil && probe.Event != "" {
						if handleEvent(msgData) {
							return
						}
						continue
					}
				}
				audioMu.Lock()
				audioChunks = append(audioChunks, msgData)
				audioMu.Unlock()
			}
		}
	}()

	timedOut := false
	select {
	case err := <-errChan:
		return nil, err
	case <-time.After(timeout):
		if len(snapshotAudio()) > 0 {
			log.Printf("[DoubaoTTS] TTS生成超时，但已收到部分音频数据")
			timedOut = true
		} else {
			return nil, &TTSError{Type: "TIMEOUT", Message: "TTS生成整体超时"}
		}
	case <-done:
	}

	if timedOut {
		// 先关闭连接等读协程退出，再读取分片，保证数据完整且无并发读写
		_ = conn.Close()
		<-done
	}

	chunks := snapshotAudio()
	if len(chunks) == 0 {
		return nil, &TTSError{Type: "NO_AUDIO", Message: "未接收到音频数据"}
	}

	total := 0
	for _, chunk := range chunks {
		total += len(chunk)
	}
	allAudio := make([]byte, 0, total)
	for _, chunk := range chunks {
		allAudio = append(allAudio, chunk...)
	}

	log.Printf("[DoubaoTTS] TTS音频流生成成功，总大小: %d bytes", len(allAudio))

	isMP3 := isMP3Data(allAudio)
	isAAC := isAACData(allAudio)

	var finalAudio []byte
	var format string

	if isMP3 {
		finalAudio = allAudio
		format = "mp3"
	} else if isAAC {
		mp3Data, err := t.convertAACToMP3(allAudio)
		if err != nil {
			log.Printf("[DoubaoTTS] AAC转MP3失败: %v，保存原始AAC", err)
			finalAudio = allAudio
			format = "aac"
		} else {
			finalAudio = mp3Data
			format = "mp3"
		}
	} else {
		mp3Data, err := t.convertAACToMP3(allAudio)
		if err != nil {
			finalAudio = allAudio
			format = "bin"
		} else {
			finalAudio = mp3Data
			format = "mp3"
		}
	}

	result := &TTSResult{
		AudioData: finalAudio,
		Format:    format,
	}

	if t.config.OutputDir != "" {
		if err := os.MkdirAll(t.config.OutputDir, 0755); err != nil {
			return nil, fmt.Errorf("创建输出目录失败: %w", err)
		}

		hash := md5.Sum([]byte(text + speaker + fmt.Sprintf("%.1f", speed)))
		filename := fmt.Sprintf("tts_%s.%s", hex.EncodeToString(hash[:])[:12], format)
		filePath := filepath.Join(t.config.OutputDir, filename)

		if err := os.WriteFile(filePath, finalAudio, 0644); err != nil {
			return nil, fmt.Errorf("保存音频文件失败: %w", err)
		}

		result.FilePath = filePath
		log.Printf("[DoubaoTTS] 音频文件保存成功: %s", filePath)
	}

	return result, nil
}

func (t *DoubaoTTS) generateSilentAudio() (*TTSResult, error) {
	log.Printf("[DoubaoTTS] 生成静音音频")

	silentMP3 := generateSilentMP3()

	result := &TTSResult{
		AudioData: silentMP3,
		Format:    "mp3",
	}

	if t.config.OutputDir != "" {
		if err := os.MkdirAll(t.config.OutputDir, 0755); err != nil {
			return nil, fmt.Errorf("创建输出目录失败: %w", err)
		}

		filename := fmt.Sprintf("silent_%d.mp3", time.Now().UnixNano())
		filePath := filepath.Join(t.config.OutputDir, filename)

		if err := os.WriteFile(filePath, silentMP3, 0644); err != nil {
			return nil, fmt.Errorf("保存静音文件失败: %w", err)
		}

		result.FilePath = filePath
	}

	return result, nil
}

func (t *DoubaoTTS) convertAACToMP3(aacData []byte) ([]byte, error) {
	ffmpegPath := t.config.FFmpegPath
	if ffmpegPath == "" {
		var err error
		ffmpegPath, err = exec.LookPath("ffmpeg")
		if err != nil {
			return nil, fmt.Errorf("FFmpeg 未找到: %w", err)
		}
	}

	tmpAAC, err := os.CreateTemp("", "doubao_*.aac")
	if err != nil {
		return nil, fmt.Errorf("创建临时文件失败: %w", err)
	}
	defer os.Remove(tmpAAC.Name())

	if _, err := tmpAAC.Write(aacData); err != nil {
		tmpAAC.Close()
		return nil, fmt.Errorf("写入AAC数据失败: %w", err)
	}
	tmpAAC.Close()

	tmpMP3, err := os.CreateTemp("", "doubao_*.mp3")
	if err != nil {
		return nil, fmt.Errorf("创建临时MP3文件失败: %w", err)
	}
	tmpMP3.Close()
	defer os.Remove(tmpMP3.Name())

	cmd := exec.Command(ffmpegPath,
		"-y",
		"-i", tmpAAC.Name(),
		"-ar", "24000",
		"-ac", "1",
		"-codec:a", "libmp3lame",
		"-b:a", "32k",
		tmpMP3.Name(),
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("FFmpeg转码失败: %w, output: %s", err, string(output))
	}

	mp3Data, err := os.ReadFile(tmpMP3.Name())
	if err != nil {
		return nil, fmt.Errorf("读取MP3文件失败: %w", err)
	}

	if len(mp3Data) == 0 {
		return nil, fmt.Errorf("转码后文件为空")
	}

	log.Printf("[DoubaoTTS] 转码成功: AAC(%d) -> MP3(%d)", len(aacData), len(mp3Data))
	return mp3Data, nil
}

func isMP3Data(data []byte) bool {
	if len(data) < 3 {
		return false
	}
	// ID3 标签
	if data[0] == 0x49 && data[1] == 0x44 && data[2] == 0x33 {
		return true
	}
	// MP3 帧同步（11 位 0xFFE），排除 ADTS AAC（12 位同步字 0xFFF，第二字节 0xF0/0xF8 模式）
	if data[0] == 0xFF && (data[1]&0xE0) == 0xE0 {
		if data[1]&0xF6 == 0xF0 {
			return false // ADTS AAC 帧头
		}
		return true
	}
	return false
}

func isAACData(data []byte) bool {
	if len(data) < 4 {
		return false
	}
	// MP4/M4A 容器（00 00 00 20 + ftyp）
	if data[0] == 0x00 && data[1] == 0x00 && data[2] == 0x00 && data[3] == 0x20 {
		return true
	}
	if len(data) > 8 && data[4] == 0x66 && data[5] == 0x74 && data[6] == 0x79 && data[7] == 0x70 {
		return true
	}
	// ADTS AAC：同步字 0xFFF（第二字节 0xF0|版本位|0|保护位，掩码 0xF6 == 0xF0）
	if data[0] == 0xFF && (data[1]&0xF6) == 0xF0 {
		return true
	}
	return false
}

func isValidStyleID(id string) bool {
	return strings.HasPrefix(id, "zh_") || strings.HasPrefix(id, "ICL_")
}

func mapSpeedToDoubao(speed float64) float64 {
	if speed <= 0 {
		return 0
	}
	result := speed - 1.0
	if result < -1.0 {
		result = -1.0
	}
	if result > 1.0 {
		result = 1.0
	}
	return result
}

func generateRandomID(length int) string {
	b := make([]byte, length)
	rand.Read(b)
	return hex.EncodeToString(b)[:length]
}

func randomInt(min, max int) int {
	b := make([]byte, 4)
	rand.Read(b)
	n := int(b[0])<<24 | int(b[1])<<16 | int(b[2])<<8 | int(b[3])
	if n < 0 {
		n = -n
	}
	return min + n%(max-min+1)
}

func generateSilentMP3() []byte {
	return []byte{
		0xFF, 0xFB, 0x90, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00,
	}
}

func LoadVoicesFromFile(path string) ([]Voice, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取语音文件失败: %w", err)
	}

	var voiceData struct {
		Voices []Voice `json:"voices"`
	}
	if err := json.Unmarshal(data, &voiceData); err != nil {
		return nil, fmt.Errorf("解析语音文件失败: %w", err)
	}

	return voiceData.Voices, nil
}

func (t *DoubaoTTS) LoadVoices(path string) error {
	voices, err := LoadVoicesFromFile(path)
	if err != nil {
		return err
	}
	t.mu.Lock()
	t.voices = voices
	t.mu.Unlock()
	return nil
}

func (t *DoubaoTTS) SetCookie(cookie string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.config.Cookie = cookie
}

func (t *DoubaoTTS) GetConfig() TTSConfig {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.config
}

// cookie 读取当前 Cookie（SetCookie 会并发改写，必须加锁）
func (t *DoubaoTTS) cookie() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.config.Cookie
}

func (t *DoubaoTTS) TestConnection() error {
	wsURL := t.buildWSURL("zh_female_wenroutaozi_uranus_bigtts", 0, 0)
	headers := t.buildHeaders()

	dialer := websocket.Dialer{
		HandshakeTimeout: 15 * time.Second,
	}

	conn, resp, err := dialer.Dial(wsURL, headers)
	if err != nil {
		if resp != nil {
			body := ""
			if resp.Body != nil {
				buf := make([]byte, 1024)
				n, _ := resp.Body.Read(buf)
				if n > 0 {
					body = string(buf[:n])
				}
				resp.Body.Close()
			}
			if strings.Contains(body, "710020202") {
				return fmt.Errorf("Cookie无效或已过期(IP不匹配)，请在NAS网络环境下登录豆包获取Cookie")
			}
			return fmt.Errorf("WebSocket握手失败(status=%d): %s", resp.StatusCode, body[:min(len(body), 200)])
		}
		return fmt.Errorf("WebSocket连接失败: %v", err)
	}
	conn.Close()
	return nil
}
