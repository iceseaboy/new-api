package ali

import "github.com/QuantumNous/new-api/constant"

var ModelList = []string{
	constant.HappyWanModel,
	"wan2.7-i2v",                      // 万相2.7图生视频（新input.media协议）
	"wan2.7-t2v",                      // 万相2.7文生视频
	"wan2.5-i2v-preview",              // 万相2.5 preview（有声视频）推荐
	"wan2.2-i2v-flash",                // 万相2.2极速版（无声视频）
	"wan2.2-i2v-plus",                 // 万相2.2专业版（无声视频）
	"wanx2.1-i2v-plus",                // 万相2.1专业版（无声视频）
	"wanx2.1-i2v-turbo",               // 万相2.1极速版（无声视频）
	"wan3.0-video",                    // 万相3.0视频生成
	"happyhorse-1.1-t2v",              // HappyHorse 文生视频
	"happyhorse-1.1-i2v",              // HappyHorse 图生视频
	"happyhorse-1.1-r2v",              // HappyHorse 参考生视频（多参考图）
	"happyhorse-1.0-video-edit",       // HappyHorse 视频编辑
	"kling/kling-v3-video-generation", // Kling v3（百炼）文生视频
}

var ChannelName = "ali"
