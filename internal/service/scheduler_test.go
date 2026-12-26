package service_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"pitchlab/internal/providers"
	"pitchlab/internal/service"
)

func liveFixtureWithHistory(t *testing.T, eng *service.Engine, fixture service.MatchRecord) service.MatchRecord {
	t.Helper()
	ctx := context.Background()
	s := &service.Scheduler{Eng: eng}
	up := providers.ExternalSPUpdate{
		OfficialID: "705", MatchDate: fixture.MatchDate, MatchNo: fixture.No, Kickoff: fixture.KO, League: fixture.League,
		HomeName: fixture.HomeName, AwayName: fixture.AwayName, Hcap: fixture.Hcap, HasRQ: true,
		SPF: fixture.Odds.SPF, RQ: fixture.Odds.RQ,
	}
	for i := 0; i < 5; i++ {
		// Make five actual price observations, not duplicate polls of one quote.
		up.SPF[0] = fixture.Odds.SPF[0] + float64(i)*0.01
		u, n, err := s.ApplySportteryUpdates(ctx, []providers.ExternalSPUpdate{up})
		if err != nil || u+n != 1 || (i == 0) != (n == 1) {
			t.Fatalf("sample %d: expected separate live fixture, inserted=%d updated=%d err=%v", i, n, u, err)
		}
	}
	all, err := eng.ListMatches(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range all {
		if !m.IsDemo && m.No == fixture.No && m.MatchDate == fixture.MatchDate && m.Home == fixture.Home && m.Away == fixture.Away {
			return m
		}
	}
	t.Fatal("live fixture missing")
	return service.MatchRecord{}
}

func TestSchedulerProductionIsolationYearBoundaryAndResultFreeze(t *testing.T) {
	eng, store := newTestEngine(t)
	ctx := context.Background()
	// Legacy sync used to assign dates to rolling samples without clearing the sample score.
	if _, err := store.DB.Exec("UPDATE matches SET match_date='2026-12-31' WHERE id=5"); err != nil {
		t.Fatal(err)
	}
	eng.Cfg.AllowDemoUsers = false
	initial, err := eng.ListMatches(ctx)
	if err != nil || initial == nil || len(initial) != 0 {
		t.Fatalf("production leaked samples or returned null: len=%d err=%v", len(initial), err)
	}
	s := &service.Scheduler{Eng: eng}
	up := providers.ExternalSPUpdate{MatchDate: "2026-12-31", MatchNo: "周四051", Kickoff: "01-01 03:30", HomeName: "皇马", AwayName: "利物浦", SPF: [3]float64{2.2, 3.4, 2.6}}
	malformed := up
	malformed.MatchDate = "x"
	malformed.Kickoff = ""
	youth := up
	youth.HomeName = "皇家马德里U19"
	duplicate := up
	duplicate.HomeName = "皇家马德里"
	duplicate.SPF[0] = 2.1
	u, n, err := s.ApplySportteryUpdates(ctx, []providers.ExternalSPUpdate{malformed, up, youth, duplicate})
	if err != nil || n != 2 || u != 0 {
		t.Fatalf("bad deduplication n=%d u=%d err=%v", n, u, err)
	}
	all, err := eng.ListMatches(ctx)
	if err != nil || len(all) != 2 {
		t.Fatalf("list: %v count=%d", err, len(all))
	}
	m := all[0]
	if m.KOISO != "2027-01-01T03:30:00+08:00" || m.MatchDate != up.MatchDate || m.IsDemo || m.ResultCalibrated || m.Settled {
		t.Fatalf("invalid date or score: %s %s demo=%v", m.KOISO, m.MatchDate, m.IsDemo)
	}
	if len(m.SPSnapshots["spf"]) != 1 || len(m.SPSnapshots["rq"]) != 0 || m.Odds.SPF[0] != 2.1 {
		t.Fatalf("unexpected or invented snapshots: %+v", m.SPSnapshots)
	}
	var meta struct {
		OfficialRQ *bool `json:"officialRQ"`
	}
	if err := json.Unmarshal(m.Meta, &meta); err != nil || meta.OfficialRQ == nil || *meta.OfficialRQ {
		t.Fatalf("missing source marker: %s", m.Meta)
	}
	if _, err := store.DB.Exec("UPDATE matches SET result_calibrated=1 WHERE id=?", m.ID); err != nil {
		t.Fatal(err)
	}
	u, n, err = s.ApplySportteryUpdates(ctx, []providers.ExternalSPUpdate{up})
	if err != nil || u+n != 0 {
		t.Fatalf("updated a finalized match: %d %d %v", u, n, err)
	}
}

func TestSchedulerReportsPersistenceFailures(t *testing.T) {
	eng, store := newTestEngine(t)
	if _, err := store.DB.Exec("CREATE TRIGGER stop_feed BEFORE INSERT ON sp_snapshots BEGIN SELECT RAISE(ABORT,'test'); END"); err != nil {
		t.Fatal(err)
	}
	s := &service.Scheduler{Eng: eng}
	up := providers.ExternalSPUpdate{MatchDate: "2026-12-31", MatchNo: "周四099", Kickoff: "01-01 03:30", HomeName: "皇马", AwayName: "阿森纳", SPF: [3]float64{2.2, 3.4, 2.6}}
	u, n, err := s.ApplySportteryUpdates(context.Background(), []providers.ExternalSPUpdate{up})
	if err == nil || u+n != 0 {
		t.Fatalf("write error silently lost: u=%d n=%d err=%v", u, n, err)
	}
	var count int
	if err := store.DB.QueryRow("SELECT count(*) FROM matches WHERE no=?", up.MatchNo).Scan(&count); err != nil || count != 0 {
		t.Fatalf("partial fixture persisted: count=%d err=%v", count, err)
	}
}

func TestSchedulerLegacySnapshotIsolation(t *testing.T) {
	eng, store := newTestEngine(t)
	eng.Cfg.AllowDemoUsers = false
	ctx := context.Background()
	s := &service.Scheduler{Eng: eng}
	up := providers.ExternalSPUpdate{MatchDate: "2027-01-01", MatchNo: "周五010", Kickoff: "01-01 20:30", HomeName: "皇马", AwayName: "利物浦", SPF: [3]float64{2.2, 3.4, 2.6}, RQ: [3]float64{3.6, 3.5, 1.8}, HasRQ: true, Hcap: -1}
	if _, n, err := s.ApplySportteryUpdates(ctx, []providers.ExternalSPUpdate{up}); err != nil || n != 1 {
		t.Fatalf("insert: %d %v", n, err)
	}
	ms, err := eng.ListMatches(ctx)
	if err != nil || len(ms) != 1 {
		t.Fatalf("list: %v count=%d", err, len(ms))
	}
	id := ms[0].ID
	if _, err := store.DB.Exec("UPDATE sp_snapshots SET stage_label='赛前最新' WHERE match_id=?", id); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DB.Exec(`INSERT INTO sp_snapshots(match_id,play,stage_label,sp_home,sp_draw,sp_away,captured_at)
	SELECT match_id,play,'开售初奖',sp_home,sp_draw,sp_away,captured_at-60000 FROM sp_snapshots WHERE match_id=?`, id); err != nil {
		t.Fatal(err)
	}
	up.SPF[0] = 2.1
	if u, _, err := s.ApplySportteryUpdates(ctx, []providers.ExternalSPUpdate{up}); err != nil || u != 1 {
		t.Fatalf("update: %d %v", u, err)
	}
	ms, err = eng.ListMatches(ctx)
	if err != nil || len(ms) != 1 {
		t.Fatalf("list: %v count=%d", err, len(ms))
	}
	var meta struct{ Path []float64 }
	if err := json.Unmarshal(ms[0].Meta, &meta); err != nil || len(meta.Path) != 2 || meta.Path[0] != 2.2 || meta.Path[1] != 2.1 {
		t.Fatalf("incorrect path: %+v", meta.Path)
	}
	for play, want := range map[string]int{"spf": 2, "rq": 1} {
		ss, err := eng.GetMatchSnapshots(ctx, id, play)
		if err != nil || len(ss) != want || len(ms[0].SPSnapshots[play]) != want || ss[0].StageLabel == "开售初奖" {
			t.Fatalf("expected %d actual %s observations, got %+v err=%v", want, play, ss, err)
		}
	}
}

func TestSchedulerRejectsOverlappingPollAndReportsOutage(t *testing.T) {
	eng, _ := newTestEngine(t)
	s := &service.Scheduler{Eng: eng}
	ctx := context.Background()
	var nested map[string]any
	url := mockHTTP(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		nested = s.SyncOnce(ctx)
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	eng.Sports.Set500URL("")
	eng.Sports.SetSportteryURL(url)
	stats := s.SyncOnce(ctx)
	if stats["spError"] == nil || stats["spInserted"] != 0 || stats["spUpdated"] != 0 {
		t.Fatalf("unexpected stats on sealed provider gate: %+v nested=%+v", stats, nested)
	}
}

func TestReportDoesNotHoldUpFeedOrCacheInvalidAnalysis(t *testing.T) {
	eng, _ := newTestEngine(t)
	eng.Cfg.AllowDemoUsers = false
	s := &service.Scheduler{Eng: eng}
	ctx := t.Context()
	day := time.Now().UTC().Add(32 * time.Hour).Format(time.DateOnly)
	var nested map[string]any
	mock := mockHTTP(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			fmt.Fprintf(w, `{"value":{"matchInfoList":[{"subMatchList":[{"matchDate":"%[1]s","businessDate":"%[1]s","matchTime":"19:00","matchNumStr":"001","homeTeamAbbName":"甲队","awayTeamAbbName":"乙队","had":{"h":2.1,"d":3,"a":4}}]}]}}`, day)
			return
		}
		// A new price check arrives while an AI request is in progress.
		nested = s.SyncOnce(ctx)
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{}"}}]}`)
	}))
	eng.Sports.Set500URL("")
	eng.Sports.SetSportteryURL(mock + "/feed")
	cfg, err := eng.GetSystemConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cfg.LLMAPIKey, cfg.LLMEnabled, cfg.LLMModel, cfg.LLMBaseURL = "fixture-only", true, "test", mock+"/v1"
	if _, err := eng.SaveSystemConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	stats := s.SyncOnce(ctx)
	if stats["spError"] == nil || stats["spInserted"] != 0 {
		t.Fatalf("expected fail-closed allowlist denial on unqualified feed: outer=%v nested=%v", stats, nested)
	}
	ms, err := eng.ListMatches(ctx)
	if err != nil || len(ms) != 0 {
		t.Fatalf("unqualified feed must not insert fixtures: %d %v", len(ms), err)
	}
}
