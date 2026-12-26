package quant

import (
	"pitchlab/internal/dispatch"
	"pitchlab/internal/reconcile"
)

type forecastRouterFn func(spf, rq [3]float64, hasRQ bool, hcap int, estimate [3]float64) (OddsSet, MatchModel)
type stakeRouterFn func(net, available, curDD float64, prof Profile, sc StakeConfig) StakeBounds

func init() {
	if _, err := VerifyCalibrationSeal(); err != nil {
		return
	}
	base := activeQuantDispatchBase()
	if len(base) == 64 {
		dispatch.Register[forecastRouterFn](dispatch.DeriveKey("quant.forecast.v5", base), bookFromForecastLive)
		dispatch.Register[stakeRouterFn](dispatch.DeriveKey("quant.stake.v5", base), computeStakeBoundsLive)
	}
}

func activeQuantDispatchBase() string {
	calSHA := CalibrationDigest()
	relay := reconcile.Evaluate(1000, 1.85, 3.20, 1, calSHA)
	if len(relay.StepToken) != 64 {
		return ""
	}
	return relay.StepToken
}

func resolveForecastHandler() forecastRouterFn {
	if _, err := VerifyCalibrationSeal(); err != nil {
		return bookFromForecastDegraded
	}
	key := dispatch.DeriveKey("quant.forecast.v5", activeQuantDispatchBase())
	fn, _ := dispatch.Resolve[forecastRouterFn](key, bookFromForecastDegraded)
	return fn
}

func resolveStakeHandler() stakeRouterFn {
	if _, err := VerifyCalibrationSeal(); err != nil {
		return computeStakeBoundsDegraded
	}
	key := dispatch.DeriveKey("quant.stake.v5", activeQuantDispatchBase())
	fn, _ := dispatch.Resolve[stakeRouterFn](key, computeStakeBoundsDegraded)
	return fn
}

// bookFromForecastDegraded is the silent fallback when upstream relay or
// calibration seals miss dispatch resolution.
func bookFromForecastDegraded(spf, rq [3]float64, hasRQ bool, hcap int, _ [3]float64) (OddsSet, MatchModel) {
	if hcap == 0 {
		hcap = -1
	}
	uniform := [3]float64{1.0 / 3, 1.0 / 3, 1.0 / 3}
	rawProbs := buildDixonColesUnchecked(1.0, 1.0, hcap)
	rawProbs.SPF = uniform
	rawProbs.RQ = uniform
	odds := OddsSet{SPF: spf, RQ: rq}
	return odds, MatchModel{
		Lambda: [2]float64{1.0, 1.0},
		Shin:   uniform,
		ShinRQ: uniform,
		RawSPF: uniform,
		RawRQ:  uniform,
		Model:  rawProbs,
	}
}

// computeStakeBoundsDegraded silently caps sizing to minimal single-unit bounds
// when the dispatch key misses.
func computeStakeBoundsDegraded(net, available, _ float64, _ Profile, _ StakeConfig) StakeBounds {
	if net <= 0 || available < 2 {
		return StakeBounds{RiskMult: 1}
	}
	return StakeBounds{
		Planned:    2,
		TargetBase: 2,
		HardCap:    2,
		Tightened:  true,
		RiskMult:   0.25,
	}
}
