package landns

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const defaultACMEDirectory = "https://acme-v02.api.letsencrypt.org/directory"

// CertRemaining returns how much validity remains on the leaf certificate at certPath.
func CertRemaining(certPath string) (time.Duration, error) {
	raw, err := os.ReadFile(certPath)
	if err != nil {
		return 0, err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return 0, errors.New("invalid PEM certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return 0, err
	}
	return time.Until(cert.NotAfter), nil
}

type acmeDirectory struct {
	NewNonce   string `json:"newNonce"`
	NewAccount string `json:"newAccount"`
	NewOrder   string `json:"newOrder"`
}

type acmeClient struct {
	dirURL     string
	httpClient *http.Client
	dir        acmeDirectory
	acctKey    *ecdsa.PrivateKey
	kid        string
	nonce      string
	dnsWait    time.Duration
}

func loadOrCreateECKey(path string) (*ecdsa.PrivateKey, error) {
	if raw, err := os.ReadFile(path); err == nil {
		if blk, _ := pem.Decode(raw); blk != nil {
			if k, err := x509.ParseECPrivateKey(blk.Bytes); err == nil {
				return k, nil
			}
			if k, err := x509.ParsePKCS8PrivateKey(blk.Bytes); err == nil {
				if ec, ok := k.(*ecdsa.PrivateKey); ok {
					return ec, nil
				}
			}
		}
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})
	if err := atomicWriteFile(path, pemBytes, 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func jwkMap(pub *ecdsa.PublicKey) map[string]string {
	xBytes := make([]byte, 32)
	yBytes := make([]byte, 32)
	xb := pub.X.Bytes()
	yb := pub.Y.Bytes()
	copy(xBytes[32-len(xb):], xb)
	copy(yBytes[32-len(yb):], yb)
	return map[string]string{
		"crv": "P-256",
		"kty": "EC",
		"x":   base64.RawURLEncoding.EncodeToString(xBytes),
		"y":   base64.RawURLEncoding.EncodeToString(yBytes),
	}
}

func jwkThumbprint(pub *ecdsa.PublicKey) string {
	jwk := jwkMap(pub)
	// RFC 7638 canonical JSON key order: crv, kty, x, y
	canon := fmt.Sprintf(`{"crv":"%s","kty":"%s","x":"%s","y":"%s"}`, jwk["crv"], jwk["kty"], jwk["x"], jwk["y"])
	sum := sha256.Sum256([]byte(canon))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (c *acmeClient) fetchDirectory(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.dirURL, nil)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("acme directory HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(&c.dir)
}

func (c *acmeClient) getNonce(ctx context.Context) (string, error) {
	if c.nonce != "" {
		n := c.nonce
		c.nonce = ""
		return n, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, c.dir.NewNonce, nil)
	if err != nil {
		return "", err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	_ = resp.Body.Close()
	n := resp.Header.Get("Replay-Nonce")
	if n == "" {
		return "", errors.New("acme newNonce missing Replay-Nonce header")
	}
	return n, nil
}

func (c *acmeClient) postJWS(ctx context.Context, targetURL string, payload any, useJWK bool) (*http.Response, []byte, error) {
	for attempt := 0; attempt < 2; attempt++ {
		nonce, err := c.getNonce(ctx)
		if err != nil {
			return nil, nil, err
		}
		prot := map[string]any{
			"alg":   "ES256",
			"nonce": nonce,
			"url":   targetURL,
		}
		if useJWK {
			prot["jwk"] = jwkMap(&c.acctKey.PublicKey)
		} else {
			prot["kid"] = c.kid
		}
		protJSON, err := json.Marshal(prot)
		if err != nil {
			return nil, nil, err
		}
		protB64 := base64.RawURLEncoding.EncodeToString(protJSON)

		var payB64 string
		if payload != nil {
			payJSON, err := json.Marshal(payload)
			if err != nil {
				return nil, nil, err
			}
			payB64 = base64.RawURLEncoding.EncodeToString(payJSON)
		}

		signingInput := protB64 + "." + payB64
		digest := sha256.Sum256([]byte(signingInput))
		r, s, err := ecdsa.Sign(rand.Reader, c.acctKey, digest[:])
		if err != nil {
			return nil, nil, err
		}
		sig := make([]byte, 64)
		rb, sb := r.Bytes(), s.Bytes()
		copy(sig[32-len(rb):32], rb)
		copy(sig[64-len(sb):64], sb)

		bodyBytes, _ := json.Marshal(map[string]string{
			"protected": protB64,
			"payload":   payB64,
			"signature": base64.RawURLEncoding.EncodeToString(sig),
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(bodyBytes))
		if err != nil {
			return nil, nil, err
		}
		req.Header.Set("Content-Type", "application/jose+json")
		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, nil, err
		}
		if nextNonce := resp.Header.Get("Replay-Nonce"); nextNonce != "" {
			c.nonce = nextNonce
		}
		respBody, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		_ = resp.Body.Close()
		if err != nil {
			return nil, nil, err
		}
		if resp.StatusCode == http.StatusBadRequest && strings.Contains(string(respBody), "badNonce") && attempt == 0 {
			continue
		}
		return resp, respBody, nil
	}
	return nil, nil, errors.New("acme request failed after badNonce retry")
}

func acmeChallengeRR(identifier, baseDomain string) string {
	clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(identifier)), "*.")
	base := strings.ToLower(strings.TrimSpace(baseDomain))
	if clean == base {
		return "_acme-challenge"
	}
	if strings.HasSuffix(clean, "."+base) {
		sub := strings.TrimSuffix(clean, "."+base)
		return "_acme-challenge." + sub
	}
	return "_acme-challenge"
}

// RenewWildcardCert runs an RFC 8555 ACME v2 DNS-01 certificate issuance using
// Aliyun DNS and atomically writes the renewed fullchain PEM & private key.
func RenewWildcardCert(ctx context.Context, cfg *Config, ali *AliDNSClient, certPath, keyPath, acctKeyPath string, httpClient *http.Client, dnsWait time.Duration) error {
	if cfg == nil || ali == nil {
		return errors.New("missing ACME/AliDNS config")
	}
	dirURL := strings.TrimSpace(cfg.ACMEDirectory)
	if dirURL == "" {
		dirURL = defaultACMEDirectory
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	if dnsWait <= 0 {
		dnsWait = 20 * time.Second
	}

	acctKey, err := loadOrCreateECKey(acctKeyPath)
	if err != nil {
		return fmt.Errorf("load ACME account key: %w", err)
	}
	ac := &acmeClient{
		dirURL:     dirURL,
		httpClient: httpClient,
		acctKey:    acctKey,
		dnsWait:    dnsWait,
	}
	if err := ac.fetchDirectory(ctx); err != nil {
		return err
	}

	// 1. Register / locate ACME account
	acctResp, acctBody, err := ac.postJWS(ctx, ac.dir.NewAccount, map[string]any{
		"termsOfServiceAgreed": true,
	}, true)
	if err != nil {
		return err
	}
	if acctResp.StatusCode != http.StatusOK && acctResp.StatusCode != http.StatusCreated {
		return fmt.Errorf("acme newAccount HTTP %d: %s", acctResp.StatusCode, strings.TrimSpace(string(acctBody)))
	}
	ac.kid = acctResp.Header.Get("Location")
	if ac.kid == "" {
		return errors.New("acme newAccount missing Location header")
	}

	// 2. Create order for configured domains (e.g. ydlims.net + *.ydlims.net)
	idents := make([]map[string]string, 0, len(cfg.CertDomains))
	for _, d := range cfg.CertDomains {
		d = strings.TrimSpace(d)
		if d != "" {
			idents = append(idents, map[string]string{"type": "dns", "value": d})
		}
	}
	if len(idents) == 0 {
		return errors.New("no cert domains configured")
	}
	orderResp, orderBody, err := ac.postJWS(ctx, ac.dir.NewOrder, map[string]any{
		"identifiers": idents,
	}, false)
	if err != nil {
		return err
	}
	if orderResp.StatusCode != http.StatusCreated && orderResp.StatusCode != http.StatusOK {
		return fmt.Errorf("acme newOrder HTTP %d: %s", orderResp.StatusCode, strings.TrimSpace(string(orderBody)))
	}
	orderURL := orderResp.Header.Get("Location")
	var order struct {
		Status         string   `json:"status"`
		Authorizations []string `json:"authorizations"`
		Finalize       string   `json:"finalize"`
		Certificate    string   `json:"certificate"`
	}
	if err := json.Unmarshal(orderBody, &order); err != nil {
		return err
	}

	// 3. Complete DNS-01 challenges (always clean up TXT records)
	thumb := jwkThumbprint(&acctKey.PublicKey)
	var createdRecords []string
	defer func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		for _, recID := range createdRecords {
			_ = ali.DeleteRecord(cleanCtx, recID)
		}
	}()

	type pendingChallenge struct {
		authzURL string
		chalURL  string
	}
	var pending []pendingChallenge

	for _, authzURL := range order.Authorizations {
		aResp, aBody, err := ac.postJWS(ctx, authzURL, nil, false)
		if err != nil {
			return err
		}
		if aResp.StatusCode != http.StatusOK {
			return fmt.Errorf("acme authz HTTP %d: %s", aResp.StatusCode, strings.TrimSpace(string(aBody)))
		}
		var authz struct {
			Status     string `json:"status"`
			Identifier struct {
				Value string `json:"value"`
			} `json:"identifier"`
			Challenges []struct {
				Type   string `json:"type"`
				URL    string `json:"url"`
				Token  string `json:"token"`
				Status string `json:"status"`
			} `json:"challenges"`
		}
		if err := json.Unmarshal(aBody, &authz); err != nil {
			return err
		}
		if authz.Status == "valid" {
			continue
		}
		var dnsChal *struct {
			Type   string `json:"type"`
			URL    string `json:"url"`
			Token  string `json:"token"`
			Status string `json:"status"`
		}
		for i := range authz.Challenges {
			if authz.Challenges[i].Type == "dns-01" {
				dnsChal = &authz.Challenges[i]
				break
			}
		}
		if dnsChal == nil {
			return fmt.Errorf("acme authz for %s has no dns-01 challenge", authz.Identifier.Value)
		}
		keyAuth := dnsChal.Token + "." + thumb
		txtDigest := sha256.Sum256([]byte(keyAuth))
		txtValue := base64.RawURLEncoding.EncodeToString(txtDigest[:])
		rr := acmeChallengeRR(authz.Identifier.Value, cfg.Domain)

		recID, err := ali.AddTXTRecord(ctx, cfg.Domain, rr, txtValue)
		if err != nil {
			return fmt.Errorf("add DNS-01 TXT record %s.%s: %w", rr, cfg.Domain, err)
		}
		createdRecords = append(createdRecords, recID)
		pending = append(pending, pendingChallenge{authzURL: authzURL, chalURL: dnsChal.URL})
	}

	if len(pending) > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(ac.dnsWait):
		}
		for _, p := range pending {
			cResp, cBody, err := ac.postJWS(ctx, p.chalURL, map[string]any{}, false)
			if err != nil {
				return err
			}
			if cResp.StatusCode < 200 || cResp.StatusCode >= 300 {
				return fmt.Errorf("acme trigger challenge HTTP %d: %s", cResp.StatusCode, strings.TrimSpace(string(cBody)))
			}
		}
		for _, p := range pending {
			if err := ac.pollStatus(ctx, p.authzURL, "valid"); err != nil {
				return fmt.Errorf("acme authz poll: %w", err)
			}
		}
	}

	// 4. Generate fresh leaf key + CSR and finalize order
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	csrDER, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject:  pkix.Name{CommonName: cfg.CertDomains[0]},
		DNSNames: cfg.CertDomains,
	}, leafKey)
	if err != nil {
		return err
	}

	fResp, fBody, err := ac.postJWS(ctx, order.Finalize, map[string]string{
		"csr": base64.RawURLEncoding.EncodeToString(csrDER),
	}, false)
	if err != nil {
		return err
	}
	if fResp.StatusCode < 200 || fResp.StatusCode >= 300 {
		return fmt.Errorf("acme finalize HTTP %d: %s", fResp.StatusCode, strings.TrimSpace(string(fBody)))
	}
	_ = json.Unmarshal(fBody, &order)

	if order.Status != "valid" || order.Certificate == "" {
		if orderURL == "" {
			return errors.New("acme order missing Location URL for polling")
		}
		for i := 0; i < 30; i++ {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(2 * time.Second):
			}
			pResp, pBody, err := ac.postJWS(ctx, orderURL, nil, false)
			if err != nil {
				return err
			}
			if pResp.StatusCode != http.StatusOK {
				return fmt.Errorf("acme order poll HTTP %d", pResp.StatusCode)
			}
			_ = json.Unmarshal(pBody, &order)
			if order.Status == "valid" && order.Certificate != "" {
				break
			}
			if order.Status == "invalid" {
				return fmt.Errorf("acme order became invalid: %s", strings.TrimSpace(string(pBody)))
			}
		}
	}
	if order.Certificate == "" {
		return errors.New("acme order did not produce certificate URL")
	}

	// 5. Download fullchain PEM and atomically write key + cert
	certResp, certPEM, err := ac.postJWS(ctx, order.Certificate, nil, false)
	if err != nil {
		return err
	}
	if certResp.StatusCode != http.StatusOK || !bytes.Contains(certPEM, []byte("BEGIN CERTIFICATE")) {
		return fmt.Errorf("acme download cert HTTP %d", certResp.StatusCode)
	}
	leafKeyDER, err := x509.MarshalECPrivateKey(leafKey)
	if err != nil {
		return err
	}
	leafKeyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: leafKeyDER})

	if err := atomicWriteFile(keyPath, leafKeyPEM, 0o600); err != nil {
		return fmt.Errorf("write renewed TLS key: %w", err)
	}
	if err := atomicWriteFile(certPath, certPEM, 0o600); err != nil {
		return fmt.Errorf("write renewed TLS cert: %w", err)
	}
	return nil
}

func (c *acmeClient) pollStatus(ctx context.Context, pollURL, want string) error {
	for i := 0; i < 30; i++ {
		resp, body, err := c.postJWS(ctx, pollURL, nil, false)
		if err != nil {
			return err
		}
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		}
		var st struct {
			Status string `json:"status"`
		}
		_ = json.Unmarshal(body, &st)
		if st.Status == want {
			return nil
		}
		if st.Status == "invalid" {
			return fmt.Errorf("status invalid: %s", strings.TrimSpace(string(body)))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return errors.New("timed out waiting for status " + want)
}
