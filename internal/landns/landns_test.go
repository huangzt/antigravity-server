package landns

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestAliDNSUpsertAndSkipWhenUnchanged(t *testing.T) {
	var (
		mu      sync.Mutex
		actions []string
		recVal  = "192.168.3.10"
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		act := q.Get("Action")
		mu.Lock()
		actions = append(actions, act)
		val := recVal
		if act == "UpdateDomainRecord" {
			recVal = q.Get("Value")
		}
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		switch act {
		case "DescribeDomainRecords":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"DomainRecords": map[string]any{
					"Record": []map[string]any{
						{"RecordId": "rec-1", "RR": "lan", "Type": "A", "Value": val, "TTL": 600},
					},
				},
			})
		case "UpdateDomainRecord", "AddDomainRecord", "DeleteDomainRecord":
			_ = json.NewEncoder(w).Encode(map[string]any{"RecordId": "rec-1"})
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	cfg := &Config{
		AccessKeyID:     "AK_TEST",
		AccessKeySecret: "SK_TEST",
		Domain:          "ydlims.net",
		RR:              "lan",
		TTL:             600,
		RenewBeforeDays: 15,
		Endpoint:        srv.URL,
	}
	curIP := "192.168.3.21"
	mgr := NewManager(cfg, "", "")
	mgr.detectIPFn = func() string { return curIP }

	// First check detects change from .10 -> .21
	mgr.checkLANIP(context.Background())
	// Second check with same IP should make ZERO HTTP calls
	mgr.checkLANIP(context.Background())

	mu.Lock()
	defer mu.Unlock()
	if recVal != "192.168.3.21" {
		t.Fatalf("expected updated IP 192.168.3.21, got %s", recVal)
	}
	if len(actions) != 2 || actions[0] != "DescribeDomainRecords" || actions[1] != "UpdateDomainRecord" {
		t.Fatalf("unexpected actions (second check should have skipped API): %v", actions)
	}
}

func writeSelfSignedCert(t *testing.T, certPath, keyPath string, notAfter time.Time) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "*.ydlims.net"},
		DNSNames:     []string{"ydlims.net", "*.ydlims.net"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     notAfter,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, _ := x509.MarshalECPrivateKey(priv)
	_ = os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)
	_ = os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600)
}

