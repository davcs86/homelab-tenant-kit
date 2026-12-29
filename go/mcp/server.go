package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"connectrpc.com/connect"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/principal"
	"github.com/davcs86/homelab-tenant-kit/go/rpc"
	"github.com/davcs86/homelab-tenant-kit/go/session"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

// MaxBodyBytes caps a request to the MCP listener; the edge route's body_limit equals it.
const MaxBodyBytes = 1 << 20

// NewServer serves tools over Streamable HTTP on /mcp, stateless and answering in JSON. A call its tool's input schema
// accepts goes to dispatch with the request's headers; a schema that does not compile is an error.
func NewServer(tools []Tool, dispatch Dispatcher, opts ...ServerOption) (http.Handler, error) {
	var o serverOptions
	for _, opt := range opts {
		opt(&o)
	}
	if o.compat != nil {
		return newCompatServer(tools, dispatch, *o.compat)
	}
	schemas, err := compileSchemas(tools)
	if err != nil {
		return nil, err
	}
	s := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "tenantkit"}, nil)
	for i, t := range tools {
		s.AddTool(&mcpsdk.Tool{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema}, toolHandler(t.Method, schemas[i], dispatch))
	}
	mux := http.NewServeMux()
	mux.Handle(resourcePath, mcpsdk.NewStreamableHTTPHandler(func(*http.Request) *mcpsdk.Server { return s }, &mcpsdk.StreamableHTTPOptions{
		Stateless:           true,
		JSONResponse:        true,
		MaxRequestBodyBytes: MaxBodyBytes,
	}))
	return mux, nil
}

func toolHandler(method string, schema *jsonschema.Schema, dispatch Dispatcher) mcpsdk.ToolHandler {
	return func(ctx context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
		var h http.Header
		if req.Extra != nil {
			h = req.Extra.Header
		}
		err := checkArguments(schema, req.Params.Arguments)
		var out json.RawMessage
		if err == nil {
			out, err = dispatch.Dispatch(ctx, method, h, req.Params.Arguments)
		}
		if err != nil {
			return &mcpsdk.CallToolResult{IsError: true, Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: toolError(err)}}}, nil
		}
		return &mcpsdk.CallToolResult{Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: string(out)}}}, nil
	}
}

// compileSchemas compiles each tool's input schema, in the draft protoc-gen-tenantkit writes.
func compileSchemas(tools []Tool) ([]*jsonschema.Schema, error) {
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	out := make([]*jsonschema.Schema, len(tools))
	for i, t := range tools {
		url := "urn:tenantkit:tool:" + strconv.Itoa(i)
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(t.InputSchema))
		if err == nil {
			err = c.AddResource(url, doc)
		}
		if err == nil {
			out[i], err = c.Compile(url)
		}
		if err != nil {
			return nil, fmt.Errorf("mcp: tool %q: input schema: %w", t.Name, err)
		}
	}
	return out, nil
}

// checkArguments returns an invalid_argument error naming one argument schema refuses, chosen deterministically, or
// nil. Numbers stay json.Number, so int64 bounds hold exactly; absent arguments are {}, as the dispatcher reads them.
func checkArguments(schema *jsonschema.Schema, args json.RawMessage) error {
	if t := bytes.TrimSpace(args); len(t) == 0 || bytes.Equal(t, []byte("null")) {
		args = json.RawMessage("{}")
	}
	v, err := jsonschema.UnmarshalJSON(bytes.NewReader(args))
	if err != nil {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("arguments: not JSON"))
	}
	var verr *jsonschema.ValidationError
	if err := schema.Validate(v); !errors.As(err, &verr) {
		return err
	}
	msgs := refusals(verr, nil)
	slices.Sort(msgs)
	return connect.NewError(connect.CodeInvalidArgument, errors.New(msgs[0]))
}

// refusals appends the kit's text for each leaf of e; it names arguments and keywords, never a value.
func refusals(e *jsonschema.ValidationError, msgs []string) []string {
	switch e.ErrorKind.(type) {
	case *kind.Schema, *kind.Group, *kind.AllOf, *kind.Reference:
		if len(e.Causes) > 0 {
			for _, c := range e.Causes {
				msgs = refusals(c, msgs)
			}
			return msgs
		}
	}
	at := func(name ...string) string {
		return strconv.Quote(strings.Join(slices.Concat(e.InstanceLocation, name), "."))
	}
	subject := "arguments"
	if len(e.InstanceLocation) > 0 {
		subject = "argument " + at()
	}
	switch k := e.ErrorKind.(type) {
	case *kind.AdditionalProperties:
		for _, p := range k.Properties {
			msgs = append(msgs, "unknown argument "+at(p))
		}
	case *kind.Required:
		for _, p := range k.Missing {
			msgs = append(msgs, "missing argument "+at(p))
		}
	case *kind.Type:
		msgs = append(msgs, subject+": want "+strings.Join(k.Want, " or ")+", got "+k.Got)
	case *kind.Not:
		msgs = append(msgs, subject+": fails the input schema's not")
	default:
		msg := subject + ": fails the input schema"
		if k != nil && len(k.KeywordPath()) > 0 {
			msg += "'s " + k.KeywordPath()[0]
		}
		msgs = append(msgs, msg)
	}
	return msgs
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
	// Compat answers refusals and /healthz in the compat wire's bytes (WithCompat).
	Compat bool
}

