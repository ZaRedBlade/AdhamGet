package main

// الترخيص: كود جهاز + مفتاح موقّع، شغل أوفلاين بالكامل (LICENCE-SPEC v1.3).
// النسخة دي فيها المفتاح العام بس — مفيش أي حاجة هنا تقدر تعمل مفاتيح.

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// licenceProduct: المنتج جوه البايتات الموقّعة. لازم يطابق اللي في أداة التفعيل.
const licenceProduct = "adhamget"

const licencePublicKeyHex = "b9e4e02ba97445bc3fbd6ee7dbf3acc82caf1c39e0c718bbac8247b785fe6553"

// canary: توقيع حقيقي على رسالة ثابتة — بيتأكد إن المفتاح العام في النسخة هو مفتاح البائع.
const (
	licenceCanaryMsg = "mahalati-canary-v1"
	licenceCanarySig = "pNvVi_OSk_PtSg2GFbwZCGsTQ82VV0EerrI_GzRX43NFPgupaS9unqkTZNF5GBgiFGTwOKjm" +
		"TpXt_Ls0lSetAg"
)

var (
	licenceDir     string
	licenceMachine string
	// machineCodeFn بتستبدلها الاختبارات عشان تحاكي جهاز معروف.
	machineCodeFn = machineCode
)

var licenceReasons = map[string]string{
	"missing":   "البرنامج لسه متفعلش على الجهاز ده",
	"format":    "مفتاح التفعيل شكله غلط — اتأكد إنك ناسخه كامل",
	"signature": "مفتاح التفعيل مش صحيح — اتأكد إنك ناسخه كامل",
	"product":   "المفتاح ده بتاع برنامج تاني، مش برنامج AdhamGet",
	"machine":   "المفتاح ده بتاع جهاز تاني، مش الجهاز ده",
	"internal":  "مشكلة في إعدادات البرنامج",
}

var licenceEditionLabels = map[string]string{
	"full": "نسخة كاملة", "shop": "نسخة محل واحد", "trial": "نسخة تجريبية",
	"legacy": "نسخة قديمة متفعلة",
}

// LicenceStatus هي نتيجة فحص الترخيص.
type LicenceStatus struct {
	OK        bool   `json:"ok"`
	Code      string `json:"code"`
	Reason    string `json:"reason"`
	Edition   string `json:"edition,omitempty"`
	EditionAr string `json:"edition_label,omitempty"`
	Expiry    string `json:"expiry,omitempty"`
	Machine   string `json:"machine_code"`
	HasKey    bool   `json:"has_key"`
	Product   string `json:"product"`
}

func badLicence(code string) LicenceStatus {
	return LicenceStatus{Code: code, Reason: licenceReasons[code], Machine: machineCodeFn(),
		Product: licenceProduct}
}

// MachineCode هو كود الجهاز اللي بيتعرض للعميل: MHL-XXXX-XXXX-XXXX-XXXX
func MachineCode() string { return machineCodeFn() }

func machineCode() string {
	if licenceMachine != "" {
		return licenceMachine
	}
	ids := platformIDs()
	if len(ids) == 0 {
		h, _ := os.Hostname()
		if h == "" {
			h = "unknown"
		}
		ids = []string{h}
	}
	raw := strings.Join(ids, "|")
	sum := sha256.Sum256([]byte("mahalati-1|" + raw))
	b32 := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sum[:10])
	code := fmt.Sprintf("MHL-%s-%s-%s-%s", b32[0:4], b32[4:8], b32[8:12], b32[12:16])
	licenceMachine = code
	return code
}

// LicenceCanaryOK بتتأكد إن المفتاح العام اللي في النسخة هو مفتاح البائع الحقيقي.
func LicenceCanaryOK() bool {
	pub, err := hex.DecodeString(licencePublicKeyHex)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return false
	}
	sig, err := b64urlDecode(licenceCanarySig)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(ed25519.PublicKey(pub), []byte(licenceCanaryMsg), sig)
}

func b64urlDecode(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if pad := len(s) % 4; pad != 0 {
		s += strings.Repeat("=", 4-pad)
	}
	return base64.URLEncoding.DecodeString(s)
}

