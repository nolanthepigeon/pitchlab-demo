package service

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestArchiveC2F08F13SavedVersions(t *testing.T) {
	f := c2Archive(t)
	first, next := c2Time("15:30"), c2Time("15:55")
	f.publish(first, "主胜")
	for _, id := range []string{"first", "again", "changed", "cancelled"} {
		f.bet(id)
	}
	f.exec("UPDATE users SET unlocked_dates_json='[]' WHERE id='a'")
	if err := f.bind("first", map[int]int64{81: first}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("locked attribution %v", err)
	}
	f.exec(`UPDATE users SET unlocked_dates_json='["2026-12-20"]' WHERE id='a'`)
	for _, id := range []string{"first", "again"} {
		if err := f.bind(id, map[int]int64{81: first}); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Store.Tx(t.Context(), func(tx *sql.Tx) error { return archiveColumn(tx, MatchRecord{ID: 81}) }); err != nil {
		t.Fatal(err)
	}
	f.publish(next, "平局")
	for _, id := range []string{"changed", "cancelled"} {
		if err := f.bind(id, map[int]int64{81: next}); err != nil {
			t.Fatal(err)
		}
	}
	f.exec("UPDATE bets SET status='cancelled' WHERE id IN ('changed','cancelled')")
	if err := f.ApplyAutoResult(t.Context(), 81, [2]int{1, 1}, nil); err != nil {
		t.Fatal(err)
	}
	a := f.read("review", "saved")
	if a.Stats.Loss != 2 || a.Stats.Samples != 1 || a.Stats.Excluded["已取消"] != 2 || a.Stats.Net != -8 {
		t.Fatalf("same %+v", a)
	}
	f.exec("UPDATE bets SET status='lost' WHERE id='changed'")
	a = f.read("review", "saved")
	if a.Stats.Samples != 0 || a.Stats.Excluded["同场采用多个版本，分单查看"] != 1 || a.Stats.Loss != 3 {
		t.Fatalf("multiple %+v", a)
	}
	for _, it := range a.Items {
		if it.BetID == "changed" && (it.Version != next || it.Hit == nil || !*it.Hit || *it.Net != -4) {
			t.Fatalf("different outcomes %+v", it)
		}
	}
	f.exec("DELETE FROM match_report_history WHERE match_id=81")
	a = f.read("review", "saved")
	for _, it := range a.Items {
		if it.BetID == "first" && (it.Legs[0].Reason != "缺少对应原稿" || it.Hit != nil || it.Version != first || it.Verdict != "") {
			t.Fatalf("missing version %+v", it)
		}
	}
	f.exec("UPDATE users SET unlocked_dates_json='[]',sub_until='2000-01-01' WHERE id='a'")
	a = f.read("review", "saved")
	for _, it := range a.Items {
		if it.BetID == "changed" && (it.Locked || !it.Legs[0].Locked || it.Verdict != "" || it.Hit != nil || it.Net == nil || *it.Net != -4) {
			t.Fatalf("ticket visibility %+v", it)
		}
	}
}

func TestArchiveC2F13AutoHalfAndUnknownQuote(t *testing.T) {
	f := c2Archive(t)
	f.bet("legacy")
	f.exec(`UPDATE bets SET legs_json='[{"m":81,"play":"spf","opt":0,"sp":312.18}]'`)
	for _, ht := range []*[2]int{nil, {0, 0}, {1, 0}} {
		if err := f.ApplyAutoResult(t.Context(), 81, [2]int{1, 1}, ht); err != nil {
			t.Fatal(err)
		}
	}
	a := f.read("review", "saved")
	if a.Total != 1 || a.Items[0].Legs[0].SP != 0 || a.Items[0].HT != "0:0" || len(a.Items[0].Corrections) != 1 || !strings.Contains(a.Items[0].Corrections[0], "半场 未知 → 0:0") {
		t.Fatalf("half %+v", a)
	}
}

func TestArchiveC2F07F13PostponedAndVoided(t *testing.T) {
	f := c2Archive(t)
	at := c2Time("15:30")
	f.publish(at, "主胜")
	f.bet("postponed")
	if err := f.bind("postponed", map[int]int64{81: at}); err != nil {
		t.Fatal(err)
	}
	f.exec(`UPDATE matches SET ko='12-20 22:00',meta_json=json_set(meta_json,'$.liveStatus','延期') WHERE id=81`)
	a := f.read("review", "final")
	if a.Stats.Samples != 0 || a.Stats.Excluded["延期"] != 1 {
		t.Fatal(a)
	}
	old := f.read("report", "first")
	if old.Total != 1 || old.Items[0].KOISO != c2KO || old.Items[0].Version != at || old.Items[0].Hit != nil || len(old.Items[0].Report) == 0 {
		t.Fatal(old)
	}
	if err := f.ConfirmMatchVoid(t.Context(), 81); err != nil {
		t.Fatal(err)
	}
	a = f.read("review", "saved")
	if a.Total != 1 || a.Items[0].Version != at || a.Items[0].Status != "cancelled" || a.Items[0].Net != nil || a.Stats.Samples != 0 || a.Stats.Excluded["已取消"] != 1 {
		t.Fatal(a)
	}
}

func TestArchiveC2F05F13OwnedStrategies(t *testing.T) {
	f := c2Archive(t)
	f.exec("UPDATE matches SET settled=1,ft_home=1,ft_away=1 WHERE id=81")
	for i, uid := range []string{"a", "a", "b"} {
		leg := fmt.Sprintf(`{"m":81,"play":"spf","opt":%d,"sp":2.5}`, i)
		plan := fmt.Sprintf(`{"legs":[%s],"passes":["single"],"mult":1,"stake":2}`, leg)
		raw := fmt.Sprintf(`{"day":"%s","status":"empty","headline":"%s今日","matches":{"81":{"day":"%s","status":"recommend","headline":"%s本场%d","plan":%s}}}`, c2Day, uid, c2Day, uid, i, plan)
		market := fmt.Sprintf(`[{"market":{"m":81,"legs":[%s]},"ko":"%s"}]`, leg, c2KO)
		f.exec(`INSERT INTO daily_decisions(user_id,fixture_date,as_of,cutoff,decision_json,market_json,comparison_json) VALUES(?,?,?,?,?,?,'{}')`, uid, c2Day, c2Time("15:30")+int64(i), c2Time("20:00"), raw, market)
	}
	a := f.read("strategy", "final")
	if a.Total != 3 || a.Stats.MatchProfit != 1 || a.Stats.DailySamples != 0 || a.Stats.Samples != 0 || a.Stats.Excluded["空仓"] != 1 {
		t.Fatalf("final %+v", a)
	}
	for _, it := range a.Items {
		if strings.HasPrefix(it.Headline, "b") || it.Kind == "match" && (it.Headline != "a本场1" || it.Net == nil || *it.Net != 3 || it.PreviousVersion != c2Time("15:30")) {
			t.Fatalf("wrong account or version %+v", it)
		}
	}
	if a = f.read("strategy", "first"); a.Stats.MatchLoss != 1 || a.Stats.MatchProfit != 0 {
		t.Fatalf("first %+v", a)
	}
	f.exec(`UPDATE daily_decisions SET market_json='[]' WHERE user_id='a'`)
	a = f.read("strategy", "final")
	if a.Stats.MatchProfit != 0 || a.Stats.Excluded["原报价待核"] != 1 || a.Items[0].Legs[0].SP != 0 {
		t.Fatalf("quote %+v", a)
	}
}
