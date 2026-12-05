package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Seg struct {
	Start int64 `json:"start"`
	End   int64 `json:"end"` // inclusive
	Done  int64 `json:"done"`
}

type Download struct {
	ID         string    `json:"id"`
	URL        string    `json:"url"`
	Name       string    `json:"name"`
	Dir        string    `json:"dir"`
	Size       int64     `json:"size"` // -1 unknown
	Ranges     bool      `json:"ranges"`
	Segs       []Seg     `json:"segs"`
	State      string    `json:"state"` // queued, downloading, paused, done, error
	Err        string    `json:"error,omitempty"`
	Added      time.Time `json:"added"`
	Conns      int       `json:"conns"`
	Referer    string    `json:"referer,omitempty"`
	Revalidate bool      `json:"revalidate,omitempty"`
	Speed      float64   `json:"speed"`
	Received   int64     `json:"received"`
	Kind       string    `json:"kind,omitempty"`   // "video": downloaded through yt-dlp
	Entry      int       `json:"entry,omitempty"`  // video: item number on a page with several videos
	Format     string    `json:"format,omitempty"` // video quality choice (h720, best, audio)

	mu     sync.Mutex
	cancel context.CancelFunc
	wg     sync.WaitGroup
	bytes  int64 // atomic counter for speed
	last   int64

	Note       string  // short status shown next to the state (not saved)
	lastStream float64 // video: bytes of the stream yt-dlp reported last
}

func (d *Download) Path() string { return filepath.Join(d.Dir, d.Name) }
func (d *Download) part() string { return d.Path() + ".agpart" }

type Settings struct {
	Dir            string `json:"dir"`
	Connections    int    `json:"connections"`
	MaxConcurrent  int    `json:"maxConcurrent"`
	Lang           string `json:"lang"`
	CookiesBrowser string `json:"cookiesBrowser"` // browser whose cookies yt-dlp may use (login or bot checks)
	Popup          string `json:"popup"`          // "off" disables the per-download window; anything else means on
}

type Manager struct {
	mu       sync.Mutex
	items    []*Download
	settings Settings
	dataDir  string
	client   *http.Client
	seq      int64
}

func NewManager(dataDir string, s Settings) *Manager {
	m := &Manager{dataDir: dataDir, settings: s}
	m.client = &http.Client{Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment, MaxIdleConnsPerHost: 32,
		TLSHandshakeTimeout: 20 * time.Second, ResponseHeaderTimeout: 30 * time.Second,
	}}
	os.MkdirAll(dataDir, 0o755)
	m.load()
	go m.ticker()
	return m
}

func (m *Manager) stateFile() string { return filepath.Join(m.dataDir, "downloads.json") }

func (m *Manager) load() {
	if b, err := os.ReadFile(filepath.Join(m.dataDir, "settings.json")); err == nil {
		var s Settings
		if json.Unmarshal(b, &s) == nil {
			if s.Dir != "" {
				m.settings.Dir = s.Dir
			}
			if s.Connections > 0 {
				m.settings.Connections = s.Connections
			}
			if s.MaxConcurrent > 0 {
				m.settings.MaxConcurrent = s.MaxConcurrent
			}
			if s.Lang != "" {
				m.settings.Lang = s.Lang
			}
			if browserNames[s.CookiesBrowser] {
				m.settings.CookiesBrowser = s.CookiesBrowser
			}
		}
	}
	b, err := os.ReadFile(m.stateFile())
	if err != nil {
		return
	}
	var items []*Download
	if json.Unmarshal(b, &items) != nil {
		return
	}
	for _, d := range items {
		if d.State == "downloading" || d.State == "queued" {
			d.State = "paused" // interrupted by app exit; user resumes
		}
		m.items = append(m.items, d)
	}
}

func (m *Manager) save() {
	m.mu.Lock()
	items := append([]*Download(nil), m.items...)
	m.mu.Unlock()
	var list []*Download
	for _, d := range items {
		d.mu.Lock()
		c := &Download{ID: d.ID, URL: d.URL, Name: d.Name, Dir: d.Dir, Size: d.Size, Ranges: d.Ranges,
			Segs: append([]Seg(nil), d.Segs...), State: d.State, Err: d.Err, Added: d.Added, Conns: d.Conns, Referer: d.Referer}
		c.Revalidate = d.Revalidate
		c.Kind, c.Format, c.Entry = d.Kind, d.Format, d.Entry
		d.mu.Unlock()
		list = append(list, c)
	}
	b, _ := json.MarshalIndent(list, "", " ")
	os.WriteFile(m.stateFile()+".tmp", b, 0o644)
	os.Rename(m.stateFile()+".tmp", m.stateFile())
}

