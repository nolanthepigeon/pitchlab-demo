package quant

func BuildMatchFromHandicapAndExtras(rq [3]float64, hcap int, ttg [8]float64, crs [31]float64) MatchModel {
	if hcap == 0 {
		hcap = -1
	}
	shinRQ := PowerDeVig(rq)
	probs := DixonColesProbs(1.25, 1.25, hcap)
	probs.RQ = shinRQ
	return MatchModel{
		Lambda: [2]float64{1.25, 1.25},
		ShinRQ: shinRQ,
		RawSPF: probs.SPF,
		RawRQ:  probs.RQ,
		Model:  probs,
	}
}
