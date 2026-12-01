package landns

import (
	"context"
	"log"
	"path/filepath"
	"time"
)

const (
	ipPollInterval   = 30 * time.Second
	certPollInterval = 12 * time.Hour
)

// Manager runs inside agy-server to:
//  1. Keep <rr>.<domain> pointed at this host's current LAN IP (only calling
//     Aliyun DNS API when the local IP actually changes), and
//  2. Renew the local TLS certificate via pure-Go Let's Encrypt DNS-01 ONLY
//     when <= RenewBeforeDays remain before expiry.
type Manager struct {
	cfg          *Config
	ali          *AliDNSClient
	certPath     string
	keyPath      string
	acctKeyPath  string
	lastSyncedIP string
	detectIPFn   func() string
	renewFn      func(ctx context.Context) error
}

// NewManager initializes a local LAN DDNS + expiry-gated cert renewal manager.
func NewManager(cfg *Config, certPath, keyPath string) *Manager {
	ali := NewAliDNSClient(cfg.AccessKeyID, cfg.AccessKeySecret, cfg.Endpoint)
	acctKeyPath := filepath.Join(filepath.Dir(certPath), "acme-account.key")
	m := &Manager{
		cfg:         cfg,
		ali:         ali,
		certPath:    certPath,
		keyPath:     keyPath,
		acctKeyPath: acctKeyPath,
		detectIPFn:  DetectPrimaryLANIP,
	}
	m.renewFn = func(ctx context.Context) error {
		return RenewWildcardCert(ctx, cfg, ali, certPath, keyPath, acctKeyPath, nil, 20*time.Second)
	}
	return m
}

// Run blocks until ctx is canceled, checking local LAN IP every 30s and
// checking local certificate expiry every 12h.
func (m *Manager) Run(ctx context.Context) {
	if m == nil || m.cfg == nil {
		return
	}
	m.checkLANIP(ctx)
	m.checkCertExpiry(ctx)

	ipTicker := time.NewTicker(ipPollInterval)
	certTicker := time.NewTicker(certPollInterval)
	defer ipTicker.Stop()
	defer certTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ipTicker.C:
			m.checkLANIP(ctx)
		case <-certTicker.C:
			m.checkCertExpiry(ctx)
		}
	}
}

func (m *Manager) checkLANIP(ctx context.Context) {
	if m.cfg.RR == "" {
		return
	}
	ip := m.detectIPFn()
	if ip == "" || ip == m.lastSyncedIP {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	changed, err := m.ali.UpsertARecord(cctx, m.cfg.Domain, m.cfg.RR, ip, m.cfg.TTL)
	if err != nil {
		log.Printf("[landns] update %s.%s -> %s failed: %v", m.cfg.RR, m.cfg.Domain, ip, err)
		return
	}
	m.lastSyncedIP = ip
	if changed {
		log.Printf("[landns] updated DNS %s.%s -> %s", m.cfg.RR, m.cfg.Domain, ip)
	}
}

func (m *Manager) checkCertExpiry(ctx context.Context) {
	if m.certPath == "" || m.keyPath == "" {
		return
	}
	rem, err := CertRemaining(m.certPath)
	threshold := time.Duration(m.cfg.RenewBeforeDays) * 24 * time.Hour
	if err == nil && rem > threshold {
		return
	}
	if err != nil {
		log.Printf("[landns] local TLS cert missing/unreadable (%v), issuing via ACME DNS-01…", err)
	} else {
		log.Printf("[landns] local TLS cert expires in %.1f days (<= %d days), renewing via ACME DNS-01…", rem.Hours()/24.0, m.cfg.RenewBeforeDays)
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	if err := m.renewFn(cctx); err != nil {
		log.Printf("[landns] TLS cert renewal failed: %v", err)
		return
	}
	log.Printf("[landns] TLS cert renewed successfully and hot-reloaded")
}
