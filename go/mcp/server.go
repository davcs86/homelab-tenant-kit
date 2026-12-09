package mcp

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/principal"
	"github.com/davcs86/homelab-tenant-kit/go/rpc"
	"github.com/davcs86/homelab-tenant-kit/go/session"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

// MaxBodyBytes caps a request to the MCP listener; the edge route's body_limit equals it.
const MaxBodyBytes = 1 << 20

// NewServer serves tools over Streamable HTTP on /mcp, stateless and answering in JSON. A call is
// passed to dispatch with the request's headers; its result is the RPC response as protojson.
func NewServer(tools []Tool, dispatch Dispatcher) http.Handler {
	s := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "tenantkit"}, nil)
	for _, t := range tools {
		s.AddTool(&mcpsdk.Tool{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema}, toolHandler(t.Method, dispatch))
	}
	mux := http.NewServeMux()
	mux.Handle(resourcePath, mcpsdk.NewStreamableHTTPHandler(func(*http.Request) *mcpsdk.Server { return s }, &mcpsdk.StreamableHTTPOptions{
		Stateless:           true,
		JSONResponse:        true,
		MaxRequestBodyBytes: MaxBodyBytes,
	}))
	return mux
}

func toolHandler(method string, dispatch Dispatcher) mcpsdk.ToolHandler {
	return func(ctx context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
		var h http.Header
		if req.Extra != nil {
			h = req.Extra.Header
		}
		out, err := dispatch.Dispatch(ctx, method, h, req.Params.Arguments)
		if err != nil {
			return &mcpsdk.CallToolResult{IsError: true, Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: toolError(err)}}}, nil
		}
		return &mcpsdk.CallToolResult{Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: string(out)}}}, nil
	}
}

// Guard admits a request to /mcp only when one of its authenticators vouches for the bearer token,
// and serves the protected-resource metadata when OAuth is on.
type Guard struct {
	Authenticators []rpc.Authenticator
	// OAuth, when set, serves the metadata and is named in every challenge.
	OAuth *OAuthVerifier
	// Health, when set, serves GET /healthz without credentials.
	Health http.Handler
	Log    *slog.Logger
}

// Handler returns next behind the guard; every path but /mcp, the metadata and /healthz answers 404.
func (g Guard) Handler(next http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle(resourcePath, g.check(next))
	if g.OAuth != nil {
		mux.Handle("GET "+metadataPrefix+resourcePath, g.OAuth.MetadataHandler())
	}
	if g.Health != nil {
		mux.Handle("GET /healthz", g.Health)
	}
	return mux
}

// capBody is the cap's 503 body, uvicorn's limit_concurrency answer (uvicorn/protocols/http/flow_control.py).
const capBody = "Service Unavailable"

// Cap answers 503 in plain text, as uvicorn's limit_concurrency does, to a request arriving while limit requests are in
// flight; limit 0 means no cap.
func Cap(h http.Handler, limit int) http.Handler {
	if limit <= 0 {
		return h
	}
	var inFlight atomic.Int64
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer inFlight.Add(-1)
		if inFlight.Add(1) > int64(limit) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Connection", "close")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(capBody))
			return
		}
		h.ServeHTTP(w, r)
	})
}

func (g Guard) check(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, reason, err := g.authenticate(r)
		if err == nil && p.Kind == principal.User {
			next.ServeHTTP(w, r)
			return
		}
		if g.Log != nil {
			attrs := []any{slog.String("reason", reason)}
			if reason == "unavailable" {
				// The cause is a store error; it never holds the token.
				attrs = append(attrs, slog.String("error", err.Error()))
			}
			g.Log.InfoContext(r.Context(), "mcp: request refused", attrs...)
		}
		switch {
		case errors.Is(err, ErrIssuerUnavailable), errors.Is(err, ErrUnavailable):
			refuse(w, http.StatusServiceUnavailable, "issuer unavailable", "")
		case errors.Is(err, ErrInsufficientScope):
			refuse(w, http.StatusForbidden, "insufficient scope", g.scopeChallenge())
		case errors.Is(err, ErrNoAccount):
			refuse(w, http.StatusForbidden, noAccount, "")
		case reason == "missing":
			refuse(w, http.StatusUnauthorized, "unauthorized", g.challenge())
		default:
			refuse(w, http.StatusUnauthorized, "unauthorized", g.challenge(`error="invalid_token"`))
		}
	})
}