func (m *Manager) SaveSettings() {
	m.mu.Lock()
	b, _ := json.MarshalIndent(m.settings, "", " ")
	m.mu.Unlock()
	os.WriteFile(filepath.Join(m.dataDir, "settings.json"), b, 0o644)
}

func (m *Manager) Settings() Settings { m.mu.Lock(); defer m.mu.Unlock(); return m.settings }
func (m *Manager) SetSettings(s Settings) {
	m.mu.Lock()
	if s.Dir != "" {
		m.settings.Dir = s.Dir
	}
	if s.Connections >= 1 && s.Connections <= 32 {
		m.settings.Connections = s.Connections
	}
	if s.MaxConcurrent >= 1 && s.MaxConcurrent <= 10 {
		m.settings.MaxConcurrent = s.MaxConcurrent
	}
	if s.Lang == "ar" || s.Lang == "en" {
		m.settings.Lang = s.Lang
	}
	if s.Popup == "on" || s.Popup == "off" {
		m.settings.Popup = s.Popup
	}
	if s.CookiesBrowser == "none" { // "" means unchanged, so other settings posts keep it
		m.settings.CookiesBrowser = ""
	} else if browserNames[s.CookiesBrowser] {
		m.settings.CookiesBrowser = s.CookiesBrowser
	}
	m.mu.Unlock()
	m.SaveSettings()
	m.schedule()
}

func (m *Manager) ticker() {
	t := time.NewTicker(time.Second)
	n := 0
	for range t.C {
		m.mu.Lock()
		items := append([]*Download(nil), m.items...)
		m.mu.Unlock()
		for _, d := range items {
			cur := atomic.LoadInt64(&d.bytes)
			d.mu.Lock()
			d.Speed = float64(cur - d.last)
			d.last = cur
			if d.State != "downloading" {
				d.Speed = 0
			}
			d.mu.Unlock()
		}
		if n++; n%5 == 0 {
			m.save()
		}
	}
}

// Add validates the URL and queues a download.
func (m *Manager) Add(rawURL, referer string, conns int) (*Download, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("invalid url: only http/https links are supported")
	}
	if conns <= 0 {
		conns = m.Settings().Connections
	}
	d := &Download{URL: u.String(), Dir: m.Settings().Dir, Size: -1, State: "queued", Added: time.Now(), Conns: conns, Referer: referer}
	d.ID = fmt.Sprintf("%d%d", time.Now().UnixNano()/1e6, atomic.AddInt64(&m.seq, 1))
	m.mu.Lock()
	m.items = append(m.items, d)
	m.mu.Unlock()
	logInfo("queued id=%s url=%s connections=%d", d.ID, sanitizeURL(d.URL), conns)
	m.save()
	m.schedule()
	return d, nil
}

func (m *Manager) Get(id string) *Download {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, d := range m.items {
		if d.ID == id {
			return d
		}
	}
	return nil
}

func (m *Manager) List() []*Download {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]*Download(nil), m.items...)
}

// schedule starts queued downloads up to the concurrency limit.
func (m *Manager) schedule() {
	m.mu.Lock()
	items := append([]*Download(nil), m.items...)
	max := m.settings.MaxConcurrent
	m.mu.Unlock()
	active := 0
	for _, d := range items {
		d.mu.Lock()
		if d.State == "downloading" {
			active++
		}
		d.mu.Unlock()
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Added.Before(items[j].Added) })
	for _, d := range items {
		if active >= max {
			return
		}
		d.mu.Lock()
		if d.State == "queued" {
			d.State = "downloading"
			ctx, cancel := context.WithCancel(context.Background())
			d.cancel = cancel
			d.wg.Add(1)
			active++
			go m.run(ctx, d)
		}
		d.mu.Unlock()
	}
}

func (m *Manager) Pause(id string) {
	d := m.Get(id)
	if d == nil {
		return
	}
	d.mu.Lock()
	st := d.State
	if st == "queued" {
		d.State = "paused"
	}
	c := d.cancel
	if st == "downloading" {
		d.State = "paused"
	}
	d.mu.Unlock()
	if c != nil && st == "downloading" {
		c()
	}
	logInfo("paused id=%s", id)
	m.save()
	m.schedule()
}

