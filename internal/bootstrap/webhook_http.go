package bootstrap

import (
	core "github.com/engigu/baihu-panel/internal/webhook"
	"net/http"
	"os"
	"time"
)

// Apply a body deadline to Hook requests without restricting large script uploads or WebSockets.
func (a *App) runHTTP(addr string) error {
	if os.Getenv("BH_WEBHOOK_ENABLED") != "true" {
		return a.Router.Run(addr)
	}
	prefix := a.Config.Server.URLPrefix
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hook, valid := core.HookPath(r.URL.Path, prefix)
		if hook && !valid {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"error":"not_found"}`))
			return
		}
		if hook {
			controller := http.NewResponseController(w)
			if e := controller.SetReadDeadline(time.Now().Add(10 * time.Second)); e != nil {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Cache-Control", "no-store")
				w.WriteHeader(503)
				_, _ = w.Write([]byte(`{"error":"read_deadline_unavailable"}`))
				return
			}
			defer controller.SetReadDeadline(time.Time{})
		}
		a.Router.ServeHTTP(w, r)
	})
	server := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	return server.ListenAndServe()
}
