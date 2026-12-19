package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

var (
	errIQTestReasoningParams     = errors.New("iq test reasoning params")
	errIQTestUnsupportedProtocol = errors.New("iq test unsupported protocol")
)

func iqTestAPIProtocolConstant(protocol string) (string, error) {
	switch protocol {
	case IQTestProtocolChatCompletions:
		return APIProtocolChatCompletions, nil
	case IQTestProtocolResponses:
		return APIProtocolResponses, nil
	case IQTestProtocolAnthropic:
		return APIProtocolAnthropic, nil
	default:
		return "", fmt.Errorf("%w: %s", errIQTestUnsupportedProtocol, protocol)
	}
}

// buildIQTestRequest constructs one gateway request for an IQ test run. The
// administrator-configured base URL is trusted, so loopback/private addresses
// are intentionally allowed here.
func buildIQTestRequest(ctx context.Context, base, apiKey, protocol, model, effort, prompt string, maxTokens int) (*http.Request, error) {
	apiProtocol, err := iqTestAPIProtocolConstant(protocol)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"model": model, "stream": true}
	var endpoint string
	switch protocol {
	case IQTestProtocolChatCompletions:
		endpoint = "/chat/completions"
		payload["messages"] = []map[string]any{{"role": "user", "content": prompt}}
		payload["stream_options"] = map[string]any{"include_usage": true}
	case IQTestProtocolResponses:
		endpoint = "/responses"
		payload["input"] = prompt
		payload["max_output_tokens"] = maxTokens
	case IQTestProtocolAnthropic:
		endpoint = "/messages"
		payload["max_tokens"] = maxTokens
		payload["messages"] = []map[string]any{{"role": "user", "content": prompt}}
	}
	params, err := reasoningParamsForProtocol(apiProtocol, model, effort)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errIQTestReasoningParams, err)
	}
	for k, v := range params {
		payload[k] = v
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, buildPelicanAPIURL(base, endpoint), bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("User-Agent", "sub2api-iq-test/1.0")
	if protocol == IQTestProtocolAnthropic {
		req.Header.Set("x-api-key", apiKey)
		req.Header.Set("anthropic-version", "2023-06-01")
	} else {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	return req, nil
}
