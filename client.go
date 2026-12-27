package netdisco

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"reflect"
	"strconv"
	"strings"
	"time"
)

const (
	defaultTimeout             = 30 * time.Second
	defaultResponseLimit int64 = 64 << 20
)

// Client owns authentication and cookies. Its zero value is unusable. Use New.
// Do not copy it or reassign its module fields while in use. Create a separate
// client for each authentication identity and tenant.
type Client struct {
	Auth             *Auth
	Devices          *Devices
	Ports            *Ports
	Nodes            *Nodes
	VLANs            *VLANs
	Reports          *Reports
	Queue            *Queue
	Users            *Users
	base             *url.URL
	tenant           string
	tenantBodyWrites bool
	httpClient       *http.Client
	ownedTransport   *http.Transport
	logger           *slog.Logger
	timeout          time.Duration
	responseLimit    int64
	username         string
	password         string
	loginOptions     LoginOptions
	auth             authState
}

// Option configures a Client before its first request.
type Option func(*clientConfig) error

type clientConfig struct {
	tenantBodyWrites bool
	httpClient       *http.Client
	logger           *slog.Logger
	timeout          time.Duration
	responseLimit    int64
	username         string
	password         string
	apiKey           string
	tenant           string
	loginOptions     LoginOptions
	hasCredentials   bool
	hasAPIKey        bool
}

// New validates configuration without network I/O. baseURL is the installation
// root including any proxy prefix, excluding /api/v1 and /t/{tenant}. Use
// WithTenant to select a tenant and apply its write safeguards. No auth option means
// unauthenticated access (e.g. a server configured with no_auth).
func New(baseURL string, opts ...Option) (*Client, error) {
	base, err := url.Parse(baseURL)
	if err != nil {
		return nil, &diagnosticError{operation: "parse base url", cause: fmt.Errorf("%w: %w", ErrInvalidArgument, err)}
	}
	if (base.Scheme != "http" && base.Scheme != "https") || base.Hostname() == "" {
		return nil, invalidArgument("base url must be an absolute http or https url")
	}
	hasExtraURLParts := base.User != nil || base.RawQuery != "" || base.Fragment != "" || base.ForceQuery
	if hasExtraURLParts {
		return nil, invalidArgument("base url must not contain credentials, query or fragment")
	}
	// A tenant encoded in the base URL would bypass tenant write safeguards.
	// Check the decoded, normalized suffix without rewriting the proxy prefix.
	root := path.Clean(base.Path)
	if strings.HasSuffix(root, "/api/v1") || path.Base(path.Dir(root)) == "t" {
		return nil, invalidArgument("use the installation root without /api/v1 or /t/{tenant}")
	}
	cfg := clientConfig{timeout: defaultTimeout, responseLimit: defaultResponseLimit}
	for _, opt := range opts {
		if opt == nil {
			return nil, invalidArgument("nil option")
		}
		if err := opt(&cfg); err != nil {
			return nil, err
		}
	}
	if cfg.hasCredentials && cfg.hasAPIKey {
		return nil, invalidArgument("credentials and static api key are mutually exclusive")
	}
	if !cfg.hasCredentials && (cfg.loginOptions.Permanent || cfg.loginOptions.TokenACL != "") {
		return nil, invalidArgument("login options require credentials")
	}
	hc, owned, err := cfg.transport()
	if err != nil {
		return nil, err
	}
	c := &Client{
		base: base, tenant: cfg.tenant, tenantBodyWrites: cfg.tenantBodyWrites,
		httpClient: hc, timeout: cfg.timeout, responseLimit: cfg.responseLimit,
		ownedTransport: owned, logger: cfg.logger,
		username: cfg.username, password: cfg.password, loginOptions: cfg.loginOptions,
	}
	c.auth.current, err = c.newSession()
	if err != nil {
		return nil, err
	}
	c.auth.current.token.APIKey = cfg.apiKey
	c.Auth = &Auth{client: c}
	c.Devices = &Devices{client: c}
	c.Ports = &Ports{client: c}
	c.Nodes = &Nodes{client: c}
	c.VLANs = &VLANs{client: c}
	c.Reports = &Reports{client: c}
	c.Queue = &Queue{client: c}
	c.Users = &Users{client: c}
	return c, nil
}

// The caller owns injected transports, including the default pool used by
// an injected client with a nil Transport. Only a clone belongs to this SDK.
func (cfg clientConfig) transport() (*http.Client, *http.Transport, error) {
	hc := &http.Client{Transport: http.DefaultTransport}
	// Each authentication generation gets its own jar. Never share an injected jar.
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if cfg.httpClient != nil {
		if cfg.httpClient.Timeout < 0 {
			return nil, nil, invalidArgument("negative HTTP client timeout")
		}
		hc.Timeout = cfg.httpClient.Timeout
		if cfg.httpClient.Transport != nil {
			hc.Transport = cfg.httpClient.Transport
		}
	}
	if nilTransport(hc.Transport) {
		return nil, nil, invalidArgument("nil HTTP transport")
	}
	if base, ok := hc.Transport.(*http.Transport); ok && cfg.httpClient == nil {
		owned := base.Clone()
		hc.Transport = owned
		return hc, owned, nil
	}
	return hc, nil, nil
}

func nilTransport(rt http.RoundTripper) bool {
	if rt == nil {
		return true
	}
	v := reflect.ValueOf(rt)
	//nolint:exhaustive // Only concrete nil-capable RoundTripper kinds support IsNil.
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}

