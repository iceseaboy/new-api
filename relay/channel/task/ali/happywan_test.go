package ali

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHappyWanVideoRequestsAndReservations(t *testing.T) {
	for _, tc := range []struct {
		name, body, want   string
		seconds, tier      float64
		resolution, action string
		oss                bool
	}{
		{
			"text defaults",
			`{"model":"alias","input":{"prompt":"a cat"}}`,
			`{"model":"happywan","input":{"prompt":"a cat"},"parameters":{"duration":-1,"resolution":"1080P"}}`,
			45, 4, "1080P", constant.TaskActionTextToVideo, false,
		},
		{
			"frame pair",
			`{"model":"alias","images":["a","b"],"seconds":"2","size":"480p","metadata":{"audio":false,"watermark":false,"return_last_frame":false}}`,
			`{"model":"happywan","input":{"media":[{"type":"first_frame","url":"a"},{"type":"last_frame","url":"b"}]},"parameters":{"resolution":"480P","duration":2,"audio":false,"watermark":false,"return_last_frame":false}}`,
			2, 1, "480P", constant.TaskActionFirstTailToVideo, false,
		},
		{
			"reference audio and image",
			`{"model":"alias","media":[{"type":"reference_audio","url":"sound"},{"type":"reference_image","url":"image"}],"duration":45,"reference_task_type":"reference"}`,
			`{"model":"happywan","input":{"media":[{"type":"reference_audio","url":"sound"},{"type":"reference_image","url":"image"}]},"parameters":{"reference_task_type":"reference","resolution":"1080P","duration":45}}`,
			45, 4, "1080P", constant.TaskActionReferenceToVideo, false,
		},
		{
			"video edit",
			`{"model":"alias","input":{"media":[{"type":"reference_video","url":"oss://bucket/clip"},{"type":"reference_audio","url":"song"}]},"parameters":{"resolution":"720P","ratio":"adaptive","reference_task_type":"edit","duration":-1,"return_last_frame":true,"output_format":"mov"}}`,
			`{"model":"happywan","input":{"media":[{"type":"reference_video","url":"oss://bucket/clip"},{"type":"reference_audio","url":"song"}]},"parameters":{"reference_task_type":"edit","ratio":"adaptive","resolution":"720P","duration":-1,"return_last_frame":true,"output_format":"mov"}}`,
			90, 2, "720P", constant.TaskActionReferenceToVideo, true,
		},
		{
			"extend",
			`{"model":"alias","metadata":{"input":{"media":[{"type":"reference_video","url":"v"}]},"parameters":{"resolution":"480P","reference_task_type":"extend","duration":5}}}`,
			`{"model":"happywan","input":{"media":[{"type":"reference_video","url":"v"}]},"parameters":{"reference_task_type":"extend","resolution":"480P","duration":5}}`,
			50, 1, "480P", constant.TaskActionReferenceToVideo, false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/video/generations", strings.NewReader(tc.body))
			c.Request.Header.Set("Content-Type", "application/json")
			info := testRelayInfo()
			info.OriginModelName = "alias"
			info.UpstreamModelName = constant.HappyWanModel
			info.TaskRelayInfo = &relaycommon.TaskRelayInfo{}
			adaptor := &TaskAdaptor{}
			require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
			body, err := adaptor.BuildRequestBody(c, info)
			require.NoError(t, err)
			encoded, err := io.ReadAll(body)
			require.NoError(t, err)
			assert.JSONEq(t, tc.want, string(encoded))
			assert.Equal(t, tc.action, info.Action)
			facts, err := adaptor.ExtractUsageFactsValidated(c, info)
			require.NoError(t, err)
			assert.Equal(t, map[string]any{"seconds": tc.seconds, "resolution": tc.resolution}, facts)
			expr, ok := billing_setting.GetBuiltinBillingExpr(constant.HappyWanModel)
			require.True(t, ok)
			cost, _, err := billingexpr.RunExprWithRequest(expr, billingexpr.TokenParams{}, billingexpr.RequestInput{Usage: facts})
			require.NoError(t, err)
			assert.InDelta(t, tc.seconds*tc.tier*0.3/6.8, cost, 1e-12)
			headerReq := httptest.NewRequest(http.MethodPost, "/", nil)
			require.NoError(t, adaptor.BuildRequestHeader(c, headerReq, info))
			assert.Equal(t, tc.oss, headerReq.Header.Get("X-DashScope-OssResourceResolve") == "enable")
			assert.Equal(t, "enable", headerReq.Header.Get("X-DashScope-Async"))
		})
	}
}

