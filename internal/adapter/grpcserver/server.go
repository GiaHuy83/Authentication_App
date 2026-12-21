package grpcserver

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"dex-auth/internal/domain"
	"dex-auth/internal/observability"
	"dex-auth/internal/service"
)

// Config configures the gRPC Management API server with optional TLS / mTLS.
type Config struct {
	Addr        string `json:"addr,omitempty"`          // e.g. "127.0.0.1:5558"
	TLSCert     string `json:"tls_cert,omitempty"`      // path to server certificate PEM
	TLSKey      string `json:"tls_key,omitempty"`       // path to server private key PEM
	TLSClientCA string `json:"tls_client_ca,omitempty"` // path to CA PEM to enforce mutual TLS (mTLS)
}

// gRPC status codes (per grpc/status specification).
const (
	grpcCodeOK               = "0"
	grpcCodeInvalidArgument  = "3"
	grpcCodeNotFound         = "5"
	grpcCodeAlreadyExists    = "6"
	grpcCodeUnimplemented    = "12"
	grpcCodeInternal         = "13"
)

// Server implements the /api.Aegis/* gRPC Management & Runtime Auth API over HTTP/2
// with standard 5-byte gRPC length-prefixed framing (application/grpc+json) and mTLS support.
type Server struct {
	svc     *service.AdminService
	mux     *http.ServeMux
	metrics *observability.Metrics
}

// NewServer creates a gRPC-framed Management API handler matching api/v2/api.proto.
func NewServer(svc *service.AdminService) *Server {
	s := &Server{
		svc: svc,
		mux: http.NewServeMux(),
	}
	s.routes()
	return s
}

// SetMetrics attaches the shared Prometheus metrics collector to record per-RPC counters & latency.
func (s *Server) SetMetrics(m *observability.Metrics) {
	s.metrics = m
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	s.mux.ServeHTTP(w, r)
	if s.metrics != nil {
		code := w.Header().Get("Grpc-Status")
		if code == "" {
			code = grpcCodeOK
		}
		s.metrics.ObserveGRPC(r.URL.Path, code, time.Since(start))
	}
}

// BuildTLSConfig constructs a TLS or mutual-TLS (mTLS) configuration for the gRPC server.
// When cfg.TLSClientCA is provided, clients MUST present a certificate signed by that CA.
func BuildTLSConfig(cfg Config) (*tls.Config, error) {
	if cfg.TLSCert == "" || cfg.TLSKey == "" {
		return nil, nil
	}
	cert, err := tls.LoadX509KeyPair(cfg.TLSCert, cfg.TLSKey)
	if err != nil {
		return nil, fmt.Errorf("load grpc tls keypair: %w", err)
	}
	tlsCfg := &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
		NextProtos:   []string{"h2", "http/1.1"},
	}
	if cfg.TLSClientCA != "" {
		caPEM, err := os.ReadFile(cfg.TLSClientCA)
		if err != nil {
			return nil, fmt.Errorf("read grpc tls_client_ca: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(caPEM) {
			return nil, errors.New("failed to parse tls_client_ca PEM")
		}
		tlsCfg.ClientCAs = pool
		tlsCfg.ClientAuth = tls.RequireAndVerifyClientCert
	}
	return tlsCfg, nil
}

