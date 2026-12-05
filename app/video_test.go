package main

import (
	"archive/zip"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsAdURL(t *testing.T) {
	ads := []string{
		"https://pubads.g.doubleclick.net/gampad/ads?x=1",
		"https://imasdk.googleapis.com/js/sdkloader/ima3.js",
		"https://cdn.example.com/video/preroll_ad.mp4",
		"https://cdn.example.com/ads/spot30.mp4",
		"https://cdn.example.com/v/clip.mp4?adformat=video",
		"https://rr1.googlevideo.com/videoplayback?id=1&ctier=A&itag=18",
		"https://ads.example.com/v.mp4",
		"https://static.adsrvr.org/x.mp4",
		"https://example.com/vast/tag.xml",
	}
	for _, u := range ads {
		if !isAdURL(u) {
			t.Errorf("should be an ad: %s", u)
		}
	}
	real := []string{
		"https://www.youtube.com/watch?v=jNQXAC9IVRw",
		"https://rr1---sn.googlevideo.com/videoplayback?id=1&ctier=L&itag=18",
		"https://cdn.example.com/videos/shadow-of-the-colossus.mp4",
		"https://cdn.example.com/upload/header.mp4",
		"https://example.com/downloads/load.mp4",
		"https://vimeo.com/76979871",
		"https://example.com/readme/advanced-course.mp4",
	}
	for _, u := range real {
		if isAdURL(u) {
			t.Errorf("should NOT be an ad: %s", u)
		}
	}
}

func TestBuildOptions(t *testing.T) {
	info := ytInfo{Duration: 100, Formats: []ytFormat{
		{FormatID: "18", Ext: "mp4", Height: 360, VCodec: "avc1", ACodec: "mp4a", TBR: 500},
		{FormatID: "137", Ext: "mp4", Height: 1080, VCodec: "avc1", ACodec: "none", TBR: 4000},
		{FormatID: "136", Ext: "mp4", Height: 720, VCodec: "avc1", ACodec: "none", TBR: 2000},
		{FormatID: "140", Ext: "m4a", VCodec: "none", ACodec: "mp4a", TBR: 128},
		{FormatID: "sb0", Ext: "mhtml", Height: 90, VCodec: "avc1", ACodec: "none", Protocol: "mhtml"},
	}}
	with := buildOptions(info, true)
	var ids []string
	for _, o := range with {
		ids = append(ids, o.ID)
	}
	if strings.Join(ids, ",") != "h1080,h720,h360,audio" {
		t.Fatalf("with ffmpeg: %v", ids)
	}
	if !with[0].Merge || with[2].Merge {
		t.Fatalf("merge flags wrong: %+v", with)
	}
	if with[0].Size != int64(4000*1000/8*100)+int64(128*1000/8*100) {
		t.Fatalf("size %d", with[0].Size)
	}
	without := buildOptions(info, false)
	ids = nil
	for _, o := range without {
		ids = append(ids, o.ID)
	}
	if strings.Join(ids, ",") != "h360,audio" {
		t.Fatalf("without ffmpeg: %v", ids)
	}
}

func TestFormatSelector(t *testing.T) {
	if s := formatSelector("h720", true); s != "bv*[height<=720]+ba/b[height<=720]/b" {
		t.Fatal(s)
	}
	if s := formatSelector("h720", false); strings.Contains(s, "+") {
		t.Fatal("no ffmpeg must not merge: " + s)
	}
	if formatSelector("audio", true) != "ba/b" || formatSelector("weird; rm -rf", true) != "bv*+ba/b" {
		t.Fatal("selector")
	}
}

func TestEntryIsAd(t *testing.T) {
	if !entryIsAd(&ytInfo{URL: "https://cdn.x.com/preroll_ad.mp4"}) {
		t.Fatal("ad url")
	}
	if !entryIsAd(&ytInfo{ID: "ad-1", URL: "https://cdn.x.com/a.mp4"}) {
		t.Fatal("ad id")
	}
	if entryIsAd(&ytInfo{ID: "main-2", URL: "https://cdn.x.com/a.mp4"}) {
		t.Fatal("real video flagged")
	}
}

func TestExtractFromZip(t *testing.T) {
	dir := t.TempDir()
	zp := filepath.Join(dir, "f.zip")
	f, _ := os.Create(zp)
	zw := zip.NewWriter(f)
	w, _ := zw.Create("ffmpeg-master/bin/ffmpeg.exe")
	w.Write([]byte("EXE"))
	zw.Close()
	f.Close()
	dst := filepath.Join(dir, "ffmpeg.exe")
	if err := extractFromZip(zp, "bin/ffmpeg.exe", dst); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "EXE" {
		t.Fatal("content")
	}
	if extractFromZip(zp, "bin/nothing.exe", dst) == nil {
		t.Fatal("missing entry should fail")
	}
}

func TestAddVideoRejectsAdsAndBadURLs(t *testing.T) {
	m := newMgr(t)
	for _, u := range []string{"ftp://x/y.mp4", "javascript:alert(1)", "https://pubads.g.doubleclick.net/v.mp4", "https://cdn.x.com/preroll_ad.mp4"} {
		if _, err := m.AddVideo(u, "", "best", "t", 0, 0); err == nil {
			t.Errorf("accepted %s", u)
		}
	}
}

// Real yt-dlp against a local page with an ad player and a main player. Skipped without yt-dlp and ffmpeg.
func TestVideoPageSkipsAd(t *testing.T) {
	ytdlp, err := exec.LookPath("yt-dlp")
	ff, err2 := exec.LookPath("ffmpeg")
	if err != nil || err2 != nil {
		t.Skip("yt-dlp or ffmpeg not installed")
	}
	t.Setenv("ADHAMGET_YTDLP", ytdlp)
	t.Setenv("HOME", t.TempDir())
	site := t.TempDir()
	for _, n := range []string{"main.mp4", "preroll_ad.mp4"} {
		dur := "3"
		if n == "main.mp4" {
			dur = "5"
		}
		out, e := exec.Command(ff, "-loglevel", "error", "-y", "-f", "lavfi", "-i", "testsrc=duration="+dur+":size=320x180:rate=25",
			"-f", "lavfi", "-i", "sine=duration="+dur, "-c:v", "libx264", "-c:a", "aac", "-pix_fmt", "yuv420p", filepath.Join(site, n)).CombinedOutput()
		if e != nil {
			t.Fatalf("ffmpeg: %v %s", e, out)
		}
	}
	os.WriteFile(filepath.Join(site, "page.html"), []byte(`<html><title>T</title><body><div class="ima-ad-container"><video src="/preroll_ad.mp4"></video></div><video src="/main.mp4"></video></body></html>`), 0o644)
	srv := httptest.NewServer(http.FileServer(http.Dir(site)))
	defer srv.Close()
	m := newMgr(t)
	info, err := m.Probe(context.Background(), srv.URL+"/page.html", "")
	if err != nil {
		t.Fatal(err)
	}
	if info.AdsSkipped != 1 || len(info.Others) != 0 || info.Entry != 2 {
		t.Fatalf("ad not skipped: %+v", info)
	}
	d, err := m.AddVideo(info.PageURL, "", "best", info.Title, 0, info.Entry)
	if err != nil {
		t.Fatal(err)
	}
	m.Wait(d)
	v := d.View()
	if v.State != "done" {
		t.Fatalf("state %s err %s", v.State, v.Err)
	}
	if !strings.Contains(v.Name, "main") && !strings.Contains(v.Name, "-2") {
		t.Logf("file name %s", v.Name)
	}
	out, _ := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", d.Path()).Output()
	if !strings.HasPrefix(strings.TrimSpace(string(out)), "5.") {
		t.Fatalf("downloaded the wrong clip, duration %q (main is 5s, ad is 3s)", out)
	}
}

func TestHTTPGetFileProgressAndErrors(t *testing.T) {
	body := strings.Repeat("x", 300000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/short" { // promises more bytes than it sends
			w.Header().Set("Content-Length", "1000")
			w.Write([]byte("abc"))
			return
		}
		w.Write([]byte(body))
	}))
	defer srv.Close()
	dir := t.TempDir()
	var last int64
	if err := httpGetFile(context.Background(), srv.URL+"/ok", filepath.Join(dir, "a"), func(d, tot int64) { last = d }); err != nil {
		t.Fatal(err)
	}
	if last != int64(len(body)) {
		t.Fatalf("progress ended at %d", last)
	}
	if httpGetFile(context.Background(), srv.URL+"/missing", filepath.Join(dir, "b"), nil) == nil {
		t.Fatal("404 must fail")
	}
	if httpGetFile(context.Background(), srv.URL+"/short", filepath.Join(dir, "c"), nil) == nil {
		t.Fatal("truncated body must fail")
	}
	if fileExists(filepath.Join(dir, "c")) {
		t.Fatal("partial file left behind")
	}
}
