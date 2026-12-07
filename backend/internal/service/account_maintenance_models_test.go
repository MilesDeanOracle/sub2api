package service

import (
	"reflect"
	"testing"
)

func TestBuildPulledModelMappingPreservesCustomMappings(t *testing.T) {
	raw := map[string]any{
		"old-whitelist":      "old-whitelist",
		"alias":              "upstream-target",
		"alias-in-upstream":  "different-target",
		"not-a-string-value": 42,
	}
	upstream := []string{"new-model", "old-whitelist", "alias-in-upstream", "new-model", "", "wild-*"}
	got := buildPulledModelMapping(raw, upstream)
	want := map[string]string{
		"alias":             "upstream-target",
		"alias-in-upstream": "different-target",
		"old-whitelist":     "old-whitelist",
		"new-model":         "new-model",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("mapping mismatch:\n got=%#v\nwant=%#v", got, want)
	}
}

func TestBuildPulledModelMappingHandlesStringMap(t *testing.T) {
	raw := map[string]string{"alias": "target", "drop": "drop"}
	got := buildPulledModelMapping(raw, []string{"upstream"})
	want := map[string]string{"alias": "target", "upstream": "upstream"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("mapping mismatch: got=%#v want=%#v", got, want)
	}
}

func TestBuildAccountMaintenanceProbePlans(t *testing.T) {
	account := &Account{
		Credentials: map[string]any{
			"model_mapping": map[string]any{
				"alias-to-image": "gpt-image-1",
			},
		},
	}
	plans := buildAccountMaintenanceProbePlans(account, []string{
		"claude-sonnet-4",
		"gpt-image-1",
		"alias-to-image",
		"text-embedding-3-large",
		"wild-*",
		"claude-sonnet-4",
	})
	if len(plans) != 5 {
		t.Fatalf("expected 5 unique plans, got %d: %#v", len(plans), plans)
	}
	got := make(map[string]string, len(plans))
	for _, plan := range plans {
		got[plan.Model] = plan.SkipReason
	}
	if got["claude-sonnet-4"] != "" {
		t.Fatalf("text model should be probeable: %#v", got)
	}
	for _, model := range []string{"gpt-image-1", "alias-to-image", "text-embedding-3-large", "wild-*"} {
		if got[model] == "" {
			t.Fatalf("model %q should be skipped: %#v", model, got)
		}
	}
}

func TestIsAccountMaintenanceNonChatModel(t *testing.T) {
	nonChat := []string{
		"gpt-image-1",
		"dall-e-3",
		"text-embedding-3-large",
		"nomic-embed-text",
		"voyage-3",
		"bge-m3",
		"gte-rerank",
		"qwen3-reranker-8b",
		"whisper-1",
		"tts-1",
		"qwen-tts",
		"cosyvoice-v2",
		"deepgram-aura",
		"gpt-4o-realtime-preview",
		"gpt-4o-audio-preview",
		"gpt-4o-transcribe",
		"grok-imagine-image",
		"grok-imagine-video",
		"gemini-2.5-flash-image",
		"imagen-4.0-generate-001",
		"veo-3.1-generate-preview",
		"sora-2",
		"kling-v2",
		"seedance-1-0-pro",
		"minimax-video-01",
		"wan2.2-t2v-plus",
		"cogvideo-x",
		"flux-pro",
		"stable-diffusion-3",
		"midjourney",
		"seedream-3.0",
		"kolors",
		"cogview-4",
		"text-moderation-latest",
		"mistral-ocr-latest",
	}
	for _, model := range nonChat {
		if !isAccountMaintenanceNonChatModel(model) {
			t.Errorf("expected %q to be non-chat", model)
		}
	}

	chat := []string{
		"gpt-4o",
		"gpt-5.1-codex-max",
		"claude-sonnet-4-5",
		"gemini-2.5-pro",
		"deepseek-chat",
		"deepseek-vl2",
		"qwen-vl-max",
		"qwen2.5-72b-instruct",
		"llava",
		"internvl3",
		"grok-4",
		"grok-2-vision",
		"o3",
		"kimi-k2",
		"minimax-m2",
		"glm-4.5",
		"ernie-4.5",
		"gpt-4o-search-preview",
	}
	for _, model := range chat {
		if isAccountMaintenanceNonChatModel(model) {
			t.Errorf("expected %q to be a chat model", model)
		}
	}
}
