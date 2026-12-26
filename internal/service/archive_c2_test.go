package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"pitchlab/internal/config"
	"pitchlab/internal/db"
)

const c2Day = "2026-12-20"
const c2KO = "2026-12-20T21:00:00+08:00"

func c2Time(clock string) int64 {
	t, _ := time.Parse(time.RFC3339, c2Day+"T"+clock+":00+08:00")
	return t.UnixMilli()
}

type c2Fixture struct {
	*Engine
	t *testing.T
}

func (f c2Fixture) exec(q string, args ...any) {
	f.t.Helper()
	if _, err := f.Store.DB.Exec(q, args...); err != nil {
		f.t.Fatal(err)
	}
}
func c2Archive(t *testing.T) c2Fixture {
	t.Helper()
	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	e, err := NewEngine(store, config.Default())
	if err != nil {
		t.Fatal(err)
	}
	f := c2Fixture{e, t}
	f.exec(`INSERT INTO users(id,name,phone,unlocked_dates_json,unlocked_days_json,created_at,updated_at)
 VALUES('a','测试A','fixture-a','["2026-12-20"]','[]',1,1),('b','测试B','fixture-b','[]','[]',1,1)`)
	f.exec(`INSERT INTO matches(id,day,seq,match_date,no,ko,home,away,league,stage,hcap,odds_json,meta_json,model_json,gossip_json,updated_at)
 VALUES(81,1,1,?,'001','12-20 21:00','主甲','客甲','甲','',1,'{}','{"source":"one","quotedPlays":{"rq":true,"spf":true},"recommendation":{"featured":true,"play":"spf","opt":2,"sp":4,"at":1797751800000}}','{}','{}',1),
 (82,1,2,?,'002','12-20 21:00','主乙','客乙','乙','',1,'{}','{}','{}','{}',1)`, c2Day, c2Day)
	return f
}
func (f c2Fixture) read(category, view string) Archive {
	f.t.Helper()
	out, err := f.ReadArchive(f.t.Context(), "a", ArchiveFilter{Category: category, View: view, MatchID: 81, Page: 1, PageSize: 20}, false)
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}
func (f c2Fixture) publish(at int64, verdict string) {
	raw := fmt.Sprintf(`{"at":%d,"koIso":"%s","matchDate":"%s","verdict":"%s","preview":"平局风险上升","cards":[{"key":"a"}],"scores":["1:1"],"facts":"PRIVATE"}`, at, c2KO, c2Day, verdict)
	f.exec(`UPDATE matches SET gossip_json=?,llm_generated=1 WHERE id=81`, raw)
}
func (f c2Fixture) bind(bid string, v map[int]int64) error {
	return f.Store.Tx(context.Background(), func(tx *sql.Tx) error {
		u, err := f.loadUserTx(tx, "a")
		if err != nil {
			return err
		}
		return archiveSaved(tx, u, bid, map[int]MatchRecord{81: {ID: 81, MatchDate: c2Day, KOISO: c2KO}}, c2Time("16:00"), v)
	})
}
func (f c2Fixture) bet(id string) {
	f.exec(`INSERT INTO bets(id,user_id,epoch,day,legs_json,notes_json,passes_json,multiple,note_count,stake,max_prize,odds,mode,created_at)
 VALUES(?,'a',0,1,'[{"m":81,"play":"spf","opt":0,"sp":2.2,"quoted":true,"perUnitPrize":true}]','[[0]]','["single"]',2,1,4,8.8,2.2,'single',?)`, id, c2Time("16:00"))
}
func TestArchiveC2F12F13(t *testing.T) {
	f := c2Archive(t)
	at := c2Time("15:30")
	f.publish(at, "主胜")
	f.bet("saved")
	if err := f.bind("saved", map[int]int64{81: at}); err != nil {
		t.Fatal(err)
	}
	f.bet("manual")
	for _, v := range []map[int]int64{{82: at}, {81: at - 1}, {81: c2Time("19:12")}} {
		if err := f.bind("manual", v); !errors.Is(err, ErrBadRequest) {
			t.Fatalf("invalid ref %v: %v", v, err)
		}
	}
	if err := f.bind("manual", nil); err != nil {
		t.Fatal(err)
	}
	one := f.read("report", "first")
	if one.Total != 1 || one.Items[0].FirstVersion != one.Items[0].LatestVersion || one.Stats.Pending != 1 {
		t.Fatalf("one %+v", one)
	}
	if err := f.Store.Tx(t.Context(), func(tx *sql.Tx) error { return archiveColumn(tx, MatchRecord{ID: 81}) }); err != nil {
		t.Fatal(err)
	}
	f.publish(c2Time("19:12"), "平局")
	f.exec(`UPDATE matches SET gossip_json=json_set(gossip_json,'$.evidence',json('[{"title":"确认首发变化","publishedAt":"2026-12-20T19:05:00+08:00"}]')) WHERE id=81`)
	if err := f.ApplyAutoResult(t.Context(), 81, [2]int{1, 1}, nil); err != nil {
		t.Fatal(err)
	}
	first, last, saved := f.read("review", "first"), f.read("review", "final"), f.read("review", "saved")
	if first.Stats.Hits != 0 || first.Stats.Samples != 1 || last.Stats.Hits != 1 || last.Stats.Samples != 1 || last.Stats.ScoreHits != 1 || last.Items[0].PreviousVersion != at {
		t.Fatalf("first=%+v last=%+v", first, last)
	}
	if saved.Total != 2 || saved.Stats.Samples != 1 || saved.Stats.Hits != 0 || saved.Stats.Loss != 2 || saved.Stats.Net != -8 {
		t.Fatalf("saved %+v", saved)
	}
	for _, it := range saved.Items {
		if it.BetID == "manual" && it.Version != 0 || it.BetID == "saved" && it.Version != at || it.Legs[0].SP != 2.2 {
			t.Fatalf("wrong binding %+v", it)
		}
	}
	if err := f.CalibrateMatchResult(t.Context(), 81, [2]int{2, 1}, [2]int{1, 0}); err != nil {
		t.Fatal(err)
	}
	if err := f.CalibrateMatchResult(t.Context(), 81, [2]int{2, 1}, [2]int{1, 0}); err != nil {
		t.Fatal(err)
	}
	saved = f.read("review", "saved")
	if saved.Stats.Profit != 2 || saved.Stats.Net != 9.6 || saved.Stats.Hits != 1 || len(saved.Items[0].Corrections) != 1 || !strings.Contains(saved.Items[0].Corrections[0], "1:1 → 2:1") {
		t.Fatalf("correction %+v", saved)
	}
	reports := f.read("report", "final")
	if reports.Total != 2 || reports.Stats.Samples != 1 || reports.Stats.Hits != 0 || len(reports.Items[0].Changes) == 0 || strings.Contains(string(reports.Items[0].Report), "PRIVATE") || !strings.Contains(string(reports.Items[0].Report), "19:05:00") {
		t.Fatalf("reports %+v", reports)
	}
}

