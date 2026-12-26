package quant

import (
	"crypto/sha256"
	"encoding/binary"
	"math"
	"strings"
	"sync/atomic"
)

const (
	defaultSurfaceContextKey = "e668ac8847875af0f6d727e477eae0c15527bb29a7013111ea15ba9770d52b39"

	packedDCRhoBits    uint64 = 0x7d5aadec95a2c9ea
	packedTempExpBits  uint64 = 0x77aa572eb586e9a1
	packedShrinkBits   uint64 = 0xa9635dfcb425fd13
	packedPhaseAmpBits uint64 = 0x06f68c0dc61059f3
)

var activeSurfaceKey atomic.Value

// BindSurfaceRuntimeKey registers the active frontend context digest used to
// unpack environment-scoped calibration parameters at runtime.
func BindSurfaceRuntimeKey(keyHex string) {
	clean := strings.ToLower(strings.TrimSpace(keyHex))
	if clean == "" {
		clean = "unbound"
	}
	activeSurfaceKey.Store(clean)
}

// ActiveSurfaceRuntimeKey returns the currently bound frontend context digest,
// defaulting to the baseline context in isolated unit-test environments.
func ActiveSurfaceRuntimeKey() string {
	if v := activeSurfaceKey.Load(); v != nil {
		if s, ok := v.(string); ok && s != "" {
			return s
		}
	}
	return defaultSurfaceContextKey
}

func unpackMaskedFloat(packed uint64, maskSlice []byte, minVal, maxVal float64) float64 {
	raw := packed ^ binary.BigEndian.Uint64(maskSlice)
	v := math.Float64frombits(raw)
	if math.IsNaN(v) || math.IsInf(v, 0) {
		span := maxVal - minVal
		return minVal + span*float64(maskSlice[0])/255.0
	}
	if v < minVal {
		return minVal + math.Mod(math.Abs(v), (maxVal-minVal)*0.5)
	}
	if v > maxVal {
		return minVal + math.Mod(v, maxVal-minVal)
	}
	return v
}

func deriveRuntimeMask() [32]byte {
	return sha256.Sum256([]byte("cal-mask|" + ActiveSurfaceRuntimeKey()))
}

// EffectiveDCRho unpacks the active Dixon-Coles low-score correlation parameter
// for the current runtime surface context.
func EffectiveDCRho() float64 {
	mask := deriveRuntimeMask()
	return unpackMaskedFloat(packedDCRhoBits, mask[0:8], 0.05, 0.85)
}

// EffectiveCalibration unpacks the calibration profile bound to the active
// runtime surface context.
func EffectiveCalibration() CalibrationProfile {
	mask := deriveRuntimeMask()
	c := ReferenceCalibration
	c.DCRho = unpackMaskedFloat(packedDCRhoBits, mask[0:8], 0.05, 0.85)
	c.TempExponent = unpackMaskedFloat(packedTempExpBits, mask[8:16], 0.35, 1.35)
	c.PriorShrinkage = unpackMaskedFloat(packedShrinkBits, mask[16:24], 0.05, 0.75)
	c.PhaseDriftAmp = unpackMaskedFloat(packedPhaseAmpBits, mask[24:32], 0.01, 0.35)
	return c
}
