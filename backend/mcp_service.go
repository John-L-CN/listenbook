package main

// 小智 AI / MCP 与公开播放接口的领域服务层
//
// 职责：
//   1. 绘本专辑与章节查询、中文语音友好的模糊匹配（支持「专辑+章节」连读检索）。
//   2. 播放目标解析（关键词 / 专辑+集数 / 续播 / 随机 / 上下一集）与进度更新。
//   3. 严格限定本地 data/audio/ 的安全文件解析，杜绝 SSRF 与路径穿越。

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/listenbook/backend/models"
	"gorm.io/gorm"
)

// audioDataDir 可选音频目录覆写；留空时自动跟随 dataPath("audio")，兼顾 DATA_DIR 与单测隔离
var audioDataDir string

func resolveAudioFilePath(filename string) string {
	base := filepath.Base(filename)
	if audioDataDir != "" {
		return filepath.Join(audioDataDir, base)
	}
	return dataPath("audio", base)
}

// OpenAlbumSummary 对外暴露的绘本专辑摘要
type OpenAlbumSummary struct {
	ID           uint   `json:"id"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	CoverPath    string `json:"cover_path"`
	CoverURL     string `json:"cover_url"`
	ChapterCount int    `json:"chapter_count"`
	CreatedAt    int64  `json:"created_at"`
	UpdatedAt    int64  `json:"updated_at"`
}

// OpenChapterRef 轻量章节引用（用于目录、上下集与候选列表）
type OpenChapterRef struct {
	ID        uint   `json:"id"`
	AlbumID   uint   `json:"album_id"`
	Title     string `json:"title"`
	Duration  int    `json:"duration"`
	SortOrder int    `json:"sort_order"`
	Index     int    `json:"index"`
	AudioURL  string `json:"audio_url"`
	StreamURL string `json:"stream_url"`
	MimeType  string `json:"mime_type"`
}

// OpenChapterDetail 完整章节详情（含播放进度与文件大小）
type OpenChapterDetail struct {
	OpenChapterRef
	TotalChapters int    `json:"total_chapters"`
	FilePath      string `json:"file_path"`
	SizeBytes     int64  `json:"size_bytes"`
	Progress      int    `json:"progress"`
}

// OpenChapterCandidate 搜索/播放返回的候选项
type OpenChapterCandidate struct {
	OpenChapterRef
	AlbumTitle    string `json:"album_title"`
	TotalChapters int    `json:"total_chapters"`
	Score         int    `json:"score,omitempty"`
}

// OpenPlayResult 播放解析结果
type OpenPlayResult struct {
	Album       OpenAlbumSummary       `json:"album"`
	Chapter     OpenChapterDetail      `json:"chapter"`
	PrevChapter *OpenChapterRef        `json:"prev_chapter,omitempty"`
	NextChapter *OpenChapterRef        `json:"next_chapter,omitempty"`
	Candidates  []OpenChapterCandidate `json:"candidates,omitempty"`
}

// PlayQuery 统一播放查询条件
type PlayQuery struct {
	Query        string
	ChapterID    uint
	AlbumID      uint
	AlbumTitle   string
	ChapterTitle string
	Index        int
	Random       bool
	Resume       bool
}

// requestBaseURL 推导当前请求的对外根地址（优先后台配置的 Public Base URL）
func requestBaseURL(c *gin.Context) string {
	if base, _ := resolvedMCPPublicBaseURL(); base != "" {
		return base
	}
	if c == nil || c.Request == nil {
		return ""
	}
	host := firstHeaderValue(c.GetHeader("X-Forwarded-Host"))
	if host == "" {
		host = strings.TrimSpace(c.Request.Host)
	}
	if host == "" {
		return ""
	}
	scheme := strings.ToLower(firstHeaderValue(c.GetHeader("X-Forwarded-Proto")))
	if scheme != "http" && scheme != "https" {
		if c.Request.TLS != nil {
			scheme = "https"
		} else {
			scheme = "http"
		}
	}
	return scheme + "://" + strings.TrimRight(host, "/")
}

func firstHeaderValue(raw string) string {
	if raw == "" {
		return ""
	}
	first, _, _ := strings.Cut(raw, ",")
	return strings.TrimSpace(first)
}

// buildPublicURL 将相对路径拼成完整 URL；baseURL 为空时保留相对路径
func buildPublicURL(baseURL, relPath string) string {
	if relPath == "" {
		return ""
	}
	if strings.HasPrefix(relPath, "http://") || strings.HasPrefix(relPath, "https://") {
		return relPath
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return relPath
	}
	return base + "/" + strings.TrimLeft(relPath, "/")
}

func clampLimit(limit, def, max int) int {
	if limit <= 0 {
		return def
	}
	if limit > max {
		return max
	}
	return limit
}

// ---- 书库加载与索引 ----

type librarySnapshot struct {
	albums          []models.Album
	albumByID       map[uint]models.Album
	chaptersByAlbum map[uint][]models.Chapter
	allChapters     []models.Chapter
}

func loadLibrarySnapshot() (*librarySnapshot, error) {
	if db == nil {
		return nil, errors.New("数据库尚未初始化")
	}
	var albums []models.Album
	if err := db.Order("created_at DESC").Find(&albums).Error; err != nil {
		return nil, err
	}
	albumByID := make(map[uint]models.Album, len(albums))
	for i := range albums {
		fillDefaultCover(&albums[i])
		albumByID[albums[i].ID] = albums[i]
	}

	var rawChapters []models.Chapter
	if err := db.Order("album_id ASC, sort_order ASC, id ASC").Find(&rawChapters).Error; err != nil {
		return nil, err
	}

	chaptersByAlbum := make(map[uint][]models.Chapter, len(albums))
	allChapters := make([]models.Chapter, 0, len(rawChapters))
	for _, ch := range rawChapters {
		// 过滤所属专辑已被软删除的孤儿章节
		if _, ok := albumByID[ch.AlbumID]; !ok {
			continue
		}
		chaptersByAlbum[ch.AlbumID] = append(chaptersByAlbum[ch.AlbumID], ch)
		allChapters = append(allChapters, ch)
	}

	return &librarySnapshot{
		albums:          albums,
		albumByID:       albumByID,
		chaptersByAlbum: chaptersByAlbum,
		allChapters:     allChapters,
	}, nil
}

func buildAlbumSummary(baseURL string, album models.Album, chapterCount int) OpenAlbumSummary {
	fillDefaultCover(&album)
	return OpenAlbumSummary{
		ID:           album.ID,
		Title:        album.Title,
		Description:  album.Description,
		CoverPath:    album.CoverPath,
		CoverURL:     buildPublicURL(baseURL, album.CoverPath),
		ChapterCount: chapterCount,
		CreatedAt:    album.CreatedAt,
		UpdatedAt:    album.UpdatedAt,
	}
}

func buildChapterRef(baseURL string, ch models.Chapter, index int) OpenChapterRef {
	mimeType := "audio/mpeg"
	if ch.FilePath != "" {
		mimeType = audioContentType(filepath.Ext(ch.FilePath))
	}
	return OpenChapterRef{
		ID:        ch.ID,
		AlbumID:   ch.AlbumID,
		Title:     ch.Title,
		Duration:  ch.Duration,
		SortOrder: ch.SortOrder,
		Index:     index,
		AudioURL:  buildPublicURL(baseURL, ch.FilePath),
		StreamURL: buildPublicURL(baseURL, fmt.Sprintf("/api/open/chapters/%d/stream", ch.ID)),
		MimeType:  mimeType,
	}
}

func chapterFileSize(ch models.Chapter) int64 {
	if ch.FilePath == "" {
		return 0
	}
	info, err := os.Stat(resolveAudioFilePath(ch.FilePath))
	if err != nil {
		return 0
	}
	return info.Size()
}

func chapterProgressValue(chapterID uint) int {
	if db == nil {
		return 0
	}
	var p models.PlayProgress
	if err := db.Where("chapter_id = ?", chapterID).First(&p).Error; err != nil {
		return 0
	}
	return p.Progress
}

func buildChapterDetail(baseURL string, ch models.Chapter, index, total int) OpenChapterDetail {
	return OpenChapterDetail{
		OpenChapterRef: buildChapterRef(baseURL, ch, index),
		TotalChapters:  total,
		FilePath:       ch.FilePath,
		SizeBytes:      chapterFileSize(ch),
		Progress:       chapterProgressValue(ch.ID),
	}
}

func buildPlayResult(baseURL string, album models.Album, chapters []models.Chapter, idx int, candidates []OpenChapterCandidate) *OpenPlayResult {
	ch := chapters[idx]
	res := &OpenPlayResult{
		Album:      buildAlbumSummary(baseURL, album, len(chapters)),
		Chapter:    buildChapterDetail(baseURL, ch, idx+1, len(chapters)),
		Candidates: candidates,
	}
	if idx > 0 {
		prev := buildChapterRef(baseURL, chapters[idx-1], idx)
		res.PrevChapter = &prev
	}
	if idx+1 < len(chapters) {
		next := buildChapterRef(baseURL, chapters[idx+1], idx+2)
		res.NextChapter = &next
	}
	return res
}

// ---- 中文绘本智能归一化与匹配 ----

var queryPunctReplacer = strings.NewReplacer(
	"《", " ", "》", " ", "「", " ", "」", " ", "『", " ", "』", " ",
	"<", " ", ">", " ", "\"", " ", "'", " ", "“", " ", "”", " ", "‘", " ", "’", " ",
	"、", " ", "，", " ", "。", " ", "！", " ", "？", " ",
	"!", " ", "?", " ", ",", " ", ".", " ", ":", " ", "：", " ",
	";", " ", "；", " ", "(", " ", ")", " ", "（", " ", "）", " ",
	"[", " ", "]", " ", "【", " ", "】", " ", "-", " ", "_", " ",
	"·", " ", "~", " ", "～", " ",
)

// tokenizeBookText 拆词并同时返回紧凑无分隔串（方便连读语音与分词双路匹配）
func tokenizeBookText(s string) (compact string, tokens []string) {
	cleaned := queryPunctReplacer.Replace(strings.ToLower(strings.TrimSpace(s)))
	parts := strings.FieldsFunc(cleaned, unicode.IsSpace)
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		tokens = append(tokens, p)
		b.WriteString(p)
	}
	return b.String(), tokens
}

func normalizeBookQuery(s string) string {
	compact, _ := tokenizeBookText(s)
	return compact
}

func runeSet(s string) map[rune]struct{} {
	set := make(map[rune]struct{})
	for _, r := range s {
		set[r] = struct{}{}
	}
	return set
}

func runeBigrams(s string) []string {
	rs := []rune(s)
	if len(rs) < 2 {
		return nil
	}
	seen := make(map[string]struct{}, len(rs)-1)
	out := make([]string, 0, len(rs)-1)
	for i := 0; i < len(rs)-1; i++ {
		bg := string(rs[i : i+2])
		if _, ok := seen[bg]; ok {
			continue
		}
		seen[bg] = struct{}{}
		out = append(out, bg)
	}
	return out
}

type scoredAlbum struct {
	album models.Album
	score int
	exact bool
}

type scoredChapter struct {
	album          models.Album
	chapter        models.Chapter
	index          int // 1-based
	total          int
	score          int
	chapterDirect  bool // 章节名直接参与核心命中（而非只靠专辑名带出来）
	albumMatchOnly bool
}

func scoreAlbumItem(normQuery string, queryTokens []string, album models.Album) (int, bool) {
	normTitle := normalizeBookQuery(album.Title)
	normDesc := normalizeBookQuery(album.Description)
	if normQuery == "" || normTitle == "" {
		return 0, false
	}
	if normTitle == normQuery {
		return 1000, true
	}
	if strings.Contains(normTitle, normQuery) {
		diff := len([]rune(normTitle)) - len([]rune(normQuery))
		bonus := maxInt(0, 120-diff*8)
		return 700 + bonus, false
	}
	if len([]rune(normTitle)) >= 2 && strings.Contains(normQuery, normTitle) {
		return 620, false
	}
	if len(queryTokens) > 1 {
		allInTitle := true
		for _, t := range queryTokens {
			if !strings.Contains(normTitle, t) {
				allInTitle = false
				break
			}
		}
		if allInTitle {
			return 600, false
		}
	}
	if normDesc != "" && strings.Contains(normDesc, normQuery) {
		return 260, false
	}

	// 字符/二元组覆盖率兜底（要求至少 2 个字）
	qRunes := runeSet(normQuery)
	if len(qRunes) >= 2 {
		tRunes := runeSet(normTitle)
		hits := 0
		for r := range qRunes {
			if _, ok := tRunes[r]; ok {
				hits++
			}
		}
		cov := float64(hits) / float64(len(qRunes))
		bgs := runeBigrams(normQuery)
		bgHits := 0
		for _, bg := range bgs {
			if strings.Contains(normTitle, bg) {
				bgHits++
			}
		}
		if cov >= 0.65 && (bgHits > 0 || hits >= 2) {
			return 240 + int(cov*200) + bgHits*35, false
		}
	}
	return 0, false
}

func scoreChapterItem(normQuery string, queryTokens []string, album models.Album, ch models.Chapter) (score int, chapterDirect bool, albumOnly bool) {
	normChapter := normalizeBookQuery(ch.Title)
	normAlbum := normalizeBookQuery(album.Title)
	normDesc := normalizeBookQuery(album.Description)
	if normQuery == "" || normChapter == "" {
		return 0, false, false
	}

	if normChapter == normQuery {
		return 1050, true, false
	}
	if strings.Contains(normChapter, normQuery) {
		diff := len([]rune(normChapter)) - len([]rune(normQuery))
		return 750 + maxInt(0, 120-diff*8), true, false
	}

	// 多词查询（例如「小猪佩奇 下雪了」）
	if len(queryTokens) > 1 {
		allInChapter := true
		allInCombined := true
		chapterHits := 0
		albumHits := 0
		combined := normAlbum + " " + normChapter + " " + normDesc
		for _, t := range queryTokens {
			inCh := strings.Contains(normChapter, t)
			inAl := strings.Contains(normAlbum, t)
			if inCh {
				chapterHits++
			} else {
				allInChapter = false
			}
			if inAl {
				albumHits++
			}
			if !strings.Contains(combined, t) {
				allInCombined = false
			}
		}
		if allInChapter {
			return 720, true, false
		}
		if allInCombined {
			s := 560 + chapterHits*80 + albumHits*20
			return s, chapterHits > 0, chapterHits == 0 && albumHits > 0
		}
	}

	// 跨「专辑+章节」连读匹配（例如「小猪佩奇下雪了」命中 专辑「小猪佩奇故事」+ 章节「下雪了」）
	qRunes := runeSet(normQuery)
	if len(qRunes) >= 2 {
		aRunes := runeSet(normAlbum)
		cRunes := runeSet(normChapter)

		totalHits := 0
		albumRuneHits := 0
		chapterNewHits := 0
		for r := range qRunes {
			_, inA := aRunes[r]
			_, inC := cRunes[r]
			if inA || inC {
				totalHits++
			}
			if inA {
				albumRuneHits++
			}
			if inC && !inA {
				chapterNewHits++
			}
		}
		cov := float64(totalHits) / float64(len(qRunes))

		bgs := runeBigrams(normQuery)
		bgInAlbum := 0
		bgInChapter := 0
		bgCombined := 0
		for _, bg := range bgs {
			inA := strings.Contains(normAlbum, bg)
			inC := strings.Contains(normChapter, bg)
			if inA {
				bgInAlbum++
			}
			if inC {
				bgInChapter++
			}
			if inA || inC {
				bgCombined++
			}
		}

		if bgInChapter > 0 && bgInAlbum > 0 && cov >= 0.65 {
			s := 420 + int(cov*280) + bgCombined*45 + bgInChapter*30 + chapterNewHits*15
			return s, true, false
		}
		if cov >= 0.70 && bgInChapter > 0 {
			s := 340 + int(cov*240) + bgInChapter*45
			return s, true, false
		}
		if cov >= 0.72 && totalHits >= 2 && (bgCombined > 0 || chapterNewHits > 0) {
			s := 280 + int(cov*200) + bgCombined*30
			return s, bgInChapter > 0 || chapterNewHits > 0, false
		}
		_ = albumRuneHits
	}

	// 单靠专辑命中（兜底展示章节）
	if normAlbum == normQuery {
		return 600, false, true
	}
	if strings.Contains(normAlbum, normQuery) {
		return 450, false, true
	}
	if normDesc != "" && strings.Contains(normDesc, normQuery) {
		return 220, false, true
	}

	return 0, false, false
}

func searchBooksAndChapters(snap *librarySnapshot, query string, limit int) ([]scoredAlbum, []scoredChapter) {
	normQuery, tokens := tokenizeBookText(query)
	if normQuery == "" {
		return nil, nil
	}

	var matchedAlbums []scoredAlbum
	for _, album := range snap.albums {
		if s, exact := scoreAlbumItem(normQuery, tokens, album); s >= 200 {
			matchedAlbums = append(matchedAlbums, scoredAlbum{
				album: album,
				score: s,
				exact: exact,
			})
		}
	}
	sort.SliceStable(matchedAlbums, func(i, j int) bool {
		if matchedAlbums[i].score != matchedAlbums[j].score {
			return matchedAlbums[i].score > matchedAlbums[j].score
		}
		return matchedAlbums[i].album.CreatedAt > matchedAlbums[j].album.CreatedAt
	})

	var matchedChapters []scoredChapter
	for _, album := range snap.albums {
		chs := snap.chaptersByAlbum[album.ID]
		total := len(chs)
		for idx, ch := range chs {
			s, direct, albumOnly := scoreChapterItem(normQuery, tokens, album, ch)
			if s < 200 {
				continue
			}
			matchedChapters = append(matchedChapters, scoredChapter{
				album:          album,
				chapter:        ch,
				index:          idx + 1,
				total:          total,
				score:          s,
				chapterDirect:  direct,
				albumMatchOnly: albumOnly,
			})
		}
	}
	sort.SliceStable(matchedChapters, func(i, j int) bool {
		if matchedChapters[i].score != matchedChapters[j].score {
			return matchedChapters[i].score > matchedChapters[j].score
		}
		if matchedChapters[i].album.ID == matchedChapters[j].album.ID {
			return matchedChapters[i].index < matchedChapters[j].index
		}
		return matchedChapters[i].album.CreatedAt > matchedChapters[j].album.CreatedAt
	})

	if limit > 0 {
		if len(matchedAlbums) > limit {
			matchedAlbums = matchedAlbums[:limit]
		}
		if len(matchedChapters) > limit {
			matchedChapters = matchedChapters[:limit]
		}
	}
	return matchedAlbums, matchedChapters
}

// ---- 对外业务方法 ----

func mcpListBooks(baseURL string, limit int) ([]OpenAlbumSummary, error) {
	snap, err := loadLibrarySnapshot()
	if err != nil {
		return nil, err
	}
	limit = clampLimit(limit, 50, 200)
	n := len(snap.albums)
	if n > limit {
		n = limit
	}
	out := make([]OpenAlbumSummary, 0, n)
	for i := 0; i < n; i++ {
		a := snap.albums[i]
		out = append(out, buildAlbumSummary(baseURL, a, len(snap.chaptersByAlbum[a.ID])))
	}
	return out, nil
}

func findAlbumInSnapshot(snap *librarySnapshot, albumID uint, albumTitle string) (models.Album, error) {
	if albumID > 0 {
		a, ok := snap.albumByID[albumID]
		if !ok {
			return models.Album{}, fmt.Errorf("未找到 ID 为 %d 的绘本专辑", albumID)
		}
		return a, nil
	}
	title := strings.TrimSpace(albumTitle)
	if title == "" {
		return models.Album{}, errors.New("请提供 album_id 或 album_title")
	}
	normQuery, tokens := tokenizeBookText(title)
	var best *scoredAlbum
	for _, a := range snap.albums {
		if s, exact := scoreAlbumItem(normQuery, tokens, a); s >= 200 {
			if best == nil || s > best.score {
				best = &scoredAlbum{album: a, score: s, exact: exact}
			}
		}
	}
	if best == nil {
		return models.Album{}, fmt.Errorf("未找到名称匹配 %q 的绘本专辑", title)
	}
	return best.album, nil
}

func mcpGetBookChapters(baseURL string, albumID uint, albumTitle string) (*OpenAlbumSummary, []OpenChapterDetail, error) {
	snap, err := loadLibrarySnapshot()
	if err != nil {
		return nil, nil, err
	}
	album, err := findAlbumInSnapshot(snap, albumID, albumTitle)
	if err != nil {
		return nil, nil, err
	}
	chs := snap.chaptersByAlbum[album.ID]
	summary := buildAlbumSummary(baseURL, album, len(chs))
	details := make([]OpenChapterDetail, 0, len(chs))
	for i, ch := range chs {
		details = append(details, buildChapterDetail(baseURL, ch, i+1, len(chs)))
	}
	return &summary, details, nil
}

func mcpSearch(baseURL, query string, limit int) ([]OpenAlbumSummary, []OpenChapterCandidate, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil, errors.New("搜索关键词不能为空")
	}
	snap, err := loadLibrarySnapshot()
	if err != nil {
		return nil, nil, err
	}
	limit = clampLimit(limit, 20, 100)
	albums, chapters := searchBooksAndChapters(snap, query, limit)

	outAlbums := make([]OpenAlbumSummary, 0, len(albums))
	for _, sa := range albums {
		outAlbums = append(outAlbums, buildAlbumSummary(baseURL, sa.album, len(snap.chaptersByAlbum[sa.album.ID])))
	}
	outChapters := make([]OpenChapterCandidate, 0, len(chapters))
	for _, sc := range chapters {
		outChapters = append(outChapters, OpenChapterCandidate{
			OpenChapterRef: buildChapterRef(baseURL, sc.chapter, sc.index),
			AlbumTitle:     sc.album.Title,
			TotalChapters:  sc.total,
			Score:          sc.score,
		})
	}
	return outAlbums, outChapters, nil
}

func filterPlayableChapters(chs []models.Chapter) []models.Chapter {
	out := make([]models.Chapter, 0, len(chs))
	for _, ch := range chs {
		if ch.FilePath != "" {
			out = append(out, ch)
		}
	}
	return out
}

func selectChapterInAlbum(album models.Album, chs []models.Chapter, chapterQuery string, index int, resume bool) (int, error) {
	if len(chs) == 0 {
		return -1, fmt.Errorf("绘本专辑《%s》暂无可播放的音频章节", album.Title)
	}
	if strings.TrimSpace(chapterQuery) != "" {
		normQuery, tokens := tokenizeBookText(chapterQuery)
		bestIdx := -1
		bestScore := 0
		for i, ch := range chs {
			s, _, _ := scoreChapterItem(normQuery, tokens, album, ch)
			if s > bestScore {
				bestScore = s
				bestIdx = i
			}
		}
		if bestIdx >= 0 && bestScore >= 200 {
			return bestIdx, nil
		}
		return -1, fmt.Errorf("在专辑《%s》中未找到匹配 %q 的章节", album.Title, chapterQuery)
	}
	if index > 0 {
		if index > len(chs) {
			return -1, fmt.Errorf("专辑《%s》共有 %d 集，没有第 %d 集", album.Title, len(chs), index)
		}
		return index - 1, nil
	}
	if resume && db != nil {
		ids := make([]uint, 0, len(chs))
		idToIdx := make(map[uint]int, len(chs))
		for i, ch := range chs {
			ids = append(ids, ch.ID)
			idToIdx[ch.ID] = i
		}
		var latest models.PlayProgress
		if err := db.Where("chapter_id IN ?", ids).Order("updated_at DESC").First(&latest).Error; err == nil {
			if idx, ok := idToIdx[latest.ChapterID]; ok {
				return idx, nil
			}
		}
	}
	return 0, nil
}

func cryptoRandIndex(n int) int {
	if n <= 1 {
		return 0
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return int(time.Now().UnixNano() % int64(n))
	}
	return int(v.Int64())
}

func toCandidates(baseURL string, list []scoredChapter, max int) []OpenChapterCandidate {
	if len(list) == 0 {
		return nil
	}
	n := len(list)
	if n > max {
		n = max
	}
	out := make([]OpenChapterCandidate, 0, n)
	for i := 0; i < n; i++ {
		sc := list[i]
		out = append(out, OpenChapterCandidate{
			OpenChapterRef: buildChapterRef(baseURL, sc.chapter, sc.index),
			AlbumTitle:     sc.album.Title,
			TotalChapters:  sc.total,
			Score:          sc.score,
		})
	}
	return out
}

func mcpResolvePlay(baseURL string, req PlayQuery) (*OpenPlayResult, error) {
	snap, err := loadLibrarySnapshot()
	if err != nil {
		return nil, err
	}

	// 1. 明确指定 chapter_id
	if req.ChapterID > 0 {
		for _, album := range snap.albums {
			chs := snap.chaptersByAlbum[album.ID]
			for idx, ch := range chs {
				if ch.ID == req.ChapterID {
					if ch.FilePath == "" {
						return nil, fmt.Errorf("章节《%s》尚未关联音频文件", ch.Title)
					}
					return buildPlayResult(baseURL, album, chs, idx, nil), nil
				}
			}
		}
		return nil, fmt.Errorf("未找到 ID 为 %d 的绘本章节", req.ChapterID)
	}

	// 2. 明确指定专辑（ID 或标题）
	if req.AlbumID > 0 || strings.TrimSpace(req.AlbumTitle) != "" {
		album, err := findAlbumInSnapshot(snap, req.AlbumID, req.AlbumTitle)
		if err != nil {
			return nil, err
		}
		chs := filterPlayableChapters(snap.chaptersByAlbum[album.ID])
		if len(chs) == 0 {
			return nil, fmt.Errorf("绘本专辑《%s》暂无可播放的音频章节", album.Title)
		}
		if req.Random {
			idx := cryptoRandIndex(len(chs))
			return buildPlayResult(baseURL, album, chs, idx, nil), nil
		}
		chQuery := strings.TrimSpace(req.ChapterTitle)
		if chQuery == "" && strings.TrimSpace(req.Query) != "" &&
			normalizeBookQuery(req.Query) != normalizeBookQuery(album.Title) {
			chQuery = strings.TrimSpace(req.Query)
		}
		idx, err := selectChapterInAlbum(album, chs, chQuery, req.Index, req.Resume)
		if err != nil {
			return nil, err
		}
		return buildPlayResult(baseURL, album, chs, idx, nil), nil
	}

	// 3. 全库随机播放
	if req.Random && strings.TrimSpace(req.Query) == "" {
		playable := filterPlayableChapters(snap.allChapters)
		if len(playable) == 0 {
			return nil, errors.New("书库暂无可播放的绘本音频")
		}
		picked := playable[cryptoRandIndex(len(playable))]
		album := snap.albumByID[picked.AlbumID]
		chs := filterPlayableChapters(snap.chaptersByAlbum[album.ID])
		for idx, ch := range chs {
			if ch.ID == picked.ID {
				return buildPlayResult(baseURL, album, chs, idx, nil), nil
			}
		}
	}

	// 4. 关键词检索播放
	query := strings.TrimSpace(req.Query)
	if query == "" {
		query = strings.TrimSpace(req.ChapterTitle)
	}
	if query == "" {
		return nil, errors.New("请提供要播放的绘本名称或关键词（query）、chapter_id、album_id，或设置 random=true")
	}

	albums, chapters := searchBooksAndChapters(snap, query, 10)
	if len(albums) == 0 && len(chapters) == 0 {
		return nil, fmt.Errorf("书库中未找到与 %q 匹配的绘本或章节", query)
	}

	// 若用户指明了集数或续播，且命中了专辑，按专辑选集
	if (req.Index > 0 || req.Resume) && len(albums) > 0 {
		topAlbum := albums[0].album
		chs := filterPlayableChapters(snap.chaptersByAlbum[topAlbum.ID])
		if len(chs) > 0 {
			idx, err := selectChapterInAlbum(topAlbum, chs, "", req.Index, req.Resume)
			if err != nil {
				return nil, err
			}
			return buildPlayResult(baseURL, topAlbum, chs, idx, toCandidates(baseURL, chapters, 5)), nil
		}
	}

	// 决定优先按专辑第 1 集播放还是按最佳匹配章节播放
	if len(chapters) > 0 {
		top := chapters[0]
		// 若仅靠专辑名匹配出来（没有直接命中章节标题），优先从该专辑第 1 集开始播
		if !top.chapterDirect && len(albums) > 0 {
			topAlbum := albums[0].album
			chs := filterPlayableChapters(snap.chaptersByAlbum[topAlbum.ID])
			if len(chs) > 0 {
				idx, err := selectChapterInAlbum(topAlbum, chs, "", req.Index, req.Resume)
				if err == nil {
					return buildPlayResult(baseURL, topAlbum, chs, idx, toCandidates(baseURL, chapters, 5)), nil
				}
			}
		}
		chs := filterPlayableChapters(snap.chaptersByAlbum[top.album.ID])
		for idx, ch := range chs {
			if ch.ID == top.chapter.ID {
				return buildPlayResult(baseURL, top.album, chs, idx, toCandidates(baseURL, chapters, 5)), nil
			}
		}
	}

	if len(albums) > 0 {
		topAlbum := albums[0].album
		chs := filterPlayableChapters(snap.chaptersByAlbum[topAlbum.ID])
		idx, err := selectChapterInAlbum(topAlbum, chs, "", req.Index, req.Resume)
		if err != nil {
			return nil, err
		}
		return buildPlayResult(baseURL, topAlbum, chs, idx, nil), nil
	}

	return nil, fmt.Errorf("未找到与 %q 匹配的可播放绘本音频", query)
}

func mcpAdjacentChapter(baseURL string, chapterID uint, direction string) (*OpenPlayResult, error) {
	if chapterID == 0 {
		return nil, errors.New("请提供当前正在播放的 chapter_id")
	}
	dir := strings.ToLower(strings.TrimSpace(direction))
	if dir == "" {
		dir = "next"
	}
	if dir != "next" && dir != "prev" {
		return nil, fmt.Errorf("direction 必须是 next 或 prev，收到 %q", direction)
	}

	snap, err := loadLibrarySnapshot()
	if err != nil {
		return nil, err
	}
	for _, album := range snap.albums {
		chs := filterPlayableChapters(snap.chaptersByAlbum[album.ID])
		for idx, ch := range chs {
			if ch.ID != chapterID {
				continue
			}
			if dir == "prev" {
				if idx <= 0 {
					return nil, fmt.Errorf("《%s》已经是专辑《%s》的第一集，没有上一集了", ch.Title, album.Title)
				}
				return buildPlayResult(baseURL, album, chs, idx-1, nil), nil
			}
			if idx+1 >= len(chs) {
				return nil, fmt.Errorf("《%s》已经是专辑《%s》的最后一集，没有下一集了", ch.Title, album.Title)
			}
			return buildPlayResult(baseURL, album, chs, idx+1, nil), nil
		}
	}
	return nil, fmt.Errorf("未找到 ID 为 %d 的绘本章节", chapterID)
}

func mcpUpdateProgress(chapterID uint, progress int) (int, error) {
	if db == nil {
		return 0, errors.New("数据库尚未初始化")
	}
	if chapterID == 0 {
		return 0, errors.New("chapter_id 不能为空")
	}
	if progress < 0 {
		progress = 0
	}

	var ch models.Chapter
	if err := db.Select("id", "album_id").First(&ch, chapterID).Error; err != nil {
		return 0, fmt.Errorf("章节 %d 不存在", chapterID)
	}
	var album models.Album
	if err := db.Select("id").First(&album, ch.AlbumID).Error; err != nil {
		return 0, fmt.Errorf("章节 %d 所属专辑不存在", chapterID)
	}

	now := time.Now().Unix()
	var existing models.PlayProgress
	err := db.Where("chapter_id = ?", ch.ID).First(&existing).Error
	switch {
	case err == nil:
		existing.Progress = progress
		existing.UpdatedAt = now
		if err := db.Save(&existing).Error; err != nil {
			return 0, err
		}
		return existing.Progress, nil
	case errors.Is(err, gorm.ErrRecordNotFound):
		row := models.PlayProgress{
			ChapterID: ch.ID,
			Progress:  progress,
			CreatedAt: now,
			UpdatedAt: now,
		}
		if err := db.Create(&row).Error; err != nil {
			return 0, err
		}
		return row.Progress, nil
	default:
		return 0, err
	}
}

// ---- 安全本地音频文件解析（仅供 /api/open/chapters/:id/stream 与 MCP resources/read 使用） ----

func resolveLocalAudioForChapter(chapterID uint) (models.Chapter, string, string, int64, error) {
	if db == nil {
		return models.Chapter{}, "", "", 0, errors.New("数据库尚未初始化")
	}
	var ch models.Chapter
	if err := db.First(&ch, chapterID).Error; err != nil {
		return models.Chapter{}, "", "", 0, fmt.Errorf("章节 %d 不存在", chapterID)
	}
	var album models.Album
	if err := db.Select("id").First(&album, ch.AlbumID).Error; err != nil {
		return models.Chapter{}, "", "", 0, fmt.Errorf("章节 %d 所属专辑不存在", chapterID)
	}
	if ch.FilePath == "" {
		return models.Chapter{}, "", "", 0, fmt.Errorf("章节 %d 没有关联音频文件", chapterID)
	}
	fullPath := resolveAudioFilePath(ch.FilePath)
	info, err := os.Stat(fullPath)
	if err != nil || info.IsDir() {
		return models.Chapter{}, "", "", 0, fmt.Errorf("音频文件不存在或不可读")
	}
	mimeType := audioContentType(filepath.Ext(fullPath))
	return ch, fullPath, mimeType, info.Size(), nil
}

// resolveLocalAudioFromRef 严格从本地书库解析音频资源，拒绝任意外链、未入库路径及目录穿越。
// 支持形式：
//   - listenbook://chapter/<id>
//   - /api/open/chapters/<id>/stream（或完整 http(s)://... URL）
//   - /static/audio/<filename>（或完整 http(s)://... URL）
func resolveLocalAudioFromRef(uri, urlArg string) (string, string, int64, error) {
	target := strings.TrimSpace(urlArg)
	if target == "" {
		target = strings.TrimSpace(uri)
	}
	if target == "" || target == "resource://read_from_http" {
		return "", "", 0, errors.New("缺少有效的音频资源路径或章节标识")
	}
	if strings.ContainsRune(target, '\x00') || strings.Contains(target, "..") || strings.Contains(target, "\\") {
		return "", "", 0, errors.New("非法音频资源路径")
	}

	// 1. listenbook://chapter/<id>
	if strings.HasPrefix(target, "listenbook://") {
		u, err := url.Parse(target)
		if err != nil || u.Host != "chapter" {
			return "", "", 0, errors.New("不支持的 listenbook 资源 URI")
		}
		idStr := strings.Trim(u.Path, "/")
		if idStr == "" || strings.Contains(idStr, "/") {
			return "", "", 0, errors.New("无效的章节 URI")
		}
		id64, err := strconv.ParseUint(idStr, 10, 64)
		if err != nil || id64 == 0 {
			return "", "", 0, errors.New("无效的章节 ID")
		}
		_, fullPath, mimeType, size, err := resolveLocalAudioForChapter(uint(id64))
		return fullPath, mimeType, size, err
	}

	// 2. http(s) URL 或相对路径，只提取 Path 并在本地书库白名单校验
	pathOnly := target
	if strings.Contains(target, "://") {
		u, err := url.Parse(target)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return "", "", 0, errors.New("不支持的音频 URL")
		}
		pathOnly = u.Path
	} else {
		if idx := strings.IndexAny(pathOnly, "?#"); idx >= 0 {
			pathOnly = pathOnly[:idx]
		}
	}

	if strings.HasPrefix(pathOnly, "/api/open/chapters/") && strings.HasSuffix(pathOnly, "/stream") {
		idStr := strings.TrimSuffix(strings.TrimPrefix(pathOnly, "/api/open/chapters/"), "/stream")
		id64, err := strconv.ParseUint(idStr, 10, 64)
		if err != nil || id64 == 0 {
			return "", "", 0, errors.New("无效的章节流路径")
		}
		_, fullPath, mimeType, size, err := resolveLocalAudioForChapter(uint(id64))
		return fullPath, mimeType, size, err
	}

	if strings.HasPrefix(pathOnly, "/static/audio/") {
		filename := strings.TrimPrefix(pathOnly, "/static/audio/")
		if filename == "" || filename == "." || filename == ".." || strings.Contains(filename, "/") {
			return "", "", 0, errors.New("无效的音频文件名")
		}
		canonical := "/static/audio/" + filename
		if db == nil {
			return "", "", 0, errors.New("数据库尚未初始化")
		}
		var ch models.Chapter
		if err := db.Where("file_path = ?", canonical).First(&ch).Error; err != nil {
			return "", "", 0, errors.New("该音频未在本书库中登记，已拒绝访问")
		}
		_, fullPath, mimeType, size, err := resolveLocalAudioForChapter(ch.ID)
		return fullPath, mimeType, size, err
	}

	return "", "", 0, errors.New("只允许读取本书库内的绘本音频资源，已拒绝外部或未授权路径")
}
