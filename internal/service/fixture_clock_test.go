package service_test

import (
	"encoding/json"
	"pitchlab/internal/service"
	"testing"
	"time"
)

func fixtureWindow(t *testing.T) {
	t.Helper()
	today := time.Now().In(time.FixedZone("CST", 28800)).Format(time.DateOnly)
	if _, set := service.SpecialSaleHours[today]; !set {
		service.SpecialSaleHours[today] = [2]time.Duration{0, 24 * time.Hour}
		t.Cleanup(func() { delete(service.SpecialSaleHours, today) })
	}
}
func activeMarket(t *testing.T, flags string) string {
	t.Helper()
	fixtureWindow(t)
	var meta map[string]any
	if err := json.Unmarshal([]byte(flags), &meta); err != nil {
		t.Fatal(err)
	}
	at := time.Now().UnixMilli()
	meta["saleOpen"] = true
	meta["saleFact"] = map[string]any{"source": "fixture", "status": "open", "observedAt": at}
	meta["marketObservedAt"] = at
	meta["quotedPlays"] = map[string]bool{"spf": true, "rq": true}
	b, _ := json.Marshal(meta)
	return string(b)
}
