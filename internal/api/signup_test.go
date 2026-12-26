package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"pitchlab/internal/auth"
	"pitchlab/internal/config"
	"pitchlab/internal/db"
	"pitchlab/internal/quant"
	"pitchlab/internal/service"
)

func signupServer(t *testing.T) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.SMSProvider, cfg.AllowDemoUsers = "mock", true
	cfg.JWTSecret = "independent-test-secret"
	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	eng, err := service.NewEngine(store, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return NewServer(eng, nil)
}

func signupPost(t *testing.T, s *Server, endpoint string, payload any, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("POST", "/api/auth/"+endpoint, bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		request.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, request)
	if w.Code != status {
		t.Fatalf("%s: got status %d, expected %d", endpoint, w.Code, status)
	}
	return w
}

func signupCookie(t *testing.T, w *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == name && c.HttpOnly && c.Value != "" {
			return c
		}
	}
	t.Fatalf("missing %s cookie", name)
	return nil
}

func onboardingData() quant.Profile {
	return quant.Profile{Budget: 3000, Target: 10, Family: 2, Answers: []int{1, 1, 1, 1, 1, 1, 1},
		PlayPref: "单关稳健", Leagues: "五大联赛", InfoSrc: "none"}
}

func TestSMSLoginThenSignup(t *testing.T) {
	s := signupServer(t)
	const phone = "13900001000"
	request := map[string]any{"phone": phone, "name": "新建档", "profile": onboardingData(), "skipSmsOnce": true}
	signupPost(t, s, "register", request, nil, 400)

	var sent struct{ MockCode string }
	w := signupPost(t, s, "sms/send", map[string]string{"phone": phone}, nil, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &sent); err != nil || len(sent.MockCode) != 6 {
		t.Fatal("mock delivery failed")
	}
	login := map[string]any{"phone": " " + phone + " ", "code": sent.MockCode, "remember": false}
	w = signupPost(t, s, "login", login, nil, 200)
	proof := signupCookie(t, w, signupCookieName)
	if proof.MaxAge != 600 {
		t.Fatal("unexpected signup period")
	}
	signupPost(t, s, "login", login, nil, 400)
	request["phone"] = "13900001001"
	signupPost(t, s, "register", request, proof, 400)
	request["phone"] = phone
	expired, err := auth.Sign(s.Eng.Cfg.JWTSecret, auth.Claims{Role: "signup:mock", Sub: phone}, -time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	signupPost(t, s, "register", request, &http.Cookie{Name: signupCookieName, Value: expired}, 400)
	w = signupPost(t, s, "register", request, proof, 200)
	if c := signupCookie(t, w, auth.UserCookieName); c.MaxAge != 0 {
		t.Fatal("unchecked remember created persistent session")
	}
	signupPost(t, s, "register", request, proof, 400)
	uid, found, err := s.Eng.FindUserIDByPhone(t.Context(), phone)
	if !found || err != nil {
		t.Fatal("new user missing")
	}
	u, err := s.Eng.GetUserState(t.Context(), uid)
	if err != nil || u.Profile.Risk != "保守" || !u.Profile.Sensitive || len(u.Events) != 1 || u.Initial != 3000 {
		t.Fatal("inconsistent initial profile")
	}
}

func TestSMSRegisterAndEditProfile(t *testing.T) {
	s := signupServer(t)
	ctx := t.Context()
	const phone = "13900001002"
	send, err := s.Eng.SendSMSCode(ctx, phone, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	req := map[string]any{"name": "新账户", "phone": phone, "code": send.MockCode, "profile": quant.Profile{Budget: 3000}}
	signupPost(t, s, "register", req, nil, 400)
	p := onboardingData()
	p.Cycle = "长期复利"
	req["profile"] = p
	w := signupPost(t, s, "register", req, nil, 200)
	if c := signupCookie(t, w, auth.UserCookieName); c.MaxAge != 7*86400 {
		t.Fatal("missing remember preference")
	}
	uid, _, _ := s.Eng.FindUserIDByPhone(ctx, phone)
	p.Budget = 12000
	u, err := s.Eng.UpdateProfile(ctx, uid, p)
	if err != nil || u.Initial != 12000 || u.Profile.Budget != 12000 || u.Profile.Cycle != "按周管理" {
		t.Fatal("profile and balance disagree")
	}
	_, err = s.Eng.Store.DB.Exec(`INSERT INTO bets(id,user_id,epoch,day,legs_json,notes_json,passes_json,multiple,note_count,stake,max_prize,odds,mode,created_at)
		VALUES('history',?,0,1,'[]','[]','[]',1,1,2,6,3,'single',100)`, uid)
	if err != nil {
		t.Fatal(err)
	}
	p.Budget = 3000
	if _, err := s.Eng.UpdateProfile(ctx, uid, p); err == nil {
		t.Fatal("initial budget changed with open bets")
	}
	p.Budget = 12000
	p.Target = 8
	u, err = s.Eng.UpdateProfile(ctx, uid, p)
	if err != nil || u.Profile.Target != 8 || u.Profile.Budget != u.Initial {
		t.Fatal("cannot edit other profile settings")
	}
}

func TestSMSAttemptsAndResend(t *testing.T) {
	s := signupServer(t)
	ctx := t.Context()
	const phone = "13900001003"
	send, err := s.Eng.SendSMSCode(ctx, phone, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := s.Eng.Store.DB.QueryRow("SELECT code FROM sms_codes WHERE phone=?", phone).Scan(&raw); err != nil || raw == send.MockCode {
		t.Fatal("expected code digest")
	}
	for range 5 {
		if err := s.Eng.VerifySMSCode(ctx, phone, "000000"); err == nil {
			t.Fatal("accepted incorrect code")
		}
	}
	if err := s.Eng.VerifySMSCode(ctx, phone, send.MockCode); err == nil {
		t.Fatal("attempt limit ignored")
	}
	s.Eng.SMSLimit = auth.NewSMSLimiter(60, 40)
	next, err := s.Eng.SendSMSCode(ctx, phone, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.Eng.Store.DB.QueryRow("SELECT count(*) FROM sms_codes WHERE phone=?", phone).Scan(&count); err != nil || count != 1 {
		t.Fatal("old code not replaced")
	}
	if err := s.Eng.VerifySMSCode(ctx, phone, next.MockCode); err != nil {
		t.Fatal(err)
	}
	if err := s.Eng.VerifySMSCode(ctx, phone, next.MockCode); err == nil {
		t.Fatal("code reused")
	}
}