// CheckLicence بتفحص مفتاح وترجّع النتيجة بترتيب المواصفة بالحرف.
func CheckLicence(key string) LicenceStatus {
	key = strings.Join(strings.Fields(key), "")
	if key == "" {
		return badLicence("missing")
	}
	parts := strings.Split(key, ".")
	if len(parts) != 3 || parts[0] != "MHL2" {
		return badLicence("format")
	}
	payload, err := b64urlDecode(parts[1])
	if err != nil {
		return badLicence("format")
	}
	sig, err := b64urlDecode(parts[2])
	if err != nil {
		return badLicence("format")
	}
	pub, err := hex.DecodeString(licencePublicKeyHex)
	if err != nil {
		return badLicence("internal")
	}
	if len(sig) != ed25519.SignatureSize || !ed25519.Verify(ed25519.PublicKey(pub), payload, sig) {
		return badLicence("signature")
	}
	fields := strings.Split(string(payload), "|")
	if len(fields) != 5 || fields[0] != "MHL2" {
		return badLicence("format")
	}
	product, mc, edition, expiry := fields[1], fields[2], fields[3], fields[4]
	if product != licenceProduct {
		return badLicence("product")
	}
	if mc != machineCodeFn() {
		return badLicence("machine")
	}
	if expiry != "never" {
		end, err := time.Parse("2006-01-02", expiry)
		if err != nil {
			return badLicence("format")
		}
		y, m, d := time.Now().Date()
		today := time.Date(y, m, d, 0, 0, 0, 0, time.Local)
		if today.After(end) {
			st := badLicence("expired")
			st.Reason = "الترخيص انتهى بتاريخ " + expiry
			st.Expiry = expiry
			return st
		}
	}
	st := LicenceStatus{OK: true, Code: "ok", Edition: edition, EditionAr: licenceEditionLabels[edition],
		Expiry: expiry, Machine: mc, Product: product}
	return st
}

// ---------------------------------------------------------------- التخزين

type licenceState struct {
	Legacy    bool   `json:"legacy,omitempty"`
	FirstSeen string `json:"first_seen,omitempty"`
	Machine   string `json:"machine,omitempty"`
	Sealed    bool   `json:"-"` // اتحسبت من بايتات الملف، مش متخزنة
}

func licenceKeyPath() string   { return filepath.Join(licenceDir, "license.key") }
func licenceStatePath() string { return filepath.Join(licenceDir, "license.state") }

// الختم بيتحسب على بايتات الملف نفسه: أي تعديل من بره البرنامج بيكسره.
func stateSeal(body []byte) string {
	k := sha256.Sum256([]byte("mahalati-state-2|" + licencePublicKeyHex + "|" + MachineCode()))
	h := sha256.Sum256(append(k[:], body...))
	return hex.EncodeToString(h[:])
}

func loadLicenceState() licenceState {
	var st licenceState
	b, err := os.ReadFile(licenceStatePath())
	if err != nil {
		return licenceState{}
	}
	seal, body, ok := strings.Cut(string(b), "\n")
	if !ok || json.Unmarshal([]byte(body), &st) != nil {
		return licenceState{}
	}
	st.Sealed = stateSeal([]byte(body)) == seal
	return st
}

func saveLicenceState(st licenceState) error {
	os.MkdirAll(licenceDir, 0o755)
	body, _ := json.Marshal(st)
	return os.WriteFile(licenceStatePath(), []byte(stateSeal(body)+"\n"+string(body)), 0o644)
}

// LicenceInit بيتنادى مرة واحدة عند التشغيل.
// استثناء «نسخة قديمة» بيتقرر مرة واحدة بس: أول مرة النسخة دي تشتغل على الجهاز،
// وبتتبني على ملفات كانت موجودة قبل ما البرنامج يكتب أي حاجة بنفسه. القرار بيتحفظ
// في license.state ومش بيتحسب تاني — عشان الملفات اللي البرنامج بيكتبها لوحده
// (downloads.json كل ٥ ثواني) متتحولش لدليل على إن الجهاز كان فيه نسخة قديمة.
func LicenceInit(dir string, legacy bool) {
	licenceDir = dir
	if ReadLicenceKey() != "" {
		return // متفعل بمفتاح: ملف الحالة مش محتاجينه
	}
	if _, err := os.Stat(licenceStatePath()); err == nil {
		if !loadLicenceState().Sealed {
			// ملف الحالة اتعبث فيه أو اتلف: بنكتب حالة نضيفة مقفولة بدل ما نفتح البرنامج
			saveLicenceState(licenceState{
				FirstSeen: time.Now().Format(time.RFC3339),
				Machine:   MachineCode(),
			})
		}
		return // القرار اتاخد قبل كده، ومش بيتغير
	}
	saveLicenceState(licenceState{
		Legacy:    legacy,
		FirstSeen: time.Now().Format(time.RFC3339),
		Machine:   MachineCode(),
	})
}

