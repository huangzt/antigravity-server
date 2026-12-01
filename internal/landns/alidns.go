package landns

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	defaultAliDNSEndpoint = "https://alidns.aliyuncs.com/"
	defaultTTL            = 600
	defaultRenewBefore    = 15 // days
)

// Config configures local LAN IP auto-DDNS and expiry-gated Let's Encrypt
// DNS-01 certificate renewal via Aliyun DNS, loaded from ~/.agy-remote/alidns.json.
type Config struct {
	AccessKeyID     string   `json:"accessKeyId"`
	AccessKeySecret string   `json:"accessKeySecret"`
	Domain          string   `json:"domain"`
	RR              string   `json:"rr"`
	TTL             int      `json:"ttl,omitempty"`
	RenewBeforeDays int      `json:"renewBeforeDays,omitempty"`
	CertDomains     []string `json:"certDomains,omitempty"`
	ACMEDirectory   string   `json:"acmeDirectory,omitempty"`
	Endpoint        string   `json:"endpoint,omitempty"` // optional override for tests
}

// LoadConfig reads ~/.agy-remote/alidns.json. Returns (nil, nil) if absent.
func LoadConfig(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var cfg Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", filepath.Base(path), err)
	}
	cfg.AccessKeyID = strings.TrimSpace(cfg.AccessKeyID)
	cfg.AccessKeySecret = strings.TrimSpace(cfg.AccessKeySecret)
	cfg.Domain = strings.TrimSpace(strings.TrimSuffix(cfg.Domain, "."))
	cfg.RR = strings.TrimSpace(cfg.RR)
	if cfg.AccessKeyID == "" || cfg.AccessKeySecret == "" || cfg.Domain == "" {
		return nil, errors.New("alidns.json missing accessKeyId, accessKeySecret, or domain")
	}
	if cfg.TTL <= 0 {
		cfg.TTL = defaultTTL
	}
	if cfg.RenewBeforeDays <= 0 {
		cfg.RenewBeforeDays = defaultRenewBefore
	}
	if len(cfg.CertDomains) == 0 {
		cfg.CertDomains = []string{cfg.Domain, "*." + cfg.Domain}
	}
	return &cfg, nil
}

// AliDNSRecord represents a single Aliyun DNS record.
type AliDNSRecord struct {
	RecordID string `json:"RecordId"`
	RR       string `json:"RR"`
	Type     string `json:"Type"`
	Value    string `json:"Value"`
	TTL      int    `json:"TTL"`
}

// AliDNSClient talks directly to Aliyun DNS OpenAPI using pure-Go HMAC-SHA1 signing.
type AliDNSClient struct {
	accessKeyID     string
	accessKeySecret string
	endpoint        string
	httpClient      *http.Client
}

// NewAliDNSClient creates a new Aliyun DNS OpenAPI client.
func NewAliDNSClient(accessKeyID, accessKeySecret, endpoint string) *AliDNSClient {
	if strings.TrimSpace(endpoint) == "" {
		endpoint = defaultAliDNSEndpoint
	}
	return &AliDNSClient{
		accessKeyID:     accessKeyID,
		accessKeySecret: accessKeySecret,
		endpoint:        endpoint,
		httpClient:      &http.Client{Timeout: 15 * time.Second},
	}
}

func aliyunPercentEncode(s string) string {
	var b strings.Builder
	b.Grow(len(s) * 2)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func randomNonce() string {
	var buf [12]byte
	_, _ = rand.Read(buf[:])
	return hex.EncodeToString(buf[:])
}

func (c *AliDNSClient) call(ctx context.Context, extra map[string]string, out any) error {
	params := map[string]string{
		"Format":           "JSON",
		"Version":          "2015-01-09",
		"AccessKeyId":      c.accessKeyID,
		"SignatureMethod":  "HMAC-SHA1",
		"Timestamp":        time.Now().UTC().Format("2006-01-02T15:04:05Z"),
		"SignatureVersion": "1.0",
		"SignatureNonce":   randomNonce(),
	}
	for k, v := range extra {
		params[k] = v
	}

	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var parts []string
	for _, k := range keys {
		parts = append(parts, aliyunPercentEncode(k)+"="+aliyunPercentEncode(params[k]))
	}
	canonical := strings.Join(parts, "&")
	stringToSign := "GET&%2F&" + aliyunPercentEncode(canonical)

	mac := hmac.New(sha1.New, []byte(c.accessKeySecret+"&"))
	mac.Write([]byte(stringToSign))
	sig := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	sep := "?"
	if strings.Contains(c.endpoint, "?") {
		sep = "&"
	}
	reqURL := c.endpoint + sep + canonical + "&Signature=" + aliyunPercentEncode(sig)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiErr struct {
			Code    string `json:"Code"`
			Message string `json:"Message"`
		}
		_ = json.Unmarshal(body, &apiErr)
		if apiErr.Code != "" {
			return fmt.Errorf("alidns %s: %s", apiErr.Code, apiErr.Message)
		}
		return fmt.Errorf("alidns HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			return fmt.Errorf("decode alidns response: %w", err)
		}
	}
	return nil
}

