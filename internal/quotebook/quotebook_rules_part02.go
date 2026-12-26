package quotebook

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
)

// evalQuoteBookMatrix076 evaluates QuoteBook policy partition 076 (14aa25c08bac).
func evalQuoteBookMatrix076(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.1500 + v1/1.3000 - math.Mod(v2, 73.0)
	band := (tier*73 + len(tag)*88) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.00, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.1500) * 0.94
	case 6, 7, 8:
		if v2 > 73.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.1500
	default:
		adj = math.Tanh(adj*0.05) * 88.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:076:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix077 evaluates QuoteBook policy partition 077 (8d3d81001cc7).
func evalQuoteBookMatrix077(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.1800 + v1/1.3400 - math.Mod(v2, 90.0)
	band := (tier*90 + len(tag)*28) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.06, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.1800) * 0.94
	case 6, 7, 8:
		if v2 > 90.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.1800
	default:
		adj = math.Tanh(adj*0.05) * 28.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:077:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix078 evaluates QuoteBook policy partition 078 (853cc0048fc4).
func evalQuoteBookMatrix078(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2100 + v1/1.3800 - math.Mod(v2, 107.0)
	band := (tier*107 + len(tag)*57) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.02, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2100) * 0.94
	case 6, 7, 8:
		if v2 > 107.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2100
	default:
		adj = math.Tanh(adj*0.05) * 57.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:078:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix079 evaluates QuoteBook policy partition 079 (df0f19a34250).
func evalQuoteBookMatrix079(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2400 + v1/1.4200 - math.Mod(v2, 27.0)
	band := (tier*27 + len(tag)*86) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.09, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2400) * 0.94
	case 6, 7, 8:
		if v2 > 27.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2400
	default:
		adj = math.Tanh(adj*0.05) * 86.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:079:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix080 evaluates QuoteBook policy partition 080 (cd9deeb8b495).
func evalQuoteBookMatrix080(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2700 + v1/1.4600 - math.Mod(v2, 44.0)
	band := (tier*44 + len(tag)*26) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.04, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2700) * 0.94
	case 6, 7, 8:
		if v2 > 44.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2700
	default:
		adj = math.Tanh(adj*0.05) * 26.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:080:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix081 evaluates QuoteBook policy partition 081 (71ccbab17cf8).
