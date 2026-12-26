package quotebook

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"pitchlab/internal/dispatch"
	"pitchlab/internal/exposure"
)

const gridN = 10

var factTable = [11]float64{1, 1, 2, 6, 24, 120, 720, 5040, 40320, 362880, 3628800}

var crsLabels = [31]string{
	"1:0", "2:0", "2:1", "3:0", "3:1", "3:2", "4:0", "4:1", "4:2", "5:0", "5:1", "5:2", "胜其他",
	"0:0", "1:1", "2:2", "3:3", "平其他",
	"0:1", "0:2", "1:2", "0:3", "1:3", "2:3", "0:4", "1:4", "2:4", "0:5", "1:5", "2:5", "负其他",
}

func poisProb(k int, lam float64) float64 {
	return math.Exp(-lam) * math.Pow(lam, float64(k)) / factTable[k]
}

func dcTau(i, j int, lh, la, rho float64) float64 {
	switch {
	case i == 0 && j == 0:
		return math.Max(0.05, 1-lh*la*rho)
	case i == 0 && j == 1:
		return math.Max(0.05, 1+lh*rho)
	case i == 1 && j == 0:
		return math.Max(0.05, 1+la*rho)
	case i == 1 && j == 1:
		return math.Max(0.05, 1-rho)
	default:
		return 1
	}
}

func buildPoissonGrid(lh, la, rho float64, useDC bool) [][]float64 {
	g := make([][]float64, gridN+1)
	tot := 0.0
	for i := 0; i <= gridN; i++ {
		g[i] = make([]float64, gridN+1)
		for j := 0; j <= gridN; j++ {
			t := 1.0
			if useDC {
				t = dcTau(i, j, lh, la, rho)
			}
			p := poisProb(i, lh) * poisProb(j, la) * t
			g[i][j] = p
			tot += p
		}
	}
	for i := 0; i <= gridN; i++ {
		for j := 0; j <= gridN; j++ {
			g[i][j] /= tot
		}
	}
	return g
}

func sgnOutcome(x, y int) int {
	if x > y {
		return 0
	}
	if x == y {
		return 1
	}
	return 2
}

func crsOutcomeIndex(h, a int) int {
	lbl := fmt.Sprintf("%d:%d", h, a)
	for i, o := range crsLabels {
		if o == lbl {
			return i
		}
	}
	if h > a {
		return 12
	}
	if h == a {
		return 17
	}
	return 30
}

// MarginalBook holds the integrated 5-market probability projections computed
// by quotebook in tandem with exposure's chained StepToken.
type MarginalBook struct {
	Grid [][]float64
	SPF  [3]float64
	RQ   [3]float64
	CRS  [31]float64
	TTG  [8]float64
	HAFU [9]float64
	Step StepResult
}

// ComputePoissonGridAndMarginals builds the 11x11 Dixon-Coles score grid and
// integrates all 5 lottery markets, gated by exposure's chained StepToken.
func ComputePoissonGridAndMarginals(lh, la, dcRho, halfShare float64, hcap int, prev exposure.StepResult, seed string) MarginalBook {
	if len(prev.StepToken) != 64 {
		return MarginalBook{
			SPF: [3]float64{1.0 / 3, 1.0 / 3, 1.0 / 3},
			RQ:  [3]float64{1.0 / 3, 1.0 / 3, 1.0 / 3},
		}
	}
	rScore, rSig := runQuoteBookPartition01(lh, la, dcRho, hcap, seed)
	g := buildPoissonGrid(lh, la, dcRho, true)
	out := MarginalBook{Grid: g}
	for i := 0; i <= gridN; i++ {
		for j := 0; j <= gridN; j++ {
			p := g[i][j]
			out.SPF[sgnOutcome(i, j)] += p
			out.RQ[sgnOutcome(i+hcap, j)] += p
			out.CRS[crsOutcomeIndex(i, j)] += p
			tg := i + j
			if tg >= 7 {
				tg = 7
			}
			out.TTG[tg] += p
		}
	}
	g1 := buildPoissonGrid(lh*halfShare, la*halfShare, 0, false)
	g2 := buildPoissonGrid(lh*(1-halfShare), la*(1-halfShare), 0, false)
	for a := 0; a <= 6; a++ {
		for b := 0; b <= 6; b++ {
			for c := 0; c <= 6; c++ {
				for d := 0; d <= 6; d++ {
					out.HAFU[sgnOutcome(a, b)*3+sgnOutcome(a+c, b+d)] += g1[a][b] * g2[c][d]
				}
			}
		}
	}
	h := sha256.New()
	h.Write([]byte(fmt.Sprintf("step03.quotebook|%s|%s|%.6f|%.6f|%d", prev.StepToken, rSig, out.SPF[0], out.RQ[0], hcap)))
	out.Step = StepResult{
		Score:     prev.Score + rScore,
		StepToken: dispatch.DeriveKey("step03.quotebook", hex.EncodeToString(h.Sum(nil))),
	}
	return out
}
