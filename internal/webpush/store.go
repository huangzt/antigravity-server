package webpush

import (
	"crypto/ecdh"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// SubscriptionKeys holds the browser PushSubscription keys.
type SubscriptionKeys struct {
	P256DH string `json:"p256dh"`
	Auth   string `json:"auth"`
}

// Subscription represents one browser/device subscribed to Web Push.
type Subscription struct {
	Endpoint  string           `json:"endpoint"`
	Keys      SubscriptionKeys `json:"keys"`
	Label     string           `json:"label,omitempty"`
	CreatedAt time.Time        `json:"createdAt"`
}

// Store persists browser Web Push subscriptions on disk.
type Store struct {
	path string
	mu   sync.RWMutex
	subs map[string]Subscription
}

// NewStore opens or initializes a subscription store at path.
func NewStore(path string) (*Store, error) {
	s := &Store{
		path: path,
		subs: make(map[string]Subscription),
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	var list []Subscription
	if err := json.Unmarshal(data, &list); err != nil {
		// Corrupted file should not break startup; start fresh.
		return s, nil
	}
	for _, sub := range list {
		if sub.Endpoint != "" && sub.Keys.P256DH != "" && sub.Keys.Auth != "" {
			s.subs[sub.Endpoint] = sub
		}
	}
	return s, nil
}

// ValidateSubscription verifies that a browser-supplied subscription is safe
// and well-formed (HTTPS public endpoint, valid P-256 p256dh and 16-byte auth).
func ValidateSubscription(sub Subscription) error {
	ep := strings.TrimSpace(sub.Endpoint)
	if ep == "" || len(ep) > 2048 {
		return errors.New("推送地址无效")
	}
	u, err := url.Parse(ep)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return errors.New("推送地址必须是有效的 HTTPS 链接")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return errors.New("不允许使用本机或内网推送地址")
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return errors.New("不允许使用私有网络推送地址")
		}
	}

	pubBytes, err := decodeB64(sub.Keys.P256DH)
	if err != nil || len(pubBytes) != 65 || pubBytes[0] != 0x04 {
		return errors.New("设备推送密钥格式不正确")
	}
	if _, err := ecdh.P256().NewPublicKey(pubBytes); err != nil {
		return errors.New("设备推送密钥无效")
	}
	authBytes, err := decodeB64(sub.Keys.Auth)
	if err != nil || len(authBytes) != 16 {
		return errors.New("设备推送认证码无效")
	}
	return nil
}

// Add inserts or updates a subscription and flushes to disk.
func (s *Store) Add(sub Subscription) error {
	if err := ValidateSubscription(sub); err != nil {
		return err
	}
	sub.Endpoint = strings.TrimSpace(sub.Endpoint)
	if sub.CreatedAt.IsZero() {
		sub.CreatedAt = time.Now().UTC()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.subs[sub.Endpoint] = sub
	return s.saveLocked()
}

// Remove deletes a subscription by endpoint.
func (s *Store) Remove(endpoint string) error {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.subs[endpoint]; !ok {
		return nil
	}
	delete(s.subs, endpoint)
	return s.saveLocked()
}

// List returns a snapshot of all subscriptions.
func (s *Store) List() []Subscription {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Subscription, 0, len(s.subs))
	for _, sub := range s.subs {
		out = append(out, sub)
	}
	return out
}

// Get returns a single subscription by endpoint.
func (s *Store) Get(endpoint string) (Subscription, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sub, ok := s.subs[strings.TrimSpace(endpoint)]
	return sub, ok
}

// Count returns the number of subscribed devices.
func (s *Store) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.subs)
}

func (s *Store) saveLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	list := make([]Subscription, 0, len(s.subs))
	for _, sub := range s.subs {
		list = append(list, sub)
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write subscriptions: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("save subscriptions: %w", err)
	}
	return nil
}

func labelFromUserAgent(ua string) string {
	low := strings.ToLower(ua)
	switch {
	case strings.Contains(low, "iphone"):
		return "iPhone"
	case strings.Contains(low, "ipad"):
		return "iPad"
	case strings.Contains(low, "android"):
		return "Android"
	case strings.Contains(low, "macintosh"), strings.Contains(low, "mac os x"):
		return "Mac"
	case strings.Contains(low, "windows"):
		return "Windows"
	default:
		return "浏览器设备"
	}
}
