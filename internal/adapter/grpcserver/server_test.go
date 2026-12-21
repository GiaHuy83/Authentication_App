package grpcserver_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"dex-auth/internal/adapter/connector"
	"dex-auth/internal/adapter/grpcserver"
	"dex-auth/internal/adapter/storage/memory"
	"dex-auth/internal/domain"
	"dex-auth/internal/service"
)

func generateTestPKI(t *testing.T) (caPool *x509.CertPool, serverCert, clientCert tls.Certificate) {
	t.Helper()
	now := time.Now()

	// 1. Root CA
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("ca key: %v", err)
	}
	caTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Test mTLS CA"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatalf("create ca cert: %v", err)
	}
	caCert, _ := x509.ParseCertificate(caDER)
	caPool = x509.NewCertPool()
	caPool.AddCert(caCert)

	signLeaf := func(serial int64, cn string, isServer bool) tls.Certificate {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatalf("leaf key: %v", err)
		}
		tmpl := &x509.Certificate{
			SerialNumber: big.NewInt(serial),
			Subject:      pkix.Name{CommonName: cn},
			NotBefore:    now.Add(-time.Hour),
			NotAfter:     now.Add(24 * time.Hour),
			KeyUsage:     x509.KeyUsageDigitalSignature,
		}
		if isServer {
			tmpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
			tmpl.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
		} else {
			tmpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
		}
		der, err := x509.CreateCertificate(rand.Reader, tmpl, caCert, &key.PublicKey, caKey)
		if err != nil {
			t.Fatalf("create leaf cert: %v", err)
		}
		return tls.Certificate{
			Certificate: [][]byte{der},
			PrivateKey:  key,
		}
	}

	return caPool, signLeaf(2, "aegis-grpc-server", true), signLeaf(3, "aegis-grpc-client", false)
}

func TestGRPCServerWithMTLS(t *testing.T) {
	ctx := context.Background()
	store := memory.New()
	reg := connector.NewRegistry()
	authSvc, err := service.NewAuthService(ctx, service.Options{Issuer: "http://127.0.0.1:5556"}, store, reg)
	if err != nil {
		t.Fatalf("NewAuthService: %v", err)
	}
	adminSvc := service.NewAdminService(store, authSvc, "2.0.0-mtls")

	caPool, serverCert, clientCert := generateTestPKI(t)

	srv := httptest.NewUnstartedServer(grpcserver.NewServer(adminSvc))
	srv.EnableHTTP2 = true
	srv.TLS = &tls.Config{
		Certificates: []tls.Certificate{serverCert},
		ClientCAs:    caPool,
		ClientAuth:   tls.RequireAndVerifyClientCert,
		MinVersion:   tls.VersionTLS12,
	}
	srv.StartTLS()
	defer srv.Close()

	// 1. Client WITHOUT mTLS client certificate must fail TLS handshake.
	noCertHTTP := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: caPool},
		},
	}
	noCertClient := grpcserver.NewClient(srv.URL, noCertHTTP)
	var ver service.VersionInfo
	if err := noCertClient.Invoke(ctx, "GetVersion", nil, &ver); err == nil {
		t.Fatal("expected mTLS server to reject client without client certificate")
	}

	// 2. Client WITH valid mTLS client certificate succeeds over gRPC framing.
	mtlsHTTP := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				RootCAs:      caPool,
				Certificates: []tls.Certificate{clientCert},
			},
			ForceAttemptHTTP2: true,
		},
	}
	mtlsClient := grpcserver.NewClient(srv.URL, mtlsHTTP)

	if err := mtlsClient.Invoke(ctx, "GetVersion", nil, &ver); err != nil {
		t.Fatalf("mTLS GetVersion failed: %v", err)
	}
	if ver.Server != "2.0.0-mtls" || ver.API != 2 {
		t.Fatalf("unexpected version: %+v", ver)
	}

	// 3. CreateClient RPC over mTLS gRPC with per-service permissions.
	var createResp struct {
		Client domain.Client `json:"client"`
	}
	err = mtlsClient.Invoke(ctx, "CreateClient", map[string]any{
		"client": domain.Client{
			ID:                "svc-orders",
			Name:              "Orders Service",
			AllowedGrantTypes: []string{"authorization_code", service.TokenExchangeGrantType},
			Permissions:       map[string][]string{"*": {"orders:read"}},
		},
	}, &createResp)
	if err != nil {
		t.Fatalf("mTLS CreateClient failed: %v", err)
	}
	if createResp.Client.ID != "svc-orders" || createResp.Client.Secret == "" {
		t.Fatalf("unexpected created client: %+v", createResp.Client)
	}

	// 4. VerifyToken RPC rejects an invalid JWT cleanly.
	var verifyResp service.VerifyTokenResult
	if err := mtlsClient.Invoke(ctx, "VerifyToken", map[string]any{
		"token":                "not.a.valid.jwt",
		"required_permissions": []string{"orders:read"},
	}, &verifyResp); err != nil {
		t.Fatalf("mTLS VerifyToken RPC call failed: %v", err)
	}
	if verifyResp.Valid {
		t.Fatalf("expected invalid token to return valid=false, got %+v", verifyResp)
	}

	// 5. IntrospectToken RPC returns active=false for an unknown token.
	var introResp domain.TokenIntrospectionResponse
	if err := mtlsClient.Invoke(ctx, "IntrospectToken", map[string]any{
		"client_id":     createResp.Client.ID,
		"client_secret": createResp.Client.Secret,
		"token":         "unknown-token",
	}, &introResp); err != nil {
		t.Fatalf("mTLS IntrospectToken RPC call failed: %v", err)
	}
	if introResp.Active {
		t.Fatalf("expected unknown token to be inactive, got %+v", introResp)
	}
}
