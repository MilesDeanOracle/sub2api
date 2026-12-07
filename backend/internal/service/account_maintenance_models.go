package service

import (
	"sort"
	"strings"
)

// accountMaintenanceProbePlan is one whitelist entry and whether it can be probed.
type accountMaintenanceProbePlan struct {
	Model      string
	SkipReason string
}

// buildPulledModelMapping builds the new credentials.model_mapping after a pull:
//   - keep explicit custom mappings (from != to);
//   - drop old whitelist identity entries (from == to);
//   - add every upstream model as an identity entry unless a custom mapping
//     already owns that source model.
func buildPulledModelMapping(raw any, upstream []string) map[string]string {
	out := make(map[string]string)
	for from, to := range rawAccountModelMapping(raw) {
		from = strings.TrimSpace(from)
		to = strings.TrimSpace(to)
		if from == "" || to == "" || from == to {
			continue
		}
		out[from] = to
	}
	for _, model := range upstream {
		model = strings.TrimSpace(model)
		if model == "" || strings.Contains(model, "*") {
			continue
		}
		if _, exists := out[model]; exists {
			continue
		}
		out[model] = model
	}
	return out
}

func rawAccountModelMapping(raw any) map[string]string {
	switch value := raw.(type) {
	case map[string]string:
		out := make(map[string]string, len(value))
		for from, to := range value {
			out[from] = to
		}
		return out
	case map[string]any:
		out := make(map[string]string, len(value))
		for from, to := range value {
			if text, ok := to.(string); ok {
				out[from] = text
			}
		}
		return out
	default:
		return nil
	}
}

func accountMaintenanceRawModelMapping(account *Account) map[string]string {
	if account == nil {
		return nil
	}
	return rawAccountModelMapping(account.Credentials["model_mapping"])
}

func sameAccountMaintenanceMapping(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if b[key] != value {
			return false
		}
	}
	return true
}

// buildAccountMaintenanceProbePlans dedupes/sorts the whitelist and marks
// entries that cannot be probed through the text/chat test path.
func buildAccountMaintenanceProbePlans(account *Account, models []string) []accountMaintenanceProbePlan {
	seen := make(map[string]struct{}, len(models))
	cleaned := make([]string, 0, len(models))
	for _, model := range models {
		model = strings.TrimSpace(model)
		if model == "" {
			continue
		}
		if _, ok := seen[model]; ok {
			continue
		}
		seen[model] = struct{}{}
		cleaned = append(cleaned, model)
	}
	sort.Strings(cleaned)

	plans := make([]accountMaintenanceProbePlan, 0, len(cleaned))
	for _, model := range cleaned {
		plans = append(plans, accountMaintenanceProbePlan{
			Model:      model,
			SkipReason: accountMaintenanceProbeSkipReason(account, model),
		})
	}
	return plans
}

func accountMaintenanceProbeSkipReason(account *Account, model string) string {
	if strings.Contains(model, "*") {
		return "通配符条目无法直接探测"
	}
	target := model
	if account != nil {
		if mapped := strings.TrimSpace(account.GetMappedModel(model)); mapped != "" {
			target = mapped
		}
	}
	if isAccountMaintenanceNonChatModel(model) || isAccountMaintenanceNonChatModel(target) {
		return "非对话模型，已跳过"
	}
	return ""
}

// isAccountMaintenanceNonChatModel is intentionally conservative: media,
// embedding and audio models are skipped so the report does not spend money on
// real image/video generation or mark chat probes as false failures.
func isAccountMaintenanceNonChatModel(model string) bool {
	normalized := strings.ToLower(strings.TrimSpace(model))
	if normalized == "" {
		return true
	}
	canonical := strings.ToLower(codexProviderQualifiedModelID(normalized))
	if canonical == "" {
		canonical = normalized
	}
	if isGrokMediaFamilyModel(canonical) ||
		isOpenAIImageGenerationModel(canonical) ||
		isGeminiCompatibleImageModel(canonical) ||
		isCodexDedicatedMediaModel(canonical) {
		return true
	}
	markers := []string{
		// Embeddings / rerank.
		"embedding", "embed-", "-embed", "bge-", "gte-", "voyage-", "e5-",
		"sentence-transformers", "rerank", "reranker",
		// Speech / audio / realtime.
		"tts", "text-to-speech", "speech", "whisper", "transcribe", "stt", "asr",
		"realtime", "audio", "voice", "music", "suno", "udio", "deepgram", "assemblyai",
		// Image generation.
		"image", "imagen", "dall-e", "dalle", "flux", "stable-diffusion", "sdxl", "sd3",
		"midjourney", "ideogram", "recraft", "seedream", "kolors", "cogview",
		"playground-v2", "pixart", "hidream", "photon",
		// Video generation.
		"video", "sora", "veo", "kling", "hailuo", "runway", "pika", "seedance",
		"wan2", "vidu", "luma", "t2v", "i2v", "cogvideo", "mochi",
		// Other non-chat endpoints.
		"moderation", "ocr",
	}
	for _, marker := range markers {
		if strings.Contains(canonical, marker) {
			return true
		}
	}
	return false
}
