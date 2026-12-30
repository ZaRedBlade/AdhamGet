package main

import (
	"fmt"
	"strings"
)

// Language tables. The same Arabic and English strings the old web page used,
// plus the few a native window needs (menus, About, confirmations).
var tr = map[string]map[string]string{
	"ar": {
		"owner": "من تطوير أدهم الزرقاني", "add": "إضافة تنزيل", "pauseAll": "إيقاف الكل", "resumeAll": "استئناف الكل",
		"clearDone": "مسح المكتمل", "settings": "الإعدادات",
		"name": "الاسم", "size": "الحجم", "progress": "التقدم", "speed": "السرعة", "eta": "المتبقي", "status": "الحالة",
		"empty": "لا توجد تنزيلات. اضغط «إضافة تنزيل» أو استخدم إضافة المتصفح.",
		"addHelp": "ألصق رابطًا أو أكثر (رابط في كل سطر).", "conns": "عدد الاتصالات", "start": "ابدأ", "cancel": "إلغاء",
		"folder": "مجلد الحفظ", "maxc": "تنزيلات متزامنة", "save": "حفظ",
		"queued": "في الطابور", "downloading": "جارٍ التنزيل", "paused": "متوقف", "done": "مكتمل", "error": "خطأ",
		"pause": "إيقاف", "resume": "استئناف", "remove": "إزالة", "folderBtn": "المجلد", "open": "فتح",
		"vFind": "البحث عن فيديو", "vGo": "تنزيل الفيديو", "vQuality": "الجودة", "vOther": "فيديو آخر في الصفحة",
		"vWait": "جارٍ قراءة الصفحة…", "vMaybeAd": "هذا الفيديو قصير وقد يكون إعلانًا", "vAds": "تم تجاهل إعلانات: ",
		"vNoFF": "بدون ffmpeg الجودات المتاحة محدودة بالملفات الجاهزة",
		"cookies": "كوكيز المتصفح (لمواقع تطلب تسجيل الدخول)", "cookiesNone": "بدون",
		"retry": "إعادة", "win": "نافذة التنزيل", "popup": "نافذة منفصلة لكل تنزيل",
		"edit": "تعديل الرابط", "editHelp": "الصق الرابط الجديد. التنزيل يكمل من حيث وقف لو الملف هو نفسه.",
		"unknown": "غير معروف", "problem": "مشكلة؟ راسلني:", "foot": "تنزيلات: ", "speedTotal": "السرعة الكلية: ",
		"noRange": "(اتصال واحد، الموقع لا يدعم الاستئناف)", "del": "حذف مع الملف", "confirmDel": "حذف الملف من الجهاز أيضًا؟",
		"dstatus": "حالة التنزيل", "downloaded": "تم تنزيل", "resumable": "إمكانية الاستئناف",
		"hide": "<< إخفاء التفاصيل", "show": "إظهار التفاصيل >>", "close": "إغلاق",
		"segmap": "أجزاء الملف والاتصالات", "info": "المعلومات", "yes": "نعم", "no": "لا",
		"cdone": "اكتمل", "cwait": "في الانتظار", "crecv": "جارٍ الاستقبال…", "cpaused": "متوقف",
		"notfound": "التنزيل غير موجود (اتشال من القايمة)",
		"file": "ملف", "help": "مساعدة", "about": "عن البرنامج", "quit": "خروج",
		"menuFile": "ملف", "menuDownload": "تنزيل", "menuHelp": "مساعدة",
		"details": "تفاصيل التنزيل المحدد", "noSel": "اختر تنزيلًا من القائمة.",
		"confirmQuit": "فيه تنزيلات لسه شغالة. تقفل البرنامج؟ التنزيلات هتوقف وتكمل لما تفتحه تاني.",
		"confirmRemove": "إزالة التنزيل من القائمة؟ الملف اللي اتنزل جزء منه هيتساب.",
		"browse": "استعراض…", "ok": "موافق", "errorTitle": "خطأ", "version": "الإصدار",
		"licence": "رخصة MIT — البرنامج مفتوح المصدر، بدون مفتاح تفعيل.",
		"appName": "AdhamGet — برنامج تحميل",
		"aboutText": "AdhamGet %s\nبرنامج تحميل بيدعم الاتصالات المتعددة والإيقاف والاستئناف.\n\nمن تطوير أدهم الزرقاني\nElbrensh9@gmail.com\n\nرخصة MIT — البرنامج مفتوح المصدر، بدون مفتاح تفعيل.",
		"links": "روابط", "paste": "ألصق من الحافظة", "selectFolder": "اختَر مجلد الحفظ",
		"starting": "جارٍ التشغيل…", "langName": "EN",
	},
	"en": {
		"owner": "by Adham Elzorkani", "add": "Add download", "pauseAll": "Pause all", "resumeAll": "Resume all",
		"clearDone": "Clear finished", "settings": "Settings",
		"name": "Name", "size": "Size", "progress": "Progress", "speed": "Speed", "eta": "Time left", "status": "Status",
		"empty": "No downloads yet. Click “Add download” or use the browser extension.",
		"addHelp": "Paste one or more links (one per line).", "conns": "Connections", "start": "Start", "cancel": "Cancel",
		"folder": "Save folder", "maxc": "Simultaneous downloads", "save": "Save",
		"queued": "Queued", "downloading": "Downloading", "paused": "Paused", "done": "Done", "error": "Error",
		"pause": "Pause", "resume": "Resume", "remove": "Remove", "folderBtn": "Folder", "open": "Open",
		"vFind": "Find video", "vGo": "Download video", "vQuality": "Quality", "vOther": "Another video on the page",
		"vWait": "Reading the page…", "vMaybeAd": "This clip is short and may be an ad", "vAds": "Ads ignored: ",
		"vNoFF": "Without ffmpeg only ready-made file qualities are offered",
		"cookies": "Browser cookies (for sites that ask you to log in)", "cookiesNone": "None",
		"retry": "Retry", "win": "Download window", "popup": "A separate window for each download",
		"edit": "Edit link", "editHelp": "Paste the new link. The download continues where it stopped if it is the same file.",
		"unknown": "Unknown", "problem": "Problem? Email:", "foot": "Downloads: ", "speedTotal": "Total speed: ",
		"noRange": "(single connection, server can't resume)", "del": "Delete with file", "confirmDel": "Also delete the file from disk?",
		"dstatus": "Download status", "downloaded": "Downloaded", "resumable": "Resume capability",
		"hide": "<< Hide details", "show": "Show details >>", "close": "Close",
		"segmap": "File parts and connections", "info": "Info", "yes": "Yes", "no": "No",
		"cdone": "Done", "cwait": "Waiting", "crecv": "Receiving data…", "cpaused": "Stopped",
		"notfound": "Download not found (removed from the list)",
		"file": "File", "help": "Help", "about": "About", "quit": "Exit",
		"menuFile": "File", "menuDownload": "Download", "menuHelp": "Help",
		"details": "Selected download", "noSel": "Pick a download from the list.",
		"confirmQuit": "Downloads are still running. Quit anyway? They stop and continue next time you open the app.",
		"confirmRemove": "Remove this download from the list? The part already on disk stays.",
		"browse": "Browse…", "ok": "OK", "errorTitle": "Error", "version": "Version",
		"licence": "MIT licence — open source, no activation key.",
		"appName": "AdhamGet — download manager",
		"aboutText": "AdhamGet %s\nA download manager with several connections, pause and resume.\n\nBy Adham Elzorkani\nElbrensh9@gmail.com\n\nMIT licence — open source, no activation key.",
		"links": "Links", "paste": "Paste from clipboard", "selectFolder": "Choose the save folder",
		"starting": "Starting…", "langName": "عربي",
	},
}

