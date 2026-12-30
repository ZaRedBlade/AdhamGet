package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const Port = 6412

var lastUI int64 // unix seconds of last UI poll

// The window is native. The engine calls these hooks and the UI fills them in;
// without a window (-nogui, or a system without the native UI) they do nothing.
var (
	showDownloadWindowHook = func(id string) {}
	raiseMainHook          = func() {}
)

var winMu sync.Mutex
var winSeen = map[string]int64{} // download id -> unix seconds of the last poll from its window

// showDownloadWindow opens the per-download window unless one is already polling.
func showDownloadWindow(id string) {
	winMu.Lock()
	seen := winSeen[id]
	winMu.Unlock()
	if time.Now().Unix()-seen <= 3 {
		return
	}
	winMu.Lock()
	winSeen[id] = time.Now().Unix() // stop double opens while the window starts
	winMu.Unlock()
	logInfo("open download window id=%s", id)
	showDownloadWindowHook(id)
}

// raiseMain brings the main window forward, e.g. when a link arrives.
func raiseMain() { raiseMainHook() }

// raiseExisting asks the AdhamGet already running on this port to show its window.
func raiseExisting() {
	req, err := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/api/action", Port), strings.NewReader(`{"action":"show"}`))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-AdhamGet", "1")
	c := &http.Client{Timeout: 2 * time.Second}
	if resp, err := c.Do(req); err == nil {
		resp.Body.Close()
	}
}