func (m *Manager) Resume(id string) {
	d := m.Get(id)
	if d == nil {
		return
	}
	d.wg.Wait()
	d.mu.Lock()
	if d.State == "paused" || d.State == "error" {
		d.State = "queued"
		d.Err = ""
	}
	d.mu.Unlock()
	logInfo("resume requested id=%s", id)
	m.save()
	m.schedule()
}

// UpdateURL replaces the link of a download (e.g. an expired or locked link) and
// keeps the bytes already on disk. The new link is checked on resume: same size and
// range support means it continues where it stopped; otherwise it starts over.
func (m *Manager) UpdateURL(id, rawURL, referer string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("invalid url: only http/https links are supported")
	}
	d := m.Get(id)
	if d == nil {
		return errors.New("download not found")
	}
	d.mu.Lock()
	st := d.State
	d.mu.Unlock()
	if st == "done" {
		return errors.New("download already finished")
	}
	if st == "downloading" {
		m.Pause(id)
	}
	d.wg.Wait()
	d.mu.Lock()
	d.URL = u.String()
	if referer != "" {
		d.Referer = referer
	}
	d.Revalidate = true
	logInfo("link edited id=%s new url=%s", d.ID, sanitizeURL(d.URL))
	if d.State == "error" || d.State == "paused" {
		d.State = "queued"
		d.Err = ""
	}
	d.mu.Unlock()
	m.save()
	m.schedule()
	return nil
}

func (m *Manager) Remove(id string, deleteFiles bool) {
	d := m.Get(id)
	if d == nil {
		return
	}
	d.mu.Lock()
	c := d.cancel
	wasActive := d.State == "downloading"
	d.State = "removed"
	d.mu.Unlock()
	if c != nil {
		c()
	}
	if wasActive {
		d.wg.Wait()
	}
	m.mu.Lock()
	for i, x := range m.items {
		if x == d {
			m.items = append(m.items[:i], m.items[i+1:]...)
			break
		}
	}
	m.mu.Unlock()
	logInfo("removed id=%s deleteFiles=%v", id, deleteFiles)
	os.Remove(d.part())
	if deleteFiles {
		os.Remove(d.Path())
	}
	m.save()
	m.schedule()
}

