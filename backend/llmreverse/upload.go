// 豆包 PDF / 文档附件上传（ImageX 五步链路 + 10052 附件消息）。
//
// 协议与实现参考私有仓库 John-L-CN/llm-web-reverse（MIT License, Copyright (c) 2026 John-L-CN）
// examples/doubao_file_upload.py 与 docs/05-doubao-pdf-upload.md，校准提交 ce83dffefbbeb8b8defb7c4a7618906694750812。
// 协议参考（独立 Go 实现，未直接复制源码）：WeeZHnMin/nibchat（MIT, Copyright (c) 2026 WeeZHnMin）、
// iJetLi/dsh-providers-hub（MIT, Copyright (c) 2026 Jet）、sanshidi/doubao-web-mcp（Apache-2.0, Copyright 2026 sanshidi，
// 含上游 doubao2api NOTICE）。许可证全文见 THIRD_PARTY_NOTICES.md。

package llmreverse

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	doubaoTopPath       = "/top/v1"
	doubaoPreparePath   = "/alice/resource/prepare_upload"
	doubaoPreHandlePath = "/alice/message/pre_handle_v2_without_conv"
	imageXRegion        = "cn-north-1"
	imageXService       = "imagex"
	imageXVersion       = "2018-08-01"
	doubaoMaxFileBytes  = 60 << 20
)

// FileInput 待上传的一个文件（字节内容与原文件名）。
type FileInput struct {
	Name string
	Data []byte
}

type uploadedFileItem struct {
	identifier string
	uri        string
	name       string
	size       int
}

type doubaoUploadBatch struct {
	localMessageID string
	items          []uploadedFileItem
}

var tosUploadHostSuffixes = []string{
	".snssdk.com", ".vodupload.com", ".bytedance.com", ".bytedance.net",
	".bytedanceapi.com", ".byteimg.com", ".volces.com", ".volcengineapi.com", ".doubao.com",
}

