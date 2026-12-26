//go:build darwin

package hwdetail

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/proxy"
)

type netGeoSnap struct {
	localIPv4     string
	publicIP      string
	publicGeo     string
	publicISP     string
	publicCountry string
	proxySummary  string
	proxyAddr     string
}

type netGeoCache struct {
	mu           sync.Mutex
	snap         netGeoSnap
	lastLocalAt  time.Time
	lastGeoAt    time.Time
	lastGeoKey   string
	fetching     bool
}

func newNetGeoCache() *netGeoCache {
	return &netGeoCache{}
}

// SnapshotLocal refreshes strictly local IPv4 & macOS proxy state with ZERO outbound network requests.
// If the user previously clicked "Query Public IP" in this session, any cached result is returned passively.
func (c *netGeoCache) SnapshotLocal() netGeoSnap {
	c.mu.Lock()
	needLocal := c.lastLocalAt.IsZero() || time.Since(c.lastLocalAt) >= 8*time.Second
	snap := c.snap
	c.mu.Unlock()

	if !needLocal {
		return snap
	}

	localIP := detectPrimaryIPv4()
	pKind, pAddr := detectMacOSProxy()
	pSummary := ""
	if pKind != "" && pAddr != "" {
		pSummary = pKind + " · " + pAddr
	}
	key := localIP + "|" + pSummary

	c.mu.Lock()
	c.snap.localIPv4 = localIP
	c.snap.proxySummary = pSummary
	c.snap.proxyAddr = pAddr
	c.lastLocalAt = time.Now()
	// If local network or proxy changed, invalidate any previously queried public IP instead of auto-refetching.
	if c.lastGeoKey != "" && key != c.lastGeoKey {
		c.snap.publicIP = ""
		c.snap.publicGeo = ""
		c.snap.publicISP = ""
		c.snap.publicCountry = ""
		c.lastGeoAt = time.Time{}
		c.lastGeoKey = ""
	}
	snap = c.snap
	c.mu.Unlock()
	return snap
}

// LookupPublicIPNow performs a single explicit user-triggered HTTPS-only lookup against https://ipwho.is/.
// Plaintext HTTP endpoints are never used.
func (c *netGeoCache) LookupPublicIPNow(parent context.Context) netGeoSnap {
	snap := c.SnapshotLocal()
	pKind, pAddr := splitProxySummary(snap.proxySummary)
	key := snap.localIPv4 + "|" + snap.proxySummary

	c.mu.Lock()
	if c.fetching {
		s := c.snap
		c.mu.Unlock()
		return s
	}
	c.fetching = true
	c.mu.Unlock()

	defer func() {
		c.mu.Lock()
		c.fetching = false
		c.lastGeoAt = time.Now()
		c.lastGeoKey = key
		c.mu.Unlock()
	}()

	if parent == nil {
		parent = context.Background()
	}
	client := buildProxyAwareClient(pKind, pAddr)
	ctx, cancel := context.WithTimeout(parent, 4000*time.Millisecond)
	defer cancel()

	ip, city, countryCode, countryName, isp := queryIPWhoisHTTPS(ctx, client)
	if ip == "" {
		c.mu.Lock()
		s := c.snap
		c.mu.Unlock()
		return s
	}

	flag := countryCodeToFlag(countryCode)
	geo := strings.TrimSpace(strings.Join(nonEmpty(flag, city), " "))
	if geo == "" {
		geo = strings.TrimSpace(strings.Join(nonEmpty(flag, countryName), " "))
	}
	cnCountry := countryCodeToZH(countryCode, countryName)
	countryDisp := strings.TrimSpace(strings.Join(nonEmpty(flag, cnCountry), " "))

	c.mu.Lock()
	c.snap.publicIP = ip
	c.snap.publicGeo = geo
	c.snap.publicISP = isp
	c.snap.publicCountry = countryDisp
	out := c.snap
	c.mu.Unlock()
	return out
}

func splitProxySummary(s string) (string, string) {
	parts := strings.SplitN(s, " · ", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return "", ""
}

func buildProxyAwareClient(proxyKind, proxyAddr string) *http.Client {
	tr := &http.Transport{
		DialContext: (&net.Dialer{Timeout: 2500 * time.Millisecond}).DialContext,
	}
	if proxyAddr != "" {
		switch proxyKind {
		case "SOCKS":
			if dialer, err := proxy.SOCKS5("tcp", proxyAddr, nil, &net.Dialer{Timeout: 2500 * time.Millisecond}); err == nil {
				tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
					return dialer.Dial(network, addr)
				}
			}
		case "HTTP", "HTTPS":
			if u, err := url.Parse("http://" + proxyAddr); err == nil {
				tr.Proxy = http.ProxyURL(u)
			}
		}
	}
	return &http.Client{Transport: tr, Timeout: 3500 * time.Millisecond}
}

