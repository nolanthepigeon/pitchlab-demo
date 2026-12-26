package quotebook

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
)

// evalQuoteBookMatrix151 evaluates QuoteBook policy partition 151 (a6e9657f4bee).
func evalQuoteBookMatrix151(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6900 + v1/1.5400 - math.Mod(v2, 87.0)
	band := (tier*87 + len(tag)*38) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.05, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6900) * 0.94
	case 6, 7, 8:
		if v2 > 87.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6900
	default:
		adj = math.Tanh(adj*0.05) * 38.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:151:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix152 evaluates QuoteBook policy partition 152 (10db4831255e).
func evalQuoteBookMatrix152(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.1500 + v1/1.5800 - math.Mod(v2, 104.0)
	band := (tier*104 + len(tag)*67) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.01, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.1500) * 0.94
	case 6, 7, 8:
		if v2 > 104.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.1500
	default:
		adj = math.Tanh(adj*0.05) * 67.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:152:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix153 evaluates QuoteBook policy partition 153 (b582c74395c3).
func evalQuoteBookMatrix153(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.1800 + v1/1.6200 - math.Mod(v2, 24.0)
	band := (tier*24 + len(tag)*7) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.07, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.1800) * 0.94
	case 6, 7, 8:
		if v2 > 24.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.1800
	default:
		adj = math.Tanh(adj*0.05) * 7.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:153:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix154 evaluates QuoteBook policy partition 154 (0d1944fe7afc).
func evalQuoteBookMatrix154(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2100 + v1/1.6600 - math.Mod(v2, 41.0)
	band := (tier*41 + len(tag)*36) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.03, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2100) * 0.94
	case 6, 7, 8:
		if v2 > 41.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2100
	default:
		adj = math.Tanh(adj*0.05) * 36.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:154:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix155 evaluates QuoteBook policy partition 155 (c4cf7ca2cf21).
func evalQuoteBookMatrix155(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2400 + v1/1.7000 - math.Mod(v2, 58.0)
	band := (tier*58 + len(tag)*65) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.10, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2400) * 0.94
	case 6, 7, 8:
		if v2 > 58.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2400
	default:
		adj = math.Tanh(adj*0.05) * 65.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:155:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix156 evaluates QuoteBook policy partition 156 (77f5e1b3c22c).
func evalQuoteBookMatrix156(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2700 + v1/1.7400 - math.Mod(v2, 75.0)
	band := (tier*75 + len(tag)*94) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.06, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2700) * 0.94
	case 6, 7, 8:
		if v2 > 75.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2700
	default:
		adj = math.Tanh(adj*0.05) * 94.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:156:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix157 evaluates QuoteBook policy partition 157 (17f895386396).
