package main

import (
	"strings"
	"testing"

	"github.com/listenbook/backend/llmreverse"
)

func withSettingsCache(t *testing.T, overrides map[string]string) {
	t.Helper()
	settingsMu.Lock()
	orig := settingsCache
	merged := make(map[string]string, len(orig)+len(overrides))
	for k, v := range orig {
		merged[k] = v
	}
	for k, v := range overrides {
		merged[k] = v
	}
	settingsCache = merged
	settingsMu.Unlock()
	t.Cleanup(func() {
		settingsMu.Lock()
		settingsCache = orig
		settingsMu.Unlock()
	})
}

func TestLLMProviderFallbackAndDoubaoDefaultThink(t *testing.T) {
	// 遗留的 deepseek_web 配置自动回落到 openai，不会报错或卡死
	withSettingsCache(t, map[string]string{
		keyLLMProvider: "deepseek_web",
		keyMimoAPIKey:  "sk-mimo-secret",
	})
	if cfg := resolvedLLMRuntimeConfig(); cfg.Provider != llmreverse.ProviderOpenAI || cfg.APIKey != "sk-mimo-secret" {
		t.Fatalf("已移除的 deepseek_web 应回落 openai: %+v", cfg)
	}

	// 切到豆包渠道时，若库里的模型不是豆包档位（如 MiMo 模型名或已下线的 deepseek-web），默认用深度思考 doubao-think
	for _, staleModel := range []string{"", "mimo-v2.6-pro", "deepseek-web", "deepseek-v4.1-flash-1214", "doubao-fast-invalid"} {
		withSettingsCache(t, map[string]string{
			keyLLMProvider:     llmreverse.ProviderDoubaoWeb,
			keyLLMModel:        staleModel,
			keyLLMAPIKey:       "sk-openai-secret",
			keyDoubaoWebCookie: "sessionid=dedicated-cookie",
		})
		cfg := resolvedLLMRuntimeConfig()
		if cfg.Provider != llmreverse.ProviderDoubaoWeb || cfg.Model != "doubao-think" {
			t.Fatalf("模型 %q 应回退到深度思考 doubao-think，实际 %+v", staleModel, cfg)
		}
		if cfg.APIKey != "sessionid=dedicated-cookie" {
			t.Fatalf("豆包渠道凭据解析异常: %+v", cfg)
		}
	}

	// 显式选择的豆包档位保持不变
	withSettingsCache(t, map[string]string{keyLLMModel: "doubao-fast"})
	if got := resolvedLLMRuntimeConfig().Model; got != "doubao-fast" {
		t.Fatalf("显式选择 doubao-fast 应保留，实际 %q", got)
	}
}

func TestBuildReversePrompt(t *testing.T) {
	p := buildReversePrompt("完整讲一下绘本", "第一页：小熊出门。")
	for _, want := range []string{"【系统设定】", pdfSystemPrompt, "用户：完整讲一下绘本", "第一页：小熊出门。", "请根据以上全部对话继续回复。"} {
		if !strings.Contains(p, want) {
			t.Errorf("扁平化 prompt 缺少 %q:\n%s", want, p)
		}
	}
}

func TestBuildDoubaoAttachmentPrompt(t *testing.T) {
	p := buildDoubaoAttachmentPrompt("完整的讲一下绘本")
	for _, want := range []string{"【系统设定】", pdfSystemPrompt, "PDF 附件", "完整的讲一下绘本", "结合每一页的图画画面"} {
		if !strings.Contains(p, want) {
			t.Errorf("附件讲读 prompt 缺少 %q:\n%s", want, p)
		}
	}
	if strings.Contains(p, "下面是绘本 PDF 里提取到的文字") {
		t.Fatal("直传 PDF 附件时不应重复塞本地抽字文本")
	}
}