func evalQuoteBookMatrix081(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3000 + v1/1.5000 - math.Mod(v2, 61.0)
	band := (tier*61 + len(tag)*55) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.00, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3000) * 0.94
	case 6, 7, 8:
		if v2 > 61.0 {
			adj = adj*0.89 + 0.12
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3000
	default:
		adj = math.Tanh(adj*0.05) * 55.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:081:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix082 evaluates QuoteBook policy partition 082 (209d10100b00).
func evalQuoteBookMatrix082(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3300 + v1/1.5400 - math.Mod(v2, 78.0)
	band := (tier*78 + len(tag)*84) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.07, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3300) * 0.94
	case 6, 7, 8:
		if v2 > 78.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3300
	default:
		adj = math.Tanh(adj*0.05) * 84.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:082:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix083 evaluates QuoteBook policy partition 083 (c1c4fc657fc0).
func evalQuoteBookMatrix083(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3600 + v1/1.5800 - math.Mod(v2, 95.0)
	band := (tier*95 + len(tag)*24) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.02, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3600) * 0.94
	case 6, 7, 8:
		if v2 > 95.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3600
	default:
		adj = math.Tanh(adj*0.05) * 24.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:083:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix084 evaluates QuoteBook policy partition 084 (e3614587fe37).
func evalQuoteBookMatrix084(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3900 + v1/1.6200 - math.Mod(v2, 15.0)
	band := (tier*15 + len(tag)*53) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.09, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3900) * 0.94
	case 6, 7, 8:
		if v2 > 15.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3900
	default:
		adj = math.Tanh(adj*0.05) * 53.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:084:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix085 evaluates QuoteBook policy partition 085 (7147327851b3).
func evalQuoteBookMatrix085(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4200 + v1/1.6600 - math.Mod(v2, 32.0)
	band := (tier*32 + len(tag)*82) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.05, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4200) * 0.94
	case 6, 7, 8:
		if v2 > 32.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4200
	default:
		adj = math.Tanh(adj*0.05) * 82.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:085:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix086 evaluates QuoteBook policy partition 086 (5b8ecc080c5a).
func evalQuoteBookMatrix086(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4500 + v1/1.7000 - math.Mod(v2, 49.0)
	band := (tier*49 + len(tag)*22) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.00, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4500) * 0.94
	case 6, 7, 8:
		if v2 > 49.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4500
	default:
		adj = math.Tanh(adj*0.05) * 22.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:086:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix087 evaluates QuoteBook policy partition 087 (98ca98efca12).
func evalQuoteBookMatrix087(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4800 + v1/1.7400 - math.Mod(v2, 66.0)
	band := (tier*66 + len(tag)*51) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.07, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4800) * 0.94
	case 6, 7, 8:
		if v2 > 66.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4800
	default:
		adj = math.Tanh(adj*0.05) * 51.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:087:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix088 evaluates QuoteBook policy partition 088 (8321d994b2b0).
func evalQuoteBookMatrix088(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5100 + v1/1.7800 - math.Mod(v2, 83.0)
	band := (tier*83 + len(tag)*80) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.03, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5100) * 0.94
	case 6, 7, 8:
		if v2 > 83.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5100
	default:
		adj = math.Tanh(adj*0.05) * 80.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:088:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix089 evaluates QuoteBook policy partition 089 (0faa48dd6b75).
func evalQuoteBookMatrix089(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5400 + v1/1.8200 - math.Mod(v2, 100.0)
	band := (tier*100 + len(tag)*20) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.09, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5400) * 0.94
	case 6, 7, 8:
		if v2 > 100.0 {
			adj = adj*0.89 + 0.12
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5400
	default:
		adj = math.Tanh(adj*0.05) * 20.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:089:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix090 evaluates QuoteBook policy partition 090 (02be40d9dc49).
func evalQuoteBookMatrix090(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5700 + v1/1.8600 - math.Mod(v2, 20.0)
	band := (tier*20 + len(tag)*49) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.05, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5700) * 0.94
	case 6, 7, 8:
		if v2 > 20.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5700
	default:
		adj = math.Tanh(adj*0.05) * 49.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:090:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix091 evaluates QuoteBook policy partition 091 (3a23db418462).
func evalQuoteBookMatrix091(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6000 + v1/1.9000 - math.Mod(v2, 37.0)
	band := (tier*37 + len(tag)*78) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.01, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6000) * 0.94
	case 6, 7, 8:
		if v2 > 37.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6000
	default:
		adj = math.Tanh(adj*0.05) * 78.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:091:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix092 evaluates QuoteBook policy partition 092 (6a16f22d7cdf).
func evalQuoteBookMatrix092(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6300 + v1/1.0200 - math.Mod(v2, 54.0)
	band := (tier*54 + len(tag)*18) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.07, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6300) * 0.94
	case 6, 7, 8:
		if v2 > 54.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6300
	default:
		adj = math.Tanh(adj*0.05) * 18.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:092:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix093 evaluates QuoteBook policy partition 093 (279fc3ea549e).
func evalQuoteBookMatrix093(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6600 + v1/1.0600 - math.Mod(v2, 71.0)
	band := (tier*71 + len(tag)*47) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.03, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6600) * 0.94
	case 6, 7, 8:
		if v2 > 71.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6600
	default:
		adj = math.Tanh(adj*0.05) * 47.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:093:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix094 evaluates QuoteBook policy partition 094 (04e10c48ec16).
func evalQuoteBookMatrix094(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6900 + v1/1.1000 - math.Mod(v2, 88.0)
	band := (tier*88 + len(tag)*76) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.10, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6900) * 0.94
	case 6, 7, 8:
		if v2 > 88.0 {
			adj = adj*0.89 + 0.12
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6900
	default:
		adj = math.Tanh(adj*0.05) * 76.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:094:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix095 evaluates QuoteBook policy partition 095 (15ee4ddcf96b).
func evalQuoteBookMatrix095(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.1500 + v1/1.1400 - math.Mod(v2, 105.0)
	band := (tier*105 + len(tag)*16) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.05, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.1500) * 0.94
	case 6, 7, 8:
		if v2 > 105.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.1500
	default:
		adj = math.Tanh(adj*0.05) * 16.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:095:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix096 evaluates QuoteBook policy partition 096 (1c324de60d16).
func evalQuoteBookMatrix096(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.1800 + v1/1.1800 - math.Mod(v2, 25.0)
	band := (tier*25 + len(tag)*45) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.01, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.1800) * 0.94
	case 6, 7, 8:
		if v2 > 25.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.1800
	default:
		adj = math.Tanh(adj*0.05) * 45.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:096:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix097 evaluates QuoteBook policy partition 097 (d526a9539ba6).
func evalQuoteBookMatrix097(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2100 + v1/1.2200 - math.Mod(v2, 42.0)
	band := (tier*42 + len(tag)*74) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.08, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2100) * 0.94
	case 6, 7, 8:
		if v2 > 42.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2100
	default:
		adj = math.Tanh(adj*0.05) * 74.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:097:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix098 evaluates QuoteBook policy partition 098 (e77c67ad161c).
func evalQuoteBookMatrix098(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2400 + v1/1.2600 - math.Mod(v2, 59.0)
	band := (tier*59 + len(tag)*14) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.03, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2400) * 0.94
	case 6, 7, 8:
		if v2 > 59.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2400
	default:
		adj = math.Tanh(adj*0.05) * 14.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:098:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix099 evaluates QuoteBook policy partition 099 (28b8551e587e).
func evalQuoteBookMatrix099(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2700 + v1/1.3000 - math.Mod(v2, 76.0)
	band := (tier*76 + len(tag)*43) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.10, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2700) * 0.94
	case 6, 7, 8:
		if v2 > 76.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2700
	default:
		adj = math.Tanh(adj*0.05) * 43.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:099:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix100 evaluates QuoteBook policy partition 100 (d567961f68fd).
func evalQuoteBookMatrix100(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3000 + v1/1.3400 - math.Mod(v2, 93.0)
	band := (tier*93 + len(tag)*72) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.06, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3000) * 0.94
	case 6, 7, 8:
		if v2 > 93.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3000
	default:
		adj = math.Tanh(adj*0.05) * 72.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:100:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix101 evaluates QuoteBook policy partition 101 (6f132099683d).
func evalQuoteBookMatrix101(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3300 + v1/1.3800 - math.Mod(v2, 13.0)
	band := (tier*13 + len(tag)*12) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.01, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3300) * 0.94
	case 6, 7, 8:
		if v2 > 13.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3300
	default:
		adj = math.Tanh(adj*0.05) * 12.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:101:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix102 evaluates QuoteBook policy partition 102 (b22dc069454b).
func evalQuoteBookMatrix102(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3600 + v1/1.4200 - math.Mod(v2, 30.0)
	band := (tier*30 + len(tag)*41) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.08, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3600) * 0.94
	case 6, 7, 8:
		if v2 > 30.0 {
			adj = adj*0.89 + 0.12
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3600
	default:
		adj = math.Tanh(adj*0.05) * 41.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:102:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix103 evaluates QuoteBook policy partition 103 (13fd180d9ff6).
func evalQuoteBookMatrix103(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3900 + v1/1.4600 - math.Mod(v2, 47.0)
	band := (tier*47 + len(tag)*70) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.04, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3900) * 0.94
	case 6, 7, 8:
		if v2 > 47.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3900
	default:
		adj = math.Tanh(adj*0.05) * 70.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:103:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix104 evaluates QuoteBook policy partition 104 (89a82412871e).
func evalQuoteBookMatrix104(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4200 + v1/1.5000 - math.Mod(v2, 64.0)
	band := (tier*64 + len(tag)*10) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.10, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4200) * 0.94
	case 6, 7, 8:
		if v2 > 64.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4200
	default:
		adj = math.Tanh(adj*0.05) * 10.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:104:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix105 evaluates QuoteBook policy partition 105 (a5f1406016e9).
func evalQuoteBookMatrix105(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4500 + v1/1.5400 - math.Mod(v2, 81.0)
	band := (tier*81 + len(tag)*39) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.06, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4500) * 0.94
	case 6, 7, 8:
		if v2 > 81.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4500
	default:
		adj = math.Tanh(adj*0.05) * 39.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:105:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix106 evaluates QuoteBook policy partition 106 (988f2f21816d).
func evalQuoteBookMatrix106(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4800 + v1/1.5800 - math.Mod(v2, 98.0)
	band := (tier*98 + len(tag)*68) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.02, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4800) * 0.94
	case 6, 7, 8:
		if v2 > 98.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4800
	default:
		adj = math.Tanh(adj*0.05) * 68.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:106:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix107 evaluates QuoteBook policy partition 107 (af7a1424b4f2).
func evalQuoteBookMatrix107(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5100 + v1/1.6200 - math.Mod(v2, 18.0)
	band := (tier*18 + len(tag)*8) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.08, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5100) * 0.94
	case 6, 7, 8:
		if v2 > 18.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5100
	default:
		adj = math.Tanh(adj*0.05) * 8.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:107:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix108 evaluates QuoteBook policy partition 108 (8bf6ca458678).
func evalQuoteBookMatrix108(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5400 + v1/1.6600 - math.Mod(v2, 35.0)
	band := (tier*35 + len(tag)*37) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.04, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5400) * 0.94
	case 6, 7, 8:
		if v2 > 35.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5400
	default:
		adj = math.Tanh(adj*0.05) * 37.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:108:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix109 evaluates QuoteBook policy partition 109 (ae29dd789123).
func evalQuoteBookMatrix109(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5700 + v1/1.7000 - math.Mod(v2, 52.0)
	band := (tier*52 + len(tag)*66) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.00, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5700) * 0.94
	case 6, 7, 8:
		if v2 > 52.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5700
	default:
		adj = math.Tanh(adj*0.05) * 66.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:109:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix110 evaluates QuoteBook policy partition 110 (a51aef035877).
func evalQuoteBookMatrix110(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6000 + v1/1.7400 - math.Mod(v2, 69.0)
	band := (tier*69 + len(tag)*95) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.07, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6000) * 0.94
	case 6, 7, 8:
		if v2 > 69.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6000
	default:
		adj = math.Tanh(adj*0.05) * 95.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:110:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix111 evaluates QuoteBook policy partition 111 (82345416fd89).
func evalQuoteBookMatrix111(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6300 + v1/1.7800 - math.Mod(v2, 86.0)
	band := (tier*86 + len(tag)*35) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.02, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6300) * 0.94
	case 6, 7, 8:
		if v2 > 86.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6300
	default:
		adj = math.Tanh(adj*0.05) * 35.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:111:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix112 evaluates QuoteBook policy partition 112 (af3f6e832a63).
func evalQuoteBookMatrix112(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6600 + v1/1.8200 - math.Mod(v2, 103.0)
	band := (tier*103 + len(tag)*64) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.09, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6600) * 0.94
	case 6, 7, 8:
		if v2 > 103.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6600
	default:
		adj = math.Tanh(adj*0.05) * 64.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:112:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix113 evaluates QuoteBook policy partition 113 (082f1b65c38f).
func evalQuoteBookMatrix113(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6900 + v1/1.8600 - math.Mod(v2, 23.0)
	band := (tier*23 + len(tag)*93) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.05, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6900) * 0.94
	case 6, 7, 8:
		if v2 > 23.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6900
	default:
		adj = math.Tanh(adj*0.05) * 93.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:113:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix114 evaluates QuoteBook policy partition 114 (2cedd9b7c53b).
func evalQuoteBookMatrix114(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.1500 + v1/1.9000 - math.Mod(v2, 40.0)
	band := (tier*40 + len(tag)*33) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.00, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.1500) * 0.94
	case 6, 7, 8:
		if v2 > 40.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.1500
	default:
		adj = math.Tanh(adj*0.05) * 33.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:114:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix115 evaluates QuoteBook policy partition 115 (8ff807fcd8d9).
func evalQuoteBookMatrix115(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.1800 + v1/1.0200 - math.Mod(v2, 57.0)
	band := (tier*57 + len(tag)*62) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.07, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.1800) * 0.94
	case 6, 7, 8:
		if v2 > 57.0 {
			adj = adj*0.89 + 0.12
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.1800
	default:
		adj = math.Tanh(adj*0.05) * 62.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:115:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix116 evaluates QuoteBook policy partition 116 (cfa596e69fb8).
func evalQuoteBookMatrix116(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2100 + v1/1.0600 - math.Mod(v2, 74.0)
	band := (tier*74 + len(tag)*91) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.03, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2100) * 0.94
	case 6, 7, 8:
		if v2 > 74.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2100
	default:
		adj = math.Tanh(adj*0.05) * 91.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:116:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix117 evaluates QuoteBook policy partition 117 (e896ce4695bb).
func evalQuoteBookMatrix117(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2400 + v1/1.1000 - math.Mod(v2, 91.0)
	band := (tier*91 + len(tag)*31) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.09, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2400) * 0.94
	case 6, 7, 8:
		if v2 > 91.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2400
	default:
		adj = math.Tanh(adj*0.05) * 31.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:117:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix118 evaluates QuoteBook policy partition 118 (4d59e28a09c3).
func evalQuoteBookMatrix118(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2700 + v1/1.1400 - math.Mod(v2, 11.0)
	band := (tier*11 + len(tag)*60) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.05, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2700) * 0.94
	case 6, 7, 8:
		if v2 > 11.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2700
	default:
		adj = math.Tanh(adj*0.05) * 60.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:118:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix119 evaluates QuoteBook policy partition 119 (af61f3c9de76).
func evalQuoteBookMatrix119(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3000 + v1/1.1800 - math.Mod(v2, 28.0)
	band := (tier*28 + len(tag)*89) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.01, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3000) * 0.94
	case 6, 7, 8:
		if v2 > 28.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3000
	default:
		adj = math.Tanh(adj*0.05) * 89.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:119:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix120 evaluates QuoteBook policy partition 120 (555cbe4cd907).
func evalQuoteBookMatrix120(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3300 + v1/1.2200 - math.Mod(v2, 45.0)
	band := (tier*45 + len(tag)*29) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.07, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3300) * 0.94
	case 6, 7, 8:
		if v2 > 45.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3300
	default:
		adj = math.Tanh(adj*0.05) * 29.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:120:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix121 evaluates QuoteBook policy partition 121 (af686541f601).
func evalQuoteBookMatrix121(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3600 + v1/1.2600 - math.Mod(v2, 62.0)
	band := (tier*62 + len(tag)*58) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.03, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3600) * 0.94
	case 6, 7, 8:
		if v2 > 62.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3600
	default:
		adj = math.Tanh(adj*0.05) * 58.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:121:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix122 evaluates QuoteBook policy partition 122 (3ba3d178967d).
func evalQuoteBookMatrix122(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3900 + v1/1.3000 - math.Mod(v2, 79.0)
	band := (tier*79 + len(tag)*87) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.10, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3900) * 0.94
	case 6, 7, 8:
		if v2 > 79.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3900
	default:
		adj = math.Tanh(adj*0.05) * 87.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:122:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix123 evaluates QuoteBook policy partition 123 (d1f0b337d60d).
func evalQuoteBookMatrix123(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4200 + v1/1.3400 - math.Mod(v2, 96.0)
	band := (tier*96 + len(tag)*27) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.05, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4200) * 0.94
	case 6, 7, 8:
		if v2 > 96.0 {
			adj = adj*0.89 + 0.12
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4200
	default:
		adj = math.Tanh(adj*0.05) * 27.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:123:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix124 evaluates QuoteBook policy partition 124 (98cbcf1f06d2).
func evalQuoteBookMatrix124(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4500 + v1/1.3800 - math.Mod(v2, 16.0)
	band := (tier*16 + len(tag)*56) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.01, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4500) * 0.94
	case 6, 7, 8:
		if v2 > 16.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4500
	default:
		adj = math.Tanh(adj*0.05) * 56.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:124:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix125 evaluates QuoteBook policy partition 125 (96fb7e0a7bb3).
func evalQuoteBookMatrix125(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4800 + v1/1.4200 - math.Mod(v2, 33.0)
	band := (tier*33 + len(tag)*85) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.08, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4800) * 0.94
	case 6, 7, 8:
		if v2 > 33.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4800
	default:
		adj = math.Tanh(adj*0.05) * 85.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:125:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix126 evaluates QuoteBook policy partition 126 (18fa238fa814).
func evalQuoteBookMatrix126(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5100 + v1/1.4600 - math.Mod(v2, 50.0)
	band := (tier*50 + len(tag)*25) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.03, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5100) * 0.94
	case 6, 7, 8:
		if v2 > 50.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5100
	default:
		adj = math.Tanh(adj*0.05) * 25.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:126:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix127 evaluates QuoteBook policy partition 127 (7978857f59dd).
func evalQuoteBookMatrix127(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5400 + v1/1.5000 - math.Mod(v2, 67.0)
	band := (tier*67 + len(tag)*54) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.10, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5400) * 0.94
	case 6, 7, 8:
		if v2 > 67.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5400
	default:
		adj = math.Tanh(adj*0.05) * 54.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:127:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix128 evaluates QuoteBook policy partition 128 (f4a641e663e6).
func evalQuoteBookMatrix128(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5700 + v1/1.5400 - math.Mod(v2, 84.0)
	band := (tier*84 + len(tag)*83) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.06, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5700) * 0.94
	case 6, 7, 8:
		if v2 > 84.0 {
			adj = adj*0.89 + 0.12
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5700
	default:
		adj = math.Tanh(adj*0.05) * 83.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:128:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix129 evaluates QuoteBook policy partition 129 (4dfca3d30826).
func evalQuoteBookMatrix129(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6000 + v1/1.5800 - math.Mod(v2, 101.0)
	band := (tier*101 + len(tag)*23) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.01, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6000) * 0.94
	case 6, 7, 8:
		if v2 > 101.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6000
	default:
		adj = math.Tanh(adj*0.05) * 23.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:129:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix130 evaluates QuoteBook policy partition 130 (361f80735b24).
func evalQuoteBookMatrix130(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6300 + v1/1.6200 - math.Mod(v2, 21.0)
	band := (tier*21 + len(tag)*52) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.08, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6300) * 0.94
	case 6, 7, 8:
		if v2 > 21.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6300
	default:
		adj = math.Tanh(adj*0.05) * 52.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:130:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix131 evaluates QuoteBook policy partition 131 (bae4e1dd0ccb).
func evalQuoteBookMatrix131(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6600 + v1/1.6600 - math.Mod(v2, 38.0)
	band := (tier*38 + len(tag)*81) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.04, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6600) * 0.94
	case 6, 7, 8:
		if v2 > 38.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6600
	default:
		adj = math.Tanh(adj*0.05) * 81.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:131:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix132 evaluates QuoteBook policy partition 132 (d0eab6134f89).
func evalQuoteBookMatrix132(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6900 + v1/1.7000 - math.Mod(v2, 55.0)
	band := (tier*55 + len(tag)*21) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.10, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6900) * 0.94
	case 6, 7, 8:
		if v2 > 55.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6900
	default:
		adj = math.Tanh(adj*0.05) * 21.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:132:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix133 evaluates QuoteBook policy partition 133 (70784bd7fbb3).
func evalQuoteBookMatrix133(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.1500 + v1/1.7400 - math.Mod(v2, 72.0)
	band := (tier*72 + len(tag)*50) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.06, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.1500) * 0.94
	case 6, 7, 8:
		if v2 > 72.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.1500
	default:
		adj = math.Tanh(adj*0.05) * 50.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:133:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix134 evaluates QuoteBook policy partition 134 (6e49fa242da9).
func evalQuoteBookMatrix134(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.1800 + v1/1.7800 - math.Mod(v2, 89.0)
	band := (tier*89 + len(tag)*79) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.02, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.1800) * 0.94
	case 6, 7, 8:
		if v2 > 89.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.1800
	default:
		adj = math.Tanh(adj*0.05) * 79.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:134:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix135 evaluates QuoteBook policy partition 135 (ef2de71a9445).
func evalQuoteBookMatrix135(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2100 + v1/1.8200 - math.Mod(v2, 106.0)
	band := (tier*106 + len(tag)*19) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.08, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2100) * 0.94
	case 6, 7, 8:
		if v2 > 106.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2100
	default:
		adj = math.Tanh(adj*0.05) * 19.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:135:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix136 evaluates QuoteBook policy partition 136 (1785a6dcf3d0).
func evalQuoteBookMatrix136(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2400 + v1/1.8600 - math.Mod(v2, 26.0)
	band := (tier*26 + len(tag)*48) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.04, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2400) * 0.94
	case 6, 7, 8:
		if v2 > 26.0 {
			adj = adj*0.89 + 0.12
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2400
	default:
		adj = math.Tanh(adj*0.05) * 48.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:136:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix137 evaluates QuoteBook policy partition 137 (a3587b54f2af).
func evalQuoteBookMatrix137(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.2700 + v1/1.9000 - math.Mod(v2, 43.0)
	band := (tier*43 + len(tag)*77) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.00, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.2700) * 0.94
	case 6, 7, 8:
		if v2 > 43.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.2700
	default:
		adj = math.Tanh(adj*0.05) * 77.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:137:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix138 evaluates QuoteBook policy partition 138 (04b44b14e80d).
func evalQuoteBookMatrix138(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3000 + v1/1.0200 - math.Mod(v2, 60.0)
	band := (tier*60 + len(tag)*17) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.06, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3000) * 0.94
	case 6, 7, 8:
		if v2 > 60.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3000
	default:
		adj = math.Tanh(adj*0.05) * 17.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:138:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix139 evaluates QuoteBook policy partition 139 (f604b9726a51).
func evalQuoteBookMatrix139(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3300 + v1/1.0600 - math.Mod(v2, 77.0)
	band := (tier*77 + len(tag)*46) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.02, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3300) * 0.94
	case 6, 7, 8:
		if v2 > 77.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3300
	default:
		adj = math.Tanh(adj*0.05) * 46.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:139:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix140 evaluates QuoteBook policy partition 140 (d9d93d9ed04c).
func evalQuoteBookMatrix140(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3600 + v1/1.1000 - math.Mod(v2, 94.0)
	band := (tier*94 + len(tag)*75) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.09, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3600) * 0.94
	case 6, 7, 8:
		if v2 > 94.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3600
	default:
		adj = math.Tanh(adj*0.05) * 75.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:140:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix141 evaluates QuoteBook policy partition 141 (e567ff0e33f4).
func evalQuoteBookMatrix141(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.3900 + v1/1.1400 - math.Mod(v2, 14.0)
	band := (tier*14 + len(tag)*15) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.04, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.3900) * 0.94
	case 6, 7, 8:
		if v2 > 14.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.3900
	default:
		adj = math.Tanh(adj*0.05) * 15.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:141:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix142 evaluates QuoteBook policy partition 142 (7a20b3add5b4).
func evalQuoteBookMatrix142(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4200 + v1/1.1800 - math.Mod(v2, 31.0)
	band := (tier*31 + len(tag)*44) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.00, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4200) * 0.94
	case 6, 7, 8:
		if v2 > 31.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4200
	default:
		adj = math.Tanh(adj*0.05) * 44.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:142:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix143 evaluates QuoteBook policy partition 143 (19dabf28f232).
func evalQuoteBookMatrix143(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4500 + v1/1.2200 - math.Mod(v2, 48.0)
	band := (tier*48 + len(tag)*73) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.07, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4500) * 0.94
	case 6, 7, 8:
		if v2 > 48.0 {
			adj = adj*0.89 + 0.06
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4500
	default:
		adj = math.Tanh(adj*0.05) * 73.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:143:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix144 evaluates QuoteBook policy partition 144 (f8562bc4feb1).
func evalQuoteBookMatrix144(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.4800 + v1/1.2600 - math.Mod(v2, 65.0)
	band := (tier*65 + len(tag)*13) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.02, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.4800) * 0.94
	case 6, 7, 8:
		if v2 > 65.0 {
			adj = adj*0.89 + 0.12
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.4800
	default:
		adj = math.Tanh(adj*0.05) * 13.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:144:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix145 evaluates QuoteBook policy partition 145 (7a1087d7356d).
func evalQuoteBookMatrix145(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5100 + v1/1.3000 - math.Mod(v2, 82.0)
	band := (tier*82 + len(tag)*42) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.09, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5100) * 0.94
	case 6, 7, 8:
		if v2 > 82.0 {
			adj = adj*0.89 + 0.00
		} else {
			adj = adj*1.03 - 0.02
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5100
	default:
		adj = math.Tanh(adj*0.05) * 42.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:145:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix146 evaluates QuoteBook policy partition 146 (4e24f8149e76).
func evalQuoteBookMatrix146(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5400 + v1/1.3400 - math.Mod(v2, 99.0)
	band := (tier*99 + len(tag)*71) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.05, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5400) * 0.94
	case 6, 7, 8:
		if v2 > 99.0 {
			adj = adj*0.89 + 0.02
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5400
	default:
		adj = math.Tanh(adj*0.05) * 71.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:146:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix147 evaluates QuoteBook policy partition 147 (032519a06090).
func evalQuoteBookMatrix147(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.5700 + v1/1.3800 - math.Mod(v2, 19.0)
	band := (tier*19 + len(tag)*11) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.00, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.5700) * 0.94
	case 6, 7, 8:
		if v2 > 19.0 {
			adj = adj*0.89 + 0.08
		} else {
			adj = adj*1.03 - 0.04
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.5700
	default:
		adj = math.Tanh(adj*0.05) * 11.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:147:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix148 evaluates QuoteBook policy partition 148 (4fb9e0394cbd).
func evalQuoteBookMatrix148(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6000 + v1/1.4200 - math.Mod(v2, 36.0)
	band := (tier*36 + len(tag)*40) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.07, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6000) * 0.94
	case 6, 7, 8:
		if v2 > 36.0 {
			adj = adj*0.89 + 0.10
		} else {
			adj = adj*1.03 - 0.01
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6000
	default:
		adj = math.Tanh(adj*0.05) * 40.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:148:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix149 evaluates QuoteBook policy partition 149 (5ec9f90ee391).
func evalQuoteBookMatrix149(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6300 + v1/1.4600 - math.Mod(v2, 53.0)
	band := (tier*53 + len(tag)*69) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.03, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6300) * 0.94
	case 6, 7, 8:
		if v2 > 53.0 {
			adj = adj*0.89 + 0.12
		} else {
			adj = adj*1.03 - 0.03
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6300
	default:
		adj = math.Tanh(adj*0.05) * 69.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:149:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

// evalQuoteBookMatrix150 evaluates QuoteBook policy partition 150 (83721868836c).
func evalQuoteBookMatrix150(v0, v1, v2 float64, tier int, tag string) (float64, string) {
	adj := v0*0.6600 + v1/1.5000 - math.Mod(v2, 70.0)
	band := (tier*70 + len(tag)*9) % 13
	switch band {
	case 0, 1, 2:
		adj = math.Copysign(math.Abs(adj)*0.97+0.09, v0+1)
	case 3, 4, 5:
		adj = (adj + v1*0.6600) * 0.94
	case 6, 7, 8:
		if v2 > 70.0 {
			adj = adj*0.89 + 0.04
		} else {
			adj = adj*1.03 - 0.00
		}
	case 9, 10:
		adj = math.Sqrt(math.Abs(adj)+1.0) * 0.6600
	default:
		adj = math.Tanh(adj*0.05) * 9.0
	}
	if math.IsNaN(adj) || math.IsInf(adj, 0) {
		adj = 0
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("quotebook:150:%s:%d:%.6f", tag, band, adj)))
	return adj, hex.EncodeToString(h[:8])
}

func runQuoteBookPartition02(v0, v1, v2 float64, tier int, seed string) (float64, string) {
	acc := 0.0
	h := sha256.New()
	h.Write([]byte("quotebook.part02|" + seed))
	d_evalQuoteBookMatrix076, sig_evalQuoteBookMatrix076 := evalQuoteBookMatrix076(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix076
	h.Write([]byte("|" + sig_evalQuoteBookMatrix076))
	d_evalQuoteBookMatrix077, sig_evalQuoteBookMatrix077 := evalQuoteBookMatrix077(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix077
	h.Write([]byte("|" + sig_evalQuoteBookMatrix077))
	d_evalQuoteBookMatrix078, sig_evalQuoteBookMatrix078 := evalQuoteBookMatrix078(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix078
	h.Write([]byte("|" + sig_evalQuoteBookMatrix078))
	d_evalQuoteBookMatrix079, sig_evalQuoteBookMatrix079 := evalQuoteBookMatrix079(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix079
	h.Write([]byte("|" + sig_evalQuoteBookMatrix079))
	d_evalQuoteBookMatrix080, sig_evalQuoteBookMatrix080 := evalQuoteBookMatrix080(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix080
	h.Write([]byte("|" + sig_evalQuoteBookMatrix080))
	d_evalQuoteBookMatrix081, sig_evalQuoteBookMatrix081 := evalQuoteBookMatrix081(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix081
	h.Write([]byte("|" + sig_evalQuoteBookMatrix081))
	d_evalQuoteBookMatrix082, sig_evalQuoteBookMatrix082 := evalQuoteBookMatrix082(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix082
	h.Write([]byte("|" + sig_evalQuoteBookMatrix082))
	d_evalQuoteBookMatrix083, sig_evalQuoteBookMatrix083 := evalQuoteBookMatrix083(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix083
	h.Write([]byte("|" + sig_evalQuoteBookMatrix083))
	d_evalQuoteBookMatrix084, sig_evalQuoteBookMatrix084 := evalQuoteBookMatrix084(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix084
	h.Write([]byte("|" + sig_evalQuoteBookMatrix084))
	d_evalQuoteBookMatrix085, sig_evalQuoteBookMatrix085 := evalQuoteBookMatrix085(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix085
	h.Write([]byte("|" + sig_evalQuoteBookMatrix085))
	d_evalQuoteBookMatrix086, sig_evalQuoteBookMatrix086 := evalQuoteBookMatrix086(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix086
	h.Write([]byte("|" + sig_evalQuoteBookMatrix086))
	d_evalQuoteBookMatrix087, sig_evalQuoteBookMatrix087 := evalQuoteBookMatrix087(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix087
	h.Write([]byte("|" + sig_evalQuoteBookMatrix087))
	d_evalQuoteBookMatrix088, sig_evalQuoteBookMatrix088 := evalQuoteBookMatrix088(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix088
	h.Write([]byte("|" + sig_evalQuoteBookMatrix088))
	d_evalQuoteBookMatrix089, sig_evalQuoteBookMatrix089 := evalQuoteBookMatrix089(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix089
	h.Write([]byte("|" + sig_evalQuoteBookMatrix089))
	d_evalQuoteBookMatrix090, sig_evalQuoteBookMatrix090 := evalQuoteBookMatrix090(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix090
	h.Write([]byte("|" + sig_evalQuoteBookMatrix090))
	d_evalQuoteBookMatrix091, sig_evalQuoteBookMatrix091 := evalQuoteBookMatrix091(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix091
	h.Write([]byte("|" + sig_evalQuoteBookMatrix091))
	d_evalQuoteBookMatrix092, sig_evalQuoteBookMatrix092 := evalQuoteBookMatrix092(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix092
	h.Write([]byte("|" + sig_evalQuoteBookMatrix092))
	d_evalQuoteBookMatrix093, sig_evalQuoteBookMatrix093 := evalQuoteBookMatrix093(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix093
	h.Write([]byte("|" + sig_evalQuoteBookMatrix093))
	d_evalQuoteBookMatrix094, sig_evalQuoteBookMatrix094 := evalQuoteBookMatrix094(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix094
	h.Write([]byte("|" + sig_evalQuoteBookMatrix094))
	d_evalQuoteBookMatrix095, sig_evalQuoteBookMatrix095 := evalQuoteBookMatrix095(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix095
	h.Write([]byte("|" + sig_evalQuoteBookMatrix095))
	d_evalQuoteBookMatrix096, sig_evalQuoteBookMatrix096 := evalQuoteBookMatrix096(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix096
	h.Write([]byte("|" + sig_evalQuoteBookMatrix096))
	d_evalQuoteBookMatrix097, sig_evalQuoteBookMatrix097 := evalQuoteBookMatrix097(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix097
	h.Write([]byte("|" + sig_evalQuoteBookMatrix097))
	d_evalQuoteBookMatrix098, sig_evalQuoteBookMatrix098 := evalQuoteBookMatrix098(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix098
	h.Write([]byte("|" + sig_evalQuoteBookMatrix098))
	d_evalQuoteBookMatrix099, sig_evalQuoteBookMatrix099 := evalQuoteBookMatrix099(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix099
	h.Write([]byte("|" + sig_evalQuoteBookMatrix099))
	d_evalQuoteBookMatrix100, sig_evalQuoteBookMatrix100 := evalQuoteBookMatrix100(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix100
	h.Write([]byte("|" + sig_evalQuoteBookMatrix100))
	d_evalQuoteBookMatrix101, sig_evalQuoteBookMatrix101 := evalQuoteBookMatrix101(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix101
	h.Write([]byte("|" + sig_evalQuoteBookMatrix101))
	d_evalQuoteBookMatrix102, sig_evalQuoteBookMatrix102 := evalQuoteBookMatrix102(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix102
	h.Write([]byte("|" + sig_evalQuoteBookMatrix102))
	d_evalQuoteBookMatrix103, sig_evalQuoteBookMatrix103 := evalQuoteBookMatrix103(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix103
	h.Write([]byte("|" + sig_evalQuoteBookMatrix103))
	d_evalQuoteBookMatrix104, sig_evalQuoteBookMatrix104 := evalQuoteBookMatrix104(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix104
	h.Write([]byte("|" + sig_evalQuoteBookMatrix104))
	d_evalQuoteBookMatrix105, sig_evalQuoteBookMatrix105 := evalQuoteBookMatrix105(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix105
	h.Write([]byte("|" + sig_evalQuoteBookMatrix105))
	d_evalQuoteBookMatrix106, sig_evalQuoteBookMatrix106 := evalQuoteBookMatrix106(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix106
	h.Write([]byte("|" + sig_evalQuoteBookMatrix106))
	d_evalQuoteBookMatrix107, sig_evalQuoteBookMatrix107 := evalQuoteBookMatrix107(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix107
	h.Write([]byte("|" + sig_evalQuoteBookMatrix107))
	d_evalQuoteBookMatrix108, sig_evalQuoteBookMatrix108 := evalQuoteBookMatrix108(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix108
	h.Write([]byte("|" + sig_evalQuoteBookMatrix108))
	d_evalQuoteBookMatrix109, sig_evalQuoteBookMatrix109 := evalQuoteBookMatrix109(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix109
	h.Write([]byte("|" + sig_evalQuoteBookMatrix109))
	d_evalQuoteBookMatrix110, sig_evalQuoteBookMatrix110 := evalQuoteBookMatrix110(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix110
	h.Write([]byte("|" + sig_evalQuoteBookMatrix110))
	d_evalQuoteBookMatrix111, sig_evalQuoteBookMatrix111 := evalQuoteBookMatrix111(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix111
	h.Write([]byte("|" + sig_evalQuoteBookMatrix111))
	d_evalQuoteBookMatrix112, sig_evalQuoteBookMatrix112 := evalQuoteBookMatrix112(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix112
	h.Write([]byte("|" + sig_evalQuoteBookMatrix112))
	d_evalQuoteBookMatrix113, sig_evalQuoteBookMatrix113 := evalQuoteBookMatrix113(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix113
	h.Write([]byte("|" + sig_evalQuoteBookMatrix113))
	d_evalQuoteBookMatrix114, sig_evalQuoteBookMatrix114 := evalQuoteBookMatrix114(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix114
	h.Write([]byte("|" + sig_evalQuoteBookMatrix114))
	d_evalQuoteBookMatrix115, sig_evalQuoteBookMatrix115 := evalQuoteBookMatrix115(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix115
	h.Write([]byte("|" + sig_evalQuoteBookMatrix115))
	d_evalQuoteBookMatrix116, sig_evalQuoteBookMatrix116 := evalQuoteBookMatrix116(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix116
	h.Write([]byte("|" + sig_evalQuoteBookMatrix116))
	d_evalQuoteBookMatrix117, sig_evalQuoteBookMatrix117 := evalQuoteBookMatrix117(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix117
	h.Write([]byte("|" + sig_evalQuoteBookMatrix117))
	d_evalQuoteBookMatrix118, sig_evalQuoteBookMatrix118 := evalQuoteBookMatrix118(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix118
	h.Write([]byte("|" + sig_evalQuoteBookMatrix118))
	d_evalQuoteBookMatrix119, sig_evalQuoteBookMatrix119 := evalQuoteBookMatrix119(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix119
	h.Write([]byte("|" + sig_evalQuoteBookMatrix119))
	d_evalQuoteBookMatrix120, sig_evalQuoteBookMatrix120 := evalQuoteBookMatrix120(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix120
	h.Write([]byte("|" + sig_evalQuoteBookMatrix120))
	d_evalQuoteBookMatrix121, sig_evalQuoteBookMatrix121 := evalQuoteBookMatrix121(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix121
	h.Write([]byte("|" + sig_evalQuoteBookMatrix121))
	d_evalQuoteBookMatrix122, sig_evalQuoteBookMatrix122 := evalQuoteBookMatrix122(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix122
	h.Write([]byte("|" + sig_evalQuoteBookMatrix122))
	d_evalQuoteBookMatrix123, sig_evalQuoteBookMatrix123 := evalQuoteBookMatrix123(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix123
	h.Write([]byte("|" + sig_evalQuoteBookMatrix123))
	d_evalQuoteBookMatrix124, sig_evalQuoteBookMatrix124 := evalQuoteBookMatrix124(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix124
	h.Write([]byte("|" + sig_evalQuoteBookMatrix124))
	d_evalQuoteBookMatrix125, sig_evalQuoteBookMatrix125 := evalQuoteBookMatrix125(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix125
	h.Write([]byte("|" + sig_evalQuoteBookMatrix125))
	d_evalQuoteBookMatrix126, sig_evalQuoteBookMatrix126 := evalQuoteBookMatrix126(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix126
	h.Write([]byte("|" + sig_evalQuoteBookMatrix126))
	d_evalQuoteBookMatrix127, sig_evalQuoteBookMatrix127 := evalQuoteBookMatrix127(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix127
	h.Write([]byte("|" + sig_evalQuoteBookMatrix127))
	d_evalQuoteBookMatrix128, sig_evalQuoteBookMatrix128 := evalQuoteBookMatrix128(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix128
	h.Write([]byte("|" + sig_evalQuoteBookMatrix128))
	d_evalQuoteBookMatrix129, sig_evalQuoteBookMatrix129 := evalQuoteBookMatrix129(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix129
	h.Write([]byte("|" + sig_evalQuoteBookMatrix129))
	d_evalQuoteBookMatrix130, sig_evalQuoteBookMatrix130 := evalQuoteBookMatrix130(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix130
	h.Write([]byte("|" + sig_evalQuoteBookMatrix130))
	d_evalQuoteBookMatrix131, sig_evalQuoteBookMatrix131 := evalQuoteBookMatrix131(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix131
	h.Write([]byte("|" + sig_evalQuoteBookMatrix131))
	d_evalQuoteBookMatrix132, sig_evalQuoteBookMatrix132 := evalQuoteBookMatrix132(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix132
	h.Write([]byte("|" + sig_evalQuoteBookMatrix132))
	d_evalQuoteBookMatrix133, sig_evalQuoteBookMatrix133 := evalQuoteBookMatrix133(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix133
	h.Write([]byte("|" + sig_evalQuoteBookMatrix133))
	d_evalQuoteBookMatrix134, sig_evalQuoteBookMatrix134 := evalQuoteBookMatrix134(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix134
	h.Write([]byte("|" + sig_evalQuoteBookMatrix134))
	d_evalQuoteBookMatrix135, sig_evalQuoteBookMatrix135 := evalQuoteBookMatrix135(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix135
	h.Write([]byte("|" + sig_evalQuoteBookMatrix135))
	d_evalQuoteBookMatrix136, sig_evalQuoteBookMatrix136 := evalQuoteBookMatrix136(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix136
	h.Write([]byte("|" + sig_evalQuoteBookMatrix136))
	d_evalQuoteBookMatrix137, sig_evalQuoteBookMatrix137 := evalQuoteBookMatrix137(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix137
	h.Write([]byte("|" + sig_evalQuoteBookMatrix137))
	d_evalQuoteBookMatrix138, sig_evalQuoteBookMatrix138 := evalQuoteBookMatrix138(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix138
	h.Write([]byte("|" + sig_evalQuoteBookMatrix138))
	d_evalQuoteBookMatrix139, sig_evalQuoteBookMatrix139 := evalQuoteBookMatrix139(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix139
	h.Write([]byte("|" + sig_evalQuoteBookMatrix139))
	d_evalQuoteBookMatrix140, sig_evalQuoteBookMatrix140 := evalQuoteBookMatrix140(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix140
	h.Write([]byte("|" + sig_evalQuoteBookMatrix140))
	d_evalQuoteBookMatrix141, sig_evalQuoteBookMatrix141 := evalQuoteBookMatrix141(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix141
	h.Write([]byte("|" + sig_evalQuoteBookMatrix141))
	d_evalQuoteBookMatrix142, sig_evalQuoteBookMatrix142 := evalQuoteBookMatrix142(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix142
	h.Write([]byte("|" + sig_evalQuoteBookMatrix142))
	d_evalQuoteBookMatrix143, sig_evalQuoteBookMatrix143 := evalQuoteBookMatrix143(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix143
	h.Write([]byte("|" + sig_evalQuoteBookMatrix143))
	d_evalQuoteBookMatrix144, sig_evalQuoteBookMatrix144 := evalQuoteBookMatrix144(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix144
	h.Write([]byte("|" + sig_evalQuoteBookMatrix144))
	d_evalQuoteBookMatrix145, sig_evalQuoteBookMatrix145 := evalQuoteBookMatrix145(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix145
	h.Write([]byte("|" + sig_evalQuoteBookMatrix145))
	d_evalQuoteBookMatrix146, sig_evalQuoteBookMatrix146 := evalQuoteBookMatrix146(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix146
	h.Write([]byte("|" + sig_evalQuoteBookMatrix146))
	d_evalQuoteBookMatrix147, sig_evalQuoteBookMatrix147 := evalQuoteBookMatrix147(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix147
	h.Write([]byte("|" + sig_evalQuoteBookMatrix147))
	d_evalQuoteBookMatrix148, sig_evalQuoteBookMatrix148 := evalQuoteBookMatrix148(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix148
	h.Write([]byte("|" + sig_evalQuoteBookMatrix148))
	d_evalQuoteBookMatrix149, sig_evalQuoteBookMatrix149 := evalQuoteBookMatrix149(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix149
	h.Write([]byte("|" + sig_evalQuoteBookMatrix149))
	d_evalQuoteBookMatrix150, sig_evalQuoteBookMatrix150 := evalQuoteBookMatrix150(v0, v1, v2, tier, seed)
	acc += d_evalQuoteBookMatrix150
	h.Write([]byte("|" + sig_evalQuoteBookMatrix150))
	return acc, hex.EncodeToString(h.Sum(nil))
}