// T returns the text for key in lang, falling back to Arabic and then to the key.
func T(lang, key string) string {
	if m, ok := tr[lang]; ok {
		if v, ok := m[key]; ok {
			return v
		}
	}
	if v, ok := tr["ar"][key]; ok {
		return v
	}
	return key
}

// NormLang maps anything that is not "en" to Arabic, the default language.
func NormLang(l string) string {
	if strings.EqualFold(strings.TrimSpace(l), "en") {
		return "en"
	}
	return "ar"
}

// FmtBytes formats a byte count the way the window shows it. Negative means unknown.
func FmtBytes(n int64) string {
	if n < 0 {
		return ""
	}
	units := []string{"B", "KB", "MB", "GB", "TB"}
	f := float64(n)
	i := 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%.0f %s", f, units[i])
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}

// FmtTime formats seconds as 1h 2m 3s; negative means unknown.
func FmtTime(sec int64) string {
	if sec < 0 {
		return "-"
	}
	h, m, s := sec/3600, (sec%3600)/60, sec%60
	var b strings.Builder
	if h > 0 {
		fmt.Fprintf(&b, "%dh ", h)
	}
	if m > 0 {
		fmt.Fprintf(&b, "%dm ", m)
	}
	fmt.Fprintf(&b, "%ds", s)
	return b.String()
}