// licenceLegacyInstall بترجّع true لو فيه بيانات موجودة من نسخة قديمة قبل الترخيص
// (يعني البرنامج اشتغل قبل كده على الجهاز ده) — عشان منقفلش على حد عنده شغل قديم.
// لازم تتنادى قبل ما البرنامج يكتب أي ملف بنفسه.
func licenceLegacyInstall() bool { return legacyDataPresent(dataDir()) }

// legacyDataPresent بتشوف لو المجلد فيه ملفات من نسخة ما قبل الترخيص.
func legacyDataPresent(dir string) bool {
	for _, f := range []string{"downloads.json", "settings.json"} {
		if fileExists(filepath.Join(dir, f)) {
			return true
		}
	}
	return false
}

// ReadLicenceKey بترجّع المفتاح المحفوظ أو "".
func ReadLicenceKey() string {
	b, err := os.ReadFile(licenceKeyPath())
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// SaveLicenceKey بتحفظ المفتاح زي ما هو.
func SaveLicenceKey(key string) error {
	os.MkdirAll(licenceDir, 0o755)
	return os.WriteFile(licenceKeyPath(), []byte(strings.TrimSpace(key)), 0o644)
}

// LicenceStatusNow هي حالة الترخيص الحالية على الجهاز ده.
func LicenceStatusNow() LicenceStatus {
	key := ReadLicenceKey()
	st := CheckLicence(key)
	st.HasKey = key != ""
	if !st.OK && key == "" {
		ls := loadLicenceState()
		if ls.Legacy && ls.Sealed {
			st = LicenceStatus{OK: true, Code: "legacy", Edition: "legacy",
				EditionAr: licenceEditionLabels["legacy"], Expiry: "never",
				Machine: MachineCode(), Product: licenceProduct}
		}
	}
	return st
}

// LicenceActivate بتحفظ المفتاح لو صح.
func LicenceActivate(key string) LicenceStatus {
	st := CheckLicence(key)
	if st.OK {
		SaveLicenceKey(key)
	}
	return st
}

// ---------------------------------------------------------------- البوابة

func licenceExempt(path string) bool {
	switch path {
	case "/activate", "/activate.html", "/favicon.png":
		return true
	}
	return strings.HasPrefix(path, "/api/licence")
}

// LicenceGate بتمنع أي صفحة أو API قبل التفعيل.
func LicenceGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if licenceExempt(r.URL.Path) || LicenceStatusNow().OK {
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "locked",
				"reason": licenceReasons["missing"], "machine_code": MachineCode()})
			return
		}
		http.Redirect(w, r, "/activate", http.StatusFound)
	})
}

// ---------------------------------------------------------------- مسارات الويب

func licenceStatusHandler(w http.ResponseWriter, r *http.Request) {
	st := LicenceStatusNow()
	writeJSON(w, map[string]any{"ok": st.OK, "licence": st, "machine_code": MachineCode(),
		"product": licenceProduct, "version": Version})
}

func licenceActivateHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, map[string]any{"ok": false, "error": "method"})
		return
	}
	var body struct {
		Key string `json:"key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": "bad json"})
		return
	}
	st := LicenceActivate(body.Key)
	logInfo("licence activate code=%s", st.Code)
	writeJSON(w, map[string]any{"ok": st.OK, "licence": st, "reason": st.Reason})
}

func licencePageHandler(w http.ResponseWriter, r *http.Request) {
	page, err := webFS.ReadFile("licence.html")
	if err != nil {
		http.Error(w, "licence page missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(page)
}