// WithCredentials enables lazy login and one recovery after an expired token.
func WithCredentials(username, password string) Option {
	return func(c *clientConfig) error {
		isInvalid := username == "" || password == "" || strings.Contains(username, ":")
		if isInvalid {
			return invalidArgument("credentials must be nonempty and username must not contain a colon")
		}
		c.username, c.password, c.hasCredentials = username, password, true
		return nil
	}
}

// WithAPIKey uses a static token. Unauthorized responses do not trigger login.
func WithAPIKey(token string) Option {
	return func(c *clientConfig) error {
		if err := validateAPIKey(token); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidArgument, err)
		}
		c.apiKey, c.hasAPIKey = token, true
		return nil
	}
}

// WithLoginOptions configures credential logins, including refresh.
func WithLoginOptions(options LoginOptions) Option {
	return func(c *clientConfig) error { c.loginOptions = options; return nil }
}

// WithTenant selects a data tenant. Authentication remains in the default tenant.
func WithTenant(tenant string) Option {
	return func(c *clientConfig) error {
		isInvalid := tenant == "." || tenant == ".." || strings.ContainsAny(tenant, "/\\\x00\r\n")
		if isInvalid {
			return invalidArgument("tenant must be a single path segment")
		}
		c.tenant = tenant
		return nil
	}
}

// WithTenantBodyWrites enables requests with a JSON body under /t/{tenant}.
// Use only on installations verified to preserve the raw body when forwarding
// tenant requests. The pinned 2.117002 deployment can acknowledge an empty
// batch or enqueue an import without its payload. Login is always unprefixed.
func WithTenantBodyWrites() Option {
	return func(c *clientConfig) error {
		c.tenantBodyWrites = true
		return nil
	}
}

// WithHTTPClient borrows the transport and timeout. New copies configuration,
// replaces the jar and disables redirects. Customize TLS or delegated auth in
// the supplied transport; the default transport verifies TLS certificates.
// Logout clones a standard *http.Transport to avoid replay on reused connections.
// Custom RoundTrippers must prevent automatic retries of mutations, including GET /logout.
func WithHTTPClient(client *http.Client) Option {
	return func(c *clientConfig) error {
		if client == nil {
			return invalidArgument("nil http client")
		}
		c.httpClient = client
		return nil
	}
}

// WithTimeout sets a positive operation limit including authentication.
func WithTimeout(timeout time.Duration) Option {
	return func(c *clientConfig) error {
		if timeout <= 0 {
			return invalidArgument("timeout must be positive")
		}
		c.timeout = timeout
		return nil
	}
}

// WithResponseLimit sets a positive maximum successful JSON response size in
// bytes. Unsuccessful HTTP responses have a separate 4 KiB message capture cap.
func WithResponseLimit(bytes int64) Option {
	return func(c *clientConfig) error {
		if bytes <= 0 {
			return invalidArgument("response limit must be positive")
		}
		c.responseLimit = bytes
		return nil
	}
}

// WithLogger enables debug logs describing HTTP attempts. A nil logger disables
// logging. No paths, parameters, identities, credentials or payloads are logged.
func WithLogger(logger *slog.Logger) Option {
	return func(c *clientConfig) error { c.logger = logger; return nil }
}

// CloseIdleConnections releases idle connections owned by the SDK without
// logging out. The owner of a borrowed transport must close its own pool.
func (c *Client) CloseIdleConnections() {
	if c != nil && c.ownedTransport != nil {
		c.ownedTransport.CloseIdleConnections()
	}
}

func apiPath(parts ...string) string {
	var path strings.Builder
	path.WriteString("/api/v1")
	for _, part := range parts {
		path.WriteString("/" + escapeSegment(part))
	}
	return path.String()
}

func escapeSegment(part string) string {
	// Dot-only resource names must not become path navigation.
	if part == "." {
		return "%2E"
	}
	if part == ".." {
		return "%2E%2E"
	}
	return url.PathEscape(part)
}

func (c *Client) endpoint(path string, query url.Values) (*url.URL, error) {
	return c.endpointFor(path, query, c.tenant)
}

func (c *Client) endpointFor(path string, query url.Values, tenant string) (*url.URL, error) {
	u := *c.base
	prefix := strings.TrimRight(u.EscapedPath(), "/")
	if tenant != "" && (strings.HasPrefix(path, "/api/") || path == "/swagger.json") {
		prefix += "/t/" + escapeSegment(tenant)
	}
	rawPath := prefix + path
	decoded, err := url.PathUnescape(rawPath)
	if err != nil {
		return nil, fmt.Errorf("netdisco: encode request path: %w", err)
	}
	u.Path, u.RawPath, u.RawQuery = decoded, rawPath, query.Encode()
	return &u, nil
}

func setString(v url.Values, key, value string) {
	if value != "" {
		v.Set(key, value)
	}
}
func setBool(v url.Values, key string, value *bool) {
	if value != nil {
		v.Set(key, strconv.FormatBool(*value))
	}
}
func setInt(v url.Values, key string, value *int) {
	if value != nil {
		v.Set(key, strconv.Itoa(*value))
	}
}

func cloneQuery(values url.Values) url.Values {
	out := make(url.Values, len(values))
	for key, items := range values {
		out[key] = append([]string(nil), items...)
	}
	return out
}
