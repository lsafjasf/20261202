package mock

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"anomalyexplainer/internal/model"
)

func (m *Model) buildCauses(st *model.State, a *model.Anomaly, metric *model.Metric, similar []model.SimilarInterval) []model.Cause {
	events := overlappingEvents(st, a)
	causes := make([]model.Cause, 0, len(events))
	for _, ev := range events {
		c := buildCauseForEvent(a, metric, ev, similar)
		if c == nil {
			continue
		}
		c.EvidenceFingerprint = Fingerprint(c.Evidence)
		causes = append(causes, *c)
	}
	sortCausesByConfidence(causes)
	return causes
}

func sortCausesByConfidence(causes []model.Cause) {
	for i := 0; i < len(causes); i++ {
		for j := i + 1; j < len(causes); j++ {
			if causes[j].Confidence > causes[i].Confidence {
				causes[i], causes[j] = causes[j], causes[i]
			}
		}
	}
}

func buildCauseForEvent(a *model.Anomaly, metric *model.Metric, ev model.Event, similar []model.SimilarInterval) *model.Cause {
	metricEv := metricEvidence(a, metric)
	eventEv := model.Evidence{
		ID: "ev-event", Kind: "event",
		Title:  "关联事件：" + ev.Title,
		Detail: ev.Detail, Source: ev.Source, Ref: ev.ID,
		Value: ev.Impact, Strength: 0.9, Status: model.EvidenceActive,
	}

	switch ev.Type {
	case "deploy":
		dimEv := dimensionEvidence(a, "gateway_node", topSliceName(a, "gateway_node"), "ev-dim-node")
		logEv := model.Evidence{
			ID: "ev-log-timeout", Kind: "log",
			Title:  "网关超时日志与发布时间线吻合",
			Detail: fmt.Sprintf("发布窗口内 pay-gw 出现大量 context deadline exceeded / 504；%s", ev.Impact),
			Source: "pay-gw 访问日志 / APM 错误监控", Value: "超时率 6.8%", Strength: 0.85,
			Status: model.EvidenceActive,
		}
		return &model.Cause{
			ID: "cause-" + ev.ID, Title: "网关发布变更引入超时", Category: "deploy",
			Summary: fmt.Sprintf("%s 开始时间（%s）与异常起点高度吻合；发布涉及下单链路超时配置，且受影响网关节点正是升级节点。",
				ev.Title, shortRFC(ev.Start)),
			Confidence: 0.86, InitialConfidence: 0.86,
			Evidence:       []model.Evidence{eventEv, metricEv, dimEv, logEv},
			LinkedEventIDs: []string{ev.ID},
			Decision:       model.DecisionPending, VerifyState: model.VerifySupported,
			VerifyNote: "Mock 初次分析：发布事件、节点维度与超时日志互相印证。",
		}

	case "incident":
		dimEv := dimensionEvidence(a, "pay_method", topSliceName(a, "pay_method"), "ev-dim-paymethod")
		logEv := model.Evidence{
			ID: "ev-log-channel", Kind: "log",
			Title:  "渠道错误码集中出现",
			Detail: fmt.Sprintf("错误监控中渠道超时类错误占比骤增；%s", ev.Impact),
			Source: "支付网关错误码监控", Value: "渠道超时占比 63%", Strength: 0.82,
			Status: model.EvidenceActive,
		}
		conf := 0.8
		if strings.Contains(ev.ID, "unionpay") {
			conf = 0.72
			logEv.Value = "云闪付超时码集中"
		}
		return &model.Cause{
			ID: "cause-" + ev.ID, Title: "第三方支付渠道侧故障", Category: "incident",
			Summary: fmt.Sprintf("渠道方通告与维度下钻一致：%s 切片跌幅最大，区域集中在通告覆盖范围；错误码来自渠道网关而非本系统。",
				topSliceName(a, "pay_method")),
			Confidence: conf, InitialConfidence: conf,
			Evidence:       []model.Evidence{eventEv, metricEv, dimEv, logEv},
			LinkedEventIDs: []string{ev.ID},
			Decision:       model.DecisionPending, VerifyState: model.VerifySupported,
			VerifyNote: "Mock 初次分析：渠道通告、支付方式维度与错误码三方一致。",
		}

	case "campaign":
		dimEv := dimensionEvidence(a, "gateway_node", topSliceName(a, "gateway_node"), "ev-dim-node")
		logEv := model.Evidence{
			ID: "ev-log-capacity", Kind: "log",
			Title:  "流量与资源水位同步抬升",
			Detail: fmt.Sprintf("活动整点秒杀造成流量脉冲，网关 CPU 与连接池水位逼近上限，排队与超时增加；%s", ev.Impact),
			Source: "流量监控 / 主机指标", Value: "QPS 12,800 · CPU 92%", Strength: 0.7,
			Status: model.EvidenceActive,
		}
		evs := []model.Evidence{eventEv, metricEv, logEv, dimEv}
		if sim := capacitySimilar(similar); sim != nil {
			evs = append(evs, model.Evidence{
				ID: "ev-similar-capacity", Kind: "similar",
				Title:  "相似历史区间：" + sim.Title,
				Detail: sim.Outcome, Source: "历史异常库", Ref: sim.ID,
				Value: fmt.Sprintf("相似度 %.2f", sim.Score), Strength: sim.Score,
				Status: model.EvidenceActive,
			})
		}
		return &model.Cause{
			ID: "cause-" + ev.ID, Title: "大促流量超预期导致网关容量瓶颈", Category: "capacity",
			Summary:    "预热活动整点流量达到基线 2.4 倍，网关资源水位与历史双 11 容量事件形态相似；容量瓶颈可解释整体性超时升高。",
			Confidence: 0.62, InitialConfidence: 0.62,
			Evidence: evs, LinkedEventIDs: []string{ev.ID},
			Decision: model.DecisionPending, VerifyState: model.VerifyUncertain,
			VerifyNote: "Mock 初次分析：流量证据强，但与发布/渠道故障时间重叠，需人工区分主因。",
		}

	case "pipeline":
		compEv := model.Evidence{
			ID: "ev-pipeline-completeness", Kind: "pipeline",
			Title:  "实时数据完整度下降",
			Detail: "ETL 延迟期间晚高峰订单/回调事件未及时入仓，实时指标口径少计成功事件，可能造成假性下跌。",
			Source: "数据平台调度 / 数据质量监控", Value: "完整度 82%", Strength: 0.7,
			Status: model.EvidenceActive,
		}
		dimEv := dimensionEvidence(a, "channel", topSliceName(a, "channel"), "ev-dim-channel")
		return &model.Cause{
			ID: "cause-" + ev.ID, Title: "埋点/数据上报延迟造成统计偏差", Category: "data_quality",
			Summary:    "异常窗口恰好伴随 ODS 任务延迟；若下跌部分来自数据未入仓而非真实失败，回刷补数后指标应回升。该原因可被数据回刷直接验证。",
			Confidence: 0.45, InitialConfidence: 0.45,
			Evidence:       []model.Evidence{eventEv, compEv, metricEv, dimEv},
			LinkedEventIDs: []string{ev.ID},
			Decision:       model.DecisionPending, VerifyState: model.VerifyUncertain,
			VerifyNote: "Mock 初次分析：存在管道延迟事实，但需回刷数据验证偏差占比。",
		}

	case "batch":
		dimEv := dimensionEvidence(a, "gateway_node", topSliceName(a, "gateway_node"), "ev-dim-node")
		logEv := model.Evidence{
			ID: "ev-log-pool", Kind: "log",
			Title:  "批处理期间连接池排队",
			Detail: fmt.Sprintf("对账批处理与午间流量叠加，网关节点连接池使用率升高，部分请求排队超时；%s", ev.Impact),
			Source: "网关连接池监控", Value: "连接池 88%", Strength: 0.6,
			Status: model.EvidenceActive,
		}
		return &model.Cause{
			ID: "cause-" + ev.ID, Title: "日间批处理挤占网关连接资源", Category: "batch",
			Summary:    "批处理时间窗与午间异常重叠，受影响节点与连接池告警一致，但影响范围小于渠道故障。",
			Confidence: 0.5, InitialConfidence: 0.5,
			Evidence:       []model.Evidence{eventEv, metricEv, dimEv, logEv},
			LinkedEventIDs: []string{ev.ID},
			Decision:       model.DecisionPending, VerifyState: model.VerifyUncertain,
			VerifyNote: "Mock 初次分析：时间与资源指标吻合，置信度中等。",
		}

	default:
		return &model.Cause{
			ID: "cause-" + ev.ID, Title: "关联事件：" + ev.Title, Category: strings.ToLower(ev.Type),
			Summary: ev.Detail, Confidence: 0.5, InitialConfidence: 0.5,
			Evidence:       []model.Evidence{eventEv, metricEvidence(a, metric)},
			LinkedEventIDs: []string{ev.ID},
			Decision:       model.DecisionPending, VerifyState: model.VerifyUncertain,
			VerifyNote: "Mock 初次分析：通用规则候选，需人工补充证据。",
		}
	}
}