func TestHappyWanRejectsInvalidBillingInputsBeforeSubmit(t *testing.T) {
	for _, fields := range []string{
		`"duration":0`, `"duration":-2`, `"seconds":"46"`, `"duration":2.5`, `"duration":"bad"`,
		`"metadata":{"parameters":{"duration":18446744073709551615}}`, `"resolution":"4K"`, `"metadata":{"model":"happywan-prime"}`,
		`"parameters":{"reference_task_type":"edit","duration":2}`, `"media":[{"type":"unknown","url":"x"}]`,
		`"media":[{"type":"first_frame","url":"f"},{"type":"reference_audio","url":"a"}]`,
		`"media":[{"type":"reference_image","url":"f"}],"reference_task_type":"extend"`,
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/video/generations", strings.NewReader(`{"model":"happywan","prompt":"x",`+fields+"}"))
		c.Request.Header.Set("Content-Type", "application/json")
		info := testRelayInfo()
		info.UpstreamModelName = constant.HappyWanModel
		info.TaskRelayInfo = &relaycommon.TaskRelayInfo{}
		err := (&TaskAdaptor{}).ValidateRequestAndSetAction(c, info)
		require.NotNil(t, err, fields)
		assert.Equal(t, http.StatusBadRequest, err.StatusCode, fields)
	}
}

func TestHappyWanFinalQuotaUsesTotalDurationAndActualResolution(t *testing.T) {
	adaptor := &TaskAdaptor{}
	task := &model.Task{}
	task.Properties.UpstreamModelName = constant.HappyWanModel
	task.Properties.OriginModelName = "alias"

	task.Data = []byte(`{"output":{"task_status":"SUCCEEDED","video_url":"video","output_format":"mov","last_frame_url":"frame"},"usage":{"duration":10.75,"input_video_duration":4.25,"output_video_duration":6.5,"SR":720}}`)
	result, err := adaptor.ParseTaskResult(task, nil, task.Data)
	require.NoError(t, err)
	assert.Equal(t, "video", result.Url)
	expr, ok := billing_setting.GetBuiltinBillingExpr(constant.HappyWanModel)
	require.True(t, ok)
	snapshot := &billingexpr.BillingSnapshot{ExprString: expr, GroupRatio: 0.5, QuotaPerUnit: 500000, TaskUsageBilling: true, UsageFacts: map[string]any{"seconds": float64(90), "resolution": "1080P"}}
	bill, _, err := service.EvaluateTaskCompletionUsage(snapshot, result.UsageFacts)
	require.NoError(t, err)
	assert.Equal(t, 237132, bill.ActualQuotaAfterGroup)
	data, err := adaptor.ConvertToOpenAIVideo(task)
	require.NoError(t, err)
	var projection struct {
		Metadata map[string]any `json:"metadata"`
	}
	require.NoError(t, common.Unmarshal(data, &projection))
	assert.Equal(t, "frame", projection.Metadata["last_frame_url"])
	assert.Equal(t, "mov", projection.Metadata["output_format"])
	for _, usage := range []string{`null`, `{"duration":-2,"SR":720}`, `{"duration":91,"SR":720}`, `{"duration":5,"SR":2160}`} {
		_, err = adaptor.ParseTaskResult(task, nil, []byte(`{"output":{"task_status":"SUCCEEDED"},"usage":`+usage+"}"))
		assert.Error(t, err)
	}
	failed, err := adaptor.ParseTaskResult(task, nil, []byte(`{"output":{"task_status":"FAILED","message":"rejected"}}`))
	require.NoError(t, err)
	assert.Equal(t, string(model.TaskStatusFailure), failed.Status)
	assert.Empty(t, failed.UsageFacts)
}
