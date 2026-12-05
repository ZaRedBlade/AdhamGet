package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Video downloads. Pages (YouTube and about a thousand other sites) are resolved by yt-dlp,
// which reads the page's real player data, so the video offered is the real one and never
// an ad creative. Direct media links (mp4, webm, m3u8, mpd) go through the same path.

// ---- ad filtering -------------------------------------------------------

var adHosts = []string{
	"doubleclick.net", "googlesyndication.com", "googleadservices.com", "imasdk.googleapis.com",
	"pagead2.googlesyndication.com", "2mdn.net", "adnxs.com", "moatads.com", "spotxchange.com",
	"spotx.tv", "springserve.com", "adsrvr.org", "smartadserver.com", "fwmrm.net", "innovid.com",
	"teads.tv", "pubmatic.com", "rubiconproject.com", "openx.net", "serving-sys.com", "adform.net",
	"videoplaza.tv", "advertising.com", "adition.com", "criteo.com", "taboola.com", "outbrain.com",
	"yieldmo.com", "tremorhub.com", "bidswitch.net", "connatix.com", "primis.tech", "vidazoo.com",
	"jwpltx.com", "adcolony.com", "unityads.unity3d.com", "applovin.com", "vungle.com", "mgid.com",
}

var (
	adPathRe  = regexp.MustCompile(`(?i)(^|[/_.\-~])(ads?|adv|advert|adverts|advertisement|adserver|preroll|pre-roll|midroll|mid-roll|postroll|vast|vmap|sponsor|sponsored|commercial)([/_.\-~]|$)|/pagead/|/ima3|/instream/ad`)
	adQueryRe = regexp.MustCompile(`(?i)[?&](ad_?type|ad_?format|adformat|ad_?unit|ad_?id|adid|adtagurl|advertising_?id|vast|vpaid|oad|ad_?break|ad_?position|ad_?cue)=|[?&]ctier=A\b|[?&]adsid=`)
)

// isAdURL reports whether a media or page URL looks like an ad creative or ad server.
func isAdURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, h := range adHosts {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	if strings.HasPrefix(host, "ads.") || strings.HasPrefix(host, "adserver.") || strings.HasPrefix(host, "ad.") {
		return true
	}
	if adPathRe.MatchString(u.Path) {
		return true
	}
	return adQueryRe.MatchString("?" + u.RawQuery)
}

// ---- tools: yt-dlp and ffmpeg ------------------------------------------

var toolMu sync.Mutex

func exeName(n string) string {
	if runtime.GOOS == "windows" {
		return n + ".exe"
	}
	return n
}

// findTool looks next to the app, in the data folder's bin directory, then on PATH.
func findTool(name, envVar, dataDir string) string {
	if p := os.Getenv(envVar); p != "" && fileExists(p) {
		return p
	}
	if ex, err := os.Executable(); err == nil {
		if p := filepath.Join(filepath.Dir(ex), exeName(name)); fileExists(p) {
			return p
		}
	}
	if p := filepath.Join(dataDir, "bin", exeName(name)); fileExists(p) {
		return p
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return ""
}

func ytdlpURL() string {
	base := "https://github.com/yt-dlp/yt-dlp/releases/latest/download/"
	switch runtime.GOOS {
	case "windows":
		return base + "yt-dlp.exe"
	case "darwin":
		return base + "yt-dlp_macos"
	}
	return base + "yt-dlp_linux"
}

// progressWriter reports bytes copied so the UI can show that a first-run download is moving.
type progressWriter struct {
	n, total int64
	on       func(done, total int64)
}

func (p *progressWriter) Write(b []byte) (int, error) {
	p.n += int64(len(b))
	if p.on != nil {
		p.on(p.n, p.total)
	}
	return len(b), nil
}

// httpGetFile downloads src to dst. It goes through the system proxy from the environment and
// gives up when the connection stalls (no data for 60 s), not when the link is merely slow.
func httpGetFile(ctx context.Context, src, dst string, on func(done, total int64)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", src, nil)
	req.Header.Set("User-Agent", "AdhamGet/"+Version)
	c := &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, TLSHandshakeTimeout: 30 * time.Second, ResponseHeaderTimeout: 60 * time.Second}}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("download of %s failed: HTTP %d", filepath.Base(dst), resp.StatusCode)
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	stall := time.AfterFunc(60*time.Second, cancel)
	defer stall.Stop()
	pw := &progressWriter{total: resp.ContentLength, on: func(d, t int64) {
		stall.Reset(60 * time.Second)
		if on != nil {
			on(d, t)
		}
	}}
	if _, err := io.Copy(io.MultiWriter(f, pw), resp.Body); err != nil {
		f.Close()
		os.Remove(dst)
		if ctx.Err() != nil {
			return errors.New("the connection stalled while downloading " + filepath.Base(dst))
		}
		return err
	}
	if resp.ContentLength > 0 && pw.n != resp.ContentLength {
		f.Close()
		os.Remove(dst)
		return errors.New("incomplete download of " + filepath.Base(dst))
	}
	return f.Close()
}