func TestArchiveC2F12RiskOnly(t *testing.T) {
	f := c2Archive(t)
	f.publish(c2Time("15:30"), "主胜")
	if err := f.Store.Tx(t.Context(), func(tx *sql.Tx) error { return archiveColumn(tx, MatchRecord{ID: 81}) }); err != nil {
		t.Fatal(err)
	}
	f.publish(c2Time("19:12"), "主胜")
	if err := f.ApplyAutoResult(t.Context(), 81, [2]int{1, 1}, nil); err != nil {
		t.Fatal(err)
	}
	risk := f.read("review", "final")
	if risk.Stats.Hits != 0 || risk.Stats.Samples != 1 || risk.Items[0].HT != "" || risk.Stats.ScoreHits != 1 {
		t.Fatalf("risk-only %+v", risk)
	}
}
func TestArchiveC2F06(t *testing.T) {
	f := c2Archive(t)
	snap := func(at int, sp float64) {
		f.exec("INSERT INTO sp_snapshots(match_id,play,stage_label,sp_home,sp_draw,sp_away,captured_at) VALUES(81,'rq','采集',?,3,4,?)", sp, at)
	}
	snap(0, 1.9)
	snap(1, 2)
	snap(2, 2.1)
	f.exec("UPDATE matches SET hcap=2 WHERE id=81")
	snap(3, 2.1)
	f.exec(`UPDATE matches SET meta_json=json_set(meta_json,'$.quoteSources.rq','two') WHERE id=81`)
	snap(4, 2.2)
	snap(5, 2.2)
	a := f.read("market", "final")
	if a.Total != 5 {
		t.Fatalf("snapshots %+v", a)
	}
	for i, want := range []string{"single", "line", "change", "single", "unknown"} {
		p := a.Items[i]
		if p.Status != want || i == 0 && (p.PreviousAt != 0 || p.Source != "two") || i == 1 && (*p.PreviousHcap != 1 || *p.Hcap != 2) || i == 2 && (p.PreviousPrices[0] != 2 || p.PreviousAt != 1) {
			t.Fatalf("item %d %+v", i, p)
		}
	}
}
func TestArchiveC2DailyAndExclusions(t *testing.T) {
	f := c2Archive(t)
	for _, test := range []struct{ meta, reason string }{{"{}", "缺少有效赛前原稿"}, {`{"liveStatus":"延期"}`, "延期"}, {`{"voided":true}`, "已取消"}} {
		f.exec("UPDATE matches SET meta_json=? WHERE id=81", test.meta)
		if out := f.read("review", "final"); out.Stats.Samples != 0 || out.Stats.Excluded[test.reason] != 1 {
			t.Fatalf("unexpected %+v", out)
		}
	}
	f.exec(`UPDATE matches SET meta_json='{}',settled=1,ft_home=1,ft_away=1 WHERE id=81`)
	for i, st := range []string{"empty", "recommend", "recommend"} {
		leg := fmt.Sprintf(`{"m":81,"play":"spf","opt":%d,"sp":2.50}`, i)
		raw := fmt.Sprintf(`{"day":"%s","status":"%s","plan":{"legs":[%s],"passes":["single"],"mult":2,"stake":4}}`, c2Day, st, leg)
		market := fmt.Sprintf(`[{"market":{"m":81,"legs":[%s]},"ko":"%s"}]`, leg, c2KO)
		f.exec(`INSERT INTO daily_decisions(user_id,fixture_date,as_of,cutoff,decision_json,market_json,comparison_json) VALUES('a',?,?,?,?,?,'{}')`, c2Day, c2Time("15:30")+int64(i), c2Time("20:00"), raw, market)
	}
	a := f.read("strategy", "final")
	if a.Total != 3 || a.Stats.DailySamples != 1 || a.Stats.DailyLoss != 1 || a.Stats.Net != 0 || a.Items[2].Kind != "empty" || a.Items[1].Net == nil || *a.Items[1].Net != 6 {
		b, _ := json.Marshal(a)
		t.Fatal(string(b))
	}
}