func (s *Server) routes() {
	// Management RPCs
	s.mux.HandleFunc("POST /api.Aegis/CreateClient", s.rpcCreateClient)
	s.mux.HandleFunc("POST /api.Aegis/UpdateClient", s.rpcUpdateClient)
	s.mux.HandleFunc("POST /api.Aegis/DeleteClient", s.rpcDeleteClient)
	s.mux.HandleFunc("POST /api.Aegis/GetClient", s.rpcGetClient)
	s.mux.HandleFunc("POST /api.Aegis/ListClients", s.rpcListClients)

	s.mux.HandleFunc("POST /api.Aegis/CreatePassword", s.rpcCreatePassword)
	s.mux.HandleFunc("POST /api.Aegis/UpdatePassword", s.rpcUpdatePassword)
	s.mux.HandleFunc("POST /api.Aegis/DeletePassword", s.rpcDeletePassword)
	s.mux.HandleFunc("POST /api.Aegis/ListPasswords", s.rpcListPasswords)
	s.mux.HandleFunc("POST /api.Aegis/VerifyPassword", s.rpcVerifyPassword)

	s.mux.HandleFunc("POST /api.Aegis/ListRefresh", s.rpcListRefresh)
	s.mux.HandleFunc("POST /api.Aegis/RevokeRefresh", s.rpcRevokeRefresh)
	s.mux.HandleFunc("POST /api.Aegis/RevokeAllUserSessions", s.rpcRevokeAll)

	// Runtime Auth / Token Verification RPCs for external microservices
	s.mux.HandleFunc("POST /api.Aegis/VerifyToken", s.rpcVerifyToken)
	s.mux.HandleFunc("POST /api.Aegis/IntrospectToken", s.rpcIntrospectToken)

	// System RPCs
	s.mux.HandleFunc("POST /api.Aegis/GetVersion", s.rpcGetVersion)
	s.mux.HandleFunc("POST /api.Aegis/GetDiscovery", s.rpcGetDiscovery)
}

func (s *Server) rpcCreateClient(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Client domain.Client `json:"client"`
	}
	if err := readGRPCFrame(r.Body, &req); err != nil {
		writeGRPCError(w, grpcCodeInvalidArgument, err.Error())
		return
	}
	created, err := s.svc.CreateClient(r.Context(), req.Client)
	if err != nil {
		writeGRPCError(w, mapDomainErrCode(err), err.Error())
		return
	}
	writeGRPCFrame(w, map[string]any{"client": created})
}

func (s *Server) rpcUpdateClient(w http.ResponseWriter, r *http.Request) {
	var req domain.Client
	if err := readGRPCFrame(r.Body, &req); err != nil {
		writeGRPCError(w, grpcCodeInvalidArgument, err.Error())
		return
	}
	updated, err := s.svc.UpdateClient(r.Context(), req.ID, req)
	if err != nil {
		writeGRPCError(w, mapDomainErrCode(err), err.Error())
		return
	}
	writeGRPCFrame(w, map[string]any{"client": updated})
}

func (s *Server) rpcDeleteClient(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := readGRPCFrame(r.Body, &req); err != nil {
		writeGRPCError(w, grpcCodeInvalidArgument, err.Error())
		return
	}
	if err := s.svc.DeleteClient(r.Context(), req.ID); err != nil {
		writeGRPCError(w, mapDomainErrCode(err), err.Error())
		return
	}
	writeGRPCFrame(w, map[string]any{"not_found": false})
}

func (s *Server) rpcGetClient(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := readGRPCFrame(r.Body, &req); err != nil {
		writeGRPCError(w, grpcCodeInvalidArgument, err.Error())
		return
	}
	c, err := s.svc.GetClient(r.Context(), req.ID)
	if err != nil {
		writeGRPCError(w, mapDomainErrCode(err), err.Error())
		return
	}
	writeGRPCFrame(w, map[string]any{"client": c})
}

func (s *Server) rpcListClients(w http.ResponseWriter, r *http.Request) {
	clients, err := s.svc.ListClients(r.Context())
	if err != nil {
		writeGRPCError(w, grpcCodeInternal, err.Error())
		return
	}
	writeGRPCFrame(w, map[string]any{"clients": clients})
}

func (s *Server) rpcCreatePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Username string `json:"username"`
		UserID   string `json:"user_id"`
		Password string `json:"password"`
		Hash     string `json:"hash"`
	}
	if err := readGRPCFrame(r.Body, &req); err != nil {
		writeGRPCError(w, grpcCodeInvalidArgument, err.Error())
		return
	}
	pw, err := s.svc.CreatePassword(r.Context(), req.Email, req.Username, req.UserID, req.Password, req.Hash)
	if err != nil {
		writeGRPCError(w, mapDomainErrCode(err), err.Error())
		return
	}
	writeGRPCFrame(w, map[string]any{"password": pw})
}

