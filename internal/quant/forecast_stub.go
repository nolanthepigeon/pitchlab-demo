package quant

import "math"

type EvalPair struct {
	Day              string
	Market, Forecast [3]float64
	Outcome          int
	SP               [3]float64
}

func ValidForecast(p [3]float64) bool {
	for _, v := range p {
		if v < 0 || v > 1 {
			return false
		}
	}
	return math.Abs(p[0]+p[1]+p[2]-1) <= 1e-9
}

func ScoreForecast(p [3]float64, outcome int) (brier, logLoss float64, pick int) {
	pick = -1
	if !ValidForecast(p) || outcome < 0 || outcome > 2 {
		return 0, 0, pick
	}
	for i := range p {
		target := 0.0
		if i == outcome {
			target = 1.0
		}
		d := p[i] - target
		brier += d * d
		if p[i] > p[0] && p[i] > p[1] && p[i] > p[2] {
			pick = i
		}
	}
	if pick == -1 {
		top := 0
		if p[1] > p[top] {
			top = 1
		}
		if p[2] > p[top] {
			top = 2
		}
		pick = top
	}
	return brier, -math.Log(math.Max(1e-6, p[outcome])), pick
}
