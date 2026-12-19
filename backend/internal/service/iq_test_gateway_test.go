//go:build unit

package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuildIQTestRequestProtocols(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		protocol string
		path     string
	}{
		{IQTestProtocolChatCompletions, "/v1/chat/completions"},
		{IQTestProtocolResponses, "/v1/responses"},
		{IQTestProtocolAnthropic, "/v1/messages"},
	}
	for _, tc := range cases {
		t.Run(tc.protocol, func(t *testing.T) {
			req, err := buildIQTestRequest(ctx, "https://gateway.example.com", "sk-key", tc.protocol, "gpt-test", "low", "draw a fox", 4096)
			require.NoError(t, err)
			require.Equal(t, http.MethodPost, req.Method)
			require.Equal(t, "https://gateway.example.com"+tc.path, req.URL.String())
			require.Equal(t, "application/json", req.Header.Get("Content-Type"))
			require.Equal(t, "text/event-stream", req.Header.Get("Accept"))
			require.Equal(t, "sub2api-iq-test/1.0", req.Header.Get("User-Agent"))
			if tc.protocol == IQTestProtocolAnthropic {
				require.Equal(t, "sk-key", req.Header.Get("x-api-key"))
				require.Equal(t, "2023-06-01", req.Header.Get("anthropic-version"))
				require.Empty(t, req.Header.Get("Authorization"))
			} else {
				require.Equal(t, "Bearer sk-key", req.Header.Get("Authorization"))
			}
			raw, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			var body map[string]any
			require.NoError(t, json.Unmarshal(raw, &body))
			require.Equal(t, "gpt-test", body["model"])
			require.Equal(t, true, body["stream"])
			switch tc.protocol {
			case IQTestProtocolChatCompletions:
				require.NotContains(t, body, "max_tokens")
				require.Equal(t, "low", body["reasoning_effort"])
				require.Equal(t, map[string]any{"include_usage": true}, body["stream_options"])
				messages := body["messages"].([]any)
				require.Equal(t, "user", messages[0].(map[string]any)["role"])
				require.Equal(t, "draw a fox", messages[0].(map[string]any)["content"])
			case IQTestProtocolResponses:
				require.Equal(t, float64(4096), body["max_output_tokens"])
				require.Equal(t, "draw a fox", body["input"])
				require.Equal(t, map[string]any{"effort": "low"}, body["reasoning"])
			case IQTestProtocolAnthropic:
				require.Equal(t, float64(4096), body["max_tokens"])
				require.Contains(t, body, "thinking")
				require.NotContains(t, body, "reasoning_effort")
			}
		})
	}
}

func TestBuildIQTestRequestWithoutEffortOmitsReasoning(t *testing.T) {
	for _, protocol := range []string{IQTestProtocolChatCompletions, IQTestProtocolResponses, IQTestProtocolAnthropic} {
		req, err := buildIQTestRequest(context.Background(), "https://gateway.example.com", "sk-key", protocol, "claude-sonnet-4-6", "", "draw", 4096)
		require.NoError(t, err)
		raw, _ := io.ReadAll(req.Body)
		var body map[string]any
		require.NoError(t, json.Unmarshal(raw, &body))
		require.NotContains(t, body, "reasoning_effort")
		require.NotContains(t, body, "reasoning")
		require.NotContains(t, body, "thinking")
		require.NotContains(t, body, "output_config")
	}
}

func TestReasoningParamsForProtocolMatchesOperationsReasoning(t *testing.T) {
	account := &Account{}
	for _, tc := range []struct {
		protocol, model, effort string
	}{
		{APIProtocolChatCompletions, "gpt-test", "low"},
		{APIProtocolChatCompletions, "gpt-test", ""},
		{APIProtocolResponses, "gpt-test", "high"},
		{APIProtocolAnthropic, "claude-sonnet-4-6", "high"},
		{APIProtocolAnthropic, "claude-sonnet-4-6", "none"},
		{APIProtocolAnthropic, "claude-old", "low"},
	} {
		t.Run(tc.protocol+"_"+tc.model+"_"+tc.effort, func(t *testing.T) {
			want, wantErr := operationsReasoning(account, tc.protocol, tc.model, tc.effort)
			got, gotErr := reasoningParamsForProtocol(tc.protocol, tc.model, tc.effort)
			if wantErr != nil {
				require.Error(t, gotErr)
				return
			}
			require.NoError(t, gotErr)
			require.Equal(t, want, got)
		})
	}
}
