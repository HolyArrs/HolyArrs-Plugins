package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tailscale.com/ipn"
	"tailscale.com/tsnet"
)

// funnelFront serves newProxy on a real listener whose conns look like
// Tailscale Funnel conns from src (or plain tailnet conns when funnel is false).
func funnelFront(t *testing.T, back http.Handler, funnel bool, src string, whoCalls *int) string {
	t.Helper()
	b := httptest.NewServer(back)
	t.Cleanup(b.Close)
	u, _ := url.Parse(b.URL)
	who := func(*http.Request) (string, string) { *whoCalls++; return "amy@example.com", "amy-phone" }
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var wrapped net.Listener = ln
	if funnel {
		wrapped = fakeFunnelListener{ln, netip.MustParseAddrPort(src)}
	}
	hs := &http.Server{Handler: newProxy(u, "secret-token-1234", who, func() string { return "holyarrs.tail1.ts.net" }), ConnContext: connContext}
	go hs.Serve(wrapped)
	t.Cleanup(func() { hs.Close() })
	return ln.Addr().String()
}

type fakeFunnelListener struct {
	net.Listener
	src netip.AddrPort
}

func (l fakeFunnelListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &ipn.FunnelConn{Conn: c, Src: l.src, Target: "holyarrs.tail1.ts.net:443"}, nil
}

// raw sends one request line exactly as written (no client cleaning).
func raw(t *testing.T, addr, method, target string, hdr map[string]string) int {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s HTTP/1.1\r\nHost: holyarrs.tail1.ts.net\r\nContent-Length: 0\r\nConnection: close\r\n", method, target)
	for k, v := range hdr {
		fmt.Fprintf(&b, "%s: %s\r\n", k, v)
	}
	b.WriteString("\r\n")
	io.WriteString(c, b.String())
	resp, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		return 400 // the server refused to parse it: never reached HolyArrs
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestFunnelAllowlist(t *testing.T) {
	var reached []string
	back := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = append(reached, r.Method+" "+r.URL.Path) })
	calls := 0
	addr := funnelFront(t, back, true, "203.0.113.9:40000", &calls)

	allowed := [][2]string{
		{"POST", "/mcp"}, {"GET", "/mcp"}, {"DELETE", "/mcp"}, {"POST", "/api/v1/mcp"}, {"GET", "/api/v1/mcp"},
		{"GET", "/.well-known/oauth-authorization-server"}, {"GET", "/.well-known/oauth-protected-resource"},
		{"GET", "/.well-known/oauth-protected-resource/mcp"}, {"GET", "/.well-known/oauth-protected-resource/api/v1/mcp"},
		{"POST", "/oauth/register"}, {"POST", "/oauth/token"}, {"POST", "/mcp?session=1"},
	}
	for _, c := range allowed {
		if got := raw(t, addr, c[0], c[1], nil); got != 200 {
			t.Errorf("%s %s: %d, want it passed", c[0], c[1], got)
		}
	}
	n := len(reached)
	refused := [][2]string{
		{"GET", "/"}, {"GET", "/login"}, {"GET", "/ai"}, {"GET", "/oauth/authorize?client_id=x"},
		{"POST", "/api/v1/auth/login"}, {"POST", "/api/v1/auth/setup"}, {"GET", "/api/v1/settings"},
		{"GET", "/api/v1/health"}, {"GET", "/healthz"}, {"GET", "/api/v1/auth/ai-connect"}, {"POST", "/api/v1/auth/ai-connect"},
		{"GET", "/oauth/register"}, {"GET", "/oauth/token"}, {"PUT", "/mcp"}, {"PATCH", "/mcp"}, {"OPTIONS", "/mcp"},
		{"HEAD", "/mcp"}, {"TRACE", "/mcp"}, {"POST", "/.well-known/oauth-authorization-server"},
		{"GET", "/mcp/"}, {"GET", "/MCP"}, {"GET", "/Mcp"}, {"GET", "//mcp"}, {"GET", "/./mcp"}, {"GET", "/x/../mcp"},
		{"GET", "/mcp/../api/v1/settings"}, {"GET", "/%6dcp"}, {"GET", "/api%2fv1%2fmcp"}, {"GET", "/api/v1/mcp%2f..%2fsettings"},
		{"GET", "/mcp;x"}, {"GET", "/mcp%00"}, {"GET", "/.well-known/oauth-protected-resource/x"},
		{"GET", "/.well-known/oauth-protected-resource/../../api/v1/settings"}, {"GET", "/api/v1/mcp/x"},
		{"GET", "http://evil/api/v1/settings"}, {"GET", "*"}, {"POST", "/oauth/register/"}, {"POST", "/oauth//token"},
		{"GET", "/api/v1/plugin-page-files/a/b"}, {"GET", "/invite/x"},
	}
	for _, c := range refused {
		if got := raw(t, addr, c[0], c[1], nil); got == 200 {
			t.Errorf("%s %s passed from the internet", c[0], c[1])
		}
	}
	if got := raw(t, addr, "GET", "/mcp", map[string]string{"Upgrade": "websocket", "Connection": "Upgrade"}); got == 200 {
		t.Error("websocket upgrade passed")
	}
	if len(reached) != n {
		t.Errorf("refused visits reached HolyArrs: %v", reached[n:])
	}
	if calls != 0 {
		t.Errorf("WhoIs called %d times for internet visits", calls)
	}
}