func sha256HexOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func md5HexOf(data []byte) string {
	sum := md5.Sum(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256Bytes(key, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(data)
	return mac.Sum(nil)
}

// signImageXRequest 生成 ImageX 网关 AWS SigV4 请求头与排序编码后的 query。
// GET 用空串 sha256 且不签 x-amz-content-sha256；POST 签 x-amz-content-sha256。
func signImageXRequest(method string, queryPairs [][2]string, accessKey, secretKey, sessionToken string, body []byte, now time.Time) (string, http.Header) {
	nowUTC := now.UTC()
	amzDate := nowUTC.Format("20060102T150405Z")
	dateStamp := nowUTC.Format("20060102")
	payloadHash := sha256HexOf(body)

	type kv struct{ k, v string }
	encoded := make([]kv, len(queryPairs))
	for i, p := range queryPairs {
		encoded[i] = kv{encodeRFC3986(p[0]), encodeRFC3986(p[1])}
	}
	sort.Slice(encoded, func(i, j int) bool {
		if encoded[i].k != encoded[j].k {
			return encoded[i].k < encoded[j].k
		}
		return encoded[i].v < encoded[j].v
	})
	qParts := make([]string, len(encoded))
	for i, e := range encoded {
		qParts[i] = e.k + "=" + e.v
	}
	canonicalQuery := strings.Join(qParts, "&")

	type hkv struct{ k, v string }
	headersToSign := []hkv{{"x-amz-date", amzDate}, {"x-amz-security-token", sessionToken}}
	if strings.ToUpper(method) == http.MethodPost {
		headersToSign = append(headersToSign, hkv{"x-amz-content-sha256", payloadHash})
	}
	sort.Slice(headersToSign, func(i, j int) bool { return headersToSign[i].k < headersToSign[j].k })
	var ch strings.Builder
	signedNames := make([]string, len(headersToSign))
	for i, h := range headersToSign {
		ch.WriteString(h.k + ":" + h.v + "\n")
		signedNames[i] = h.k
	}
	signedHeaders := strings.Join(signedNames, ";")
	canonicalRequest := strings.Join([]string{strings.ToUpper(method), doubaoTopPath, canonicalQuery, ch.String(), signedHeaders, payloadHash}, "\n")
	scope := dateStamp + "/" + imageXRegion + "/" + imageXService + "/aws4_request"
	stringToSign := strings.Join([]string{"AWS4-HMAC-SHA256", amzDate, scope, sha256HexOf([]byte(canonicalRequest))}, "\n")

	kDate := hmacSHA256Bytes([]byte("AWS4"+secretKey), []byte(dateStamp))
	kRegion := hmacSHA256Bytes(kDate, []byte(imageXRegion))
	kService := hmacSHA256Bytes(kRegion, []byte(imageXService))
	kSigning := hmacSHA256Bytes(kService, []byte("aws4_request"))
	signature := hex.EncodeToString(hmacSHA256Bytes(kSigning, []byte(stringToSign)))

	hdrs := http.Header{}
	hdrs.Set("Authorization", fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s", accessKey, scope, signedHeaders, signature))
	hdrs.Set("x-amz-date", amzDate)
	hdrs.Set("x-amz-security-token", sessionToken)
	hdrs.Set("User-Agent", "Mozilla/5.0")
	if strings.ToUpper(method) == http.MethodPost {
		hdrs.Set("x-amz-content-sha256", payloadHash)
		hdrs.Set("Content-Type", "application/json")
	}
	return canonicalQuery, hdrs
}

// validateTOSUploadHost 校验 ApplyImageUpload 返回的上传主机，防 SSRF。
func validateTOSUploadHost(raw string) (string, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" || strings.ContainsAny(trimmed, " \t\r\n\\") {
		return "", fmt.Errorf("非法 TOS 上传主机: %q", raw)
	}
	if !strings.Contains(trimmed, "://") {
		trimmed = "https://" + trimmed
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme != "https" {
		return "", errors.New("TOS 上传主机必须使用 https")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", errors.New("TOS 上传主机不允许携带认证信息、路径参数或 fragment")
	}
	if p := u.Port(); p != "" && p != "443" {
		return "", errors.New("TOS 上传主机端口只能是默认 443")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return "", errors.New("非法 TOS 上传主机名")
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return "", errors.New("TOS 上传主机不能是 IP 字面量")
	}
	for _, r := range host {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '-') {
			return "", errors.New("TOS 上传主机包含非法字符")
		}
	}
	for _, suffix := range tosUploadHostSuffixes {
		if strings.HasSuffix(host, suffix) {
			return host, nil
		}
	}
	return "", fmt.Errorf("TOS 上传主机不在允许的后缀白名单内: %s", host)
}

func encodeStoreURIPath(raw string) (string, error) {
	if raw == "" || strings.ContainsAny(raw, "?#\\") {
		return "", errors.New("非法 StoreUri")
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("StoreUri 含控制字符")
		}
	}
	segs := strings.Split(raw, "/")
	out := make([]string, len(segs))
	for i, s := range segs {
		if s == "" || s == "." || s == ".." {
			return "", errors.New("StoreUri 含空段或相对路径段")
		}
		out[i] = encodeRFC3986(s)
	}
	return strings.Join(out, "/"), nil
}

func doUploadJSON(ctx context.Context, client *http.Client, method, url string, hdrs http.Header, body []byte, timeout time.Duration, label string) (map[string]any, error) {
	ctxReq, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctxReq, method, url, reader)
	if err != nil {
		return nil, fmt.Errorf("%s 构造请求失败: %w", label, err)
	}
	for k, vals := range hdrs {
		for _, v := range vals {
			req.Header.Add(k, v)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s 请求失败: %w", label, err)
	}
	defer resp.Body.Close()
	text := readLimitedBody(resp.Body, 4<<20)
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("%s 鉴权失败（HTTP %d）：豆包 Cookie 失效或被拒绝", label, resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%s HTTP %d：%s", label, resp.StatusCode, shortenRunes(text, 180))
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(text), &obj); err != nil || obj == nil {
		return nil, fmt.Errorf("%s 响应不是合法 JSON：%s", label, shortenRunes(text, 160))
	}
	return obj, nil
}

func checkDoubaoEnvelopeCode(obj map[string]any, label string) error {
	code := intVal(obj["code"])
	if code != 0 {
		msg := strVal(obj["msg"])
		if msg == "" {
			msg = strVal(obj["message"])
		}
		if code >= 710000000 {
			return errors.New(doubaoLoginHint(code, msg))
		}
		return fmt.Errorf("%s 业务错误（code=%d）：%s", label, code, msg)
	}
	if meta := asMap(obj["ResponseMetadata"]); meta != nil {
		if e := asMap(meta["Error"]); e != nil && (strVal(e["Code"]) != "" || e["CodeN"] != nil) {
			return fmt.Errorf("%s 网关错误（%s / %v）：%s", label, strVal(e["Code"]), e["CodeN"], shortenRunes(strVal(e["Message"]), 180))
		}
	}
	return nil
}

func uploadDoubaoDocuments(ctx context.Context, cookie, baseURL string, files []FileInput, tosBaseURLOverride string) (*doubaoUploadBatch, error) {
	if len(files) == 0 {
		return nil, errors.New("上传文件列表不能为空")
	}
	baseURL = strings.TrimRight(baseURL, "/")
	client := &http.Client{}

	// 第 1 步：同一资源类型（文档 resource_type=1）整批只调一次 prepare_upload。
	prepBody, _ := json.Marshal(map[string]any{"tenant_id": "5", "scene_id": "5", "resource_type": 1})
	prepHdrs := http.Header{}
	for k, v := range buildDoubaoHeaders(cookie) {
		prepHdrs.Set(k, v)
	}
	prepHdrs.Set("Content-Type", "application/json")
	prepHdrs.Set("Accept", "*/*")
	prepObj, err := doUploadJSON(ctx, client, http.MethodPost, baseURL+doubaoPreparePath+"?"+doubaoDesktopAPIQuery(cookie), prepHdrs, prepBody, 30*time.Second, "prepare_upload")
	if err != nil {
		return nil, err
	}
	if err := checkDoubaoEnvelopeCode(prepObj, "prepare_upload"); err != nil {
		return nil, err
	}
	data := asMap(prepObj["data"])
	token := asMap(data["upload_auth_token"])
	serviceID := strVal(data["service_id"])
	ak, sk, st := strVal(token["access_key"]), strVal(token["secret_key"]), strVal(token["session_token"])
	if serviceID == "" || ak == "" || sk == "" || st == "" {
		return nil, errors.New("prepare_upload 响应缺少 service_id 或完整 STS 凭证")
	}

	localMessageID := uuid.NewString()
	preGenerateID := ""
	batch := &doubaoUploadBatch{localMessageID: localMessageID}

	for _, f := range files {
		if len(f.Data) == 0 {
			return nil, fmt.Errorf("上传文件为空: %s", f.Name)
		}
		if len(f.Data) > doubaoMaxFileBytes {
			return nil, fmt.Errorf("文件超过 60MB 上限: %s", f.Name)
		}
		name := strings.TrimSpace(f.Name)
		if name == "" {
			name = "document.pdf"
		}
		ext := ""
		if idx := strings.LastIndex(name, "."); idx >= 0 {
			ext = strings.ToLower(name[idx:])
		}
		size := len(f.Data)
		md5Hex := md5HexOf(f.Data)
		crcHex := fmt.Sprintf("%08x", crc32.ChecksumIEEE(f.Data))
		identifier := uuid.NewString()

		// 第 2 步：ApplyImageUpload（SigV4 GET，不带 Cookie）
		applyPairs := [][2]string{
			{"Action", "ApplyImageUpload"}, {"Version", imageXVersion},
			{"ServiceId", serviceID}, {"NeedFallback", "true"},
			{"FileSize", fmt.Sprintf("%d", size)}, {"FileExtension", ext}, {"s", uuid.NewString()[:10]},
		}
		aQS, aHdrs := signImageXRequest(http.MethodGet, applyPairs, ak, sk, st, nil, time.Now())
		aObj, err := doUploadJSON(ctx, client, http.MethodGet, baseURL+doubaoTopPath+"?"+aQS, aHdrs, nil, 30*time.Second, "ApplyImageUpload")
		if err != nil {
			return nil, err
		}
		if err := checkDoubaoEnvelopeCode(aObj, "ApplyImageUpload"); err != nil {
			return nil, err
		}
		addr := asMap(asMap(aObj["Result"])["UploadAddress"])
		storeInfos := asSlice(addr["StoreInfos"])
		if len(storeInfos) == 0 || strVal(addr["SessionKey"]) == "" {
			return nil, errors.New("ApplyImageUpload 响应缺少 StoreInfos 或 SessionKey")
		}
		storeInfo := asMap(storeInfos[0])
		storeURI := strVal(storeInfo["StoreUri"])
		tosAuth := strVal(storeInfo["Auth"])
		sessionKey := strVal(addr["SessionKey"])
		if storeURI == "" || tosAuth == "" {
			return nil, errors.New("ApplyImageUpload 未返回 StoreUri 或 Auth")
		}
		hosts := asSlice(addr["UploadHosts"])
		tosURL := ""
		if tosBaseURLOverride != "" {
			tosURL = strings.TrimRight(tosBaseURLOverride, "/") + "/upload/v1/" + storeURI
		} else {
			rawHost := "tos-mya2lf.vodupload.com"
			if len(hosts) > 0 && strVal(hosts[0]) != "" {
				rawHost = strVal(hosts[0])
			}
			host, err := validateTOSUploadHost(rawHost)
			if err != nil {
				return nil, err
			}
			encURI, err := encodeStoreURIPath(storeURI)
			if err != nil {
				return nil, err
			}
			tosURL = "https://" + host + "/upload/v1/" + encURI
		}

		// 第 3 步：TOS 直传原始字节（HTTP 200 里 code=2000 才算成功）
		tosHdrs := http.Header{}
		tosHdrs.Set("Authorization", tosAuth)
		tosHdrs.Set("content-crc32", crcHex)
		tosHdrs.Set("Content-Type", "application/octet-stream")
		tosHdrs.Set("Content-Disposition", `attachment; filename="undefined"`)
		tosHdrs.Set("Referer", DoubaoBaseURL+"/")
		tObj, err := doUploadJSON(ctx, client, http.MethodPost, tosURL, tosHdrs, f.Data, 120*time.Second, "TOS 直传")
		if err != nil {
			return nil, err
		}
		tosCode := intVal(tObj["code"])
		if tosCode != 2000 && tosCode != 0 {
			return nil, fmt.Errorf("TOS 上传被拒（code=%d）：%s", tosCode, shortenRunes(strVal(tObj["message"]), 160))
		}

		// 第 4 步：CommitImageUpload（SigV4 POST）
		commitPairs := [][2]string{{"Action", "CommitImageUpload"}, {"Version", imageXVersion}, {"ServiceId", serviceID}}
		commitBody, _ := json.Marshal(map[string]any{"SessionKey": sessionKey})
		cQS, cHdrs := signImageXRequest(http.MethodPost, commitPairs, ak, sk, st, commitBody, time.Now())
		cObj, err := doUploadJSON(ctx, client, http.MethodPost, baseURL+doubaoTopPath+"?"+cQS, cHdrs, commitBody, 30*time.Second, "CommitImageUpload")
		if err != nil {
			return nil, err
		}
		if err := checkDoubaoEnvelopeCode(cObj, "CommitImageUpload"); err != nil {
			return nil, err
		}
		results := asSlice(asMap(cObj["Result"])["Results"])
		uriStatus := int64(0)
		if len(results) > 0 {
			uriStatus = intVal(asMap(results[0])["UriStatus"])
		}
		if uriStatus != 2000 {
			return nil, fmt.Errorf("CommitImageUpload 拒收对象（UriStatus=%d）", uriStatus)
		}

		// 第 5 步：pre_handle 登记 uri 与 identifier，链式回传 pre_generate_id
		ph := map[string]any{
			"uplink_entity": map[string]any{
				"entity_type": 1,
				"entity_content": map[string]any{
					"file": map[string]any{
						"file_name": name, "key": storeURI, "md5": md5Hex, "file_type": 1,
						"image": map[string]any{"key": storeURI}, "size": size,
					},
				},
				"identifier": identifier,
			},
			"bot_id":           doubaoBotID,
			"local_message_id": localMessageID,
		}
		if preGenerateID != "" {
			ph["pre_generate_id"] = preGenerateID
		}
		phBody, _ := json.Marshal(ph)
		phObj, err := doUploadJSON(ctx, client, http.MethodPost, baseURL+doubaoPreHandlePath+"?"+doubaoDesktopAPIQuery(cookie), prepHdrs, phBody, 30*time.Second, "pre_handle")
		if err != nil {
			return nil, err
		}
		if err := checkDoubaoEnvelopeCode(phObj, "pre_handle"); err != nil {
			return nil, err
		}
		if nextPG := strVal(asMap(phObj["data"])["pre_generate_id"]); nextPG != "" {
			preGenerateID = nextPG
		}

		batch.items = append(batch.items, uploadedFileItem{identifier: identifier, uri: storeURI, name: name, size: size})
	}
	return batch, nil
}

func buildDoubaoBodyWithFiles(prompt, model string, batch *doubaoUploadBatch) map[string]any {
	body := buildDoubaoBody(prompt, model)
	cid := uuid.NewString()
	asMap(body["option"])["collect_id"] = cid
	asMap(body["ext"])["collection_id"] = cid

	atts := make([]any, 0, len(batch.items))
	for _, item := range batch.items {
		atts = append(atts, map[string]any{
			"type":       3,
			"identifier": item.identifier,
			"file": map[string]any{
				"uri": item.uri, "url": "", "file_type": 0, "name": item.name, "size": item.size,
			},
			"parse_state":   1,
			"review_state":  1,
			"upload_status": 1,
			"progress":      100,
			"src":           "",
		})
	}
	attBlock := map[string]any{
		"block_type": 10052,
		"content": map[string]any{
			"attachment_block": map[string]any{"attachments": atts},
			"pc_event_block":   "",
		},
		"block_id":      uuid.NewString(),
		"parent_id":     "",
		"meta_info":     []any{},
		"extra_info":    map[string]any{},
		"append_fields": []any{},
	}
	messages := asSlice(body["messages"])
	textMsg := asMap(messages[0])
	if blocks := asSlice(textMsg["content_block"]); len(blocks) > 0 {
		if blk := asMap(blocks[0]); blk != nil {
			blk["extra_info"] = map[string]any{}
		}
	}
	attMsg := map[string]any{
		"local_message_id": batch.localMessageID,
		"content_block":    []any{attBlock},
		"message_status":   0,
	}
	body["messages"] = []any{attMsg, textMsg}
	return body
}

func doubaoDesktopAPIQuery(cookie string) string {
	deviceID := doubaoCookieValue(cookie, "device_id")
	if deviceID == "" {
		deviceID = fmt.Sprintf("%d", 7_000_000_000_000_000+fnv1a64("device:"+cookie)%2_000_000_000_000_000)
	}
	webID := doubaoCookieValue(cookie, "web_id")
	if webID == "" {
		webID = fmt.Sprintf("%d", 7_000_000_000_000_000_000+fnv1a64("web:"+cookie)%2_000_000_000_000_000_000)
	}
	teaUUID := doubaoCookieValue(cookie, "tea_uuid")
	if teaUUID == "" {
		teaUUID = deviceID
	}
	fp := doubaoCookieValue(cookie, "s_v_web_id")
	if fp == "" {
		fp = "verify_" + deviceID
	}
	pairs := [][2]string{
		{"aid", doubaoAID}, {"real_aid", doubaoAID}, {"version_code", doubaoVersionCode},
		{"pkg_type", "release_version"}, {"pc_version", doubaoVersion},
		{"chromium_version", doubaoChromiumVersion}, {"runtime_version", doubaoRuntimeVersion},
		{"client_platform", "pc_client"}, {"device_platform", "web"},
		{"doubao_device_platform", "desktop"}, {"web_platform", "desktop"},
		{"channel", "win"}, {"language", "zh"}, {"region", "CN"}, {"sys_region", "CN"},
		{"tz_name", "Asia/Shanghai"}, {"samantha_web", "1"}, {"use-olympus-account", "1"},
		{"device_id", deviceID}, {"tea_uuid", teaUUID}, {"web_id", webID},
		{"fp", fp}, {"web_tab_id", uuid.NewString()},
	}
	if msToken := doubaoCookieValue(cookie, "msToken"); msToken != "" {
		pairs = append(pairs, [2]string{"msToken", msToken})
	}
	encoded := make([]string, 0, len(pairs))
	for _, kv := range pairs {
		encoded = append(encoded, encodeRFC3986(kv[0])+"="+encodeRFC3986(kv[1]))
	}
	return strings.Join(encoded, "&")
}
