package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// captures the download ids the engine asks the window to open
func captureWindows(t *testing.T) func() []string {
	winMu.Lock()
	winSeen = map[string]int64{}
	winMu.Unlock()
	var mu sync.Mutex
	var ids []string
	old := showDownloadWindowHook
	showDownloadWindowHook = func(id string) { mu.Lock(); ids = append(ids, id); mu.Unlock() }
	t.Cleanup(func() {
		showDownloadWindowHook = old
		winMu.Lock()
		winSeen = map[string]int64{}
		winMu.Unlock()
	})
	return func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), ids...) }
}

func TestDownloadWindowAndItemAPI(t *testing.T) {
	get := captureWindows(t)
	data := mkData(3<<20 + 77)
	var hits, ranged int32
	files := rangeServer(data, 5*time.Millisecond, 0, 0, &hits, &ranged)
	defer files.Close()
	m := newMgr(t)
	api := httptest.NewServer(NewServer(m))
	defer api.Close()

	post := func(path, body string) {
		req, _ := http.NewRequest("POST", api.URL+path, strings.NewReader(body))
		req.Header.Set("X-AdhamGet", "1")
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("%s: %v %v", path, err, resp)
		}
		resp.Body.Close()
	}
	post("/api/add", `{"url":"`+files.URL+`/a.bin","conns":4}`)
	time.Sleep(300 * time.Millisecond)
	w := get()
	if len(w) != 1 {
		t.Fatalf("expected one download window, got %v", w)
	}
	id := w[0]

	// item API: size, received, speed and per-connection parts
	var out struct{ Item View }
	for i := 0; i < 100; i++ {
		resp, err := http.Get(api.URL + "/api/item?id=" + id)
		if err != nil {
			t.Fatal(err)
		}
		json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()
		if out.Item.State == "done" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	v := out.Item
	if v.State != "done" || v.Size != int64(len(data)) || v.Received != v.Size || len(v.Segs) != 4 {
		t.Fatalf("bad item view: %+v", v)
	}
	if resp, _ := http.Get(api.URL + "/api/item?id=nope"); resp.StatusCode != 404 {
		t.Fatalf("unknown id should be 404, got %d", resp.StatusCode)
	}

	// asking for the same window again does not open a second one
	post("/api/action", `{"id":"`+id+`","action":"window"}`)
	time.Sleep(100 * time.Millisecond)
	if n := len(get()); n != 1 {
		t.Fatalf("window opened twice: %v", get())
	}

	// the setting turns the popup off
	post("/api/settings", `{"popup":"off"}`)
	post("/api/add", `{"url":"`+files.URL+`/b.bin"}`)
	time.Sleep(200 * time.Millisecond)
	if n := len(get()); n != 1 {
		t.Fatalf("popup=off still opened a window: %v", get())
	}
}

// A link from the browser extension must bring the window up, not open a web page.
func TestShowRaisesWindow(t *testing.T) {
	var mu sync.Mutex
	raised := 0
	old := raiseMainHook
	raiseMainHook = func() { mu.Lock(); raised++; mu.Unlock() }
	t.Cleanup(func() { raiseMainHook = old })

	m := newMgr(t)
	api := httptest.NewServer(NewServer(m))
	defer api.Close()
	data := mkData(1024)
	files := rangeServer(data, 0, 0, 0, new(int32), new(int32))
	defer files.Close()

	req, _ := http.NewRequest("POST", api.URL+"/api/add", strings.NewReader(`{"url":"`+files.URL+`/c.bin","show":true}`))
	req.Header.Set("X-AdhamGet", "1")
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	time.Sleep(200 * time.Millisecond)
	mu.Lock()
	n := raised
	mu.Unlock()
	if n == 0 {
		t.Fatal("a link with show=true did not raise the window")
	}
}