// noteProgress turns byte counts into a short bilingual status line.
func noteProgress(set func(string), what string) func(done, total int64) {
	if set == nil {
		return nil
	}
	var last int64
	return func(done, total int64) {
		pct := int64(-1)
		if total > 0 {
			pct = done * 100 / total
		}
		if pct == last && pct >= 0 {
			return
		}
		last = pct
		if pct >= 0 {
			set(fmt.Sprintf("تحضير %s (أول مرة فقط) / Preparing %s (first time only) %d%%", what, what, pct))
		} else {
			set(fmt.Sprintf("تحضير %s (أول مرة فقط) / Preparing %s (first time only) %d MB", what, what, done>>20))
		}
	}
}

// ensureYtdlp returns the yt-dlp path, downloading the official standalone build on first use.
func (m *Manager) ensureYtdlp(ctx context.Context, note func(string)) (string, error) {
	toolMu.Lock()
	defer toolMu.Unlock()
	if p := findTool("yt-dlp", "ADHAMGET_YTDLP", m.dataDir); p != "" {
		return p, nil
	}
	bin := filepath.Join(m.dataDir, "bin")
	os.MkdirAll(bin, 0o755)
	dst := filepath.Join(bin, exeName("yt-dlp"))
	logInfo("downloading yt-dlp from %s", ytdlpURL())
	if err := httpGetFile(ctx, ytdlpURL(), dst+".tmp", noteProgress(note, "yt-dlp")); err != nil {
		return "", fmt.Errorf("yt-dlp is missing and could not be downloaded: %v", err)
	}
	if st, e := os.Stat(dst + ".tmp"); e != nil || st.Size() < 5<<20 {
		os.Remove(dst + ".tmp")
		return "", errors.New("yt-dlp download looks incomplete, check the connection and try again")
	}
	os.Chmod(dst+".tmp", 0o755)
	if err := os.Rename(dst+".tmp", dst); err != nil {
		return "", err
	}
	return dst, nil
}

// ffmpegPath returns ffmpeg when present. On Windows it can be fetched once (see ensureFFmpeg).
func (m *Manager) ffmpegPath() string { return findTool("ffmpeg", "ADHAMGET_FFMPEG", m.dataDir) }

// ffmpeg builds for Windows, about 120 MB and 180 MB zips; the first that works is used.
var ffmpegWinZips = []string{
	"https://www.gyan.dev/ffmpeg/builds/ffmpeg-release-essentials.zip",
	"https://github.com/BtbN/FFmpeg-Builds/releases/download/latest/ffmpeg-master-latest-win64-lgpl.zip",
}

// ensureFFmpeg downloads ffmpeg.exe on Windows if it is not installed. Other systems must install it.
func (m *Manager) ensureFFmpeg(ctx context.Context, note func(string)) string {
	if p := m.ffmpegPath(); p != "" {
		return p
	}
	if runtime.GOOS != "windows" {
		return ""
	}
	toolMu.Lock()
	defer toolMu.Unlock()
	bin := filepath.Join(m.dataDir, "bin")
	os.MkdirAll(bin, 0o755)
	zp := filepath.Join(bin, "ffmpeg.zip.tmp")
	logInfo("downloading ffmpeg for merging video and audio")
	var gerr error
	for _, src := range ffmpegWinZips {
		if gerr = httpGetFile(ctx, src, zp, noteProgress(note, "ffmpeg")); gerr == nil {
			break
		}
		logWarn("ffmpeg download from %s failed: %v", src, gerr)
		if ctx.Err() != nil {
			return ""
		}
	}
	if gerr != nil {
		return ""
	}
	defer os.Remove(zp)
	if err := extractFromZip(zp, "bin/ffmpeg.exe", filepath.Join(bin, "ffmpeg.exe")); err != nil {
		logWarn("ffmpeg unpack failed: %v", err)
		return ""
	}
	return filepath.Join(bin, "ffmpeg.exe")
}

