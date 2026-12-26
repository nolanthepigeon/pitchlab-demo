package quant

import "testing"

func TestHeld62(t *testing.T) {
	models := map[int]MatchModel{1: {Model: ModelProbs{SPF: [3]float64{.5, .5, 0}}}}
	pick := func(opt int, sp float64) DailyPlan {
		return EvaluateDaily([]Leg{{M: 1, Play: "spf", Opt: opt, SP: sp}}, []string{"single"}, 1, models)
	}
	saved, a, b := pick(0, 1.8), pick(0, 2), pick(1, 4)
	if r := CompareHeld([]DailyPlan{saved}, &a, &b, models); !r.Known || !r.PreferSecond || r.Loss[0] != .5 || r.Loss[1] != .5 {
		t.Fatal(r)
	}
	saved = pick(0, 2)
	if r := CompareHeld([]DailyPlan{saved}, &a, &b, models); !r.Known || !r.PreferSecond || r.Loss[1] != 0 {
		t.Fatal(r)
	}
	b = pick(1, 3)
	if r := CompareHeld([]DailyPlan{saved}, &a, &b, models); !r.Known || r.PreferSecond || r.Loss[1] != 0 {
		t.Fatal("crossing", r)
	}
	if CompareHeld([]DailyPlan{saved}, &a, &b, nil).Known {
		t.Fatal("unknown exposure")
	}
}
