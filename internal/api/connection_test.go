package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLiveConnectionRequiresSignIn(t *testing.T) {
	s := newTestServer(t, openDB(t, t.TempDir()))
	anon := &client{t: t, s: s}
	anon.do("GET", "/v1/live-connection", nil, 401)
}

func TestLiveConnectionNamesTheForwardedRegion(t *testing.T) {
	lookup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/json/203.0.113.9" {
			t.Errorf("lookup path = %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "success", "countryCode": "US", "region": "IL", "regionName": "Illinois",
			"proxy": true, "mobile": true,
		})
	}))
	defer lookup.Close()
	prev := connectionLookupBase
	connectionLookupBase = lookup.URL + "/json/"
	defer func() { connectionLookupBase = prev }()

	s := newTestServer(t, openDB(t, t.TempDir()))
	admin := setupAdmin(t, s)

	req := httptest.NewRequest(http.MethodGet, "/v1/live-connection", nil)
	req.RemoteAddr = "10.0.0.4:1234"
	// A caller can prepend a value; the ingress appends the address it saw.
	req.Header.Set("X-Forwarded-For", "198.51.100.7, 203.0.113.9")
	req.AddCookie(admin.cookie)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var got connectionInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Region != "Illinois" || got.RegionCode != "IL" || got.Country != "US" || !got.VPN || !got.Mobile {
		t.Fatalf("connection = %+v", got)
	}
}

func TestRequestClientIPIgnoresForwardedHeaderFromPublicPeer(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "198.51.100.8:443"
	req.Header.Set("X-Forwarded-For", "203.0.113.9")
	if got := requestClientIP(req); got != "198.51.100.8" {
		t.Fatalf("client IP = %s", got)
	}
}

func TestLookupConnectionSkipsPrivateAddress(t *testing.T) {
	got := lookupConnection("127.0.0.1")
	if got.Region != "" || got.VPN {
		t.Fatalf("private lookup = %+v", got)
	}
}