// extractFromZip copies the first entry whose name ends with suffix to dst.
func extractFromZip(zipPath, suffix, dst string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, suffix) {
			rc, err := f.Open()
			if err != nil {
				return err
			}
			defer rc.Close()
			out, err := os.Create(dst + ".tmp")
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, rc); err != nil {
				out.Close()
				return err
			}
			out.Close()
			return os.Rename(dst+".tmp", dst)
		}
	}
	return errors.New("entry not found in zip: " + suffix)
}

// ---- probe --------------------------------------------------------------

type VideoOption struct {
	ID          string `json:"id"` // best, audio, or h<height>
	Label       string `json:"label"`
	Height      int    `json:"height"`
	Size        int64  `json:"size"`  // approximate bytes, 0 unknown
	Merge       bool   `json:"merge"` // needs ffmpeg to join video and audio
	Ext         string `json:"ext"`
	VideoFormat string `json:"-"`
}

type VideoInfo struct {
	Title      string        `json:"title"`
	Duration   float64       `json:"duration"`
	Thumbnail  string        `json:"thumbnail"`
	Uploader   string        `json:"uploader"`
	Site       string        `json:"site"`
	Live       bool          `json:"live"`
	FFmpeg     bool          `json:"ffmpeg"`
	Options    []VideoOption `json:"options"`
	PageURL    string        `json:"url"`
	Entry      int           `json:"entry"`            // 1-based item on a page with several videos, 0 for a single video
	Others     []*VideoInfo  `json:"others,omitempty"` // other real videos on the same page
	MaybeAd    bool          `json:"maybeAd,omitempty"`
	AdsSkipped int           `json:"adsSkipped,omitempty"`
}

type ytFormat struct {
	FormatID       string  `json:"format_id"`
	Ext            string  `json:"ext"`
	Height         int     `json:"height"`
	VCodec         string  `json:"vcodec"`
	ACodec         string  `json:"acodec"`
	Filesize       int64   `json:"filesize"`
	FilesizeApprox float64 `json:"filesize_approx"`
	TBR            float64 `json:"tbr"`
	Protocol       string  `json:"protocol"`
	URL            string  `json:"url"`
}

type ytInfo struct {
	Title         string     `json:"title"`
	Duration      float64    `json:"duration"`
	Thumbnail     string     `json:"thumbnail"`
	Uploader      string     `json:"uploader"`
	Extractor     string     `json:"extractor_key"`
	IsLive        bool       `json:"is_live"`
	Formats       []ytFormat `json:"formats"`
	WebpageURL    string     `json:"webpage_url"`
	Type          string     `json:"_type"`
	ID            string     `json:"id"`
	URL           string     `json:"url"`
	Entries       []*ytInfo  `json:"entries"`
	PlaylistIndex int        `json:"playlist_index"`
}

// entryIsAd decides whether a video found on a page is an ad creative: its address, any of
// its stream addresses, or its id/title points at an ad server or ad path.
func entryIsAd(e *ytInfo) bool {
	if isAdURL(e.URL) || isAdURL(e.WebpageURL) {
		return true
	}
	for _, f := range e.Formats {
		if f.URL != "" && isAdURL(f.URL) {
			return true
		}
	}
	return adPathRe.MatchString("/" + e.ID + "/")
}

func (f ytFormat) size(dur float64) int64 {
	if f.Filesize > 0 {
		return f.Filesize
	}
	if f.FilesizeApprox > 0 {
		return int64(f.FilesizeApprox)
	}
	if f.TBR > 0 && dur > 0 {
		return int64(f.TBR * 1000 / 8 * dur)
	}
	return 0
}

func hasV(f ytFormat) bool { return f.VCodec != "" && f.VCodec != "none" }
func hasA(f ytFormat) bool { return f.ACodec != "" && f.ACodec != "none" }