func (s *Server) rpcUpdatePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email       string `json:"email"`
		NewUsername string `json:"new_username"`
		NewPassword string `json:"new_password"`
	}
	if err := readGRPCFrame(r.Body, &req); err != nil {
		writeGRPCError(w, grpcCodeInvalidArgument, err.Error())
		return
	}
	pw, err := s.svc.UpdatePassword(r.Context(), req.Email, req.NewUsername, req.NewPassword)
	if err != nil {
		writeGRPCError(w, mapDomainErrCode(err), err.Error())
		return
	}
	writeGRPCFrame(w, map[string]any{"password": pw})
}

func (s *Server) rpcDeletePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if err := readGRPCFrame(r.Body, &req); err != nil {
		writeGRPCError(w, grpcCodeInvalidArgument, err.Error())
		return
	}
	if err := s.svc.DeletePassword(r.Context(), req.Email); err != nil {
		writeGRPCError(w, mapDomainErrCode(err), err.Error())
		return
	}
	writeGRPCFrame(w, map[string]any{"not_found": false})
}

func (s *Server) rpcListPasswords(w http.ResponseWriter, r *http.Request) {
	list, err := s.svc.ListPasswords(r.Context())
	if err != nil {
		writeGRPCError(w, grpcCodeInternal, err.Error())
		return
	}
	writeGRPCFrame(w, map[string]any{"passwords": list})
}

func (s *Server) rpcVerifyPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := readGRPCFrame(r.Body, &req); err != nil {
		writeGRPCError(w, grpcCodeInvalidArgument, err.Error())
		return
	}
	verified, err := s.svc.VerifyPassword(r.Context(), req.Email, req.Password)
	if err != nil {
		writeGRPCError(w, grpcCodeInternal, err.Error())
		return
	}
	writeGRPCFrame(w, map[string]any{"verified": verified})
}

func (s *Server) rpcListRefresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID string `json:"user_id"`
	}
	_ = readGRPCFrame(r.Body, &req)
	list, err := s.svc.ListRefreshTokens(r.Context(), req.UserID)
	if err != nil {
		writeGRPCError(w, grpcCodeInternal, err.Error())
		return
	}
	writeGRPCFrame(w, map[string]any{"refresh_tokens": list})
}

func (s *Server) rpcRevokeRefresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TokenID string `json:"token_id"`
	}
	if err := readGRPCFrame(r.Body, &req); err != nil {
		writeGRPCError(w, grpcCodeInvalidArgument, err.Error())
		return
	}
	if err := s.svc.RevokeRefreshToken(r.Context(), req.TokenID); err != nil {
		writeGRPCError(w, mapDomainErrCode(err), err.Error())
		return
	}
	writeGRPCFrame(w, map[string]any{"not_found": false})
}

func (s *Server) rpcRevokeAll(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID string `json:"user_id"`
	}
	if err := readGRPCFrame(r.Body, &req); err != nil {
		writeGRPCError(w, grpcCodeInvalidArgument, err.Error())
		return
	}
	count, err := s.svc.RevokeAllUserSessions(r.Context(), req.UserID)
	if err != nil {
		writeGRPCError(w, grpcCodeInvalidArgument, err.Error())
		return
	}
	writeGRPCFrame(w, map[string]any{"revoked_refresh_tokens": count})
}

func (s *Server) rpcVerifyToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token               string   `json:"token"`
		RequiredPermissions []string `json:"required_permissions,omitempty"`
	}
	if err := readGRPCFrame(r.Body, &req); err != nil {
		writeGRPCError(w, grpcCodeInvalidArgument, err.Error())
		return
	}
	res := s.svc.VerifyToken(r.Context(), req.Token, req.RequiredPermissions)
	writeGRPCFrame(w, res)
}

