package main

import "net/http"

// hstsValue tells a browser to use HTTPS for this exact host for a year after it has
// loaded the agent once. It deliberately omits includeSubDomains and preload: the agent
// is served under shared names such as a tailnet's ts.net suffix, and a rule that
// reaches sibling hosts would break services this agent does not own.
const hstsValue = "max-age=31536000"

// withHSTS adds Strict-Transport-Security to responses sent over TLS. The agent does
// not redirect a plain-HTTP visit that came through the Tailscale proxy: the tailnet may
// have no HTTPS certificates, and then http is the only address that works. This is what
// upgrades later visits once there is HTTPS. The proxy itself speaks TLS to the agent, so
// the header also goes out on plain pages, where browsers ignore it.
func withHSTS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS != nil {
			w.Header().Set("Strict-Transport-Security", hstsValue)
		}
		next.ServeHTTP(w, r)
	})
}
