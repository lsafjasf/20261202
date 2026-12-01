package model

import (
	"math"
	"sort"
	"strings"
)

// Classifier 是本地 mock 的分流模型：基于团队职责关键词做确定性评分，
// 不依赖任何外部服务。生产环境可替换为真实模型实现。
type Classifier interface {
	Classify(title, content string, teams []Team) Suggestion
}

type MockClassifier struct{}

func NewMockClassifier() *MockClassifier { return &MockClassifier{} }

var fallbackOwners = map[string]string{
	"tech":    "张工",
	"billing": "李会计",
	"hr":      "王 HR",
	"ops":     "赵运维",
}

func (c *MockClassifier) Classify(title, content string, teams []Team) Suggestion {
	// mock 约定："\n[补充]\n" 之后是最新补充信息，按 2 倍权重计分，
	// 模拟"补充信息驱动重新分类"。生产模型可自行决定加权策略。
	raw := title + "\n" + content
	basePart, updatePart, hasUpdate := strings.Cut(raw, "\n[补充]\n")
	baseText := strings.ToLower(basePart)
	updateText := strings.ToLower(updatePart)
	type score struct {
		team   Team
		points int
		hits   []string
	}
	scores := make([]score, 0, len(teams))
	for _, team := range teams {
		s := score{team: team}
		for _, kw := range team.Keywords {
			k := strings.ToLower(kw)
			weight := 0
			if strings.Contains(baseText, k) {
				weight++
			}
			if hasUpdate && strings.Contains(updateText, k) {
				weight += 2
			}
			if weight > 0 {
				s.points += weight
				s.hits = append(s.hits, kw)
			}
		}
		scores = append(scores, s)
	}
	sort.SliceStable(scores, func(i, j int) bool {
		if scores[i].points != scores[j].points {
			return scores[i].points > scores[j].points
		}
		return scores[i].team.ID < scores[j].team.ID
	})

	best := scores[0]
	total := 0
	for _, s := range scores {
		total += s.points
	}

	sug := Suggestion{
		TeamID:    best.team.ID,
		Owner:     fallbackOwners[best.team.ID],
		Materials: append([]string(nil), best.team.Materials...),
	}
	switch {
	case best.points == 0:
		sug.Confidence = 0.25
		sug.Reasons = []string{"未命中任何团队关键词，按默认队列兜底，建议人工复核"}
	case total == best.points:
		sug.Confidence = 0.92
		sug.Reasons = []string{"关键词唯一命中「" + best.team.Name + "」：" + strings.Join(best.hits, "、")}
	default:
		conf := 0.55 + 0.35*float64(best.points)/float64(total)
		sug.Confidence = math.Round(conf*100) / 100
		sug.Reasons = []string{"「" + best.team.Name + "」命中关键词：" + strings.Join(best.hits, "、")}
	}
	return sug
}