// Row is one line of the download list, already formatted for the window.
type Row struct {
	ID       string
	Name     string
	Size     string
	Progress string
	Speed    string
	ETA      string
	Status   string
	State    string
	URL      string
	Pct      float64
}

// BuildRow turns one engine view into a list row.
func BuildRow(v View, lang string) Row {
	name := v.Name
	if name == "" {
		name = v.URL
	}
	size := T(lang, "unknown")
	if v.State == "done" || v.Size > 0 {
		size = FmtBytes(v.Size)
	}
	pct := v.Progress
	if v.Size <= 0 {
		if v.State == "done" {
			pct = 100
		} else {
			pct = 0
		}
	}
	prog := fmt.Sprintf("%.1f%%", pct)
	speed, eta := "-", "-"
	if v.State == "downloading" {
		speed = FmtBytes(int64(v.Speed)) + "/s"
		eta = FmtTime(v.ETA)
	}
	status := T(lang, v.State)
	if v.Err != "" {
		status += " — " + v.Err
	}
	if v.Note != "" {
		status += " — " + v.Note
	}
	if v.State == "downloading" && !v.Ranges {
		status += " " + T(lang, "noRange")
	}
	return Row{ID: v.ID, Name: name, Size: size, Progress: prog, Speed: speed, ETA: eta,
		Status: status, State: v.State, URL: v.URL, Pct: pct}
}

// BuildRows returns the rows newest first, the order the old list used.
func BuildRows(items []View, lang string) []Row {
	rows := make([]Row, 0, len(items))
	for i := len(items) - 1; i >= 0; i-- {
		rows = append(rows, BuildRow(items[i], lang))
	}
	return rows
}

// Actions says which buttons make sense for a download in this state.
type Actions struct {
	Pause, Resume, Open, Folder, Window, Edit, Remove, Delete bool
}

// ActionsFor returns the enabled actions for a state.
func ActionsFor(state string) Actions {
	a := Actions{Window: true, Remove: true, Delete: true, Folder: true}
	switch state {
	case "downloading", "queued":
		a.Pause, a.Edit = true, true
	case "paused", "error":
		a.Resume, a.Edit = true, true
	case "done":
		a.Open = true
	default:
		a.Edit = true
	}
	return a
}

// StatusLine is the text in the window's status bar.
func StatusLine(lang string, count int, speed float64, version string) string {
	return fmt.Sprintf("%s%d    |    %s%s/s    |    AdhamGet %s",
		T(lang, "foot"), count, T(lang, "speedTotal"), FmtBytes(int64(speed)), version)
}

// TotalSpeed adds up the speed of every download.
func TotalSpeed(items []View) float64 {
	var total float64
	for _, v := range items {
		total += v.Speed
	}
	return total
}

// ActiveCount counts downloads that are queued or running.
func ActiveCount(items []View) int {
	n := 0
	for _, v := range items {
		if v.State == "downloading" || v.State == "queued" {
			n++
		}
	}
	return n
}

// ConnInfo is the per-connection line in the download window.
func ConnInfo(seg Seg, state, lang string) string {
	length := seg.End - seg.Start + 1
	switch {
	case length > 0 && seg.Done >= length:
		return T(lang, "cdone")
	case state == "downloading":
		return T(lang, "crecv")
	case state == "queued":
		return T(lang, "cwait")
	case state == "done":
		return T(lang, "cdone")
	default:
		return T(lang, "cpaused")
	}
}
