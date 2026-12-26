package providers

import (
	"net/http"
	"testing"
	"time"
)

func TestSourceDelays(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	r := &http.Response{StatusCode: 429, Header: make(http.Header)}
	r.Header.Set("Retry-After", "1800")
	if resumeAt(now, r, nil) != now.Add(30*time.Minute) {
		t.Fatal("Retry-After ignored")
	}
	r.StatusCode = 200
	r.Header.Del("Retry-After")
	r.Header.Set("x-ratelimit-requests-remaining", "12")
	if resumeAt(now, r, nil) != now.Add(time.Hour) {
		t.Fatal("must spread calls over remaining UTC day")
	}
	r.Header.Set("x-ratelimit-requests-remaining", "0")
	if resumeAt(now, r, nil) != now.Add(12*time.Hour) {
		t.Fatal("daily reset")
	}
	r.Header.Set("x-ratelimit-requests-remaining", "85")
	r.Header.Set("x-ratelimit-remaining", "0")
	if resumeAt(now, r, nil) != now.Add(time.Minute) {
		t.Fatal("minute reset")
	}
}

func TestAutoNewsTeamContext(t *testing.T) {
	feed := []FetchedSnippet{{Title: "联赛首发公布：曼联 vs 利物浦"}, {Title: "前曼联门将在新东家首发"}, {Title: "International squad news"}, {Title: "曼联女足首发"}, {Title: "曼联首发预测"}, {Title: "官方：曼联一线队大名单公布"}}
	if got := MatchNews(feed, []string{"曼联", "国际米兰"}); len(got) != 2 || got[0].Title != feed[0].Title || got[1].Title != feed[5].Title {
		t.Fatal(got)
	}
}
