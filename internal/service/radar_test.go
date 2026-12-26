package service

import (
	"encoding/json"
	"testing"
)

func TestRadarProjectionSharesMeasuredWindow(t *testing.T) {
	var meta map[string]any
	err := json.Unmarshal([]byte(`{"radar":[[0.5,0.32,0.31,0.93,0.31,null],[0.14,0.63,0.46,0.4,0.19,null]],"sports":{"homeForm":[{"gf":1,"ga":1},{"gf":1,"ga":3},{"gf":1,"ga":3},{"gf":1,"ga":2},{"gf":2,"ga":0},{"gf":3,"ga":1},{"gf":0,"ga":1},{"gf":1,"ga":1}],"awayForm":[{"gf":0,"ga":0},{"gf":1,"ga":2},{"gf":0,"ga":1},{"gf":0,"ga":0},{"gf":0,"ga":1},{"gf":0,"ga":2},{"gf":3,"ga":0},{"gf":1,"ga":2}]}}`), &meta)
	if err != nil {
		t.Fatal(err)
	}
	projectRadar(meta)
	rates := func() [2]any { r := meta["radar"].([]any); return [2]any{r[0].([]any)[5], r[1].([]any)[5]} }
	if meta["radarAxis6"] != "近8场不败率" || rates() != [2]any{.50, .375} {
		t.Fatal(meta)
	}
	sp := meta["sports"].(map[string]any)
	sp["awayForm"] = sp["awayForm"].([]any)[:2]
	sp["homeStanding"] = map[string]any{"played": 10., "elo": 1700.}
	projectRadar(meta)
	if meta["radarAxis6"] != "近2场不败率" || rates() != [2]any{.5, .5} {
		t.Fatal(meta)
	}
	delete(meta, "radarAxis6")
	sp["awayStanding"] = sp["homeStanding"]
	sp["awayForm"] = nil
	projectRadar(meta)
	if meta["radarAxis6"] != nil || rates() != [2]any{.5, .5} {
		t.Fatal("replaced complete season ratings")
	}
	sp["awayStanding"] = nil
	meta["radar"].([]any)[1].([]any)[5] = nil
	projectRadar(meta)
	if meta["radarAxis6"] != nil || rates()[1] != nil {
		t.Fatal("invented missing record")
	}
}
