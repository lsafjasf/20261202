package store

import "proofread/internal/proofread"

const SeedText = `在本次产品迭代中，我们我们重点优化了用户的登录体验。帐号安全是本次升级的核心,所有使用者都需要重新确认自己的帐号信息。新的登录流程比旧版本更块、更稳定,并且支持在弱网环境下继续使用。

为了避免数据丢失，系统会在每天凌晨自动备份数据，同时向用户发送通知。。如果用户在 24 小时内没有完成确认,系统将暂停其部分功能。我们建议使用者尽快完成确认，并在设置页面检查自己的帐号状态.

此外，团队还针对移动端进行了优化，页面加载速度提升了百分之三十。该功能将于2026年12月2日上线，灰度计划已在2026-12-02确认。后续我们我们会继续收集用户反馈，持续改进产品。

用户也可以从移动端登陆，查看其它设备的登录记录。请使用统一账号访问控制台，目标是把首屏耗时再降低30%。`

func seedDocument() proofread.Document {
	now := proofread.Now()
	return proofread.Document{
		ID:        "doc_winter_release",
		Title:     "冬季版本体验优化说明",
		Author:    "林默",
		Text:      SeedText,
		Version:   1,
		UpdatedAt: now,
	}
}