func metricEvidence(a *model.Anomaly, metric *model.Metric) model.Evidence {
	unit := "%"
	baseline := a.ExpectedValue
	if metric != nil {
		unit = metric.Unit
		baseline = metric.Baseline
	}
	drop := baseline - a.DetectedActualValue
	return model.Evidence{
		ID: "ev-metric-trough", Kind: "metric",
		Title: "异常点指标读数",
		Detail: fmt.Sprintf("异常点 %s 读数 %.1f%s，基线 %.1f%s，下跌 %.1fpp，超出常规波动区间。",
			formatRFC(a.PointTime), a.DetectedActualValue, unit, baseline, unit, drop),
		Source: "指标时序库 m_pay_success", Ref: "point:" + a.PointTime,
		Value:    fmt.Sprintf("%.1f%s", a.DetectedActualValue, unit),
		Strength: 0.85, Status: model.EvidenceActive,
	}
}

func dimensionEvidence(a *model.Anomaly, dimKey, sliceName, evID string) model.Evidence {
	dim, slice := findSlice(a, dimKey, sliceName)
	if dim == nil || slice == nil {
		return model.Evidence{
			ID: evID, Kind: "dimension", Title: "相关维度下钻",
			Detail: "未找到匹配维度切片", Source: "维度明细报表", Status: model.EvidenceActive,
		}
	}
	note := ""
	if slice.Note != "" {
		note = "；" + slice.Note
	}
	return model.Evidence{
		ID: evID, Kind: "dimension",
		Title: fmt.Sprintf("维度下钻：%s / %s", dim.Label, slice.Name),
		Detail: fmt.Sprintf("异常窗口内「%s」取值 %.1f%%，基线 %.1f%%，偏差 %.1fpp，影响贡献度 %.0f%%%s。",
			slice.Name, slice.Value, slice.Baseline, slice.Delta, slice.Contribution*100, note),
		Source: "维度明细报表", Ref: "dim:" + dim.Key + ":" + slice.Name,
		Value:    fmt.Sprintf("%.1f%% (Δ%.1fpp)", slice.Value, slice.Delta),
		Strength: math.Min(0.95, 0.4+math.Abs(slice.Delta)/12),
		Status:   model.EvidenceActive,
	}
}

