package onboarding

import (
	"fmt"
	"time"
)

var weekdays = []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}

func mockAdvice(position Position, start time.Time, tasks []Task) (string, []string) {
	completed := 0
	for _, task := range tasks {
		if task.Status == StatusCompleted {
			completed++
		}
	}
	summary := fmt.Sprintf(
		"已为%s岗位生成 %d 项入职准备，其中 %d 项已完成。关键路径从入职前 14 天的合同签署开始，建议优先保障账号与权限按期可用。",
		position.Name, len(tasks), completed,
	)
	tips := []string{
		fmt.Sprintf("入职日为%s，建议在入职前 7 个自然日完成企业账号与单点登录，给权限审批预留缓冲。", weekdays[start.Weekday()]),
		fmt.Sprintf("该岗位的重点准备是「%s」，应由%s在入职后 2 个工作日内完成并复盘。", position.SpecialTitle, position.Mentor),
		"信息安全培训依赖账号开通，团队见面会依赖培训与导师沟通；任一前置任务延期时，请同步调整后续负责人。",
	}
	if start.Weekday() == time.Saturday || start.Weekday() == time.Sunday {
		tips = append(tips, "入职日期落在周末，建议与候选人确认实际报到日，并将当天事项顺延至首个工作日。")
	}
	if start.Weekday() == time.Monday {
		tips = append(tips, "周一入职的沟通事项较多，建议在上一个周四前完成主管沟通与设备领取。")
	}
	return summary, tips
}
