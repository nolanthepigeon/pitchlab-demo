package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdminExplicitMatchVoid(t *testing.T) {
	s := signupServer(t)
	s.Eng.Cfg.AdminPassword = t.Name() + "-1!"
	if err := s.Eng.Store.SeedIfEmpty(t.Context(), s.Eng.Cfg); err != nil {
		t.Fatal(err)
	}
	session := httptest.NewRecorder()
	if _, err := s.issueAdminSession(session, "admin", "admin"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		body   string
		status int
	}{
		{`{"voided":true,"ft":[0,0],"ht":[0,0]}`, 400},
		{`{"voided":true}`, 200},
		{`{"voided":true}`, 200},
		{`{"ft":[0,0],"ht":[0,0]}`, 400},
	} {
		r := httptest.NewRequest(http.MethodPut, "/api/admin/matches/5/result", strings.NewReader(tc.body))
		r.AddCookie(session.Result().Cookies()[0])
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("body=%s got %d want %d", tc.body, w.Code, tc.status)
		}
	}
}
