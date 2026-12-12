package doubao

import (
	"math"
	"strings"
	"testing"
)

func TestMapSpeedToDoubao(t *testing.T) {
	cases := map[float64]float64{
		0:    0,
		0.9:  -0.1,
		1.0:  0,
		1.5:  0.5,
		3.0:  1.0,  // 上限裁剪
		0.1:  -0.9, // 下限内
		-1.0: 0,
	}
	for in, want := range cases {
		got := mapSpeedToDoubao(in)
		if math.Abs(got-want) > 1e-9 {
			t.Errorf("mapSpeedToDoubao(%v) = %v, want %v", in, got, want)
		}
	}
}

func TestIsMP3Data(t *testing.T) {
	if !isMP3Data([]byte{'I', 'D', '3', 0x03}) {
		t.Error("ID3 头应识别为 MP3")
	}
	if !isMP3Data([]byte{0xFF, 0xFB, 0x90}) {
		t.Error("MPEG 帧同步应识别为 MP3")
	}
	if isMP3Data([]byte{0xFF, 0xF1, 0x50}) {
		t.Error("ADTS AAC 不应识别为 MP3")
	}
	if isMP3Data([]byte{0x00}) {
		t.Error("过短数据不应识别为 MP3")
	}
}

func TestIsAACData(t *testing.T) {
	if !isAACData([]byte{0x00, 0x00, 0x00, 0x20, 'f', 't', 'y', 'p'}) {
		t.Error("MP4 容器应识别为 AAC")
	}
	if !isAACData([]byte{0xFF, 0xF1, 0x50, 0x80}) {
		t.Error("ADTS 头应识别为 AAC")
	}
	if isAACData([]byte{'I', 'D', '3', 0x00}) {
		t.Error("ID3/MP3 不应识别为 AAC")
	}
}

func TestNormalizeQRCodeImage(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"iVBORw0KGgo=", "data:image/png;base64,iVBORw0KGgo="},
		{"data:image/png;base64,iVBORw0KGgo=", "data:image/png;base64,iVBORw0KGgo="},
		{
			"data:image/png;base64,data:image/png;base64,iVBORw0KGgo=",
			"data:image/png;base64,iVBORw0KGgo=",
		},
	}
	for _, tc := range cases {
		if got := normalizeQRCodeImage(tc.in); got != tc.want {
			t.Errorf("normalizeQRCodeImage(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestGenerateRandomIDLength(t *testing.T) {
	for _, n := range []int{8, 32} {
		got := generateRandomID(n)
		if len(got) != n {
			t.Fatalf("generateRandomID(%d) 长度 = %d", n, len(got))
		}
	}
	if generateRandomID(32) == generateRandomID(32) {
		t.Fatal("随机 ID 不应重复")
	}
}

func TestIsValidStyleID(t *testing.T) {
	if !isValidStyleID("zh_female_wenroutaozi_uranus_bigtts") {
		t.Error("zh_ 前缀应合法")
	}
	if !isValidStyleID("ICL_c021bc19bf92") {
		t.Error("ICL_ 前缀应合法")
	}
	if isValidStyleID("bad_style") {
		t.Error("其它前缀应拒绝")
	}
}

func TestFindVoiceByIDReturnsCopy(t *testing.T) {
	t.Parallel()
	tts := NewDoubaoTTS(TTSConfig{})
	v := tts.FindVoiceByID("zh_female_wenroutaozi_uranus_bigtts")
	if v == nil {
		t.Fatal("应找到默认音色")
	}
	v.Name = "被改坏"
	if again := tts.FindVoiceByID("zh_female_wenroutaozi_uranus_bigtts"); again.Name == "被改坏" {
		t.Fatal("FindVoiceByID 应返回副本，不能改到内部表")
	}

	voices := tts.GetVoices()
	if len(voices) == 0 {
		t.Fatal("音色列表不应为空")
	}
	voices[0].Name = "改坏"
	if tts.GetVoices()[0].Name == "改坏" {
		t.Fatal("GetVoices 应返回副本")
	}
}

func TestSetCookieConcurrentWithBuildHeaders(t *testing.T) {
	tts := NewDoubaoTTS(TTSConfig{})
	done := make(chan struct{})
	go func() {
		for i := 0; i < 200; i++ {
			tts.SetCookie("sessionid=abc")
		}
		close(done)
	}()
	for i := 0; i < 200; i++ {
		h := tts.buildHeaders()
		if i%2 == 0 && h.Get("Cookie") == "" {
			// 允许初始为空，但不允许出现数据竞争（-race 下会直接报错）
			continue
		}
	}
	<-done
	if tts.GetConfig().Cookie == "" {
		t.Fatal("Cookie 应写入配置")
	}
	if !strings.Contains(tts.buildHeaders().Get("Cookie"), "sessionid=abc") {
		t.Fatal("请求头应携带最新 Cookie")
	}
}