// Handler returns next behind the guard; every path but /mcp, the metadata and /healthz answers 404, and a routed path
// with another method 405; compat answers both as Starlette's router does.
func (g Guard) Handler(next http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle(resourcePath, g.check(next))
	if g.OAuth != nil && g.Compat {
		mux.Handle("GET "+metadataPrefix+resourcePath, g.OAuth.compatMetadataHandler())
	} else if g.OAuth != nil {
		mux.Handle("GET "+metadataPrefix+resourcePath, g.OAuth.MetadataHandler())
	}
	if g.Health != nil && g.Compat {
		mux.Handle("GET /healthz", compatHealth(g.Health))
	} else if g.Health != nil {
		mux.Handle("GET /healthz", g.Health)
	}
	if !g.Compat {
		return mux
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := mux.Handler(r); pattern == "" {
			w = &routeRefusal{ResponseWriter: w}
		}
		mux.ServeHTTP(w, r)
	})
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
			unavailable(w)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// ConnectionCap makes srv also answer Cap's 503 to a request arriving while srv holds limit open connections, the
// request's own included: uvicorn's limit_concurrency refuses when len(connections) >= limit or len(tasks) >= limit
// (uvicorn/protocols/http/h11_impl.py), and srv.Handler, built with Cap, counts the tasks. It sets srv.ConnState and
// wraps srv.Handler, so it runs before srv serves; limit 0 means no cap. The compat wire uses it.
func ConnectionCap(srv *http.Server, limit int) {
	if limit <= 0 {
		return
	}
	var open atomic.Int64
	state := srv.ConnState
	srv.ConnState = func(c net.Conn, s http.ConnState) {
		switch s {
		case http.StateNew:
			open.Add(1)
		case http.StateHijacked, http.StateClosed:
			open.Add(-1)
		}
		if state != nil {
			state(c, s)
		}
	}
	next := srv.Handler
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if open.Load() >= int64(limit) {
			unavailable(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// unavailable writes the cap's 503, as uvicorn's service_unavailable does.
func unavailable(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Connection", "close")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write([]byte(capBody))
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
				// The class alone: the cause can be the tenant's user-created hook, which knows the person's name.
				attrs = append(attrs, slog.String("error", store.ErrorClass(err)))
			}
			g.Log.InfoContext(r.Context(), "mcp: request refused", attrs...)
		}
		answer := func(status int, msg, challenge string) { refuse(w, status, msg, challenge, g.Compat) }
		switch {
		case errors.Is(err, ErrIssuerUnavailable), errors.Is(err, ErrUnavailable):
			answer(http.StatusServiceUnavailable, "issuer unavailable", "")
		case errors.Is(err, ErrInsufficientScope) && g.Compat:
			answer(http.StatusForbidden, "insufficient_scope", g.scopeChallenge())
		case errors.Is(err, ErrInsufficientScope):
			answer(http.StatusForbidden, "insufficient scope", g.scopeChallenge())
		case errors.Is(err, ErrNoAccount):
			answer(http.StatusForbidden, noAccount, "")
		case reason == "missing", g.Compat && !bearerShaped(r.Header):
			answer(http.StatusUnauthorized, "unauthorized", g.challenge())
		default:
			answer(http.StatusUnauthorized, "unauthorized", g.challenge(`error="invalid_token"`))
		}
	})
}

// authenticate returns the first principal an authenticator vouches for and, on a refusal, its reason. Under compat
// only a bearerShaped credential is checked at all.
func (g Guard) authenticate(r *http.Request) (principal.Principal, string, error) {
	if len(r.Header.Values("Authorization")) == 0 {
		return principal.Principal{}, "missing", errors.New("mcp: no credentials")
	}
	if g.Compat && !bearerShaped(r.Header) {
		return principal.Principal{}, "invalid", errors.New("mcp: the credential is not one Bearer token")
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

// refuse answers {"error": msg}; compat, as Starlette's JSONResponse, without the trailing newline.
func refuse(w http.ResponseWriter, status int, msg, challenge string, compat bool) {
	if challenge != "" {
		w.Header().Set("WWW-Authenticate", challenge)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	body := `{"error":` + strconv.Quote(msg) + `}`
	if !compat {
		body += "\n"
	}
	_, _ = w.Write([]byte(body))
}

// bearerShaped reports whether h holds one Authorization header that webhooks-mcp checks as a token: "Bearer " and
// ASCII without whitespace (Python's \S+). Only such a token's refusal says error="invalid_token" on the compat wire.
func bearerShaped(h http.Header) bool {
	v := h.Values("Authorization")
	if len(v) != 1 {
		return false
	}
	token, ok := strings.CutPrefix(v[0], "Bearer ")
	return ok && token != "" && !strings.ContainsFunc(token, func(r rune) bool { return r >= 0x80 || strings.ContainsRune(" \t\n\r\f\v", r) })
}

// compatHealth serves h's answer as the compat wire's /healthz, Starlette's JSONResponse: without its final newline or
// a Cache-Control header.
func compatHealth(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &recorder{header: w.Header(), code: http.StatusOK}
		h.ServeHTTP(rec, r)
		w.Header().Del("Cache-Control")
		w.WriteHeader(rec.code)
		_, _ = w.Write(bytes.TrimSuffix(rec.body.Bytes(), []byte("\n")))
	})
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
