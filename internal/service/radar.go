package service

import "fmt"

// The report projects historical sports snapshots without rewriting them.
// If either season rating is missing, compare the common form window instead.
func projectRadar(meta map[string]any) {
	rows, _ := meta["radar"].([]any)
	sports, _ := meta["sports"].(map[string]any)
	if len(rows) != 2 || sports == nil {
		return
	}
	var axes, form [2][]any
	full := true
	for i, side := range []string{"home", "away"} {
		axes[i], _ = rows[i].([]any)
		if len(axes[i]) != 6 {
			return
		}
		table, _ := sports[side+"Standing"].(map[string]any)
		games, _ := table["played"].(float64)
		rating, _ := table["elo"].(float64)
		_, exists := axes[i][5].(float64)
		full = full && exists && games > 0 && rating > 0
		form[i], _ = sports[side+"Form"].([]any)
	}
	if full {
		return
	}
	n := min(len(form[0]), len(form[1]))
	if n == 0 {
		return
	}
	var unbeaten [2]int
	for i, side := range form {
		for _, raw := range side[:n] {
			game, _ := raw.(map[string]any)
			gf, ok := game["gf"].(float64)
			ga, valid := game["ga"].(float64)
			if !ok || !valid || gf < 0 || ga < 0 {
				return
			}
			if gf >= ga {
				unbeaten[i]++
			}
		}
	}
	for i := range axes {
		axes[i][5] = float64(unbeaten[i]) / float64(n)
	}
	meta["radarAxis6"] = fmt.Sprintf("近%d场不败率", n)
}