func (s *Server) rpcIntrospectToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
		Token        string `json:"token"`
	}
	if err := readGRPCFrame(r.Body, &req); err != nil {
		writeGRPCError(w, grpcCodeInvalidArgument, err.Error())
		return
	}
	resp, err := s.svc.IntrospectToken(r.Context(), req.ClientID, req.ClientSecret, req.Token)
	if err != nil {
		writeGRPCError(w, mapDomainErrCode(err), err.Error())
		return
	}
	writeGRPCFrame(w, resp)
}

func (s *Server) rpcGetVersion(w http.ResponseWriter, _ *http.Request) {
	writeGRPCFrame(w, s.svc.GetVersion())
}

func (s *Server) rpcGetDiscovery(w http.ResponseWriter, _ *http.Request) {
	writeGRPCFrame(w, s.svc.GetDiscovery())
}

// --- Standard 5-byte gRPC wire framing helpers ---

func encodeGRPCFrame(v any) ([]byte, error) {
	payload, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	frame := make([]byte, 5+len(payload))
	frame[0] = 0 // uncompressed
	binary.BigEndian.PutUint32(frame[1:5], uint32(len(payload)))
	copy(frame[5:], payload)
	return frame, nil
}

func readGRPCFrame(r io.Reader, dst any) error {
	var hdr [5]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		if errors.Is(err, io.EOF) {
			return nil // empty request body allowed for no-arg RPCs
		}
		return fmt.Errorf("read grpc frame header: %w", err)
	}
	if hdr[0] != 0 {
		return errors.New("compressed grpc frames are not supported")
	}
	length := binary.BigEndian.Uint32(hdr[1:5])
	if length == 0 {
		return nil
	}
	if length > 4<<20 {
		return errors.New("grpc frame exceeds 4MB limit")
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(r, payload); err != nil {
		return fmt.Errorf("read grpc frame payload: %w", err)
	}
	return json.Unmarshal(payload, dst)
}

func writeGRPCFrame(w http.ResponseWriter, v any) {
	frame, err := encodeGRPCFrame(v)
	if err != nil {
		writeGRPCError(w, grpcCodeInternal, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/grpc+json")
	w.Header().Set("Trailer", "Grpc-Status, Grpc-Message")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(frame)
	w.Header().Set("Grpc-Status", grpcCodeOK)
	w.Header().Set("Grpc-Message", "")
}

func writeGRPCError(w http.ResponseWriter, code, msg string) {
	w.Header().Set("Content-Type", "application/grpc+json")
	w.Header().Set("Grpc-Status", code)
	w.Header().Set("Grpc-Message", msg)
	w.WriteHeader(http.StatusOK)
}

func mapDomainErrCode(err error) string {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return grpcCodeNotFound
	case errors.Is(err, domain.ErrAlreadyExists):
		return grpcCodeAlreadyExists
	default:
		return grpcCodeInvalidArgument
	}
}

// Client is a lightweight Go gRPC-framed client (supporting mTLS) for calling /api.Aegis/* RPCs.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient creates a gRPC Client pointing at baseURL (e.g. "https://127.0.0.1:5558").
func NewClient(baseURL string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: httpClient,
	}
}

// Invoke sends a framed gRPC request to /api.Aegis/<method> and decodes the response frame.
func (c *Client) Invoke(ctx context.Context, method string, reqBody, respDst any) error {
	if reqBody == nil {
		reqBody = struct{}{}
	}
	frame, err := encodeGRPCFrame(reqBody)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api.Aegis/"+method, bytes.NewReader(frame))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/grpc+json")
	req.Header.Set("TE", "trailers")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var readErr error
	if respDst != nil {
		readErr = readGRPCFrame(resp.Body, respDst)
	} else {
		_, _ = io.Copy(io.Discard, resp.Body)
	}

	status := resp.Trailer.Get("Grpc-Status")
	if status == "" {
		status = resp.Header.Get("Grpc-Status")
	}
	if status != "" && status != grpcCodeOK {
		msg := resp.Trailer.Get("Grpc-Message")
		if msg == "" {
			msg = resp.Header.Get("Grpc-Message")
		}
		return fmt.Errorf("grpc error (code=%s): %s", status, msg)
	}
	return readErr
}
