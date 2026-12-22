package api

import (
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// connectionLookupBase is the IP geolocation service used only to explain a
// Nuance region refusal. Tests replace it with a local server.
var connectionLookupBase = "http://ip-api.com/json/"

var connectionHTTP = &http.Client{Timeout: 2 * time.Second}

type connectionInfo struct {
	Region     string `json:"region"`
	RegionCode string `json:"region_code"`
	Country    string `json:"country_code"`
	VPN        bool   `json:"vpn"`
	Mobile     bool   `json:"mobile"`
}

// handleLiveConnection tells a signed-in learner where this connection appears
// to be, so a live-video region refusal can name that region. The address
// itself is not returned.
func (s *Server) handleLiveConnection(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireUser(w, r); !ok {
		return
	}
	writeJSON(w, http.StatusOK, lookupConnection(requestClientIP(r)))
}

func lookupConnection(ip string) connectionInfo {
	parsed := net.ParseIP(ip)
	if parsed == nil || parsed.IsPrivate() || parsed.IsLoopback() || parsed.IsUnspecified() {
		return connectionInfo{}
	}
	endpoint := connectionLookupBase + url.PathEscape(ip) + "?fields=status,countryCode,region,regionName,proxy,mobile"
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return connectionInfo{}
	}
	resp, err := connectionHTTP.Do(req)
	if err != nil {
		return connectionInfo{}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return connectionInfo{}
	}
	var body struct {
		Status     string `json:"status"`
		Country    string `json:"countryCode"`
		Region     string `json:"region"`
		RegionName string `json:"regionName"`
		Proxy      bool   `json:"proxy"`
		Mobile     bool   `json:"mobile"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || body.Status != "success" {
		return connectionInfo{}
	}
	return connectionInfo{
		Region:     strings.TrimSpace(body.RegionName),
		RegionCode: strings.TrimSpace(body.Region),
		Country:    strings.TrimSpace(body.Country),
		VPN:        body.Proxy,
		Mobile:     body.Mobile,
	}
}

// requestClientIP returns the browser's address. Container Apps reaches the
// process through a private ingress hop. It appends the address it saw to
// X-Forwarded-For, so the rightmost address is the one the ingress provided.
// A public peer address is used as-is so a caller cannot choose the looked-up
// region by sending that header.
func requestClientIP(r *http.Request) string {
	peer := clientIP(r)
	parsed := net.ParseIP(peer)
	if parsed != nil && (parsed.IsPrivate() || parsed.IsLoopback()) {
		if forwarded := lastForwardedIP(r.Header.Get("X-Forwarded-For")); forwarded != "" {
			return forwarded
		}
	}
	return peer
}

func lastForwardedIP(header string) string {
	parts := strings.Split(header, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		candidate := strings.TrimSpace(parts[i])
		if host, _, err := net.SplitHostPort(candidate); err == nil {
			candidate = host
		}
		if ip := net.ParseIP(candidate); ip != nil {
			return ip.String()
		}
	}
	return ""
}
