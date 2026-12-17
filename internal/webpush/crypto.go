// Package webpush implements RFC 8030 / RFC 8291 (aes128gcm) / RFC 8292 (VAPID)
// browser push notifications using only the Go standard library, enabling
// native lock-screen notifications on iOS 16.4+ Home Screen PWAs, Android, and
// desktop browsers.
package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// Apple's web.push.apple.com rejects .local/.localhost domains in VAPID "sub"
	// with HTTP 403 BadJwtToken; use a valid public HTTPS URI as the fallback.
	defaultVAPIDSubject = "https://github.com/AFSlayer/antigravity-server"
	maxPayloadBytes     = 3072
	recordSize          = 4096
)

// VAPIDKeys holds the P-256 keypair used to authenticate Web Push requests.
type VAPIDKeys struct {
	PublicKey  string `json:"publicKey"`  // 65-byte uncompressed P-256 point, base64url no padding
	PrivateKey string `json:"privateKey"` // 32-byte scalar, base64url no padding
}

// LoadOrCreateVAPID loads the VAPID keypair from path, generating and saving a
// new P-256 keypair (0600) if none exists.
func LoadOrCreateVAPID(path string) (*VAPIDKeys, error) {
	if data, err := os.ReadFile(path); err == nil {
		var k VAPIDKeys
		if err := json.Unmarshal(data, &k); err == nil && k.PublicKey != "" && k.PrivateKey != "" {
			if _, err := k.ecdsaPrivateKey(); err == nil {
				return &k, nil
			}
		}
	}

	k, err := GenerateVAPIDKeys()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	encoded, err := json.MarshalIndent(k, "", "  ")
	if err != nil {
		return nil, err
	}
	encoded = append(encoded, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, encoded, 0o600); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	return k, nil
}

// GenerateVAPIDKeys creates a fresh P-256 VAPID keypair.
func GenerateVAPIDKeys() (*VAPIDKeys, error) {
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate vapid key: %w", err)
	}
	return &VAPIDKeys{
		PublicKey:  base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()),
		PrivateKey: base64.RawURLEncoding.EncodeToString(priv.Bytes()),
	}, nil
}

func (k *VAPIDKeys) ecdsaPrivateKey() (*ecdsa.PrivateKey, error) {
	privBytes, err := decodeB64(k.PrivateKey)
	if err != nil || len(privBytes) != 32 {
		return nil, errors.New("invalid vapid private key")
	}
	pubBytes, err := decodeB64(k.PublicKey)
	if err != nil || len(pubBytes) != 65 || pubBytes[0] != 0x04 {
		return nil, errors.New("invalid vapid public key")
	}
	return &ecdsa.PrivateKey{
		PublicKey: ecdsa.PublicKey{
			Curve: elliptic.P256(),
			X:     new(big.Int).SetBytes(pubBytes[1:33]),
			Y:     new(big.Int).SetBytes(pubBytes[33:65]),
		},
		D: new(big.Int).SetBytes(privBytes),
	}, nil
}

// SignVAPID constructs the RFC 8292 Authorization header value ("vapid t=..., k=...")
// for the given push service endpoint URL.
func (k *VAPIDKeys) SignVAPID(endpoint, subject string, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "", fmt.Errorf("invalid push endpoint %q", endpoint)
	}
	priv, err := k.ecdsaPrivateKey()
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(subject) == "" {
		subject = defaultVAPIDSubject
	}

	headerJSON := `{"alg":"ES256","typ":"JWT"}`
	claims, err := json.Marshal(struct {
		Aud string `json:"aud"`
		Exp int64  `json:"exp"`
		Sub string `json:"sub"`
	}{
		Aud: u.Scheme + "://" + u.Host,
		Exp: now.Add(12 * time.Hour).Unix(),
		Sub: subject,
	})
	if err != nil {
		return "", err
	}

	signingInput := base64.RawURLEncoding.EncodeToString([]byte(headerJSON)) + "." +
		base64.RawURLEncoding.EncodeToString(claims)
	digest := sha256.Sum256([]byte(signingInput))

	r, s, err := ecdsa.Sign(rand.Reader, priv, digest[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])

	jwt := signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
	return fmt.Sprintf("vapid t=%s, k=%s", jwt, k.PublicKey), nil
}

func hkdfExtract(salt, ikm []byte) []byte {
	mac := hmac.New(sha256.New, salt)
	mac.Write(ikm)
	return mac.Sum(nil)
}

func hkdfExpandSingleBlock(prk, info []byte, length int) []byte {
	mac := hmac.New(sha256.New, prk)
	mac.Write(info)
	mac.Write([]byte{0x01})
	return mac.Sum(nil)[:length]
}

// encryptPayload encrypts plaintext per RFC 8291 (aes128gcm) using a freshly
// generated ephemeral P-256 keypair and 16-byte salt.
func encryptPayload(plaintext, uaPubBytes, authSecret []byte) ([]byte, error) {
	asPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, err
	}
	return encryptPayloadWith(plaintext, uaPubBytes, authSecret, asPriv, salt)
}

