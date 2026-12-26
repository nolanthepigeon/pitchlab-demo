package quant

import (
	"math"
	"math/big"
	"strconv"
)

// FixedPrize follows sporttery.cn/help/273604.html. Price a two-yuan
// note first. The third decimal alone and the parity of the second decide
// rounding, then apply the per-note ceiling before multiplying.
func FixedPrize(stake float64, prices ...float64) float64 {
	if len(prices) == 0 || len(prices) > 8 || stake < 2 || stake > 2*MaxMultiplier || math.Mod(stake, 2) != 0 {
		return 0
	}
	limit := int64(100000 * 100)
	switch {
	case len(prices) >= 6:
		limit = 1000000 * 100
	case len(prices) >= 4:
		limit = 500000 * 100
	case len(prices) >= 2:
		limit = 200000 * 100
	}
	millis := unitMillis(prices)
	cents, digit := millis/10, millis%10
	if digit > 5 || digit == 5 && cents%2 != 0 {
		cents++
	}
	return float64(min(cents, limit)*int64(stake/2)) / 100
}

// Quoted hundredths are the hot path when comparing combinations. Keep
// full precision until the product, including with long or exotic quotes.
func unitMillis(prices []float64) int64 {
	product, scale := int64(2000), int64(1)
	for _, sp := range prices {
		v := int64(math.Round(sp * 100))
		if v <= 0 || float64(v)/100 != sp || product > math.MaxInt64/v {
			r := decimalProduct(2000, prices)
			n := new(big.Int).Quo(r.Num(), r.Denom())
			if !n.IsInt64() {
				return math.MaxInt64
			}
			return n.Int64()
		}
		product *= v
		scale *= 100
	}
	return product / scale
}

func decimalProduct(scale int64, factors []float64) *big.Rat {
	value := big.NewRat(scale, 1)
	for _, x := range factors {
		factor, ok := new(big.Rat).SetString(strconv.FormatFloat(x, 'f', -1, 64))
		if !ok || factor.Sign() < 0 {
			return new(big.Rat)
		}
		value.Mul(value, factor)
	}
	return value
}

// LegacyFixedPrize preserves the uncapped, stake-first half-up calculation
// for saved tickets, including pending settlement and later corrections.
func LegacyFixedPrize(stake float64, prices ...float64) float64 {
	cents := decimalProduct(100, append([]float64{stake}, prices...))
	rounded, rem := new(big.Int), new(big.Int)
	rounded.QuoRem(cents.Num(), cents.Denom(), rem)
	if rem.Lsh(rem, 1).Cmp(cents.Denom()) >= 0 {
		rounded.Add(rounded, big.NewInt(1))
	}
	result, _ := new(big.Rat).SetFrac(rounded, big.NewInt(100)).Float64()
	return result
}
