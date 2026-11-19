package router

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestNativeClaudeRelayPreservesAutoModeSafeguards(t *testing.T) {
	const modelName = "claude-sonnet-4-6"
	const safeguards = `[{"type":"dangerous_tool_use","classifier_context":{"v":1,"permission_mode":"auto"}}]`
	const verdicts = `[{"type":"dangerous_tool_use","status":"available","tool_use_results":{"toolu_smoke":{"status":"evaluated","verdict":"not_flagged"}}}]`
	const tool = `{"type":"tool_use","id":"toolu_smoke","name":"read_example","input":{}}`
	const beta = "dangerous-tool-use-2026-09-03"

	for _, test := range []struct {
		name   string
		stream bool
	}{
		{name: "message"},
		{name: "server-sent events", stream: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			harness := newRelayHarness(t)
			originalRatios := ratio_setting.ModelRatio2JSONString()
			t.Cleanup(func() { require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(originalRatios)) })
			require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(fmt.Sprintf(`{%q: 1}`, modelName)))
			channel := harness.newChannel(constant.ChannelTypeAnthropic, "test-claude-upstream-key")
			channel.Models = modelName
			harness.install(t, channel)
			harness.upstream.respond = func(w http.ResponseWriter, _ int, _ capturedRequest) {
				if !test.stream {
					w.Header().Set("Content-Type", "application/json")
					_, _ = io.WriteString(w, `{"type":"message","id":"msg_smoke","model":"`+modelName+`","role":"assistant","content":[`+tool+`],"safeguard_results":`+verdicts+`,"stop_reason":"tool_use","usage":{"input_tokens":100,"output_tokens":20}}`)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				events := []string{
					`{"type":"message_start","message":{"type":"message","id":"msg_smoke","model":"` + modelName + `","role":"assistant","content":[],"usage":{"input_tokens":100,"output_tokens":0}}}`,
					`{"type":"content_block_start","index":0,"content_block":` + tool + `}`,
					`{"type":"content_block_stop","index":0}`,
					`{"type":"message_delta","delta":{"stop_reason":"tool_use","safeguard_results":` + verdicts + `},"usage":{"output_tokens":20}}`,
					`{"type":"message_stop"}`,
				}
				for _, event := range events {
					_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", gjson.Get(event, "type").String(), event)
				}
			}

			body := fmt.Sprintf(`{"model":%q,"max_tokens":64,"stream":%t,"messages":[{"role":"user","content":"Read the example."}],"tools":[{"name":"read_example","input_schema":{"type":"object"}}],"safeguards":%s}`, modelName, test.stream, safeguards)
			request, err := http.NewRequest(http.MethodPost, harness.gateway.URL+"/v1/messages", strings.NewReader(body))
			require.NoError(t, err)
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("x-api-key", relayTestToken)
			request.Header.Set("anthropic-version", "2023-06-01")
			request.Header.Add("anthropic-beta", beta)
			request.Header.Add("anthropic-beta", "interleaved-thinking-2025-05-14")
			response, err := http.DefaultClient.Do(request)
			require.NoError(t, err)
			defer response.Body.Close()
			responseBody, err := io.ReadAll(response.Body)
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, response.StatusCode, string(responseBody))
			harness.waitIdle(t)

			forwarded := harness.upstream.captured()
			require.Len(t, forwarded, 1)
			assert.Equal(t, "2023-06-01", forwarded[0].Header.Get("anthropic-version"))
			assert.Equal(t, beta+",interleaved-thinking-2025-05-14", forwarded[0].Header.Get("anthropic-beta"))
			assert.JSONEq(t, safeguards, gjson.Get(forwarded[0].Body, "safeguards").Raw)
			if test.stream {
				var toolID, streamedVerdicts string
				for _, line := range strings.Split(string(responseBody), "\n") {
					data, ok := strings.CutPrefix(line, "data: ")
					if !ok {
						continue
					}
					switch gjson.Get(data, "type").String() {
					case "content_block_start":
						toolID = gjson.Get(data, "content_block.id").String()
					case "message_delta":
						streamedVerdicts = gjson.Get(data, "delta.safeguard_results").Raw
					}
				}
				assert.Equal(t, "toolu_smoke", toolID)
				assert.JSONEq(t, verdicts, streamedVerdicts)
			} else {
				assert.Equal(t, "toolu_smoke", gjson.GetBytes(responseBody, "content.0.id").String())
				assert.JSONEq(t, verdicts, gjson.GetBytes(responseBody, "safeguard_results").Raw)
			}
			var logs []model.Log
			require.NoError(t, model.LOG_DB.Where("type = ?", model.LogTypeConsume).Find(&logs).Error)
			require.Len(t, logs, 1)
			assert.Equal(t, modelName, logs[0].ModelName)
			assert.Equal(t, 100, logs[0].PromptTokens)
			assert.Equal(t, 20, logs[0].CompletionTokens)
			var token model.Token
			require.NoError(t, model.DB.First(&token, harness.tokenID).Error)
			assert.Positive(t, logs[0].Quota)
			assert.Equal(t, logs[0].Quota, 100_000_000-token.RemainQuota)
			var user model.User
			require.NoError(t, model.DB.First(&user, harness.userID).Error)
			assert.Equal(t, logs[0].Quota, 100_000_000-user.Quota)
		})
	}
}