// Tailnet visits are unchanged: every path, WhoIs used.
func TestTailnetUnchangedWithFunnel(t *testing.T) {
	var got []string
	back := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.URL.Path+" "+r.Header.Get(FunnelHeader))
	})
	calls := 0
	addr := funnelFront(t, back, false, "", &calls)
	for _, p := range []string{"/", "/login", "/oauth/authorize", "/api/v1/settings"} {
		if c := raw(t, addr, "GET", p, nil); c != 200 {
			t.Errorf("tailnet %s: %d", p, c)
		}
	}
	for _, g := range got {
		if strings.HasSuffix(g, "1") {
			t.Errorf("tailnet visit marked as internet: %s", g)
		}
	}
	if calls != 4 {
		t.Errorf("WhoIs calls %d, want 4", calls)
	}
}

func TestFunnelHeaders(t *testing.T) {
	var h http.Header
	back := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h = r.Header.Clone() })
	calls := 0
	addr := funnelFront(t, back, true, "[::ffff:198.51.100.7]:5000", &calls)
	raw(t, addr, "POST", "/mcp", map[string]string{
		"X-Holyarrs-Tailscale-Addr": "10.0.0.2", "X-Holyarrs-Tailscale-Funnel": "0", "X-Forwarded-For": "10.0.0.2",
		"X-Holyarrs-Tailscale-User": "owner@example.com", "Tailscale-Funnel-Request": "?0", "X-Holyarrs-Tailscale-Proto": "https",
	})
	if h.Get(AddrHeader) != "198.51.100.7" {
		t.Errorf("addr = %q, want the visitor's own", h.Get(AddrHeader))
	}
	if v := h.Values(FunnelHeader); len(v) != 1 || v[0] != "1" {
		t.Errorf("funnel header = %q", v)
	}
	if h.Get(UserHeader) != "" || h.Get(DeviceHeader) != "" || h.Get("X-Forwarded-For") != "" || h.Get("Tailscale-Funnel-Request") != "" {
		t.Error("identity or forwarding header reached HolyArrs")
	}
	if h.Get(ProtoHeader) != "" {
		t.Error("a visitor's proto header passed on a plain conn")
	}
	if h.Get(MarkHeader) != "secret-token-1234" {
		t.Error("mark missing")
	}
	// Two visitors get two addresses (separate sign-in limits).
	addr2 := funnelFront(t, back, true, "203.0.113.50:1", &calls)
	raw(t, addr2, "POST", "/oauth/register", nil)
	if h.Get(AddrHeader) != "203.0.113.50" {
		t.Errorf("second visitor addr = %q", h.Get(AddrHeader))
	}
}

// fakeTS is a tsnet.Server stand-in.
type fakeTS struct {
	funnelErr, tlsErr error
	used              []string
}

