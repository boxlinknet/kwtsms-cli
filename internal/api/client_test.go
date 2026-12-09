package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// testNumberPlaceholder is the number passed to the mocked send endpoint; it is
// only echoed in the request body, never validated, so a placeholder is enough.
// 2026-11-05 09:39 +03: replaces a real-looking sample mobile, int-testnumber.
const testNumberPlaceholder = "965XXXXXXXX"

// serve returns an httptest.Server that responds with the given status code and JSON body.
// It also sets baseURL to point at the test server and restores it on cleanup.
func serve(t *testing.T, status int, body interface{}) *httptest.Server {
	t.Helper()
	data, _ := json.Marshal(body)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		w.Write(data)
	}))
	orig := baseURL
	baseURL = srv.URL + "/"
	t.Cleanup(func() {
		srv.Close()
		baseURL = orig
	})
	return srv
}

func TestGetBalance_OK(t *testing.T) {
	serve(t, 200, map[string]interface{}{
		"result":    "OK",
		"available": 1234,
		"purchased": 5000,
	})
	resp, err := GetBalance("user", "pass")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Available != 1234 {
		t.Errorf("Available = %v, want 1234", resp.Available)
	}
	if resp.Purchased != 5000 {
		t.Errorf("Purchased = %v, want 5000", resp.Purchased)
	}
}

// 2026-12-03 21:48 +03: decimal credits decode without error (#2172)
func TestGetBalance_DecimalCredits(t *testing.T) {
	serve(t, 200, map[string]interface{}{"result": "OK", "available": 1234.5, "purchased": 5000.25})
	resp, err := GetBalance("user", "pass")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Available != 1234.5 || resp.Purchased != 5000.25 {
		t.Errorf("got %v / %v, want 1234.5 / 5000.25", resp.Available, resp.Purchased)
	}
}

func TestGetBalance_APIError(t *testing.T) {
	serve(t, 200, map[string]interface{}{
		"result":      "ERROR",
		"code":        "ERR003",
		"description": "Authentication error.",
	})
	_, err := GetBalance("bad", "creds")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if err.Error() != "[ERR003] Authentication error." {
		t.Errorf("error = %q, want [ERR003] Authentication error.", err.Error())
	}
}

func TestGetBalance_HTTPError(t *testing.T) {
	serve(t, 500, map[string]interface{}{})
	_, err := GetBalance("user", "pass")
	if err == nil {
		t.Fatal("expected error on HTTP 500, got nil")
	}
}

func TestGetSenderID_OK(t *testing.T) {
	serve(t, 200, map[string]interface{}{
		"result":   "OK",
		"senderid": []string{"MY-BRAND", "KWT-SMS"},
	})
	resp, err := GetSenderID("user", "pass")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.SenderID) != 2 {
		t.Errorf("got %d sender IDs, want 2", len(resp.SenderID))
	}
	if resp.SenderID[0] != "MY-BRAND" {
		t.Errorf("SenderID[0] = %q, want MY-BRAND", resp.SenderID[0])
	}
}

func TestGetSenderID_APIError(t *testing.T) {
	serve(t, 200, map[string]interface{}{
		"result":      "ERROR",
		"code":        "ERR003",
		"description": "Authentication error.",
	})
	_, err := GetSenderID("bad", "creds")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestSendSMS_OK(t *testing.T) {
	serve(t, 200, map[string]interface{}{
		"result":         "OK",
		"msg-id":         "abc123",
		"numbers":        1,
		"points-charged": 1,
		"balance-after":  999,
	})
	resp, err := SendSMS("user", "pass", "MY-BRAND", testNumberPlaceholder, "Hello", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.MsgID != "abc123" {
		t.Errorf("MsgID = %q, want abc123", resp.MsgID)
	}
	if resp.Numbers != 1 {
		t.Errorf("Numbers = %d, want 1", resp.Numbers)
	}
	if resp.BalanceAfter != 999 {
		t.Errorf("BalanceAfter = %v, want 999", resp.BalanceAfter)
	}
}

func TestSendSMS_TestMode(t *testing.T) {
	var gotBody map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"result": "OK", "msg-id": "x", "numbers": 1,
			"points-charged": 1, "balance-after": 100,
		})
	}))
	orig := baseURL
	baseURL = srv.URL + "/"
	t.Cleanup(func() { srv.Close(); baseURL = orig })

	SendSMS("user", "pass", "MY-BRAND", testNumberPlaceholder, "Hello", true)
	if gotBody["test"] != "1" {
		t.Errorf("test field = %v, want \"1\"", gotBody["test"])
	}
}