// authenticate returns the first principal an authenticator vouches for and, on a refusal, its reason.
func (g Guard) authenticate(r *http.Request) (principal.Principal, string, error) {
	if len(r.Header.Values("Authorization")) == 0 {
		return principal.Principal{}, "missing", errors.New("mcp: no credentials")
	}
	for _, a := range g.Authenticators {
		p, ok, err := a.Authenticate(r.Context(), r.Header)
		switch {
		case errors.Is(err, ErrIssuerUnavailable):
			return p, "issuer_unavailable", err
		case errors.Is(err, ErrUnavailable):
			return p, "unavailable", err
		case errors.Is(err, ErrInsufficientScope):
			return p, "scope", err
		case errors.Is(err, ErrNoGroups):
			return p, "no_groups", err
		case errors.Is(err, ErrNoAccount):
			return p, "no_account", err
		case err != nil:
			return p, "invalid", err
		case ok:
			return p, "", nil
		}
	}
	return principal.Principal{}, "invalid", errors.New("mcp: no authenticator accepts the credentials")
}

func (g Guard) scopeChallenge() string {
	if g.OAuth == nil {
		return g.challenge(`error="insufficient_scope"`)
	}
	scopes := slices.Concat(g.OAuth.RequiredScopes(), g.OAuth.cfg.AdvertisedScopes)
	return g.challenge(`error="insufficient_scope"`, "scope="+strconv.Quote(strings.Join(scopes, " ")))
}

// challenge is the WWW-Authenticate value; with OAuth it names the protected-resource metadata.
func (g Guard) challenge(params ...string) string {
	if g.OAuth != nil {
		params = append(params, "resource_metadata="+strconv.Quote(g.OAuth.MetadataURL()))
	}
	if len(params) == 0 {
		return "Bearer"
	}
	return "Bearer " + strings.Join(params, ", ")
}

// noAccount is every no-account refusal's one answer, so it tells nothing about the subject. The provider's MCP tokens
// name no user, so an account comes from a web sign-in or an operator.
const noAccount = "no usable account for this identity: sign in once through the web app (holding a role group), " +
	"or ask an operator to create or link one"

func refuse(w http.ResponseWriter, status int, msg, challenge string) {
	if challenge != "" {
		w.Header().Set("WWW-Authenticate", challenge)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"error":` + strconv.Quote(msg) + `}` + "\n"))
}

// Settings are the MCP listener's environment, for config.Load.
type Settings struct {
	OAuthIssuer        string `env:"MCP_OAUTH_ISSUER"`
	OAuthResource      string `env:"MCP_OAUTH_RESOURCE"`
	AcceptAccessTokens bool   `env:"MCP_ACCEPT_ACCESS_TOKENS"`
}

// GuardOption sets an OAuthConfig field NewGuard does not take as an argument.
type GuardOption func(*OAuthConfig)

// WithAdvertisedScopes sets OAuthConfig.AdvertisedScopes; it needs sso among the identity sources.
func WithAdvertisedScopes(scopes ...string) GuardOption {
	return func(c *OAuthConfig) { c.AdvertisedScopes = scopes }
}

// NewGuard accepts OAuth tokens (scopes tenant and groups, groups <tenant>-<role>) with sso among sources, plus access
// tokens only if AcceptAccessTokens; without sso, access tokens only. Errors name the setting, never its value.
func NewGuard(sources []string, s Settings, accounts identity.ExternalAccounts, db *store.DB, roles acl.RoleSet, tenant string, log *slog.Logger, opts ...GuardOption) (Guard, error) {
	g := Guard{Log: log}
	cfg := OAuthConfig{
		Issuer: s.OAuthIssuer, Resource: s.OAuthResource, RequiredScope: tenant, GroupPrefix: tenant + "-", Roles: roles, DB: db,
		Accounts: accounts, Log: log,
	}
	for _, o := range opts {
		o(&cfg)
	}
	if !slices.Contains(sources, "sso") {
		var errs []error
		if len(cfg.AdvertisedScopes) > 0 {
			errs = append(errs, errors.New("config: advertised scopes apply only with sso among the identity sources"))
		}
		if s.OAuthIssuer != "" || s.OAuthResource != "" {
			errs = append(errs, errors.New("config: MCP_OAUTH_ISSUER and MCP_OAUTH_RESOURCE apply only with sso among the identity sources"))
		}
		if s.AcceptAccessTokens {
			errs = append(errs, errors.New("config: MCP_ACCEPT_ACCESS_TOKENS applies only with sso among the identity sources; without it, access tokens are the only credential"))
		}
		if len(errs) > 0 {
			return Guard{}, errors.Join(errs...)
		}
		pat, err := NewPATVerifier(session.NewTokens(db))
		if err != nil {
			return Guard{}, err
		}
		g.Authenticators = []rpc.Authenticator{pat}
		return g, nil
	}
	oauth, err := NewOAuthVerifier(cfg)
	if err != nil {
		return Guard{}, err
	}
	g.OAuth, g.Authenticators = oauth, []rpc.Authenticator{oauth}
	if s.AcceptAccessTokens {
		pat, err := NewPATVerifier(session.NewTokens(db))
		if err != nil {
			return Guard{}, err
		}
		g.Authenticators = append(g.Authenticators, pat)
	}
	return g, nil
}