func (f *fakeTS) ln(kind string, err error) (net.Listener, error) {
	f.used = append(f.used, kind)
	if err != nil {
		return nil, err
	}
	return net.Listen("tcp", "127.0.0.1:0")
}
func (f *fakeTS) ListenFunnel(string, string, ...tsnet.FunnelOption) (net.Listener, error) {
	return f.ln("funnel", f.funnelErr)
}
func (f *fakeTS) ListenTLS(string, string) (net.Listener, error) { return f.ln("tls", f.tlsErr) }
func (f *fakeTS) Listen(string, string) (net.Listener, error)    { return f.ln("plain", nil) }

func TestListenFunnelFallback(t *testing.T) {
	for _, c := range []struct {
		name      string
		want      bool
		funnelErr error
		tlsErr    error
		used      string
		state     string
	}{
		{"off", false, nil, nil, "tls", FunnelOff},
		{"on", true, nil, nil, "funnel", FunnelOn},
		{"no attr", true, errors.New(`Funnel not available; "funnel" node attribute not set. See https://tailscale.com/s/no-funnel.`), nil, "funnel,tls", FunnelNotAllowed},
		{"port", true, errors.New("port 443 is not allowed for funnel; allowed ports are: 8443"), nil, "funnel,tls", FunnelNotAllowed},
		{"https off", true, errors.New("Funnel not available; HTTPS must be enabled. See https://tailscale.com/s/https."),
			errors.New("tsnet: " + httpsOffText + " to proceed."), "funnel,tls,plain", FunnelHTTPSOff},
		{"other", true, errors.New("control said no"), nil, "funnel,tls", FunnelFailed},
	} {
		f := &fakeTS{funnelErr: c.funnelErr, tlsErr: c.tlsErr}
		ln, err := listen(f, c.want)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		ln.Close()
		if strings.Join(f.used, ",") != c.used {
			t.Errorf("%s: used %v, want %s", c.name, f.used, c.used)
		}
		if i := loadFunnel(); i.state != c.state || strings.Contains(i.err, "https://") {
			t.Errorf("%s: state %+v, want %s (links hidden)", c.name, i, c.state)
		}
	}
}

func TestFunnelWanted(t *testing.T) {
	d := t.TempDir()
	if funnelWanted(d) {
		t.Error("on with no file")
	}
	for in, want := range map[string]bool{"on\n": true, "on": true, "off": false, "": false, "yes": false} {
		os.WriteFile(filepath.Join(d, funnelFile), []byte(in), 0o600)
		if funnelWanted(d) != want {
			t.Errorf("%q: want %v", in, want)
		}
	}
}

// The tailnet-only page is served for the allow step off the tailnet.
func TestFunnelAuthorizePage(t *testing.T) {
	rec := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/oauth/authorize?client_id=x", nil)
	r = r.WithContext(context.WithValue(r.Context(), ctxFunnelSrc, netip.MustParseAddrPort("203.0.113.9:1")))
	funnelGate(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("reached HolyArrs") })).ServeHTTP(rec, r)
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), "Tailscale network") || rec.Header().Get("Content-Security-Policy") == "" {
		t.Errorf("code %d body %q", rec.Code, rec.Body.String())
	}
}

// tsnet's own error texts that funnelState keys on (pinned against the source).
func TestFunnelErrorTextsMatchTailscale(t *testing.T) {
	out, err := execGoList()
	if err != nil {
		t.Skip(err)
	}
	src, err := os.ReadFile(filepath.Join(out, "ipn", "serve.go"))
	if err != nil {
		t.Skip(err)
	}
	for _, s := range []string{`\"funnel\" node attribute not set`, "HTTPS must be enabled", "is not allowed for funnel"} {
		if !strings.Contains(string(src), s) {
			t.Errorf("tailscale no longer says %q; update funnelState", s)
		}
	}
}

func execGoList() (string, error) {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "tailscale.com").Output()
	return strings.TrimSpace(string(out)), err
}

// A Funnel visit with no visitor address is refused (it would share one limit).
func TestFunnelNoSourceRefused(t *testing.T) {
	rec := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/mcp", nil)
	r = r.WithContext(context.WithValue(r.Context(), ctxFunnelSrc, netip.AddrPortFrom(netip.IPv4Unspecified(), 0)))
	funnelGate(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("reached HolyArrs") })).ServeHTTP(rec, r)
	if rec.Code != 403 {
		t.Errorf("code %d", rec.Code)
	}
}