// encryptPayloadWith performs RFC 8291 aes128gcm encryption with caller-supplied
// ephemeral key and salt (used directly by RFC 8291 test vectors).
func encryptPayloadWith(plaintext, uaPubBytes, authSecret []byte, asPriv *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	if len(plaintext) > maxPayloadBytes {
		return nil, fmt.Errorf("push payload too large (%d bytes)", len(plaintext))
	}
	if len(uaPubBytes) != 65 || uaPubBytes[0] != 0x04 {
		return nil, errors.New("invalid subscriber p256dh key")
	}
	if len(authSecret) != 16 {
		return nil, errors.New("invalid subscriber auth secret")
	}
	if len(salt) != 16 {
		return nil, errors.New("invalid salt length")
	}

	uaPub, err := ecdh.P256().NewPublicKey(uaPubBytes)
	if err != nil {
		return nil, fmt.Errorf("parse subscriber p256dh: %w", err)
	}
	ecdhSecret, err := asPriv.ECDH(uaPub)
	if err != nil {
		return nil, fmt.Errorf("ecdh: %w", err)
	}
	asPubBytes := asPriv.PublicKey().Bytes()

	// RFC 8291 §3.3: IKM = HKDF(salt=auth_secret, IKM=ecdh_secret, info="WebPush: info\x00"||ua_pub||as_pub, L=32)
	prkKey := hkdfExtract(authSecret, ecdhSecret)
	keyInfo := make([]byte, 0, len("WebPush: info\x00")+len(uaPubBytes)+len(asPubBytes))
	keyInfo = append(keyInfo, "WebPush: info\x00"...)
	keyInfo = append(keyInfo, uaPubBytes...)
	keyInfo = append(keyInfo, asPubBytes...)
	ikm := hkdfExpandSingleBlock(prkKey, keyInfo, 32)

	// RFC 8291 §3.4: CEK & NONCE
	prk := hkdfExtract(salt, ikm)
	cek := hkdfExpandSingleBlock(prk, []byte("Content-Encoding: aes128gcm\x00"), 16)
	nonce := hkdfExpandSingleBlock(prk, []byte("Content-Encoding: nonce\x00"), 12)

	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	// RFC 8188 §2: single final record delimiter 0x02
	record := make([]byte, len(plaintext)+1)
	copy(record, plaintext)
	record[len(plaintext)] = 0x02
	ciphertext := gcm.Seal(nil, nonce, record, nil)

	// RFC 8188 §2.1 header: salt (16) || rs (4 BE) || idlen (1) || keyid (65) || ciphertext
	var out bytes.Buffer
	out.Grow(16 + 4 + 1 + len(asPubBytes) + len(ciphertext))
	out.Write(salt)
	var rsBuf [4]byte
	binary.BigEndian.PutUint32(rsBuf[:], recordSize)
	out.Write(rsBuf[:])
	out.WriteByte(byte(len(asPubBytes)))
	out.Write(asPubBytes)
	out.Write(ciphertext)
	return out.Bytes(), nil
}

func decodeB64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	if b, err := base64.URLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	if b, err := base64.RawStdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.StdEncoding.DecodeString(s)
}

// Notification is the JSON message delivered to the Service Worker and APNs.
type Notification struct {
	Title             string `json:"title"`
	Body              string `json:"body"`
	URL               string `json:"url,omitempty"`
	CascadeID         string `json:"cascadeId,omitempty"`
	Tag               string `json:"tag,omitempty"`
	InterruptionLevel string `json:"interruptionLevel,omitempty"` // "active" | "time-sensitive"
	// Status is the agent state this alert reports (WAITING_APPROVAL |
	// COMPLETED | FAILED). Forwarded to Android FCM data messages.
	Status string `json:"status,omitempty"`
}

// ErrSubscriptionGone indicates the push service permanently rejected the
// subscription (HTTP 404 or 410), so it should be deleted locally.
var ErrSubscriptionGone = errors.New("push subscription expired or unsubscribed")

// Send encrypts note and delivers it to sub via the push service endpoint.
func Send(ctx context.Context, client *http.Client, vapid *VAPIDKeys, sub Subscription, note Notification) error {
	return SendWithSubject(ctx, client, vapid, defaultVAPIDSubject, sub, note)
}

// SendWithSubject encrypts note and delivers it to sub using the given VAPID
// subject URI (mailto: or https:// with a public domain).
func SendWithSubject(ctx context.Context, client *http.Client, vapid *VAPIDKeys, subject string, sub Subscription, note Notification) error {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	uaPub, err := decodeB64(sub.Keys.P256DH)
	if err != nil {
		return fmt.Errorf("decode p256dh: %w", err)
	}
	authSecret, err := decodeB64(sub.Keys.Auth)
	if err != nil {
		return fmt.Errorf("decode auth: %w", err)
	}
	payload, err := json.Marshal(note)
	if err != nil {
		return err
	}
	body, err := encryptPayload(payload, uaPub, authSecret)
	if err != nil {
		return err
	}
	authHeader, err := vapid.SignVAPID(sub.Endpoint, subject, time.Now())
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", "86400")
	req.Header.Set("Urgency", "high")
	req.Header.Set("Authorization", authHeader)

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))

	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return ErrSubscriptionGone
	default:
		msg := strings.TrimSpace(string(respBody))
		if msg != "" {
			return fmt.Errorf("push service returned HTTP %d: %s", resp.StatusCode, msg)
		}
		return fmt.Errorf("push service returned HTTP %d", resp.StatusCode)
	}
}