func findSlice(a *model.Anomaly, dimKey, name string) (*model.Dimension, *model.DimensionSlice) {
	for i := range a.Dimensions {
		d := &a.Dimensions[i]
		if d.Key != dimKey {
			continue
		}
		for j := range d.Slices {
			if d.Slices[j].Name == name {
				return d, &d.Slices[j]
			}
		}
	}
	return nil, nil
}

func topSliceName(a *model.Anomaly, dimKey string) string {
	var best *model.DimensionSlice
	var dim *model.Dimension
	for i := range a.Dimensions {
		d := &a.Dimensions[i]
		if d.Key != dimKey {
			continue
		}
		for j := range d.Slices {
			s := &d.Slices[j]
			if best == nil || math.Abs(s.Delta) > math.Abs(best.Delta) {
				best = s
				dim = d
			}
		}
	}
	if best == nil || dim == nil {
		return ""
	}
	return best.Name
}

func capacitySimilar(similar []model.SimilarInterval) *model.SimilarInterval {
	for i := range similar {
		if strings.Contains(similar[i].ConfirmedCause, "容量") {
			return &similar[i]
		}
	}
	if len(similar) > 0 {
		return &similar[0]
	}
	return nil
}

// Fingerprint is a stable hash of the evidence content used to detect that
// re-verification changed the evidence behind a human decision.
func Fingerprint(evs []model.Evidence) string {
	type fpEvidence struct {
		ID            string  `json:"id"`
		Kind          string  `json:"kind"`
		Title         string  `json:"title"`
		Detail        string  `json:"detail"`
		Source        string  `json:"source"`
		Ref           string  `json:"ref"`
		Value         string  `json:"value"`
		Strength      float64 `json:"strength"`
		Status        string  `json:"status"`
		InvalidReason string  `json:"invalidReason"`
	}
	fp := make([]fpEvidence, 0, len(evs))
	for _, e := range evs {
		fp = append(fp, fpEvidence{
			ID: e.ID, Kind: e.Kind, Title: e.Title, Detail: e.Detail, Source: e.Source,
			Ref: e.Ref, Value: e.Value, Strength: e.Strength, Status: e.Status,
			InvalidReason: e.InvalidReason,
		})
	}
	raw, _ := json.Marshal(fp)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])[:16]
}

func shortRFC(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	return t.Format("01-02 15:04")
}

func formatRFC(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	return t.Format("01-02 15:04")
}