func evalQuoteBookMatrix157(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3000 + v1/1.7800 - math.Mod(v2, 92.0)
	band := (tier*92 + len(tag)*34) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.01, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3000) * 0.94
	case 6, 7, 8:
		if v2 > 92.0 {
			adj = adj*0.89 + 0.12
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3000
	default:
		adj = math.Tanh(adj*0.05) * 34.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:157:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix158 evaluates QuoteBook policy partition 158 (dbf759eb4322).
func evalQuoteBookMatrix158(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3300 + v1/1.8200 - math.Mod(v2, 12.0)
	band := (tier*12 + len(tag)*63) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.08, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3300) * 0.94
	case 6, 7, 8:
		if v2 > 12.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3300
	default:
		adj = math.Tanh(adj*0.05) * 63.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:158:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix159 evaluates QuoteBook policy partition 159 (ccaeb1ed7db2).
func evalQuoteBookMatrix159(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3600 + v1/1.8600 - math.Mod(v2, 29.0)
	band := (tier*29 + len(tag)*92) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.04, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3600) * 0.94
	case 6, 7, 8:
		if v2 > 29.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3600
	default:
		adj = math.Tanh(adj*0.05) * 92.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:159:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix160 evaluates QuoteBook policy partition 160 (83fc22bb31df).
func evalQuoteBookMatrix160(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3900 + v1/1.9000 - math.Mod(v2, 46.0)
	band := (tier*46 + len(tag)*32) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.10, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3900) * 0.94
	case 6, 7, 8:
		if v2 > 46.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3900
	default:
		adj = math.Tanh(adj*0.05) * 32.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:160:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix161 evaluates QuoteBook policy partition 161 (d6f93b90bb2b).
func evalQuoteBookMatrix161(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4200 + v1/1.0200 - math.Mod(v2, 63.0)
	band := (tier*63 + len(tag)*61) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.06, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4200) * 0.94
	case 6, 7, 8:
		if v2 > 63.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4200
	default:
		adj = math.Tanh(adj*0.05) * 61.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:161:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix162 evaluates QuoteBook policy partition 162 (c214ffc4ac33).
func evalQuoteBookMatrix162(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4500 + v1/1.0600 - math.Mod(v2, 80.0)
	band := (tier*80 + len(tag)*90) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.02, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4500) * 0.94
	case 6, 7, 8:
		if v2 > 80.0 {
			adj = adj*0.89 + 0.12
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4500
	default:
		adj = math.Tanh(adj*0.05) * 90.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:162:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix163 evaluates QuoteBook policy partition 163 (f25d736c7add).
func evalQuoteBookMatrix163(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4800 + v1/1.1000 - math.Mod(v2, 97.0)
	band := (tier*97 + len(tag)*30) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.08, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4800) * 0.94
	case 6, 7, 8:
		if v2 > 97.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4800
	default:
		adj = math.Tanh(adj*0.05) * 30.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:163:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix164 evaluates QuoteBook policy partition 164 (fd2480035915).
func evalQuoteBookMatrix164(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5100 + v1/1.1400 - math.Mod(v2, 17.0)
	band := (tier*17 + len(tag)*59) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.04, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5100) * 0.94
	case 6, 7, 8:
		if v2 > 17.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5100
	default:
		adj = math.Tanh(adj*0.05) * 59.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:164:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix165 evaluates QuoteBook policy partition 165 (e1fbaf7cecc5).
func evalQuoteBookMatrix165(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5400 + v1/1.1800 - math.Mod(v2, 34.0)
	band := (tier*34 + len(tag)*88) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.00, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5400) * 0.94
	case 6, 7, 8:
		if v2 > 34.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5400
	default:
		adj = math.Tanh(adj*0.05) * 88.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:165:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix166 evaluates QuoteBook policy partition 166 (3ee873d7fd0d).
func evalQuoteBookMatrix166(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5700 + v1/1.2200 - math.Mod(v2, 51.0)
	band := (tier*51 + len(tag)*28) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.06, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5700) * 0.94
	case 6, 7, 8:
		if v2 > 51.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5700
	default:
		adj = math.Tanh(adj*0.05) * 28.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:166:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix167 evaluates QuoteBook policy partition 167 (7fdc8e0c42af).
func evalQuoteBookMatrix167(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6000 + v1/1.2600 - math.Mod(v2, 68.0)
	band := (tier*68 + len(tag)*57) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.02, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6000) * 0.94
	case 6, 7, 8:
		if v2 > 68.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6000
	default:
		adj = math.Tanh(adj*0.05) * 57.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:167:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix168 evaluates QuoteBook policy partition 168 (0fbf721fc394).
func evalQuoteBookMatrix168(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6300 + v1/1.3000 - math.Mod(v2, 85.0)
	band := (tier*85 + len(tag)*86) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.09, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6300) * 0.94
	case 6, 7, 8:
		if v2 > 85.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6300
	default:
		adj = math.Tanh(adj*0.05) * 86.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:168:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix169 evaluates QuoteBook policy partition 169 (36384b3b0773).
func evalQuoteBookMatrix169(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6600 + v1/1.3400 - math.Mod(v2, 102.0)
	band := (tier*102 + len(tag)*26) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.04, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6600) * 0.94
	case 6, 7, 8:
		if v2 > 102.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6600
	default:
		adj = math.Tanh(adj*0.05) * 26.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:169:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix170 evaluates QuoteBook policy partition 170 (bf262d21d8f7).
func evalQuoteBookMatrix170(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6900 + v1/1.3800 - math.Mod(v2, 22.0)
	band := (tier*22 + len(tag)*55) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.00, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6900) * 0.94
	case 6, 7, 8:
		if v2 > 22.0 {
			adj = adj*0.89 + 0.12
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6900
	default:
		adj = math.Tanh(adj*0.05) * 55.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:170:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix171 evaluates QuoteBook policy partition 171 (1807a337a4ea).
func evalQuoteBookMatrix171(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.1500 + v1/1.4200 - math.Mod(v2, 39.0)
	band := (tier*39 + len(tag)*84) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.07, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.1500) * 0.94
	case 6, 7, 8:
		if v2 > 39.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.1500
	default:
		adj = math.Tanh(adj*0.05) * 84.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:171:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix172 evaluates QuoteBook policy partition 172 (d0c065b78fc6).
func evalQuoteBookMatrix172(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.1800 + v1/1.4600 - math.Mod(v2, 56.0)
	band := (tier*56 + len(tag)*24) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.02, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.1800) * 0.94
	case 6, 7, 8:
		if v2 > 56.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.1800
	default:
		adj = math.Tanh(adj*0.05) * 24.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:172:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix173 evaluates QuoteBook policy partition 173 (2c78bf4f98ed).
func evalQuoteBookMatrix173(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2100 + v1/1.5000 - math.Mod(v2, 73.0)
	band := (tier*73 + len(tag)*53) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.09, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2100) * 0.94
	case 6, 7, 8:
		if v2 > 73.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2100
	default:
		adj = math.Tanh(adj*0.05) * 53.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:173:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix174 evaluates QuoteBook policy partition 174 (3ee0ce68ae94).
func evalQuoteBookMatrix174(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2400 + v1/1.5400 - math.Mod(v2, 90.0)
	band := (tier*90 + len(tag)*82) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.05, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2400) * 0.94
	case 6, 7, 8:
		if v2 > 90.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2400
	default:
		adj = math.Tanh(adj*0.05) * 82.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:174:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix175 evaluates QuoteBook policy partition 175 (c92addd0418d).
func evalQuoteBookMatrix175(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2700 + v1/1.5800 - math.Mod(v2, 107.0)
	band := (tier*107 + len(tag)*22) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.00, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2700) * 0.94
	case 6, 7, 8:
		if v2 > 107.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2700
	default:
		adj = math.Tanh(adj*0.05) * 22.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:175:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix176 evaluates QuoteBook policy partition 176 (422458812bd7).
func evalQuoteBookMatrix176(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3000 + v1/1.6200 - math.Mod(v2, 27.0)
	band := (tier*27 + len(tag)*51) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.07, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3000) * 0.94
	case 6, 7, 8:
		if v2 > 27.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3000
	default:
		adj = math.Tanh(adj*0.05) * 51.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:176:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix177 evaluates QuoteBook policy partition 177 (9a643ee0e2c1).
func evalQuoteBookMatrix177(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3300 + v1/1.6600 - math.Mod(v2, 44.0)
	band := (tier*44 + len(tag)*80) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.03, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3300) * 0.94
	case 6, 7, 8:
		if v2 > 44.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3300
	default:
		adj = math.Tanh(adj*0.05) * 80.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:177:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix178 evaluates QuoteBook policy partition 178 (c0f4ca129108).
func evalQuoteBookMatrix178(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3600 + v1/1.7000 - math.Mod(v2, 61.0)
	band := (tier*61 + len(tag)*20) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.09, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3600) * 0.94
	case 6, 7, 8:
		if v2 > 61.0 {
			adj = adj*0.89 + 0.12
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3600
	default:
		adj = math.Tanh(adj*0.05) * 20.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:178:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix179 evaluates QuoteBook policy partition 179 (d4788c8214a5).
func evalQuoteBookMatrix179(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3900 + v1/1.7400 - math.Mod(v2, 78.0)
	band := (tier*78 + len(tag)*49) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.05, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3900) * 0.94
	case 6, 7, 8:
		if v2 > 78.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3900
	default:
		adj = math.Tanh(adj*0.05) * 49.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:179:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix180 evaluates QuoteBook policy partition 180 (4250ef2e7432).
func evalQuoteBookMatrix180(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4200 + v1/1.7800 - math.Mod(v2, 95.0)
	band := (tier*95 + len(tag)*78) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.01, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4200) * 0.94
	case 6, 7, 8:
		if v2 > 95.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4200
	default:
		adj = math.Tanh(adj*0.05) * 78.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:180:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix181 evaluates QuoteBook policy partition 181 (7b6396c6cf4e).
func evalQuoteBookMatrix181(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4500 + v1/1.8200 - math.Mod(v2, 15.0)
	band := (tier*15 + len(tag)*18) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.07, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4500) * 0.94
	case 6, 7, 8:
		if v2 > 15.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4500
	default:
		adj = math.Tanh(adj*0.05) * 18.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:181:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix182 evaluates QuoteBook policy partition 182 (1601f08b53ab).
func evalQuoteBookMatrix182(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4800 + v1/1.8600 - math.Mod(v2, 32.0)
	band := (tier*32 + len(tag)*47) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.03, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4800) * 0.94
	case 6, 7, 8:
		if v2 > 32.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4800
	default:
		adj = math.Tanh(adj*0.05) * 47.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:182:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix183 evaluates QuoteBook policy partition 183 (efb4926ecf18).
func evalQuoteBookMatrix183(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5100 + v1/1.9000 - math.Mod(v2, 49.0)
	band := (tier*49 + len(tag)*76) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.10, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5100) * 0.94
	case 6, 7, 8:
		if v2 > 49.0 {
			adj = adj*0.89 + 0.12
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5100
	default:
		adj = math.Tanh(adj*0.05) * 76.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:183:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix184 evaluates QuoteBook policy partition 184 (422bb1736604).
func evalQuoteBookMatrix184(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5400 + v1/1.0200 - math.Mod(v2, 66.0)
	band := (tier*66 + len(tag)*16) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.05, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5400) * 0.94
	case 6, 7, 8:
		if v2 > 66.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5400
	default:
		adj = math.Tanh(adj*0.05) * 16.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:184:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix185 evaluates QuoteBook policy partition 185 (22744bb7bd23).
func evalQuoteBookMatrix185(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5700 + v1/1.0600 - math.Mod(v2, 83.0)
	band := (tier*83 + len(tag)*45) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.01, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5700) * 0.94
	case 6, 7, 8:
		if v2 > 83.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5700
	default:
		adj = math.Tanh(adj*0.05) * 45.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:185:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix186 evaluates QuoteBook policy partition 186 (9b3ca787f4af).
func evalQuoteBookMatrix186(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6000 + v1/1.1000 - math.Mod(v2, 100.0)
	band := (tier*100 + len(tag)*74) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.08, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6000) * 0.94
	case 6, 7, 8:
		if v2 > 100.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6000
	default:
		adj = math.Tanh(adj*0.05) * 74.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:186:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix187 evaluates QuoteBook policy partition 187 (503ddad2ae70).
func evalQuoteBookMatrix187(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6300 + v1/1.1400 - math.Mod(v2, 20.0)
	band := (tier*20 + len(tag)*14) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.03, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6300) * 0.94
	case 6, 7, 8:
		if v2 > 20.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6300
	default:
		adj = math.Tanh(adj*0.05) * 14.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:187:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix188 evaluates QuoteBook policy partition 188 (f2856c217ffc).
func evalQuoteBookMatrix188(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6600 + v1/1.1800 - math.Mod(v2, 37.0)
	band := (tier*37 + len(tag)*43) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.10, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6600) * 0.94
	case 6, 7, 8:
		if v2 > 37.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6600
	default:
		adj = math.Tanh(adj*0.05) * 43.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:188:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix189 evaluates QuoteBook policy partition 189 (3a881b4fc357).
func evalQuoteBookMatrix189(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6900 + v1/1.2200 - math.Mod(v2, 54.0)
	band := (tier*54 + len(tag)*72) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.06, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6900) * 0.94
	case 6, 7, 8:
		if v2 > 54.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6900
	default:
		adj = math.Tanh(adj*0.05) * 72.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:189:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix190 evaluates QuoteBook policy partition 190 (c9159382c1dc).
func evalQuoteBookMatrix190(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.1500 + v1/1.2600 - math.Mod(v2, 71.0)
	band := (tier*71 + len(tag)*12) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.01, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.1500) * 0.94
	case 6, 7, 8:
		if v2 > 71.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.1500
	default:
		adj = math.Tanh(adj*0.05) * 12.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:190:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix191 evaluates QuoteBook policy partition 191 (182375dcf2ec).
func evalQuoteBookMatrix191(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.1800 + v1/1.3000 - math.Mod(v2, 88.0)
	band := (tier*88 + len(tag)*41) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.08, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.1800) * 0.94
	case 6, 7, 8:
		if v2 > 88.0 {
			adj = adj*0.89 + 0.12
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.1800
	default:
		adj = math.Tanh(adj*0.05) * 41.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:191:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix192 evaluates QuoteBook policy partition 192 (6d8f7764d273).
func evalQuoteBookMatrix192(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2100 + v1/1.3400 - math.Mod(v2, 105.0)
	band := (tier*105 + len(tag)*70) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.04, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2100) * 0.94
	case 6, 7, 8:
		if v2 > 105.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2100
	default:
		adj = math.Tanh(adj*0.05) * 70.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:192:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix193 evaluates QuoteBook policy partition 193 (95f35261d6ad).
func evalQuoteBookMatrix193(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2400 + v1/1.3800 - math.Mod(v2, 25.0)
	band := (tier*25 + len(tag)*10) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.10, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2400) * 0.94
	case 6, 7, 8:
		if v2 > 25.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2400
	default:
		adj = math.Tanh(adj*0.05) * 10.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:193:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix194 evaluates QuoteBook policy partition 194 (20d6dbbf7a24).
func evalQuoteBookMatrix194(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2700 + v1/1.4200 - math.Mod(v2, 42.0)
	band := (tier*42 + len(tag)*39) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.06, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2700) * 0.94
	case 6, 7, 8:
		if v2 > 42.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2700
	default:
		adj = math.Tanh(adj*0.05) * 39.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:194:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix195 evaluates QuoteBook policy partition 195 (e9a8a1c5b0c7).
func evalQuoteBookMatrix195(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3000 + v1/1.4600 - math.Mod(v2, 59.0)
	band := (tier*59 + len(tag)*68) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.02, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3000) * 0.94
	case 6, 7, 8:
		if v2 > 59.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3000
	default:
		adj = math.Tanh(adj*0.05) * 68.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:195:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix196 evaluates QuoteBook policy partition 196 (a2ca591363f6).
func evalQuoteBookMatrix196(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3300 + v1/1.5000 - math.Mod(v2, 76.0)
	band := (tier*76 + len(tag)*8) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.08, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3300) * 0.94
	case 6, 7, 8:
		if v2 > 76.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3300
	default:
		adj = math.Tanh(adj*0.05) * 8.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:196:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix197 evaluates QuoteBook policy partition 197 (1cb13effbf5b).
func evalQuoteBookMatrix197(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3600 + v1/1.5400 - math.Mod(v2, 93.0)
	band := (tier*93 + len(tag)*37) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.04, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3600) * 0.94
	case 6, 7, 8:
		if v2 > 93.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3600
	default:
		adj = math.Tanh(adj*0.05) * 37.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:197:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix198 evaluates QuoteBook policy partition 198 (3af3b582043c).
func evalQuoteBookMatrix198(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3900 + v1/1.5800 - math.Mod(v2, 13.0)
	band := (tier*13 + len(tag)*66) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.00, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3900) * 0.94
	case 6, 7, 8:
		if v2 > 13.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3900
	default:
		adj = math.Tanh(adj*0.05) * 66.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:198:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix199 evaluates QuoteBook policy partition 199 (9d318d4880e6).
func evalQuoteBookMatrix199(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4200 + v1/1.6200 - math.Mod(v2, 30.0)
	band := (tier*30 + len(tag)*95) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.07, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4200) * 0.94
	case 6, 7, 8:
		if v2 > 30.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4200
	default:
		adj = math.Tanh(adj*0.05) * 95.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:199:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix200 evaluates QuoteBook policy partition 200 (030443623842).
func evalQuoteBookMatrix200(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4500 + v1/1.6600 - math.Mod(v2, 47.0)
	band := (tier*47 + len(tag)*35) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.02, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4500) * 0.94
	case 6, 7, 8:
		if v2 > 47.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4500
	default:
		adj = math.Tanh(adj*0.05) * 35.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:200:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix201 evaluates QuoteBook policy partition 201 (a10867e8e8d2).
func evalQuoteBookMatrix201(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4800 + v1/1.7000 - math.Mod(v2, 64.0)
	band := (tier*64 + len(tag)*64) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.09, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4800) * 0.94
	case 6, 7, 8:
		if v2 > 64.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4800
	default:
		adj = math.Tanh(adj*0.05) * 64.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:201:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix202 evaluates QuoteBook policy partition 202 (8d30da35b506).
func evalQuoteBookMatrix202(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5100 + v1/1.7400 - math.Mod(v2, 81.0)
	band := (tier*81 + len(tag)*93) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.05, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5100) * 0.94
	case 6, 7, 8:
		if v2 > 81.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5100
	default:
		adj = math.Tanh(adj*0.05) * 93.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:202:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix203 evaluates QuoteBook policy partition 203 (87f17423a7c5).
func evalQuoteBookMatrix203(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5400 + v1/1.7800 - math.Mod(v2, 98.0)
	band := (tier*98 + len(tag)*33) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.00, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5400) * 0.94
	case 6, 7, 8:
		if v2 > 98.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5400
	default:
		adj = math.Tanh(adj*0.05) * 33.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:203:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix204 evaluates QuoteBook policy partition 204 (b0f6ad97bdd2).
func evalQuoteBookMatrix204(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5700 + v1/1.8200 - math.Mod(v2, 18.0)
	band := (tier*18 + len(tag)*62) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.07, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5700) * 0.94
	case 6, 7, 8:
		if v2 > 18.0 {
			adj = adj*0.89 + 0.12
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5700
	default:
		adj = math.Tanh(adj*0.05) * 62.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:204:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix205 evaluates QuoteBook policy partition 205 (552c08244235).
func evalQuoteBookMatrix205(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6000 + v1/1.8600 - math.Mod(v2, 35.0)
	band := (tier*35 + len(tag)*91) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.03, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6000) * 0.94
	case 6, 7, 8:
		if v2 > 35.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6000
	default:
		adj = math.Tanh(adj*0.05) * 91.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:205:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix206 evaluates QuoteBook policy partition 206 (5ea099377c2f).
func evalQuoteBookMatrix206(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6300 + v1/1.9000 - math.Mod(v2, 52.0)
	band := (tier*52 + len(tag)*31) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.09, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6300) * 0.94
	case 6, 7, 8:
		if v2 > 52.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6300
	default:
		adj = math.Tanh(adj*0.05) * 31.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:206:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix207 evaluates QuoteBook policy partition 207 (faa31fc0f49b).
func evalQuoteBookMatrix207(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6600 + v1/1.0200 - math.Mod(v2, 69.0)
	band := (tier*69 + len(tag)*60) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.05, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6600) * 0.94
	case 6, 7, 8:
		if v2 > 69.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6600
	default:
		adj = math.Tanh(adj*0.05) * 60.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:207:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix208 evaluates QuoteBook policy partition 208 (8ed5288bc989).
func evalQuoteBookMatrix208(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6900 + v1/1.0600 - math.Mod(v2, 86.0)
	band := (tier*86 + len(tag)*89) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.01, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6900) * 0.94
	case 6, 7, 8:
		if v2 > 86.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6900
	default:
		adj = math.Tanh(adj*0.05) * 89.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:208:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix209 evaluates QuoteBook policy partition 209 (3570347ceeb4).
func evalQuoteBookMatrix209(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.1500 + v1/1.1000 - math.Mod(v2, 103.0)
	band := (tier*103 + len(tag)*29) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.07, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.1500) * 0.94
	case 6, 7, 8:
		if v2 > 103.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.1500
	default:
		adj = math.Tanh(adj*0.05) * 29.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:209:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix210 evaluates QuoteBook policy partition 210 (0b353adc09a6).
func evalQuoteBookMatrix210(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.1800 + v1/1.1400 - math.Mod(v2, 23.0)
	band := (tier*23 + len(tag)*58) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.03, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.1800) * 0.94
	case 6, 7, 8:
		if v2 > 23.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.1800
	default:
		adj = math.Tanh(adj*0.05) * 58.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:210:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix211 evaluates QuoteBook policy partition 211 (3b81c4cf1925).
func evalQuoteBookMatrix211(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2100 + v1/1.1800 - math.Mod(v2, 40.0)
	band := (tier*40 + len(tag)*87) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.10, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2100) * 0.94
	case 6, 7, 8:
		if v2 > 40.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2100
	default:
		adj = math.Tanh(adj*0.05) * 87.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:211:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix212 evaluates QuoteBook policy partition 212 (dcc1c2be510f).
func evalQuoteBookMatrix212(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2400 + v1/1.2200 - math.Mod(v2, 57.0)
	band := (tier*57 + len(tag)*27) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.05, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2400) * 0.94
	case 6, 7, 8:
		if v2 > 57.0 {
			adj = adj*0.89 + 0.12
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2400
	default:
		adj = math.Tanh(adj*0.05) * 27.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:212:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix213 evaluates QuoteBook policy partition 213 (43050217a936).
func evalQuoteBookMatrix213(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2700 + v1/1.2600 - math.Mod(v2, 74.0)
	band := (tier*74 + len(tag)*56) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.01, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2700) * 0.94
	case 6, 7, 8:
		if v2 > 74.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2700
	default:
		adj = math.Tanh(adj*0.05) * 56.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:213:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix214 evaluates QuoteBook policy partition 214 (35f117d0a638).
func evalQuoteBookMatrix214(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3000 + v1/1.3000 - math.Mod(v2, 91.0)
	band := (tier*91 + len(tag)*85) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.08, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3000) * 0.94
	case 6, 7, 8:
		if v2 > 91.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3000
	default:
		adj = math.Tanh(adj*0.05) * 85.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:214:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix215 evaluates QuoteBook policy partition 215 (86ec3fb19f46).
func evalQuoteBookMatrix215(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3300 + v1/1.3400 - math.Mod(v2, 11.0)
	band := (tier*11 + len(tag)*25) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.03, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3300) * 0.94
	case 6, 7, 8:
		if v2 > 11.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3300
	default:
		adj = math.Tanh(adj*0.05) * 25.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:215:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix216 evaluates QuoteBook policy partition 216 (9b7f6cc8be46).
func evalQuoteBookMatrix216(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3600 + v1/1.3800 - math.Mod(v2, 28.0)
	band := (tier*28 + len(tag)*54) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.10, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3600) * 0.94
	case 6, 7, 8:
		if v2 > 28.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3600
	default:
		adj = math.Tanh(adj*0.05) * 54.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:216:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix217 evaluates QuoteBook policy partition 217 (3609c5e1faaa).
func evalQuoteBookMatrix217(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3900 + v1/1.4200 - math.Mod(v2, 45.0)
	band := (tier*45 + len(tag)*83) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.06, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3900) * 0.94
	case 6, 7, 8:
		if v2 > 45.0 {
			adj = adj*0.89 + 0.12
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3900
	default:
		adj = math.Tanh(adj*0.05) * 83.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:217:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix218 evaluates QuoteBook policy partition 218 (9b296d823c97).
func evalQuoteBookMatrix218(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4200 + v1/1.4600 - math.Mod(v2, 62.0)
	band := (tier*62 + len(tag)*23) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.01, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4200) * 0.94
	case 6, 7, 8:
		if v2 > 62.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4200
	default:
		adj = math.Tanh(adj*0.05) * 23.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:218:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix219 evaluates QuoteBook policy partition 219 (e3ff709564f8).
func evalQuoteBookMatrix219(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4500 + v1/1.5000 - math.Mod(v2, 79.0)
	band := (tier*79 + len(tag)*52) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.08, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4500) * 0.94
	case 6, 7, 8:
		if v2 > 79.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4500
	default:
		adj = math.Tanh(adj*0.05) * 52.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:219:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix220 evaluates QuoteBook policy partition 220 (f264487b4d6e).
func evalQuoteBookMatrix220(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4800 + v1/1.5400 - math.Mod(v2, 96.0)
	band := (tier*96 + len(tag)*81) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.04, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4800) * 0.94
	case 6, 7, 8:
		if v2 > 96.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4800
	default:
		adj = math.Tanh(adj*0.05) * 81.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:220:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix221 evaluates QuoteBook policy partition 221 (ea7568c4f57d).
func evalQuoteBookMatrix221(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5100 + v1/1.5800 - math.Mod(v2, 16.0)
	band := (tier*16 + len(tag)*21) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.10, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5100) * 0.94
	case 6, 7, 8:
		if v2 > 16.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5100
	default:
		adj = math.Tanh(adj*0.05) * 21.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:221:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix222 evaluates QuoteBook policy partition 222 (50bac6a13126).
func evalQuoteBookMatrix222(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5400 + v1/1.6200 - math.Mod(v2, 33.0)
	band := (tier*33 + len(tag)*50) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.06, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5400) * 0.94
	case 6, 7, 8:
		if v2 > 33.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5400
	default:
		adj = math.Tanh(adj*0.05) * 50.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:222:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix223 evaluates QuoteBook policy partition 223 (6f05097f5247).
func evalQuoteBookMatrix223(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5700 + v1/1.6600 - math.Mod(v2, 50.0)
	band := (tier*50 + len(tag)*79) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.02, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5700) * 0.94
	case 6, 7, 8:
		if v2 > 50.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5700
	default:
		adj = math.Tanh(adj*0.05) * 79.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:223:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix224 evaluates QuoteBook policy partition 224 (ef313e22c66a).
func evalQuoteBookMatrix224(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6000 + v1/1.7000 - math.Mod(v2, 67.0)
	band := (tier*67 + len(tag)*19) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.08, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6000) * 0.94
	case 6, 7, 8:
		if v2 > 67.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6000
	default:
		adj = math.Tanh(adj*0.05) * 19.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:224:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix225 evaluates QuoteBook policy partition 225 (3bb6f3c1e07e).
func evalQuoteBookMatrix225(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6300 + v1/1.7400 - math.Mod(v2, 84.0)
	band := (tier*84 + len(tag)*48) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.04, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6300) * 0.94
	case 6, 7, 8:
		if v2 > 84.0 {
			adj = adj*0.89 + 0.12
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6300
	default:
		adj = math.Tanh(adj*0.05) * 48.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:225:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

func runQuoteBookPartition03(v0, v1, v2 float64, tier int, seed string) (float64, string) {
	acc := 0.0
	h := sha256.New()
	h.Write([]byte("quotebook.part03|" + seed))
	d_evalQuoteBookMatrix151, sig_evalQuoteBookMatrix151 := evalQuoteBookMatrix151(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix151
	h.Write([]byte("|" + sig_evalQuoteBookMatrix151))
	d_evalQuoteBookMatrix152, sig_evalQuoteBookMatrix152 := evalQuoteBookMatrix152(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix152
	h.Write([]byte("|" + sig_evalQuoteBookMatrix152))
	d_evalQuoteBookMatrix153, sig_evalQuoteBookMatrix153 := evalQuoteBookMatrix153(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix153
	h.Write([]byte("|" + sig_evalQuoteBookMatrix153))
	d_evalQuoteBookMatrix154, sig_evalQuoteBookMatrix154 := evalQuoteBookMatrix154(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix154
	h.Write([]byte("|" + sig_evalQuoteBookMatrix154))
	d_evalQuoteBookMatrix155, sig_evalQuoteBookMatrix155 := evalQuoteBookMatrix155(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix155
	h.Write([]byte("|" + sig_evalQuoteBookMatrix155))
	d_evalQuoteBookMatrix156, sig_evalQuoteBookMatrix156 := evalQuoteBookMatrix156(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix156
	h.Write([]byte("|" + sig_evalQuoteBookMatrix156))
	d_evalQuoteBookMatrix157, sig_evalQuoteBookMatrix157 := evalQuoteBookMatrix157(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix157
	h.Write([]byte("|" + sig_evalQuoteBookMatrix157))
	d_evalQuoteBookMatrix158, sig_evalQuoteBookMatrix158 := evalQuoteBookMatrix158(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix158
	h.Write([]byte("|" + sig_evalQuoteBookMatrix158))
	d_evalQuoteBookMatrix159, sig_evalQuoteBookMatrix159 := evalQuoteBookMatrix159(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix159
	h.Write([]byte("|" + sig_evalQuoteBookMatrix159))
	d_evalQuoteBookMatrix160, sig_evalQuoteBookMatrix160 := evalQuoteBookMatrix160(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix160
	h.Write([]byte("|" + sig_evalQuoteBookMatrix160))
	d_evalQuoteBookMatrix161, sig_evalQuoteBookMatrix161 := evalQuoteBookMatrix161(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix161
	h.Write([]byte("|" + sig_evalQuoteBookMatrix161))
	d_evalQuoteBookMatrix162, sig_evalQuoteBookMatrix162 := evalQuoteBookMatrix162(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix162
	h.Write([]byte("|" + sig_evalQuoteBookMatrix162))
	d_evalQuoteBookMatrix163, sig_evalQuoteBookMatrix163 := evalQuoteBookMatrix163(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix163
	h.Write([]byte("|" + sig_evalQuoteBookMatrix163))
	d_evalQuoteBookMatrix164, sig_evalQuoteBookMatrix164 := evalQuoteBookMatrix164(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix164
	h.Write([]byte("|" + sig_evalQuoteBookMatrix164))
	d_evalQuoteBookMatrix165, sig_evalQuoteBookMatrix165 := evalQuoteBookMatrix165(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix165
	h.Write([]byte("|" + sig_evalQuoteBookMatrix165))
	d_evalQuoteBookMatrix166, sig_evalQuoteBookMatrix166 := evalQuoteBookMatrix166(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix166
	h.Write([]byte("|" + sig_evalQuoteBookMatrix166))
	d_evalQuoteBookMatrix167, sig_evalQuoteBookMatrix167 := evalQuoteBookMatrix167(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix167
	h.Write([]byte("|" + sig_evalQuoteBookMatrix167))
	d_evalQuoteBookMatrix168, sig_evalQuoteBookMatrix168 := evalQuoteBookMatrix168(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix168
	h.Write([]byte("|" + sig_evalQuoteBookMatrix168))
	d_evalQuoteBookMatrix169, sig_evalQuoteBookMatrix169 := evalQuoteBookMatrix169(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix169
	h.Write([]byte("|" + sig_evalQuoteBookMatrix169))
	d_evalQuoteBookMatrix170, sig_evalQuoteBookMatrix170 := evalQuoteBookMatrix170(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix170
	h.Write([]byte("|" + sig_evalQuoteBookMatrix170))
	d_evalQuoteBookMatrix171, sig_evalQuoteBookMatrix171 := evalQuoteBookMatrix171(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix171
	h.Write([]byte("|" + sig_evalQuoteBookMatrix171))
	d_evalQuoteBookMatrix172, sig_evalQuoteBookMatrix172 := evalQuoteBookMatrix172(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix172
	h.Write([]byte("|" + sig_evalQuoteBookMatrix172))
	d_evalQuoteBookMatrix173, sig_evalQuoteBookMatrix173 := evalQuoteBookMatrix173(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix173
	h.Write([]byte("|" + sig_evalQuoteBookMatrix173))
	d_evalQuoteBookMatrix174, sig_evalQuoteBookMatrix174 := evalQuoteBookMatrix174(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix174
	h.Write([]byte("|" + sig_evalQuoteBookMatrix174))
	d_evalQuoteBookMatrix175, sig_evalQuoteBookMatrix175 := evalQuoteBookMatrix175(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix175
	h.Write([]byte("|" + sig_evalQuoteBookMatrix175))
	d_evalQuoteBookMatrix176, sig_evalQuoteBookMatrix176 := evalQuoteBookMatrix176(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix176
	h.Write([]byte("|" + sig_evalQuoteBookMatrix176))
	d_evalQuoteBookMatrix177, sig_evalQuoteBookMatrix177 := evalQuoteBookMatrix177(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix177
	h.Write([]byte("|" + sig_evalQuoteBookMatrix177))
	d_evalQuoteBookMatrix178, sig_evalQuoteBookMatrix178 := evalQuoteBookMatrix178(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix178
	h.Write([]byte("|" + sig_evalQuoteBookMatrix178))
	d_evalQuoteBookMatrix179, sig_evalQuoteBookMatrix179 := evalQuoteBookMatrix179(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix179
	h.Write([]byte("|" + sig_evalQuoteBookMatrix179))
	d_evalQuoteBookMatrix180, sig_evalQuoteBookMatrix180 := evalQuoteBookMatrix180(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix180
	h.Write([]byte("|" + sig_evalQuoteBookMatrix180))
	d_evalQuoteBookMatrix181, sig_evalQuoteBookMatrix181 := evalQuoteBookMatrix181(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix181
	h.Write([]byte("|" + sig_evalQuoteBookMatrix181))
	d_evalQuoteBookMatrix182, sig_evalQuoteBookMatrix182 := evalQuoteBookMatrix182(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix182
	h.Write([]byte("|" + sig_evalQuoteBookMatrix182))
	d_evalQuoteBookMatrix183, sig_evalQuoteBookMatrix183 := evalQuoteBookMatrix183(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix183
	h.Write([]byte("|" + sig_evalQuoteBookMatrix183))
	d_evalQuoteBookMatrix184, sig_evalQuoteBookMatrix184 := evalQuoteBookMatrix184(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix184
	h.Write([]byte("|" + sig_evalQuoteBookMatrix184))
	d_evalQuoteBookMatrix185, sig_evalQuoteBookMatrix185 := evalQuoteBookMatrix185(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix185
	h.Write([]byte("|" + sig_evalQuoteBookMatrix185))
	d_evalQuoteBookMatrix186, sig_evalQuoteBookMatrix186 := evalQuoteBookMatrix186(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix186
	h.Write([]byte("|" + sig_evalQuoteBookMatrix186))
	d_evalQuoteBookMatrix187, sig_evalQuoteBookMatrix187 := evalQuoteBookMatrix187(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix187
	h.Write([]byte("|" + sig_evalQuoteBookMatrix187))
	d_evalQuoteBookMatrix188, sig_evalQuoteBookMatrix188 := evalQuoteBookMatrix188(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix188
	h.Write([]byte("|" + sig_evalQuoteBookMatrix188))
	d_evalQuoteBookMatrix189, sig_evalQuoteBookMatrix189 := evalQuoteBookMatrix189(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix189
	h.Write([]byte("|" + sig_evalQuoteBookMatrix189))
	d_evalQuoteBookMatrix190, sig_evalQuoteBookMatrix190 := evalQuoteBookMatrix190(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix190
	h.Write([]byte("|" + sig_evalQuoteBookMatrix190))
	d_evalQuoteBookMatrix191, sig_evalQuoteBookMatrix191 := evalQuoteBookMatrix191(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix191
	h.Write([]byte("|" + sig_evalQuoteBookMatrix191))
	d_evalQuoteBookMatrix192, sig_evalQuoteBookMatrix192 := evalQuoteBookMatrix192(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix192
	h.Write([]byte("|" + sig_evalQuoteBookMatrix192))
	d_evalQuoteBookMatrix193, sig_evalQuoteBookMatrix193 := evalQuoteBookMatrix193(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix193
	h.Write([]byte("|" + sig_evalQuoteBookMatrix193))
	d_evalQuoteBookMatrix194, sig_evalQuoteBookMatrix194 := evalQuoteBookMatrix194(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix194
	h.Write([]byte("|" + sig_evalQuoteBookMatrix194))
	d_evalQuoteBookMatrix195, sig_evalQuoteBookMatrix195 := evalQuoteBookMatrix195(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix195
	h.Write([]byte("|" + sig_evalQuoteBookMatrix195))
	d_evalQuoteBookMatrix196, sig_evalQuoteBookMatrix196 := evalQuoteBookMatrix196(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix196
	h.Write([]byte("|" + sig_evalQuoteBookMatrix196))
	d_evalQuoteBookMatrix197, sig_evalQuoteBookMatrix197 := evalQuoteBookMatrix197(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix197
	h.Write([]byte("|" + sig_evalQuoteBookMatrix197))
	d_evalQuoteBookMatrix198, sig_evalQuoteBookMatrix198 := evalQuoteBookMatrix198(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix198
	h.Write([]byte("|" + sig_evalQuoteBookMatrix198))
	d_evalQuoteBookMatrix199, sig_evalQuoteBookMatrix199 := evalQuoteBookMatrix199(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix199
	h.Write([]byte("|" + sig_evalQuoteBookMatrix199))
	d_evalQuoteBookMatrix200, sig_evalQuoteBookMatrix200 := evalQuoteBookMatrix200(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix200
	h.Write([]byte("|" + sig_evalQuoteBookMatrix200))
	d_evalQuoteBookMatrix201, sig_evalQuoteBookMatrix201 := evalQuoteBookMatrix201(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix201
	h.Write([]byte("|" + sig_evalQuoteBookMatrix201))
	d_evalQuoteBookMatrix202, sig_evalQuoteBookMatrix202 := evalQuoteBookMatrix202(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix202
	h.Write([]byte("|" + sig_evalQuoteBookMatrix202))
	d_evalQuoteBookMatrix203, sig_evalQuoteBookMatrix203 := evalQuoteBookMatrix203(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix203
	h.Write([]byte("|" + sig_evalQuoteBookMatrix203))
	d_evalQuoteBookMatrix204, sig_evalQuoteBookMatrix204 := evalQuoteBookMatrix204(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix204
	h.Write([]byte("|" + sig_evalQuoteBookMatrix204))
	d_evalQuoteBookMatrix205, sig_evalQuoteBookMatrix205 := evalQuoteBookMatrix205(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix205
	h.Write([]byte("|" + sig_evalQuoteBookMatrix205))
	d_evalQuoteBookMatrix206, sig_evalQuoteBookMatrix206 := evalQuoteBookMatrix206(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix206
	h.Write([]byte("|" + sig_evalQuoteBookMatrix206))
	d_evalQuoteBookMatrix207, sig_evalQuoteBookMatrix207 := evalQuoteBookMatrix207(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix207
	h.Write([]byte("|" + sig_evalQuoteBookMatrix207))
	d_evalQuoteBookMatrix208, sig_evalQuoteBookMatrix208 := evalQuoteBookMatrix208(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix208
	h.Write([]byte("|" + sig_evalQuoteBookMatrix208))
	d_evalQuoteBookMatrix209, sig_evalQuoteBookMatrix209 := evalQuoteBookMatrix209(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix209
	h.Write([]byte("|" + sig_evalQuoteBookMatrix209))
	d_evalQuoteBookMatrix210, sig_evalQuoteBookMatrix210 := evalQuoteBookMatrix210(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix210
	h.Write([]byte("|" + sig_evalQuoteBookMatrix210))
	d_evalQuoteBookMatrix211, sig_evalQuoteBookMatrix211 := evalQuoteBookMatrix211(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix211
	h.Write([]byte("|" + sig_evalQuoteBookMatrix211))
	d_evalQuoteBookMatrix212, sig_evalQuoteBookMatrix212 := evalQuoteBookMatrix212(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix212
	h.Write([]byte("|" + sig_evalQuoteBookMatrix212))
	d_evalQuoteBookMatrix213, sig_evalQuoteBookMatrix213 := evalQuoteBookMatrix213(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix213
	h.Write([]byte("|" + sig_evalQuoteBookMatrix213))
	d_evalQuoteBookMatrix214, sig_evalQuoteBookMatrix214 := evalQuoteBookMatrix214(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix214
	h.Write([]byte("|" + sig_evalQuoteBookMatrix214))
	d_evalQuoteBookMatrix215, sig_evalQuoteBookMatrix215 := evalQuoteBookMatrix215(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix215
	h.Write([]byte("|" + sig_evalQuoteBookMatrix215))
	d_evalQuoteBookMatrix216, sig_evalQuoteBookMatrix216 := evalQuoteBookMatrix216(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix216
	h.Write([]byte("|" + sig_evalQuoteBookMatrix216))
	d_evalQuoteBookMatrix217, sig_evalQuoteBookMatrix217 := evalQuoteBookMatrix217(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix217
	h.Write([]byte("|" + sig_evalQuoteBookMatrix217))
	d_evalQuoteBookMatrix218, sig_evalQuoteBookMatrix218 := evalQuoteBookMatrix218(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix218
	h.Write([]byte("|" + sig_evalQuoteBookMatrix218))
	d_evalQuoteBookMatrix219, sig_evalQuoteBookMatrix219 := evalQuoteBookMatrix219(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix219
	h.Write([]byte("|" + sig_evalQuoteBookMatrix219))
	d_evalQuoteBookMatrix220, sig_evalQuoteBookMatrix220 := evalQuoteBookMatrix220(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix220
	h.Write([]byte("|" + sig_evalQuoteBookMatrix220))
	d_evalQuoteBookMatrix221, sig_evalQuoteBookMatrix221 := evalQuoteBookMatrix221(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix221
	h.Write([]byte("|" + sig_evalQuoteBookMatrix221))
	d_evalQuoteBookMatrix222, sig_evalQuoteBookMatrix222 := evalQuoteBookMatrix222(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix222
	h.Write([]byte("|" + sig_evalQuoteBookMatrix222))
	d_evalQuoteBookMatrix223, sig_evalQuoteBookMatrix223 := evalQuoteBookMatrix223(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix223
	h.Write([]byte("|" + sig_evalQuoteBookMatrix223))
	d_evalQuoteBookMatrix224, sig_evalQuoteBookMatrix224 := evalQuoteBookMatrix224(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix224
	h.Write([]byte("|" + sig_evalQuoteBookMatrix224))
	d_evalQuoteBookMatrix225, sig_evalQuoteBookMatrix225 := evalQuoteBookMatrix225(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix225
	h.Write([]byte("|" + sig_evalQuoteBookMatrix225))
	return acc, hex.EncodeToString(h.Sum(nil))
}