func TestSendSMS_APIError(t *testing.T) {
	serve(t, 200, map[string]interface{}{
		"result":      "ERROR",
		"code":        "ERR010",
		"description": "Zero balance.",
	})
	_, err := SendSMS("user", "pass", "MY-BRAND", testNumberPlaceholder, "Hello", false)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if err.Error() != "[ERR010] Zero balance." {
		t.Errorf("error = %q, want [ERR010] Zero balance.", err.Error())
	}
}

func TestGetCoverage_OK(t *testing.T) {
	serve(t, 200, map[string]interface{}{
		"result":   "OK",
		"coverage": []string{"965", "966", "971"},
	})
	raw, err := GetCoverage("user", "pass")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if raw == nil {
		t.Error("expected non-nil raw message")
	}
}

func TestGetCoverage_APIError(t *testing.T) {
	serve(t, 200, map[string]interface{}{
		"result":      "ERROR",
		"code":        "ERR033",
		"description": "No active coverage.",
	})
	_, err := GetCoverage("user", "pass")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestUserAgentHeader(t *testing.T) {
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"result": "OK", "available": 100, "purchased": 1000,
		})
	}))
	orig := baseURL
	baseURL = srv.URL + "/"
	origUA := UserAgent
	UserAgent = "kwtsms-cli/test"
	t.Cleanup(func() { srv.Close(); baseURL = orig; UserAgent = origUA })

	GetBalance("user", "pass")
	if gotUA != "kwtsms-cli/test" {
		t.Errorf("User-Agent = %q, want kwtsms-cli/test", gotUA)
	}
}

// 2026-11-16 01:34 +03: tests for validate, status, dlr with the httptest fake server, no network (task int-cli-review).
func TestValidateNumbers_OK(t *testing.T) {
	var got map[string]string
	srv := serve(t, 200, map[string]interface{}{
		"result": "OK",
		"mobile": map[string]interface{}{"OK": []string{"965XXXXXXXX"}, "ER": []string{"+965XXXXXXXX"}, "NR": []string{}},
	})
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/validate/" {
			t.Errorf("path = %q, want /validate/", r.URL.Path)
		}
		json.NewDecoder(r.Body).Decode(&got)
		w.Write([]byte(`{"result":"OK","mobile":{"OK":["965XXXXXXXX"],"ER":["+965XXXXXXXX"],"NR":[]}}`))
	})
	resp, err := ValidateNumbers("user", "pass", "965XXXXXXXX,+965XXXXXXXX")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got["mobile"] != "965XXXXXXXX,+965XXXXXXXX" {
		t.Errorf("mobile sent = %q", got["mobile"])
	}
	if len(resp.Mobile.OK) != 1 || len(resp.Mobile.ER) != 1 || resp.Mobile.NR == nil || len(resp.Mobile.NR) != 0 {
		t.Errorf("unexpected buckets: %+v", resp.Mobile)
	}
}

func TestValidateNumbers_APIError(t *testing.T) {
	serve(t, 200, map[string]interface{}{"result": "ERROR", "code": "ERR002", "description": "Missing parameter."})
	_, err := ValidateNumbers("user", "pass", "965XXXXXXXX")
	if err == nil || err.Error() != "[ERR002] Missing parameter." {
		t.Errorf("error = %v", err)
	}
}