// buildOptions turns yt-dlp's format list into quality choices. Without ffmpeg only
// formats that already contain video and audio are offered, so every choice really works.
func buildOptions(info ytInfo, ffmpeg bool) []VideoOption {
	type best struct {
		f     ytFormat
		muxed bool
	}
	byH := map[int]best{}
	var audioSize int64
	var bestA ytFormat
	for _, f := range info.Formats {
		if f.Protocol == "mhtml" || strings.HasPrefix(f.Protocol, "rtsp") {
			continue
		}
		if hasA(f) && !hasV(f) && f.TBR >= bestA.TBR {
			bestA = f
		}
	}
	audioSize = bestA.size(info.Duration)
	for _, f := range info.Formats {
		if f.Protocol == "mhtml" || !hasV(f) || f.Height <= 0 {
			continue
		}
		muxed := hasA(f)
		if !muxed && !ffmpeg {
			continue
		}
		cur, ok := byH[f.Height]
		pref := func(x best) float64 { // prefer muxed when no ffmpeg; otherwise highest bitrate, mp4 slightly
			s := x.f.TBR
			if x.f.Ext == "mp4" {
				s += 0.001
			}
			return s
		}
		if !ok || pref(best{f, muxed}) > pref(cur) {
			byH[f.Height] = best{f, muxed}
		}
	}
	var hs []int
	for h := range byH {
		hs = append(hs, h)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(hs)))
	var out []VideoOption
	for i, h := range hs {
		b := byH[h]
		sz := b.f.size(info.Duration)
		if !b.muxed && sz > 0 {
			sz += audioSize
		}
		o := VideoOption{ID: "h" + strconv.Itoa(h), Label: strconv.Itoa(h) + "p", Height: h, Size: sz, Merge: !b.muxed, Ext: "mp4"}
		if i == 0 {
			o.Label += " (best)"
		}
		out = append(out, o)
	}
	if len(out) == 0 && len(info.Formats) > 0 {
		out = append(out, VideoOption{ID: "best", Label: "best", Ext: "mp4"})
	}
	if bestA.FormatID != "" {
		out = append(out, VideoOption{ID: "audio", Label: "audio only", Size: audioSize, Ext: bestA.Ext})
	}
	return out
}

// formatSelector maps a choice id to a yt-dlp -f expression.
func formatSelector(id string, ffmpeg bool) string {
	switch {
	case id == "audio":
		return "ba/b"
	case strings.HasPrefix(id, "h"):
		h, err := strconv.Atoi(id[1:])
		if err == nil && h > 0 {
			if ffmpeg {
				return fmt.Sprintf("bv*[height<=%d]+ba/b[height<=%d]/b", h, h)
			}
			return fmt.Sprintf("b[height<=%d][acodec!=none]/b[height<=%d]", h, h)
		}
	}
	if ffmpeg {
		return "bv*+ba/b"
	}
	return "b"
}

func validVideoURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("invalid url: only http/https links are supported")
	}
	return u.String(), nil
}

var browserNames = map[string]bool{"chrome": true, "edge": true, "firefox": true, "brave": true, "opera": true, "vivaldi": true, "chromium": true, "safari": true}

// baseArgs are the yt-dlp options shared by probe and download.
func (m *Manager) baseArgs(referer string) []string {
	a := []string{"--no-playlist", "--no-warnings", "--no-colors", "--ignore-config", "--no-exec"}
	if referer != "" {
		a = append(a, "--referer", referer)
	}
	if b := m.Settings().CookiesBrowser; browserNames[b] {
		a = append(a, "--cookies-from-browser", b)
	}
	if p := m.ffmpegPath(); p != "" {
		a = append(a, "--ffmpeg-location", p)
	}
	return a
}

// friendlyYtdlpError shortens yt-dlp's message and adds the common fix.
func friendlyYtdlpError(msg string) string {
	msg = strings.TrimSpace(msg)
	lines := strings.Split(msg, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.Contains(lines[i], "ERROR:") {
			msg = strings.TrimSpace(lines[i][strings.Index(lines[i], "ERROR:")+6:])
			break
		}
	}
	l := strings.ToLower(msg)
	switch {
	case strings.Contains(l, "not a bot") || strings.Contains(l, "sign in to confirm") || strings.Contains(l, "login required") || strings.Contains(l, "cookies"):
		msg += " — choose your browser under Settings > Browser cookies so the site sees you as logged in."
	case strings.Contains(l, "unsupported url"):
		msg = "no video found at this link"
	}
	if len(msg) > 300 {
		msg = msg[:300]
	}
	return msg
}

