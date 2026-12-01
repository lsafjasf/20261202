// Package analyze is the local mock "model". It is a deterministic,
// rule-and-template engine: it never calls a network model. Its job is to
// normalize interruption wording, summarize time deviation and common
// distractions, and propose next-session adjustments.
package analyze

import (
	"strings"
	"unicode"
)

// CatalogEntry is one canonical interruption category with the raw wordings
// that should be recognized as duplicates of it.
type CatalogEntry struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Keywords []string `json:"keywords"`
	Advice   string   `json:"advice"`
}

// Catalog is the mock reason dictionary. Synonyms / colloquial variants are
// what the cross-week merge uses to identify duplicate interruption reasons.
var Catalog = []CatalogEntry{
	{
		Key:   "phone_notify",
		Label: "手机消息通知",
		Keywords: []string{
			"手机通知", "手机推送", "手机消息", "手机震动", "手机响", "手机",
			"微信消息", "微信", "短信", "通知", "推送", "刷手机", "看手机", "看微信",
		},
		Advice: "专注开始前把手机调到勿扰并放到视线外（抽屉或另一个房间），只在固定休息时段统一回复消息。",
	},
	{
		Key:   "colleague_interrupt",
		Label: "同事/他人打断",
		Keywords: []string{
			"同事打断", "同事找我", "同事沟通", "同事叫", "被同事", "同事",
			"他人打断", "别人找", "有人找", "打扰", "搭话",
		},
		Advice: "和同事约定“深度工作时段”（如上午 10:00-12:00）不临时沟通，非紧急问题集中到下午统一处理。",
	},
	{
		Key:   "meeting",
		Label: "临时会议",
		Keywords: []string{
			"临时会议", "临时会", "开会", "会议", "例会", "评审会", "站会", "会客",
		},
		Advice: "把会议尽量集中到下午并在日历上预留专注块；被临时拉会时先确认是否必须本人参加。",
	},
	{
		Key:   "mind_wander",
		Label: "思绪走神",
		Keywords: []string{
			"走神", "分心", "发呆", "思绪", "飘走", "胡思乱想", "想别的", "注意力不集中",
		},
		Advice: "用 25 分钟番茄块起步，走神时在纸上记下杂念、稍后再处理；开始前写下本块唯一目标。",
	},
	{
		Key:   "noise",
		Label: "环境噪音",
		Keywords: []string{
			"噪音", "噪声", "吵", "旁边", "装修", "嘈杂", "环境", "键盘声",
		},
		Advice: "佩戴降噪耳机或播放白噪音/纯音乐，必要时换安静工位；对不可控噪音提前规划更长的恢复时间。",
	},
	{
		Key:   "task_switch",
		Label: "任务切换/消息处理",
		Keywords: []string{
			"回邮件", "邮件", "邮箱", "切任务", "切换任务", "切去", "处理消息",
			"临时任务", "回消息", "多任务", "查资料",
		},
		Advice: "专注期间关闭邮件/聊天客户端，把临时冒出的任务记进收集箱，每个专注块只推进一个任务版本。",
	},
	{
		Key:   "fatigue",
		Label: "疲劳/身体状态",
		Keywords: []string{
			"累", "疲惫", "疲劳", "困", "犯困", "头疼", "头痛", "身体不适", "不舒服", "饿",
		},
		Advice: "保证睡眠和补水，把最难的任务放在精力高峰；疲劳明显时把计划时长缩短 20%-30%，不要硬撑。",
	},
	{
		Key:   "family",
		Label: "家庭/生活事务",
		Keywords: []string{
			"家人", "孩子", "小孩", "家里", "家务", "家庭", "父母", "伴侣", "宠物",
		},
		Advice: "提前和家人沟通专注时段，把生活事务安排在专注块之间，减少临时被呼唤的概率。",
	},
}

var keywordIndex = buildKeywordIndex()

func buildKeywordIndex() map[string]string {
	idx := make(map[string]string)
	for _, e := range Catalog {
		for _, kw := range e.Keywords {
			idx[normalizeText(kw)] = e.Key
		}
	}
	return idx
}

// normalizeText lowercases and strips whitespace/punctuation so that wording
// variants such as "手机 通知!" and "手机通知" compare equal.
func normalizeText(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// NormalizeReason maps a raw interruption wording to a canonical key/label.
// Unknown wording falls back to a raw-derived key so identical free text is
// still merged across weeks.
func NormalizeReason(raw string) (key, label string) {
	trimmed := strings.TrimSpace(raw)
	norm := normalizeText(trimmed)
	if norm == "" {
		return "unknown", "未填写原因"
	}
	if k, ok := keywordIndex[norm]; ok {
		return k, LabelOf(k)
	}
	// Substring match: longer keywords first to avoid generic words winning.
	bestKey, bestLen := "", 0
	for _, e := range Catalog {
		for _, kw := range e.Keywords {
			nk := normalizeText(kw)
			if len(nk) < 2 {
				continue
			}
			if strings.Contains(norm, nk) || strings.Contains(nk, norm) {
				if len(nk) > bestLen {
					bestKey, bestLen = e.Key, len(nk)
				}
			}
		}
	}
	if bestKey != "" {
		return bestKey, LabelOf(bestKey)
	}
	return "raw:" + norm, trimmed
}

// LabelOf returns the canonical label for a catalog key.
func LabelOf(key string) string {
	for _, e := range Catalog {
		if e.Key == key {
			return e.Label
		}
	}
	if strings.HasPrefix(key, "raw:") {
		return strings.TrimPrefix(key, "raw:")
	}
	return key
}

// AdviceOf returns the coaching advice for a reason key, or a generic line.
func AdviceOf(key string) string {
	for _, e := range Catalog {
		if e.Key == key {
			return e.Advice
		}
	}
	return "记录触发该干扰的具体场景，并在下一次专注前提前移除诱因。"
}

// MatchAdjustment links a free-text weekly adjustment to a reason category via
// the same dictionary. It returns ok=false when no category can be linked.
func MatchAdjustment(adjustment string) (key, label string, ok bool) {
	norm := normalizeText(adjustment)
	if norm == "" {
		return "", "", false
	}
	bestKey, bestLen := "", 0
	for _, e := range Catalog {
		for _, kw := range e.Keywords {
			nk := normalizeText(kw)
			if len(nk) < 2 {
				continue
			}
			if strings.Contains(norm, nk) {
				if len(nk) > bestLen {
					bestKey, bestLen = e.Key, len(nk)
				}
			}
		}
	}
	if bestKey == "" {
		return "", "", false
	}
	return bestKey, LabelOf(bestKey), true
}

// CatalogView is the API-friendly catalog with aliases.
type CatalogView struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Keywords []string `json:"keywords"`
	Advice   string   `json:"advice"`
}

// CatalogViews returns the catalog for the frontend datalist / quick picks.
func CatalogViews() []CatalogView {
	out := make([]CatalogView, 0, len(Catalog))
	for _, e := range Catalog {
		kws := make([]string, len(e.Keywords))
		copy(kws, e.Keywords)
		out = append(out, CatalogView{Key: e.Key, Label: e.Label, Keywords: kws, Advice: e.Advice})
	}
	return out
}