func TestGetStatus_OK(t *testing.T) {
	serve(t, 200, map[string]interface{}{"result": "OK", "status": "sent", "description": "Message successfully sent to gateway"})
	resp, err := GetStatus("user", "pass", "f4c841adee210f31307633ceaebff2ec")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != "sent" || resp.Description != "Message successfully sent to gateway" {
		t.Errorf("unexpected response: %+v", resp)
	}
}

func TestGetStatus_Error404KeepsCode(t *testing.T) {
	serve(t, 404, map[string]interface{}{"result": "ERROR", "code": "ERR029", "description": "Message does not exist or msgid is wrong."})
	_, err := GetStatus("user", "pass", "abc")
	if err == nil || err.Error() != "[ERR029] Message does not exist or msgid is wrong." {
		t.Errorf("error = %v", err)
	}
}

func TestGetDLR_OK(t *testing.T) {
	serve(t, 200, map[string]interface{}{
		"result": "OK",
		"report": []map[string]string{{"Number": "965XXXXXXXX", "Status": "Received by recipient"}},
	})
	resp, err := GetDLR("user", "pass", "f4c841adee210f31307633ceaebff2ec")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Report) != 1 || resp.Report[0].Number != "965XXXXXXXX" || resp.Report[0].Status != "Received by recipient" {
		t.Errorf("unexpected report: %+v", resp.Report)
	}
}

func TestGetDLR_Error400KeepsCode(t *testing.T) {
	serve(t, 400, map[string]interface{}{"result": "ERROR", "code": "ERR019", "description": "No reports found."})
	_, err := GetDLR("user", "pass", "abc")
	if err == nil || err.Error() != "[ERR019] No reports found." {
		t.Errorf("error = %v", err)
	}
}

func TestGetDLR_HTTPErrorNoBody(t *testing.T) {
	serve(t, 500, map[string]interface{}{})
	if _, err := GetDLR("user", "pass", "abc"); err == nil {
		t.Fatal("expected error on HTTP 500")
	}
}

// 2026-12-09 15:35 +03: prefer *-exact credit fields, fixture values from the live API (#2172)
func TestGetBalance_Exact(t *testing.T) {
	serve(t, 200, map[string]interface{}{"result": "OK", "available": 44, "purchased": 0, "available-exact": 44.5, "purchased-exact": 0})
	resp, err := GetBalance("user", "pass")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Available != 44.5 {
		t.Errorf("Available = %v, want 44.5", resp.Available)
	}
}

// 2026-12-09 15:35 +03: send answer with *-exact keys gives 2.5 / 44.5 (#2172)
func TestSendSMS_Exact(t *testing.T) {
	serve(t, 200, map[string]interface{}{
		"result": "OK", "msg-id": "x", "numbers": 1,
		"points-charged": 3, "balance-after": 44,
		"points-charged-exact": 2.5, "balance-after-exact": 44.5,
	})
	resp, err := SendSMS("user", "pass", "MY-BRAND", "965XXXXXXXX", "Hello", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.PointsCharged != 2.5 || resp.BalanceAfter != 44.5 {
		t.Errorf("got %v / %v, want 2.5 / 44.5", resp.PointsCharged, resp.BalanceAfter)
	}
}

// 2026-12-09 15:35 +03: answer without *-exact keys keeps the plain values (#2172)
func TestSendSMS_NoExactKeepsPlain(t *testing.T) {
	serve(t, 200, map[string]interface{}{
		"result": "OK", "msg-id": "x", "numbers": 1,
		"points-charged": 3, "balance-after": 44,
	})
	resp, err := SendSMS("user", "pass", "MY-BRAND", "965XXXXXXXX", "Hello", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.PointsCharged != 3 || resp.BalanceAfter != 44 {
		t.Errorf("got %v / %v, want 3 / 44", resp.PointsCharged, resp.BalanceAfter)
	}
}