func NewServer(m *Manager) http.Handler {
	mux := http.NewServeMux()
	// There is no web page any more: the window is native. This only tells a
	// browser (or curl) that the program is alive.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintf(w, "AdhamGet %s: the window is the program itself. The browser extension uses this local API.\n", Version)
	})
	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"app": "AdhamGet", "version": Version})
	})
	mux.HandleFunc("/api/list", func(w http.ResponseWriter, r *http.Request) {
		atomic.StoreInt64(&lastUI, time.Now().Unix())
		var out []View
		for _, d := range m.List() {
			out = append(out, d.View())
		}
		if out == nil {
			out = []View{}
		}
		writeJSON(w, map[string]any{"items": out, "settings": m.Settings(), "version": Version})
	})
	mux.HandleFunc("/api/item", func(w http.ResponseWriter, r *http.Request) {
		d := m.Get(r.URL.Query().Get("id"))
		if d == nil {
			http.Error(w, "not found", 404)
			return
		}
		winMu.Lock()
		winSeen[d.ID] = time.Now().Unix()
		winMu.Unlock()
		writeJSON(w, map[string]any{"item": d.View(), "settings": m.Settings()})
	})
	mux.HandleFunc("/api/settings", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			var s Settings
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&s) != nil {
				http.Error(w, "bad json", 400)
				return
			}
			m.SetSettings(s)
		}
		writeJSON(w, m.Settings())
	})
	mux.HandleFunc("/api/add", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			URL     string   `json:"url"`
			URLs    []string `json:"urls"`
			Referer string   `json:"referer"`
			Conns   int      `json:"conns"`
			Show    bool     `json:"show"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req) != nil {
			http.Error(w, "bad json", 400)
			return
		}
		if req.URL != "" {
			req.URLs = append(req.URLs, req.URL)
		}
		var ids []string
		for _, u := range req.URLs {
			d, err := m.Add(u, req.Referer, req.Conns)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			ids = append(ids, d.ID)
		}
		if req.Show {
			go raiseMain()
		}
		if m.Settings().Popup != "off" && len(ids) <= 5 {
			for _, id := range ids {
				go showDownloadWindow(id)
			}
		}
		writeJSON(w, map[string]any{"ok": true, "ids": ids})
	})
	mux.HandleFunc("/api/video/probe", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			URL     string `json:"url"`
			Referer string `json:"referer"`
		}
		if r.Method != "POST" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req) != nil {
			http.Error(w, "bad json", 400)
			return
		}
		info, err := m.Probe(r.Context(), req.URL, req.Referer)
		if err != nil {
			logWarn("video probe failed url=%s err=%v", sanitizeURL(req.URL), err)
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, info)
	})
	mux.HandleFunc("/api/video/add", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			URL     string `json:"url"`
			Referer string `json:"referer"`
			Format  string `json:"format"`
			Title   string `json:"title"`
			Size    int64  `json:"size"`
			Entry   int    `json:"entry"`
			Show    bool   `json:"show"`
		}
		if r.Method != "POST" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req) != nil {
			http.Error(w, "bad json", 400)
			return
		}
		if req.Format == "" {
			req.Format = "best"
		}
		d, err := m.AddVideo(req.URL, req.Referer, req.Format, req.Title, req.Size, req.Entry)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if req.Show {
			go raiseMain()
		}
		if m.Settings().Popup != "off" {
			go showDownloadWindow(d.ID)
		}
		writeJSON(w, map[string]any{"ok": true, "ids": []string{d.ID}})
	})
	mux.HandleFunc("/api/action", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID, Action string
			URL        string
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req) != nil {
			http.Error(w, "bad json", 400)
			return
		}
		switch req.Action {
		case "pause":
			m.Pause(req.ID)
		case "resume":
			m.Resume(req.ID)
		case "remove":
			m.Remove(req.ID, false)
		case "delete":
			m.Remove(req.ID, true)
		case "seturl":
			if err := m.UpdateURL(req.ID, req.URL, ""); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
		case "window":
			if d := m.Get(req.ID); d != nil {
				go showDownloadWindow(d.ID)
			}
		case "folder":
			if d := m.Get(req.ID); d != nil {
				openFolder(d.Dir, d.Path())
			}
		case "open":
			if d := m.Get(req.ID); d != nil {
				d.mu.Lock()
				done := d.State == "done"
				d.mu.Unlock()
				if done {
					openFile(d.Path())
				}
			}
		case "show":
			raiseMain()
		case "pauseall", "resumeall":
			for _, d := range m.List() {
				if req.Action == "pauseall" {
					m.Pause(d.ID)
				} else {
					m.Resume(d.ID)
				}
			}
		case "clear":
			for _, d := range m.List() {
				d.mu.Lock()
				done := d.State == "done"
				d.mu.Unlock()
				if done {
					m.Remove(d.ID, false)
				}
			}
		default:
			http.Error(w, "unknown action", 400)
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	})
	return guard(mux)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

// guard: only loopback Host names (anti DNS-rebinding); API writes need the
// X-AdhamGet header; cross-origin calls are only allowed from Chrome extensions.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Host
		if hh, _, err := net.SplitHostPort(h); err == nil {
			h = hh
		}
		if h != "127.0.0.1" && h != "localhost" {
			logWarn("blocked request: bad host %q path=%s", r.Host, r.URL.Path)
			http.Error(w, "forbidden host", 403)
			return
		}
		origin := r.Header.Get("Origin")
		self := origin == fmt.Sprintf("http://127.0.0.1:%d", Port) || origin == fmt.Sprintf("http://localhost:%d", Port)
		ext := strings.HasPrefix(origin, "chrome-extension://") || strings.HasPrefix(origin, "moz-extension://") || strings.HasPrefix(origin, "extension://")
		if ext {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-AdhamGet")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Private-Network", "true")
			w.Header().Set("Vary", "Origin")
			if r.Method == "OPTIONS" {
				w.WriteHeader(204)
				return
			}
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Method == "POST" {
			if r.Header.Get("X-AdhamGet") != "1" || (origin != "" && !self && !ext) {
				logWarn("blocked write request path=%s origin=%q", r.URL.Path, origin)
				http.Error(w, "forbidden", 403)
				return
			}
		}
		if origin != "" && !self && !ext && strings.HasPrefix(r.URL.Path, "/api/") {
			http.Error(w, "forbidden", 403)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func uiURL() string { return fmt.Sprintf("http://127.0.0.1:%d/", Port) }

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }
