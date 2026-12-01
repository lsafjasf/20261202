package scoring

import "testing"

func TestScoreRuleVersionsDiffer(t *testing.T) {
	v1, _ := ByVersion("v1")
	v2 := Current()
	s1 := Score(v1, 90, 65, 3)
	s2 := Score(v2, 90, 65, 3)
	if s1 >= s2 {
		t.Fatalf("strict v1 score should be lower than tolerant v2: v1=%d v2=%d", s1, s2)
	}
	if want := 100 - 25*2 - 3*8; s1 != want {
		t.Fatalf("v1 score = %d, want %d", s1, want)
	}
	got := Score(v2, 100, 97, 0)
	if want := 100; got != want {
		t.Fatalf("v2 within tolerance score = %d, want %d", got, want)
	}
}

func TestComparableFlag(t *testing.T) {
	if !Comparable(Current().Version) {
		t.Fatal("current rule must be comparable")
	}
	if Comparable("v1") {
		t.Fatal("v1 conclusions must not be comparable after v2")
	}
	if reason := IncomparableReason("v1"); reason == "" {
		t.Fatal("expected explanation for old rule")
	}
}