// Probe asks yt-dlp what the page offers and returns quality choices.
func (m *Manager) Probe(ctx context.Context, rawURL, referer string) (*VideoInfo, error) {
	u, err := validVideoURL(rawURL)
	if err != nil {
		return nil, err
	}
	if isAdURL(u) {
		return nil, errors.New("ignored: this link is an ad, not the video")
	}
	bin, err := m.ensureYtdlp(ctx, nil)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	args := append(m.baseArgs(referer), "-J", "--", u)
	cmd := exec.CommandContext(ctx, bin, args...)
	hidden(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, errors.New("timed out reading the video page")
		}
		return nil, errors.New(friendlyYtdlpError(stderr.String()))
	}
	var yi ytInfo
	if err := json.Unmarshal(stdout.Bytes(), &yi); err != nil {
		return nil, errors.New("could not read the video information")
	}
	ff := m.ffmpegPath() != "" || runtime.GOOS == "windows" // Windows fetches it on first merge
	mk := func(e *ytInfo, entry int) *VideoInfo {
		t := e.Title
		if t == "" {
			t = yi.Title
		}
		return &VideoInfo{Title: t, Duration: e.Duration, Thumbnail: e.Thumbnail, Uploader: e.Uploader, Site: yi.Extractor,
			Live: e.IsLive, FFmpeg: ff, PageURL: u, Options: buildOptions(*e, ff), Entry: entry}
	}
	var info *VideoInfo
	if yi.Type == "playlist" || yi.Type == "multi_video" {
		// A page with several players: drop ad creatives, offer the real video(s).
		var cands []*VideoInfo
		skipped := 0
		for i, e := range yi.Entries {
			if e == nil {
				continue
			}
			if entryIsAd(e) {
				skipped++
				continue
			}
			idx := e.PlaylistIndex
			if idx <= 0 {
				idx = i + 1
			}
			c := mk(e, idx)
			if len(c.Options) == 0 {
				continue
			}
			cands = append(cands, c)
		}
		if len(cands) == 0 {
			if skipped > 0 {
				return nil, errors.New("only ads were found on this page, no real video")
			}
			return nil, errors.New("no downloadable video found at this link")
		}
		// Without an ad marker, a clip of 30 seconds or less next to a much longer video is
		// probably an ad: it is kept but listed last and flagged.
		var longest float64
		for _, c := range cands {
			if c.Duration > longest {
				longest = c.Duration
			}
		}
		sort.SliceStable(cands, func(i, j int) bool {
			ai := len(cands) > 1 && cands[i].Duration > 0 && cands[i].Duration <= 30 && longest >= 3*cands[i].Duration
			aj := len(cands) > 1 && cands[j].Duration > 0 && cands[j].Duration <= 30 && longest >= 3*cands[j].Duration
			return !ai && aj
		})
		for _, c := range cands {
			if len(cands) > 1 && c.Duration > 0 && c.Duration <= 30 && longest >= 3*c.Duration {
				c.MaybeAd = true
			}
		}
		info = cands[0]
		info.Others = cands[1:]
		info.AdsSkipped = skipped
	} else {
		info = mk(&yi, 0)
	}
	if len(info.Options) == 0 {
		return nil, errors.New("no downloadable video found at this link")
	}
	logInfo("video probe site=%s options=%d others=%d adsSkipped=%d url=%s", yi.Extractor, len(info.Options), len(info.Others), info.AdsSkipped, sanitizeURL(u))
	return info, nil
}

// ---- download -----------------------------------------------------------

// AddVideo queues a video download. optID is one of the ids Probe returned.
func (m *Manager) AddVideo(rawURL, referer, optID, title string, size int64, entry int) (*Download, error) {
	u, err := validVideoURL(rawURL)
	if err != nil {
		return nil, err
	}
	if isAdURL(u) {
		return nil, errors.New("ignored: this link is an ad, not the video")
	}
	d := &Download{URL: u, Dir: m.Settings().Dir, Size: size, State: "queued", Added: time.Now(), Conns: 1,
		Referer: referer, Kind: "video", Format: optID, Entry: entry, Name: sanitize(title)}
	if size <= 0 {
		d.Size = -1
	}
	d.ID = fmt.Sprintf("%d%d", time.Now().UnixNano()/1e6, atomic.AddInt64(&m.seq, 1))
	m.mu.Lock()
	m.items = append(m.items, d)
	m.mu.Unlock()
	logInfo("queued video id=%s format=%s url=%s", d.ID, optID, sanitizeURL(d.URL))
	m.save()
	m.schedule()
	return d, nil
}

