package mock

import (
	"encoding/json"
	"math"
	"testing"

	"anomalyexplainer/internal/model"
	"anomalyexplainer/internal/seed"
)

func analyzedState(t *testing.T) *model.State {
	t.Helper()
	st := seed.BuildRaw()
	New().AnalyzeAll(st)
	return st
}

func evening(t *testing.T, st *model.State) *model.Anomaly {
	t.Helper()
	for i := range st.Anomalies {
		if st.Anomalies[i].ID == "an_20261201_evening" {
			return &st.Anomalies[i]
		}
	}
	t.Fatal("evening anomaly missing")
	return nil
}

func TestAnalyzeProducesSimilarAndCauses(t *testing.T) {
	st := analyzedState(t)
	a := evening(t, st)

	if len(a.Similar) != 4 {
		t.Fatalf("expected 4 similar intervals, got %d", len(a.Similar))
	}
	if a.Similar[0].ID != "hist_20261111_double11" {
		t.Fatalf("expected double-11 window top match, got %s (%.3f)", a.Similar[0].ID, a.Similar[0].Score)
	}
	for i := 1; i < len(a.Similar); i++ {
		if a.Similar[i-1].Score < a.Similar[i].Score {
			t.Fatal("similar intervals not sorted by score desc")
		}
	}

	if len(a.Causes) != 4 {
		t.Fatalf("expected 4 causes, got %d", len(a.Causes))
	}
	for i := 1; i < len(a.Causes); i++ {
		if a.Causes[i-1].Confidence < a.Causes[i].Confidence {
			t.Fatal("causes not sorted by confidence desc")
		}
	}
	for _, c := range a.Causes {
		if c.EvidenceFingerprint == "" {
			t.Fatalf("cause %s missing fingerprint", c.ID)
		}
		if len(c.Evidence) < 3 {
			t.Fatalf("cause %s has too little evidence: %d", c.ID, len(c.Evidence))
		}
		if c.Decision != model.DecisionPending {
			t.Fatalf("new cause %s must start pending", c.ID)
		}
	}
	if a.AnalysisModel != model.ModelName {
		t.Fatalf("analysis model = %q", a.AnalysisModel)
	}
}

func TestAnalyzeIsDeterministic(t *testing.T) {
	s1 := analyzedState(t)
	s2 := analyzedState(t)
	b1, _ := json.Marshal(evening(t, s1))
	b2, _ := json.Marshal(evening(t, s2))
	if string(b1) != string(b2) {
		t.Fatal("mock analysis is not deterministic across seeds")
	}
}

func TestFingerprintSensitiveToEvidence(t *testing.T) {
	evs := []model.Evidence{{ID: "e1", Kind: "metric", Title: "t", Detail: "d", Value: "91%"}}
	fp1 := Fingerprint(evs)
	evs[0].Value = "95%"
	fp2 := Fingerprint(evs)
	if fp1 == fp2 {
		t.Fatal("fingerprint must change when evidence content changes")
	}
	if Fingerprint(evs) != fp2 {
		t.Fatal("fingerprint must be stable for identical evidence")
	}
}

func TestReverifyWithdrawPreservesHumanDecision(t *testing.T) {
	st := analyzedState(t)
	a := evening(t, st)
	c2 := &a.Causes[1] // sorted order: deploy, incident, capacity, data_quality
	if c2.Category != "incident" {
		t.Fatalf("unexpected second cause category %s", c2.Category)
	}
	c2.Decision = model.DecisionConfirmed
	c2.DecisionNote = "人工确认渠道故障"
	c2.DecidedBy = "分析员乙"
	c2.DecidedAt = "2026-12-01T22:00:00+08:00"
	before := *c2

	ev := st.Events[1] // evt_incident_wxpay_2012 is the second seeded event
	if ev.ID != "evt_incident_wxpay_2012" {
		t.Fatalf("unexpected event %s", ev.ID)
	}
	New().ReverifyWithdraw(a, &ev, "演练通告误发")

	if c2.Decision != model.DecisionConfirmed || c2.DecidedBy != "分析员乙" || c2.DecisionNote != "人工确认渠道故障" {
		t.Fatalf("human decision was overwritten: %+v", c2)
	}
	if c2.DecidedAt != before.DecidedAt {
		t.Fatal("decision timestamp changed")
	}
	if !c2.EvidenceChanged {
		t.Fatal("confirmed cause must be marked evidence changed")
	}
	if c2.VerifyState != model.VerifyContradicted {
		t.Fatalf("verify state = %s", c2.VerifyState)
	}
	if math.Abs(c2.Confidence-0.32) > 0.001 {
		t.Fatalf("confidence downgrade = %.2f", c2.Confidence)
	}
	invalid := 0
	for _, e := range c2.Evidence {
		if e.Ref == ev.ID {
			if e.Status != model.EvidenceInvalid {
				t.Fatal("event evidence must be invalid")
			}
			invalid++
		}
	}
	if invalid != 1 {
		t.Fatalf("expected one invalidated event evidence, got %d", invalid)
	}
}

func TestReverifyBackfillPreservesDecisionAndFlagsChange(t *testing.T) {
	st := analyzedState(t)
	a := evening(t, st)
	c1 := &a.Causes[0]
	if c1.Category != "deploy" {
		t.Fatalf("unexpected first cause %s", c1.Category)
	}
	c1.Decision = model.DecisionConfirmed
	c1.DecidedBy = "林岚"

	sc := seed.TrackingCorrection()
	// Apply the same data patch the HTTP layer applies.
	for _, pc := range sc.CorrectedPoints {
		m := seedFindMetric(st, pc.MetricID)
		for i := range m.Series {
			if m.Series[i].T == pc.T {
				m.Series[i].V = pc.After
				m.Series[i].Backfilled = true
			}
		}
	}
	for i := range a.Dimensions {
		d := &a.Dimensions[i]
		for _, corr := range sc.CorrectedSlices {
			if d.Key != corr.DimensionKey {
				continue
			}
			for j := range d.Slices {
				if d.Slices[j].Name == corr.SliceName {
					d.Slices[j].Value = corr.Value
					d.Slices[j].Delta = corr.Delta
				}
			}
		}
	}
	for _, p := range st.Metrics[0].Series {
		if p.T == a.PointTime {
			a.ActualValue = p.V
		}
	}
	st.DataVersion = 2

	New().ReverifyBackfill(st, a, sc)

	if c1.Decision != model.DecisionConfirmed || c1.DecidedBy != "林岚" {
		t.Fatal("backfill re-verification overwrote human confirmation")
	}
	if !c1.EvidenceChanged {
		t.Fatal("confirmed deploy cause should be flagged evidence changed")
	}
	if math.Abs(c1.Confidence-0.80) > 0.001 || c1.VerifyState != model.VerifySupported {
		t.Fatalf("deploy re-verification = %.2f %s", c1.Confidence, c1.VerifyState)
	}
	c4 := a.Causes[3]
	if c4.Category != "data_quality" || c4.VerifyState != model.VerifyStrengthened {
		t.Fatalf("data quality cause wrong: %s %s", c4.Category, c4.VerifyState)
	}
	if math.Abs(c4.Confidence-0.78) > 0.001 {
		t.Fatalf("data quality confidence = %.2f", c4.Confidence)
	}
}

func seedFindMetric(st *model.State, id string) *model.Metric {
	for i := range st.Metrics {
		if st.Metrics[i].ID == id {
			return &st.Metrics[i]
		}
	}
	return nil
}