// DescribeRecords returns matching DNS records for domain/rr/recordType.
func (c *AliDNSClient) DescribeRecords(ctx context.Context, domain, rr, recordType string) ([]AliDNSRecord, error) {
	var resp struct {
		DomainRecords struct {
			Record []AliDNSRecord `json:"Record"`
		} `json:"DomainRecords"`
	}
	extra := map[string]string{
		"Action":     "DescribeDomainRecords",
		"DomainName": domain,
		"RRKeyWord":  rr,
		"PageSize":   "50",
	}
	if recordType != "" {
		extra["Type"] = recordType
	}
	if err := c.call(ctx, extra, &resp); err != nil {
		return nil, err
	}
	out := make([]AliDNSRecord, 0, len(resp.DomainRecords.Record))
	for _, r := range resp.DomainRecords.Record {
		if strings.EqualFold(r.RR, rr) && (recordType == "" || strings.EqualFold(r.Type, recordType)) {
			out = append(out, r)
		}
	}
	return out, nil
}

// UpsertARecord ensures rr.domain points to ip with the requested TTL.
func (c *AliDNSClient) UpsertARecord(ctx context.Context, domain, rr, ip string, ttl int) (changed bool, err error) {
	if ttl <= 0 {
		ttl = defaultTTL
	}
	recs, err := c.DescribeRecords(ctx, domain, rr, "A")
	if err != nil {
		return false, err
	}
	if len(recs) > 0 {
		cur := recs[0]
		if cur.Value == ip {
			return false, nil
		}
		err = c.call(ctx, map[string]string{
			"Action":   "UpdateDomainRecord",
			"RecordId": cur.RecordID,
			"RR":       rr,
			"Type":     "A",
			"Value":    ip,
			"TTL":      strconv.Itoa(ttl),
		}, nil)
		return err == nil, err
	}
	err = c.call(ctx, map[string]string{
		"Action":     "AddDomainRecord",
		"DomainName": domain,
		"RR":         rr,
		"Type":       "A",
		"Value":      ip,
		"TTL":        strconv.Itoa(ttl),
	}, nil)
	return err == nil, err
}

// AddTXTRecord creates a DNS TXT record (for ACME DNS-01) and returns its RecordId.
func (c *AliDNSClient) AddTXTRecord(ctx context.Context, domain, rr, value string) (string, error) {
	var resp struct {
		RecordID string `json:"RecordId"`
	}
	err := c.call(ctx, map[string]string{
		"Action":     "AddDomainRecord",
		"DomainName": domain,
		"RR":         rr,
		"Type":       "TXT",
		"Value":      value,
		"TTL":        "600",
	}, &resp)
	if err != nil {
		return "", err
	}
	return resp.RecordID, nil
}

// DeleteRecord removes a DNS record by RecordId.
func (c *AliDNSClient) DeleteRecord(ctx context.Context, recordID string) error {
	if strings.TrimSpace(recordID) == "" {
		return nil
	}
	return c.call(ctx, map[string]string{
		"Action":   "DeleteDomainRecord",
		"RecordId": recordID,
	}, nil)
}

// DetectPrimaryLANIP finds the host's primary non-loopback, non-VPN RFC1918
// IPv4 address (preferring en0 / en1 Wi-Fi & Ethernet interfaces).
func DetectPrimaryLANIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	type cand struct {
		ip   string
		rank int
		name string
	}
	var cands []cand
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		name := strings.ToLower(iface.Name)
		if strings.HasPrefix(name, "lo") || strings.HasPrefix(name, "utun") ||
			strings.HasPrefix(name, "tun") || strings.HasPrefix(name, "wg") ||
			strings.HasPrefix(name, "tailscale") || strings.HasPrefix(name, "awdl") ||
			strings.HasPrefix(name, "llw") || strings.HasPrefix(name, "anpi") ||
			strings.HasPrefix(name, "bridge") || strings.HasPrefix(name, "docker") ||
			strings.HasPrefix(name, "veth") || strings.HasPrefix(name, "virbr") ||
			strings.HasPrefix(name, "vmnet") {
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
			ip4 := ipNet.IP.To4()
			if ip4 == nil || !isRFC1918(ip4) {
				continue
			}
			rank := 2
			if name == "en0" {
				rank = 0
			} else if strings.HasPrefix(name, "en") || strings.HasPrefix(name, "eth") || strings.HasPrefix(name, "wlan") {
				rank = 1
			}
			cands = append(cands, cand{ip: ip4.String(), rank: rank, name: name})
		}
	}
	if len(cands) == 0 {
		return ""
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].rank != cands[j].rank {
			return cands[i].rank < cands[j].rank
		}
		return cands[i].name < cands[j].name
	})
	return cands[0].ip
}

func isRFC1918(ip net.IP) bool {
	return ip[0] == 10 ||
		(ip[0] == 172 && ip[1] >= 16 && ip[1] <= 31) ||
		(ip[0] == 192 && ip[1] == 168)
}