func TestCertRenewalOnlyWhenExpiringSoonAndACMEFlow(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "fullchain.pem")
	keyPath := filepath.Join(dir, "privkey.key")

	// 1. Cert with 60 days left -> MUST NOT renew (threshold 15 days)
	writeSelfSignedCert(t, certPath, keyPath, time.Now().Add(60*24*time.Hour))
	renewCalled := 0
	cfg := &Config{
		AccessKeyID:     "AK",
		AccessKeySecret: "SK",
		Domain:          "ydlims.net",
		RR:              "lan",
		RenewBeforeDays: 15,
		CertDomains:     []string{"ydlims.net", "*.ydlims.net"},
	}
	mgr := NewManager(cfg, certPath, keyPath)
	mgr.renewFn = func(ctx context.Context) error {
		renewCalled++
		return nil
	}
	mgr.checkCertExpiry(context.Background())
	if renewCalled != 0 {
		t.Fatalf("expected 0 renewals when 60 days remain, got %d", renewCalled)
	}

	// 2. Cert with 5 days left -> MUST trigger renewal!
	writeSelfSignedCert(t, certPath, keyPath, time.Now().Add(5*24*time.Hour))
	mgr.checkCertExpiry(context.Background())
	if renewCalled != 1 {
		t.Fatalf("expected 1 renewal when 5 days remain, got %d", renewCalled)
	}

	// 3. Full mock ACME v2 DNS-01 + Aliyun TXT cleanup test
	var (
		mu         sync.Mutex
		txtAdded   int
		txtDeleted int
	)
	aliSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		act := r.URL.Query().Get("Action")
		mu.Lock()
		if act == "AddDomainRecord" {
			txtAdded++
		} else if act == "DeleteDomainRecord" {
			txtDeleted++
		}
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"RecordId": "txt-123"})
	}))
	defer aliSrv.Close()

	// Create a valid PEM cert returned by mock ACME server
	issuedCertPath := filepath.Join(dir, "issued.pem")
	issuedKeyPath := filepath.Join(dir, "issued.key")
	writeSelfSignedCert(t, issuedCertPath, issuedKeyPath, time.Now().Add(90*24*time.Hour))
	issuedPEM, _ := os.ReadFile(issuedCertPath)

	var acmeSrv *httptest.Server
	acmeSrv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Replay-Nonce", "test-nonce-123")
		switch r.URL.Path {
		case "/directory":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"newNonce":   acmeSrv.URL + "/nonce",
				"newAccount": acmeSrv.URL + "/acct",
				"newOrder":   acmeSrv.URL + "/order",
			})
		case "/nonce":
			w.WriteHeader(http.StatusOK)
		case "/acct":
			w.Header().Set("Location", acmeSrv.URL+"/acct/1")
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "valid"})
		case "/order":
			w.Header().Set("Location", acmeSrv.URL+"/order/1")
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":         "pending",
				"authorizations": []string{acmeSrv.URL + "/authz/1"},
				"finalize":       acmeSrv.URL + "/finalize/1",
			})
		case "/authz/1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":     "pending",
				"identifier": map[string]string{"type": "dns", "value": "*.ydlims.net"},
				"challenges": []map[string]string{
					{"type": "dns-01", "url": acmeSrv.URL + "/chal/1", "token": "tok123", "status": "pending"},
				},
			})
		case "/chal/1":
			// After trigger, authz becomes valid on next poll
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "valid"})
		case "/finalize/1":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"status":      "valid",
				"certificate": acmeSrv.URL + "/cert/1",
			})
		case "/cert/1":
			w.Header().Set("Content-Type", "application/pem-certificate-chain")
			_, _ = w.Write(issuedPEM)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer acmeSrv.Close()

	// Make authz return valid after challenge triggered
	triggered := false
	acmeSrv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Replay-Nonce", "test-nonce-123")
		switch r.URL.Path {
		case "/directory":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"newNonce":   acmeSrv.URL + "/nonce",
				"newAccount": acmeSrv.URL + "/acct",
				"newOrder":   acmeSrv.URL + "/order",
			})
		case "/nonce":
			w.WriteHeader(http.StatusOK)
		case "/acct":
			w.Header().Set("Location", acmeSrv.URL+"/acct/1")
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "valid"})
		case "/order":
			w.Header().Set("Location", acmeSrv.URL+"/order/1")
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":         "pending",
				"authorizations": []string{acmeSrv.URL + "/authz/1"},
				"finalize":       acmeSrv.URL + "/finalize/1",
			})
		case "/authz/1":
			st := "pending"
			if triggered {
				st = "valid"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":     st,
				"identifier": map[string]string{"type": "dns", "value": "*.ydlims.net"},
				"challenges": []map[string]string{
					{"type": "dns-01", "url": acmeSrv.URL + "/chal/1", "token": "tok123", "status": st},
				},
			})
		case "/chal/1":
			triggered = true
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "valid"})
		case "/finalize/1":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"status":      "valid",
				"certificate": acmeSrv.URL + "/cert/1",
			})
		case "/cert/1":
			w.Header().Set("Content-Type", "application/pem-certificate-chain")
			_, _ = w.Write(issuedPEM)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	cfg.ACMEDirectory = acmeSrv.URL + "/directory"
	aliClient := NewAliDNSClient("AK", "SK", aliSrv.URL)
	if err := RenewWildcardCert(context.Background(), cfg, aliClient, certPath, keyPath, filepath.Join(dir, "acct.key"), acmeSrv.Client(), 10*time.Millisecond); err != nil {
		t.Fatalf("RenewWildcardCert failed: %v", err)
	}
	rem, err := CertRemaining(certPath)
	if err != nil || rem < 80*24*time.Hour {
		t.Fatalf("expected renewed cert with ~90d remaining, got rem=%v err=%v", rem, err)
	}
	mu.Lock()
	if txtAdded != 1 || txtDeleted != 1 {
		t.Fatalf("expected 1 TXT added and 1 TXT deleted, got added=%d deleted=%d", txtAdded, txtDeleted)
	}
	mu.Unlock()
}
