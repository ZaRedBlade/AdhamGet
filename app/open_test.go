package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// AdhamGet is open source: it must open with no key, no device code and no
// activation page. These tests hold that in place.
func TestOpensWithoutAnyKey(t *testing.T) {
	m := newMgr(t)
	srv := httptest.NewServer(NewServer(m))
	defer srv.Close()
	for _, path := range []string{"/", "/api/list", "/api/ping"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("%s answered %d with no key", path, resp.StatusCode)
		}
	}
}

// The window is native now: the old web page must not come back.
func TestNoWebPage(t *testing.T) {
	m := newMgr(t)
	srv := httptest.NewServer(NewServer(m))
	defer srv.Close()
	for _, path := range []string{"/index.html", "/app.js", "/app.css", "/dl.html"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("%s answers %d: a web page is being served again", path, resp.StatusCode)
		}
	}
}

func TestNoActivationRoutes(t *testing.T) {
	m := newMgr(t)
	srv := httptest.NewServer(NewServer(m))
	defer srv.Close()
	for _, path := range []string{"/activate", "/api/licence", "/api/licence/activate"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("%s still answers %d - the activation lock is back", path, resp.StatusCode)
		}
	}
}
