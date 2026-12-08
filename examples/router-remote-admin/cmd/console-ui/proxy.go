package main

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"
)

// routerWebProxyHandler exposes the remote ASUSWRT router's HTTP management UI
// on a dedicated port so root-relative paths (/Main_Login.asp, /login.cgi, etc.)
// and cookies work identically to accessing the router directly on LAN.
func (a *consoleApp) routerWebProxyHandler() http.Handler {
	transport := &http.Transport{
		ResponseHeaderTimeout: 30 * time.Second,
		IdleConnTimeout:       60 * time.Second,
		MaxIdleConns:          32,
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, webAddr, _ := a.getForwardState()
		if webAddr == "" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			host := strings.Split(r.Host, ":")[0]
			if host == "" {
				host = "127.0.0.1"
			}
			_, _ = fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><title>Router Not Paired</title></head>
<body style="font-family:system-ui,sans-serif;background:#0f172a;color:#e2e8f0;display:flex;align-items:center;justify-content:center;min-height:100vh;margin:0">
<div style="background:#1e293b;padding:32px;border-radius:14px;max-width:460px;text-align:center;border:1px solid #334155">
<h2 style="margin-top:0">尚未配對 ASUS Router</h2>
<p style="color:#94a3b8">請先回到 Console 管理介面完成 Orphe-Core 雙向配對後，再開啟路由器管理介面。</p>
<a href="http://%s:%s/" style="display:inline-block;margin-top:12px;padding:10px 18px;background:#3b82f6;color:#fff;text-decoration:none;border-radius:8px;font-weight:600">返回 Console UI</a>
</div></body></html>`, host, a.portalPort)
			return
		}

		clientHost := r.Host
		targetURL := &url.URL{
			Scheme: "http",
			Host:   webAddr,
		}

		proxy := httputil.NewSingleHostReverseProxy(targetURL)
		proxy.Transport = transport
		origDirector := proxy.Director
		proxy.Director = func(req *http.Request) {
			origDirector(req)
			req.Host = a.routerHost
			if origin := req.Header.Get("Origin"); origin != "" {
				req.Header.Set("Origin", "http://"+a.routerHost)
			}
			if ref := req.Header.Get("Referer"); ref != "" {
				if u, err := url.Parse(ref); err == nil {
					u.Scheme = "http"
					u.Host = a.routerHost
					req.Header.Set("Referer", u.String())
				}
			}
		}
		proxy.ModifyResponse = func(resp *http.Response) error {
			if loc := resp.Header.Get("Location"); loc != "" {
				if u, err := url.Parse(loc); err == nil && (u.Host == a.routerHost || u.Host == webAddr) {
					u.Scheme = "http"
					u.Host = clientHost
					resp.Header.Set("Location", u.String())
				}
			}
			return nil
		}
		proxy.ErrorHandler = func(rw http.ResponseWriter, req *http.Request, err error) {
			rw.Header().Set("Content-Type", "text/html; charset=utf-8")
			rw.WriteHeader(http.StatusBadGateway)
			_, _ = fmt.Fprintf(rw, `<!doctype html><html><head><meta charset="utf-8"><title>Tunnel Error</title></head>
<body style="font-family:system-ui,sans-serif;background:#0f172a;color:#e2e8f0;padding:40px">
<h2>無法透過 Orphe-Core 通道連線至 ASUS Router Web UI</h2>
<p style="color:#f87171">%v</p>
<p style="color:#94a3b8">請確認路由器端的 <code>router-agent</code> 已啟動，且雙方已完成配對與 ACL 授權。</p>
</body></html>`, err)
		}
		proxy.ServeHTTP(w, r)
	})
}