func (m *Manager) Wait(d *Download) {
	for {
		d.mu.Lock()
		st := d.State
		d.mu.Unlock()
		if st == "done" || st == "error" || st == "paused" {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (m *Manager) fail(d *Download, err error) {
	d.mu.Lock()
	if d.State == "downloading" {
		d.State = "error"
		d.Err = err.Error()
		logError("failed id=%s url=%s err=%v", d.ID, sanitizeURL(d.URL), err)
	}
	d.mu.Unlock()
}

func (m *Manager) newReq(ctx context.Context, d *Download) *http.Request {
	req, _ := http.NewRequestWithContext(ctx, "GET", d.URL, nil)
	req.Header.Set("User-Agent", "AdhamGet/1.0 (+Adham Elzorkani)")
	if d.Referer != "" {
		req.Header.Set("Referer", d.Referer)
	}
	req.Header.Set("Accept-Encoding", "identity")
	return req
}

// probe finds size, range support and file name.
func (m *Manager) probe(ctx context.Context, d *Download) error {
	req := m.newReq(ctx, d)
	req.Header.Set("Range", "bytes=0-0")
	resp, err := m.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode >= 400 {
		return fmt.Errorf("server replied %s", resp.Status)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Size = -1
	d.Ranges = false
	if resp.StatusCode == 206 {
		if cr := resp.Header.Get("Content-Range"); strings.Contains(cr, "/") {
			var total int64
			if _, e := fmt.Sscanf(cr[strings.LastIndex(cr, "/")+1:], "%d", &total); e == nil && total > 0 {
				d.Size, d.Ranges = total, true
			}
		}
	} else if resp.ContentLength > 0 {
		d.Size = resp.ContentLength
	}
	if d.Name == "" {
		d.Name = fileName(resp, d.URL)
		d.Name = uniqueName(d.Dir, d.Name)
	}
	logInfo("probe id=%s http=%d size=%d ranges=%v name=%q", d.ID, resp.StatusCode, d.Size, d.Ranges, d.Name)
	return nil
}

func fileName(resp *http.Response, rawURL string) string {
	if cd := resp.Header.Get("Content-Disposition"); cd != "" {
		if _, p, err := mime.ParseMediaType(cd); err == nil {
			if n := p["filename"]; n != "" {
				return sanitize(n)
			}
		}
	}
	u, _ := url.Parse(rawURL)
	n, _ := url.PathUnescape(path.Base(u.Path))
	if n == "" || n == "/" || n == "." {
		n = "download"
	}
	return sanitize(n)
}

func sanitize(n string) string {
	n = filepath.Base(strings.ReplaceAll(n, "\\", "/"))
	for _, c := range `<>:"/\|?*` {
		n = strings.ReplaceAll(n, string(c), "_")
	}
	n = strings.TrimSpace(strings.Trim(n, "."))
	if n == "" {
		n = "download"
	}
	return n
}

func uniqueName(dir, name string) string {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	cand := name
	for i := 1; ; i++ {
		_, e1 := os.Stat(filepath.Join(dir, cand))
		_, e2 := os.Stat(filepath.Join(dir, cand+".agpart"))
		if os.IsNotExist(e1) && os.IsNotExist(e2) {
			return cand
		}
		cand = fmt.Sprintf("%s (%d)%s", base, i, ext)
	}
}

func (m *Manager) run(ctx context.Context, d *Download) {
	defer d.wg.Done()
	defer m.schedule()
	defer m.save()
	os.MkdirAll(d.Dir, 0o755)
	if d.Kind == "video" {
		m.runVideo(ctx, d)
		return
	}

	d.mu.Lock()
	needProbe := d.Name == "" || len(d.Segs) == 0
	revalidate := d.Revalidate && !needProbe
	oldSize, oldRanges := d.Size, d.Ranges
	d.mu.Unlock()
	if revalidate {
		if err := m.probe(ctx, d); err != nil {
			if ctx.Err() == nil {
				m.fail(d, err)
			}
			return
		}
		d.mu.Lock()
		if d.Size != oldSize || d.Ranges != oldRanges {
			d.Segs = nil // different file behind the new link: start over
			needProbe = true
		}
		logInfo("link check id=%s old size=%d new size=%d ranges=%v restart=%v", d.ID, oldSize, d.Size, d.Ranges, needProbe)
		d.Revalidate = false
		d.mu.Unlock()
		if needProbe {
			os.Remove(d.part())
		}
	}
	if needProbe {
		if err := m.probe(ctx, d); err != nil {
			if ctx.Err() == nil {
				m.fail(d, err)
			}
			return
		}
		d.mu.Lock()
		n := d.Conns
		if !d.Ranges || d.Size <= 0 {
			n = 1
		}
		if d.Size > 0 && d.Size < int64(n)*(256<<10) { // small file: fewer parts
			n = int(d.Size/(256<<10)) + 1
		}
		d.Segs = nil
		if d.Size > 0 {
			chunk := d.Size / int64(n)
			for i := 0; i < n; i++ {
				s := int64(i) * chunk
				e := s + chunk - 1
				if i == n-1 {
					e = d.Size - 1
				}
				d.Segs = append(d.Segs, Seg{Start: s, End: e})
			}
		} else {
			d.Segs = []Seg{{Start: 0, End: -1}}
		}
		d.mu.Unlock()
	}

	// the non-range case cannot resume: restart from zero
	d.mu.Lock()
	if !d.Ranges {
		for i := range d.Segs {
			d.Segs[i].Done = 0
		}
	}
	var resumed int64
	for _, s := range d.Segs {
		resumed += s.Done
	}
	d.mu.Unlock()
	logInfo("run id=%s name=%q already=%d size=%d segments=%d", d.ID, d.Name, resumed, d.Size, len(d.Segs))
	atomic.StoreInt64(&d.bytes, resumed)
	d.last = resumed

	f, err := os.OpenFile(d.part(), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		m.fail(d, err)
		return
	}
	defer f.Close()
	d.mu.Lock()
	size := d.Size
	nseg := len(d.Segs)
	d.mu.Unlock()
	if size > 0 {
		f.Truncate(size)
	}

	var wg sync.WaitGroup
	var firstErr atomic.Value
	for i := 0; i < nseg; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := m.segment(ctx, d, f, i); err != nil && ctx.Err() == nil {
				firstErr.CompareAndSwap(nil, err)
				m.fail(d, err)
			}
		}(i)
	}
	wg.Wait()
	f.Sync()

	d.mu.Lock()
	st := d.State
	d.mu.Unlock()
	if st != "downloading" {
		return
	}
	// finish: verify and rename
	d.mu.Lock()
	var total int64
	complete := true
	for _, s := range d.Segs {
		total += s.Done
		if s.End >= 0 && s.Done != s.End-s.Start+1 {
			complete = false
		}
	}
	if d.Size < 0 {
		d.Size = total
	}
	ok := complete && total == d.Size
	d.mu.Unlock()
	if !ok {
		m.fail(d, errors.New("incomplete download: size mismatch"))
		return
	}
	f.Close()
	if err := os.Rename(d.part(), d.Path()); err != nil {
		m.fail(d, err)
		return
	}
	d.mu.Lock()
	d.State = "done"
	logInfo("done id=%s name=%q bytes=%d", d.ID, d.Name, d.Size)
	d.mu.Unlock()
}

// segment downloads one segment, retrying with backoff on transient errors.
func (m *Manager) segment(ctx context.Context, d *Download, f *os.File, i int) error {
	attempts := 0
	for {
		d.mu.Lock()
		s := d.Segs[i]
		ranges := d.Ranges
		d.mu.Unlock()
		if s.End >= 0 && s.Done >= s.End-s.Start+1 {
			return nil
		}
		req := m.newReq(ctx, d)
		if ranges {
			if s.End >= 0 {
				req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", s.Start+s.Done, s.End))
			} else {
				req.Header.Set("Range", fmt.Sprintf("bytes=%d-", s.Start+s.Done))
			}
		}
		n, err := m.copyBody(ctx, d, f, i, req, ranges)
		if err == nil {
			d.mu.Lock()
			s = d.Segs[i]
			d.mu.Unlock()
			if s.End < 0 || s.Done >= s.End-s.Start+1 {
				return nil
			}
			err = io.ErrUnexpectedEOF
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if n > 0 {
			attempts = 0 // progress was made
		}
		if attempts++; attempts > 6 || errors.Is(err, errFatal) {
			return err
		}
		logWarn("segment retry id=%s seg=%d attempt=%d err=%v", d.ID, i, attempts, err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempts) * 700 * time.Millisecond):
		}
	}
}

var errFatal = errors.New("fatal")

func (m *Manager) copyBody(ctx context.Context, d *Download, f *os.File, i int, req *http.Request, ranges bool) (int64, error) {
	resp, err := m.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		e := fmt.Errorf("server replied %s", resp.Status)
		if resp.StatusCode == 404 || resp.StatusCode == 403 || resp.StatusCode == 401 || resp.StatusCode == 410 {
			return 0, fmt.Errorf("%w: %v", errFatal, e)
		}
		return 0, e
	}
	if ranges && resp.StatusCode != 206 {
		return 0, fmt.Errorf("%w: server ignored the Range request", errFatal)
	}
	buf := make([]byte, 128<<10)
	var written int64
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			d.mu.Lock()
			s := d.Segs[i]
			d.mu.Unlock()
			chunk := buf[:n]
			if s.End >= 0 {
				if left := s.End - s.Start + 1 - s.Done; int64(len(chunk)) > left {
					chunk = chunk[:left]
				}
			}
			if len(chunk) > 0 {
				if _, werr := f.WriteAt(chunk, s.Start+s.Done); werr != nil {
					return written, fmt.Errorf("%w: %v", errFatal, werr)
				}
				d.mu.Lock()
				d.Segs[i].Done += int64(len(chunk))
				d.mu.Unlock()
				atomic.AddInt64(&d.bytes, int64(len(chunk)))
				written += int64(len(chunk))
			}
		}
		if rerr == io.EOF {
			return written, nil
		}
		if rerr != nil {
			return written, rerr
		}
		if ctx.Err() != nil {
			return written, ctx.Err()
		}
	}
}

// View is the JSON shape sent to the UI.
type View struct {
	ID, URL, Name, Dir, State, Err string
	Size, Received                 int64
	Speed                          float64
	Progress                       float64
	ETA                            int64
	Conns                          int
	Ranges                         bool
	Segs                           []Seg
	Note                           string
}

func (d *Download) View() View {
	d.mu.Lock()
	defer d.mu.Unlock()
	var rec int64
	for _, s := range d.Segs {
		rec += s.Done
	}
	if d.State == "done" && d.Size > 0 {
		rec = d.Size
	}
	v := View{ID: d.ID, URL: d.URL, Name: d.Name, Dir: d.Dir, State: d.State, Err: d.Err,
		Size: d.Size, Received: rec, Speed: d.Speed, Conns: len(d.Segs), Ranges: d.Ranges, ETA: -1, Note: d.Note}
	v.Segs = append([]Seg(nil), d.Segs...)
	if d.Size > 0 {
		v.Progress = float64(rec) / float64(d.Size) * 100
		if d.Speed > 0 && d.State == "downloading" {
			v.ETA = int64(float64(d.Size-rec) / d.Speed)
		}
	}
	return v
}
