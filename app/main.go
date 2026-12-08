package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const Version = "1.4.0"

func dataDir() string {
	if d := os.Getenv("ADHAMGET_DATA"); d != "" {
		return d
	}
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return filepath.Join(d, "AdhamGet", "data")
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".adhamget")
}

// logDir is %LOCALAPPDATA%\AdhamGet\logs on Windows.
func logDir() string {
	if d := os.Getenv("ADHAMGET_LOGS"); d != "" {
		return d
	}
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return filepath.Join(d, "AdhamGet", "logs")
	}
	return filepath.Join(dataDir(), "..", "logs")
}

func defaultDir() string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, "Downloads", "AdhamGet")
}

func main() {
	cli := flag.String("cli", "", "download this URL from the command line and exit (testing / scripting)")
	vid := flag.String("video", "", "download the video on this page link (yt-dlp) and exit; -q picks the quality, e.g. h720")
	q := flag.String("q", "best", "quality for -video (h1080, h720, best, audio)")
	out := flag.String("o", "", "output folder for -cli")
	conns := flag.Int("n", 8, "connections for -cli")
	noui := flag.Bool("nogui", false, "do not open the window")
	licStatus := flag.Bool("licence-status", false, "print the licence status as JSON and exit")
	flag.Parse()

	InitLogger(logDir())
	LicenceInit(dataDir(), licenceLegacyInstall())
	if *licStatus {
		b, _ := json.MarshalIndent(LicenceStatusNow(), "", "  ")
		fmt.Println(string(b))
		return
	}
	if st := LicenceStatusNow(); !st.OK && (*vid != "" || *cli != "") {
		fmt.Fprintln(os.Stderr, "البرنامج مش متفعل:", st.Reason)
		fmt.Fprintln(os.Stderr, "افتح البرنامج مرة واحدة وخد كود الجهاز", MachineCode())
		os.Exit(3)
	}
	logInfo("AdhamGet %s starting (data=%s logs=%s)", Version, dataDir(), logDir())
	m := NewManager(dataDir(), Settings{Dir: defaultDir(), Connections: 8, MaxConcurrent: 3, Lang: "ar"})
	if st := LicenceStatusNow(); !st.OK && *vid == "" && *cli == "" {
		logInfo("licence locked (%s) - opening the activation page", st.Code)
	}
	if *vid != "" {
		if *out != "" {
			m.settings.Dir = *out
		}
		info, err := m.Probe(context.Background(), *vid, "")
		if err != nil {
			fmt.Println("error:", err)
			os.Exit(2)
		}
		fmt.Printf("%s (%s)\n", info.Title, info.Site)
		for _, o := range info.Options {
			fmt.Printf("  %-12s %s %d bytes merge=%v\n", o.ID, o.Label, o.Size, o.Merge)
		}
		for _, o := range info.Others {
			fmt.Printf("  other: %s entry=%d maybeAd=%v\n", o.Title, o.Entry, o.MaybeAd)
		}
		fmt.Printf("  ads skipped: %d, chosen entry %d\n", info.AdsSkipped, info.Entry)
		d, err := m.AddVideo(*vid, "", *q, info.Title, 0, info.Entry)
		if err != nil {
			fmt.Println("error:", err)
			os.Exit(2)
		}
		m.Wait(d)
		v := d.View()
		if v.State != "done" {
			fmt.Println("failed:", v.Err)
			os.Exit(1)
		}
		fmt.Printf("done: %s (%d bytes)\n", d.Path(), v.Size)
		return
	}
	if *cli != "" {
		if *out != "" {
			m.settings.Dir = *out
		}
		d, err := m.Add(*cli, "", *conns)
		if err != nil {
			fmt.Println("error:", err)
			os.Exit(2)
		}
		start := time.Now()
		go func() {
			for {
				v := d.View()
				fmt.Printf("\r%s  %.1f%%  %.2f MB/s   ", v.Name, v.Progress, v.Speed/1e6)
				time.Sleep(500 * time.Millisecond)
			}
		}()
		m.Wait(d)
		v := d.View()
		if v.State != "done" {
			fmt.Println("\nfailed:", v.Err)
			os.Exit(1)
		}
		fmt.Printf("\ndone: %s (%d bytes, %d connections, %.1fs)\n", d.Path(), v.Size, v.Conns, time.Since(start).Seconds())
		return
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", Port))
	if err != nil {
		// already running: just show the window
		if !*noui {
			openUI()
		}
		return
	}
	if !*noui {
		if LicenceStatusNow().OK {
			go func() { time.Sleep(300 * time.Millisecond); openUI() }()
		} else {
			go func() { time.Sleep(300 * time.Millisecond); openWin(uiURL()+"activate", 520, 700) }()
		}
	}
	srv := &http.Server{Handler: LicenceGate(NewServer(m))}
	if err := srv.Serve(ln); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}