func queryIPWhoisHTTPS(ctx context.Context, client *http.Client) (ip, city, cc, country, isp string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://ipwho.is/", nil)
	if err != nil {
		return
	}
	req.Header.Set("User-Agent", "Aera/0.1")
	resp, err := client.Do(req)
	if err != nil {
		return
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 {
		return
	}
	var payload struct {
		Success     bool   `json:"success"`
		IP          string `json:"ip"`
		Country     string `json:"country"`
		CountryCode string `json:"country_code"`
		City        string `json:"city"`
		Connection  struct {
			ISP string `json:"isp"`
			Org string `json:"org"`
		} `json:"connection"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil || !payload.Success {
		return
	}
	ispStr := payload.Connection.Org
	if ispStr == "" {
		ispStr = payload.Connection.ISP
	}
	return payload.IP, payload.City, payload.CountryCode, payload.Country, ispStr
}

func detectPrimaryIPv4() string {
	// Prefer en0 first, then any non-loopback active IPv4
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	var fallback string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if strings.HasPrefix(iface.Name, "utun") || strings.HasPrefix(iface.Name, "awdl") || strings.HasPrefix(iface.Name, "llw") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP == nil {
				continue
			}
			v4 := ipNet.IP.To4()
			if v4 == nil || v4.IsLoopback() || v4.IsLinkLocalUnicast() {
				continue
			}
			if iface.Name == "en0" {
				return v4.String()
			}
			if fallback == "" {
				fallback = v4.String()
			}
		}
	}
	return fallback
}

func detectMacOSProxy() (string, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/sbin/scutil", "--proxy").Output()
	if err != nil {
		return "", ""
	}
	kv := make(map[string]string)
	for _, line := range strings.Split(string(out), "\n") {
		idx := strings.Index(line, ":")
		if idx < 0 {
			continue
		}
		k := strings.TrimSpace(line[:idx])
		v := strings.TrimSpace(line[idx+1:])
		kv[k] = v
	}
	if kv["SOCKSEnable"] == "1" && kv["SOCKSProxy"] != "" {
		addr := kv["SOCKSProxy"]
		if kv["SOCKSPort"] != "" {
			addr = fmt.Sprintf("%s:%s", addr, kv["SOCKSPort"])
		}
		return "SOCKS", addr
	}
	if kv["HTTPSEnable"] == "1" && kv["HTTPSProxy"] != "" {
		addr := kv["HTTPSProxy"]
		if kv["HTTPSPort"] != "" {
			addr = fmt.Sprintf("%s:%s", addr, kv["HTTPSPort"])
		}
		return "HTTPS", addr
	}
	if kv["HTTPEnable"] == "1" && kv["HTTPProxy"] != "" {
		addr := kv["HTTPProxy"]
		if kv["HTTPPort"] != "" {
			addr = fmt.Sprintf("%s:%s", addr, kv["HTTPPort"])
		}
		return "HTTP", addr
	}
	return "", ""
}

func countryCodeToFlag(cc string) string {
	cc = strings.ToUpper(strings.TrimSpace(cc))
	if len(cc) != 2 {
		return ""
	}
	r1 := rune(0x1F1E6) + rune(cc[0]-'A')
	r2 := rune(0x1F1E6) + rune(cc[1]-'A')
	return string([]rune{r1, r2})
}

func countryCodeToZH(cc, fallback string) string {
	m := map[string]string{
		"CN": "中国", "HK": "香港", "TW": "台湾", "MO": "澳门",
		"JP": "日本", "SG": "新加坡", "KR": "韩国", "US": "美国",
		"GB": "英国", "DE": "德国", "FR": "法国", "NL": "荷兰",
		"AU": "澳大利亚", "CA": "加拿大", "IN": "印度", "MY": "马来西亚",
	}
	if zh, ok := m[strings.ToUpper(strings.TrimSpace(cc))]; ok {
		return zh
	}
	return fallback
}

func nonEmpty(items ...string) []string {
	var out []string
	for _, s := range items {
		if strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}
