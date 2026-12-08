package main

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"tailscale.com/ipn"
)

// Tailscale Funnel: when the owner turns it on in HolyArrs (a "funnel" file
// in the data folder), this device is also reachable from the internet, but
// only for the AI connection and the routes an AI app calls to sign in.
// Everything else from the internet gets a 404, here and again in HolyArrs.

// funnelFile is written by HolyArrs when the owner turns Funnel on.
const funnelFile = "funnel"

// Funnel states written to status.json.
const (
	FunnelOff        = "off"
	FunnelOn         = "on"
	FunnelNotAllowed = "not_allowed" // the tailnet policy has no "funnel" node attribute
	FunnelHTTPSOff   = "https_off"   // HTTPS certificates are off for the tailnet
	FunnelFailed     = "failed"      // any other refusal; see funnel_error
)

// Headers HolyArrs believes only with the mark (the plugin strips every
// visitor copy first).
const (
	FunnelHeader = "X-Holyarrs-Tailscale-Funnel" // "1" on a visit from the internet
	ProtoHeader  = "X-Holyarrs-Tailscale-Proto"  // "https" when the visitor used TLS
)

// funnelWanted says whether the owner turned Funnel on.
func funnelWanted(data string) bool {
	b, err := os.ReadFile(filepath.Join(data, funnelFile))
	return err == nil && strings.TrimSpace(string(b)) == "on"
}

// funnelState turns a ListenFunnel error into a state for status.json.
func funnelState(err error) string {
	switch {
	case err == nil:
		return FunnelOn
	case strings.Contains(err.Error(), `"funnel" node attribute not set`), strings.Contains(err.Error(), "is not allowed for funnel"):
		return FunnelNotAllowed
	case strings.Contains(err.Error(), "HTTPS must be enabled"), httpsOff(err):
		return FunnelHTTPSOff
	}
	return FunnelFailed
}

// funnelNow is the Funnel state and error for status.json.
var funnelNow atomic.Value // funnelInfo

type funnelInfo struct{ state, err string }

func setFunnel(state string, err error) {
	i := funnelInfo{state: state}
	if err != nil {
		i.err = redact(err.Error())
	}
	funnelNow.Store(i)
}

func loadFunnel() funnelInfo {
	i, _ := funnelNow.Load().(funnelInfo)
	if i.state == "" {
		i.state = FunnelOff
	}
	return i
}

type ctxKey int

const (
	ctxFunnelSrc ctxKey = iota // netip.AddrPort of an internet visitor
	ctxTLS                     // true when the visit came over TLS
)

// connContext marks visits that came in through Funnel, with the visitor's
// own address. Only Tailscale sets *ipn.FunnelConn, after its relay has
// already checked the connection, so a visitor cannot fake it.
func connContext(ctx context.Context, c net.Conn) context.Context {
	if tc, ok := c.(*tls.Conn); ok {
		ctx = context.WithValue(ctx, ctxTLS, true)
		c = tc.NetConn()
	}
	// tsnet wraps listener conns; unwrap until a FunnelConn or nothing.
	for range 4 {
		if fc, ok := c.(*ipn.FunnelConn); ok {
			src := fc.Src
			if !src.IsValid() {
				src = netip.AddrPortFrom(netip.IPv4Unspecified(), 0)
			}
			return context.WithValue(ctx, ctxFunnelSrc, src)
		}
		u, ok := c.(interface{ NetConn() net.Conn })
		if !ok {
			break
		}
		c = u.NetConn()
	}
	return ctx
}

// funnelSrc is the internet visitor's address, ok when r came through Funnel.
func funnelSrc(r *http.Request) (netip.AddrPort, bool) {
	s, ok := r.Context().Value(ctxFunnelSrc).(netip.AddrPort)
	return s, ok
}

func viaTLS(r *http.Request) bool { v, _ := r.Context().Value(ctxTLS).(bool); return v }

// funnelAllowed is the whole list of what the internet may reach: the AI
// connection and the routes an AI app calls before it has a key. The page
// where a person allows an app (/oauth/authorize, /login, /ai) is not on it.
// Paths are compared exactly as sent: no cleaning, so encoded or dotted
// variants never match.
func funnelAllowed(r *http.Request) bool {
	// An encoded path never matches, nor does a websocket or other upgrade.
	if r.URL.RawPath != "" || r.URL.Opaque != "" || r.Header.Get("Upgrade") != "" {
		return false
	}
	p := r.URL.Path
	switch r.Method {
	case http.MethodPost:
		return p == "/mcp" || p == "/api/v1/mcp" || p == "/oauth/register" || p == "/oauth/token"
	case http.MethodGet:
		switch p {
		case "/mcp", "/api/v1/mcp",
			"/.well-known/oauth-authorization-server",
			"/.well-known/oauth-protected-resource",
			"/.well-known/oauth-protected-resource/mcp",
			"/.well-known/oauth-protected-resource/api/v1/mcp":
			return true
		}
	case http.MethodDelete:
		// MCP clients end their session with DELETE on the connection.
		return p == "/mcp" || p == "/api/v1/mcp"
	}
	return false
}

// tailnetOnlyPage is what a browser off the tailnet sees when it follows an
// AI app's sign-in link through the public address.
const tailnetOnlyPage = `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>HolyArrs</title>` +
	`<body style="font:16px system-ui;background:#111;color:#eee;padding:24px"><h1 style="font-size:20px">Open this on your Tailscale network</h1>` +
	`<p>To allow an AI app, open this link on a phone or computer that is connected to your Tailscale network. ` +
	`Sign-in to HolyArrs is never offered on the internet.</p></body>`

// funnelGate lets internet visits reach only funnelAllowed; tailnet visits
// pass untouched.
func funnelGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		src, ok := funnelSrc(r)
		if ok && (!src.Addr().IsValid() || src.Addr().IsUnspecified()) {
			// No visitor address: it would share one sign-in limit with
			// every other such visit, so it is refused.
			http.Error(w, "no visitor address", http.StatusForbidden)
			return
		}
		if !ok || funnelAllowed(r) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method == http.MethodGet && (r.URL.Path == "/oauth/authorize" || r.URL.Path == "/ai" || r.URL.Path == "/login") {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(tailnetOnlyPage))
			return
		}
		http.NotFound(w, r)
	})
}