var progRe = regexp.MustCompile(`^AGPROG (\S+) (\S+) (\S+) (\S+) (\S+)$`)

func num(s string) float64 {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return f
}

// runVideo downloads with yt-dlp and mirrors its progress into the Download.
func (m *Manager) runVideo(ctx context.Context, d *Download) {
	setNote := func(s string) { d.mu.Lock(); d.Note = s; d.mu.Unlock() }
	bin, err := m.ensureYtdlp(ctx, setNote)
	setNote("")
	if err != nil {
		if ctx.Err() == nil {
			m.fail(d, err)
		}
		return
	}
	d.mu.Lock()
	format, link, ref, dir, entry := d.Format, d.URL, d.Referer, d.Dir, d.Entry
	d.lastStream = 0
	d.mu.Unlock()
	ff := m.ffmpegPath()
	if ff == "" && format != "audio" {
		ff = m.ensureFFmpeg(ctx, setNote) // Windows only; empty elsewhere
		setNote("")
		if ff == "" && runtime.GOOS == "windows" && ctx.Err() == nil {
			logWarn("ffmpeg unavailable, downloading a single-file quality")
			setNote("تعذر تحميل ffmpeg، سيتم تنزيل أفضل ملف جاهز / ffmpeg could not be downloaded, using the best ready-made file")
		}
	}
	if ctx.Err() != nil {
		return
	}
	sel := formatSelector(format, ff != "")
	args := append(m.baseArgs(ref), "-f", sel, "--newline", "--concurrent-fragments", "4", "--no-mtime",
		"--progress-template", "download:AGPROG %(progress.downloaded_bytes)s %(progress.total_bytes)s %(progress.total_bytes_estimate)s %(progress.speed)s %(progress.eta)s",
		"--print", "after_move:AGDONE %(filepath)s",
		"-P", dir, "-o", "%(title).150B [%(id)s].%(ext)s")
	if ff != "" && format != "audio" {
		args = append(args, "--merge-output-format", "mp4")
	}
	if entry > 0 {
		args = append(args, "--playlist-items", strconv.Itoa(entry))
	}
	args = append(args, "--", link)
	cmd := exec.CommandContext(ctx, bin, args...)
	hidden(cmd)
	stdout, _ := cmd.StdoutPipe()
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	os.MkdirAll(dir, 0o755)
	if err := cmd.Start(); err != nil {
		m.fail(d, err)
		return
	}
	logInfo("video download started id=%s format=%s", d.ID, sel)
	var finished string
	var doneBytes float64
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "AGDONE ") {
			finished = strings.TrimSpace(line[7:])
			continue
		}
		mm := progRe.FindStringSubmatch(line)
		if mm == nil {
			continue
		}
		got := num(mm[1])
		total := num(mm[2])
		if total == 0 {
			total = num(mm[3])
		}
		d.mu.Lock()
		if got < d.lastStream && d.lastStream > 0 { // a new stream (audio after video) started
			doneBytes += d.lastStream
		}
		d.lastStream = got
		all := doneBytes + got
		if total > 0 && d.Size <= 0 {
			d.Size = int64(doneBytes + total)
		}
		if d.Size > 0 && int64(all) > d.Size {
			d.Size = int64(all)
		}
		d.Segs = []Seg{{Start: 0, End: max64(d.Size, 1) - 1, Done: int64(all)}}
		d.Ranges = true
		d.mu.Unlock()
		atomic.StoreInt64(&d.bytes, int64(all)) // the ticker derives speed from this counter
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return // paused or removed
	}
	if err != nil || finished == "" {
		msg := friendlyYtdlpError(errBuf.String())
		if msg == "" {
			msg = "yt-dlp stopped without finishing"
		}
		m.fail(d, errors.New(msg))
		return
	}
	d.mu.Lock()
	d.Dir = filepath.Dir(finished)
	d.Name = filepath.Base(finished)
	if st, e := os.Stat(finished); e == nil {
		d.Size = st.Size()
	}
	d.Segs = []Seg{{Start: 0, End: max64(d.Size, 1) - 1, Done: d.Size}}
	d.State = "done"
	d.Err = ""
	d.mu.Unlock()
	logInfo("video done id=%s file=%s", d.ID, d.Name)
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
