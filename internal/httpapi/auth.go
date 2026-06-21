package httpapi

import (
	"net"
	"net/http"
	"strings"
)

type AdminAuthConfig struct {
	Token       string
	IPAllowlist []string
}

func adminAuthMiddleware(cfg AdminAuthConfig, next http.Handler) http.Handler {
	allowedIPs := make(map[string]struct{}, len(cfg.IPAllowlist))
	for _, ip := range cfg.IPAllowlist {
		allowedIPs[strings.TrimSpace(ip)] = struct{}{}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cfg.Token != "" && r.Header.Get("X-Admin-Token") != cfg.Token {
			writeJSON(w, http.StatusUnauthorized, errorResponse{Error: "invalid admin token"})
			return
		}

		if len(allowedIPs) > 0 {
			ip := clientIP(r)
			if _, ok := allowedIPs[ip]; !ok {
				writeJSON(w, http.StatusForbidden, errorResponse{Error: "admin IP not allowed"})
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

func clientIP(r *http.Request) string {
	if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		return strings.TrimSpace(parts[0])
	}

	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}
