package quant

import (
	"math"
	"testing"
)

func TestQuotedThreeWayCompatibility(t *testing.T) {
	for _, odds := range [][3]float64{{2, 4, 4}, {1.03, 12, 31}, {2.15, 3.25, 3.1}, {4.8, 3.7, 1.84}} {
		want := originalThreeWay(odds)
		got := PowerDeVig(odds)
		market := MarketProbabilities(odds[:])
		for i, p := range want {
			if math.Float64bits(got[i]) != math.Float64bits(p) || math.Float64bits(market[i]) != math.Float64bits(p) {
				t.Fatalf("odds %v: got %v and %v, want %v", odds, got, market, want)
			}
		}
	}
}

func TestMarketProbabilities(t *testing.T) {
	for _, n := range []int{1, 2, 3, 8, 9, 31} {
		for _, k := range []float64{0.25, 1.2, 4} {
			// Construct nonuniform prices from a known solution.
			odds := make([]float64, n)
			want := make([]float64, n)
			for i := range odds {
				want[i] = float64(i+1) / float64(n*(n+1)/2)
				odds[i] = math.Pow(want[i], -1/k)
			}
			if n == 1 {
				odds[0] = 2
			}
			got := MarketProbabilities(odds)
			if len(got) != n {
				t.Fatalf("n=%d k=%g: got %v", n, k, got)
			}
			for i, p := range got {
				if !(math.Abs(p-want[i]) < 1e-13) {
					t.Fatalf("n=%d k=%g index=%d: got %g, want %g", n, k, i, p, want[i])
				}
			}
		}
	}
}

func TestMarketProbabilitiesInvalid(t *testing.T) {
	if MarketProbabilities(nil) != nil || MarketProbabilities([]float64{}) != nil {
		t.Fatal("empty market must return nil")
	}
	for _, price := range []float64{-1, 0, 0.01, 0.99, 1, math.NaN(), math.Inf(1), math.Inf(-1)} {
		if got := MarketProbabilities([]float64{2, price, 4}); got != nil {
			t.Fatalf("price %g: got %v, want nil", price, got)
		}
	}
}

func originalThreeWay(odds [3]float64) [3]float64 {
	var raw [3]float64
	for i, o := range odds {
		if o <= 0.01 {
			o = 1.01
		}
		raw[i] = 1.0 / o
	}
	if raw[0]+raw[1]+raw[2] == 1 {
		return raw
	}
	lo, hi := 0.5, 2.0
	for it := 0; it < 54; it++ {
		mid := (lo + hi) / 2
		s := math.Pow(raw[0], mid) + math.Pow(raw[1], mid) + math.Pow(raw[2], mid)
		if s > 1 {
			lo = mid
		} else {
			hi = mid
		}
	}
	k := (lo + hi) / 2
	var ps [3]float64
	sum := 0.0
	for i := 0; i < 3; i++ {
		ps[i] = math.Pow(raw[i], k)
		sum += ps[i]
	}
	for i := 0; i < 3; i++ {
		ps[i] /= sum
	}
	return ps
}
