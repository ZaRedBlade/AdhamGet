package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// المفاتيح دي حقيقية وموقّعة بمفتاح البائع، على كود جهاز وهمي (MHL-2K7Q-4X9Z-A3BC-D5EF)
// عشان مفيش جهاز حقيقي يتفعل بالغلط. الاختبار بيحاكي كود الجهاز في ذاكرته بس.
const (
	testMachine     = "MHL-2K7Q-4X9Z-A3BC-D5EF"
	testKeyOK       = "MHL2.TUhMMnxhZGhhbWdldHxNSEwtMks3US00WDlaLUEzQkMtRDVFRnxmdWxsfG5ldmVy._VOsjejln-RLP2C2C-wvdDlG2jiFCrHse-k18hZ57de-9Cws-UTyBCXlEGYGq7Ci_4hGnSpAwdrfPN4Z0a2LCQ"
	testKeyOtherM   = "MHL2.TUhMMnxhZGhhbWdldHxNSEwtQUFBQS1CQkJCLUNDQ0MtRERERHxmdWxsfG5ldmVy.wsdQcydm8CHJbtpRBaTIeHzSaIZAxaG-4jITT93AEw6MdOCKoChOulQY2rP71SIOw6pZnULlc1PCPW7eQV8xAw"
	testKeyExpired  = "MHL2.TUhMMnxhZGhhbWdldHxNSEwtMks3US00WDlaLUEzQkMtRDVFRnx0cmlhbHwyMDIwLTAxLTAx.HB8HvCvpG-L_iS1ZwOltVVcTTcL2x_M3ey9ByAr6vU3j_YvosGgkE4g-ArNKOPbdu62imiu8KyWUS3KWoDEDCA"
	testKeyTampered = "MHL2.TUhMMnxhZGhhbWdldHxNSEwtMks3US00WDlaLUEzQkMtRDVFRnxmdWxsfG5ldmVy._VOsjejln-RLP2C2C-wvdDlG2jiFCrHse-k18hZ57de-9Cws-UTyBCXlEGYGq7Ci_4hGnSpAwdrfPN4ZAAAAAA"
	testKeyCafe     = "MHL2.TUhMMnxjYWZlfE1ITC0ySzdRLTRYOVotQTNCQy1ENUVGfGZ1bGx8MjAyNy0wMy0wNg.CQGgkMRp0RjvIBO_O4NSqWMcynTM7T-MNM53hmo15uclZfoFA-GS_PsvjdU6A5qwIPrmK6d3GQvSKI6Kkfq_BQ"
	testKeyV1       = "MHL1.TUhMMXxNSEwtMks3US00WDlaLUEzQkMtRDVFRnxmdWxsfG5ldmVy.N1C5_-PFVZDjYyPfrSOe_BaJYj-2XlwZLZsvdhOj75HcIQTio3X2QkGpAnpjc5NC47LI1OUyws4AhcvWiy2TCA"
)

// useTestMachine بتخلي كود الجهاز ثابت في الاختبار وبترجّع دالة ترجّع الحالة الأصلية.
func useTestMachine(t *testing.T) {
	t.Helper()
	oldFn, oldDir := machineCodeFn, licenceDir
	machineCodeFn = func() string { return testMachine }
	licenceDir = t.TempDir()
	t.Cleanup(func() { machineCodeFn, licenceDir = oldFn, oldDir })
}

func TestLicenceCanary(t *testing.T) {
	if !LicenceCanaryOK() {
		t.Fatal("المفتاح العام في النسخة مش مفتاح البائع")
	}
}

func TestLicenceFreshInstallLocked(t *testing.T) {
	useTestMachine(t)
	LicenceInit(licenceDir, false)
	st := LicenceStatusNow()
	if st.OK || st.Code != "missing" {
		t.Fatalf("تنصيب جديد لازم يكون مقفول، طلع %+v", st)
	}
	if st.Machine != testMachine {
		t.Fatalf("كود الجهاز %q", st.Machine)
	}
}

func TestLicenceVectors(t *testing.T) {
	useTestMachine(t)
	LicenceInit(licenceDir, false)
	cases := []struct {
		name, key, want string
	}{
		{"مفتاح صح", testKeyOK, "ok"},
		{"مفتاح برنامج تاني", testKeyCafe, "product"},
		{"سجل قديم MHL1", testKeyV1, "format"},
		{"جهاز تاني", testKeyOtherM, "machine"},
		{"منتهي", testKeyExpired, "expired"},
		{"متلاعب فيه", testKeyTampered, "signature"},
		{"فاضي", "", "missing"},
		{"نص مش مفتاح", "hello", "format"},
	}
	for _, c := range cases {
		if got := CheckLicence(c.key); got.Code != c.want {
			t.Errorf("%s: طلع %q والمتوقع %q (%s)", c.name, got.Code, c.want, got.Reason)
		}
	}
}

func TestLicenceActivateAndPersist(t *testing.T) {
	useTestMachine(t)
	LicenceInit(licenceDir, false)
	if st := LicenceActivate(testKeyOK); !st.OK {
		t.Fatalf("المفتاح الصح اترفض: %+v", st)
	}
	if _, err := os.Stat(filepath.Join(licenceDir, "license.key")); err != nil {
		t.Fatal("مفيش ملف مفتاح اتحفظ")
	}
	LicenceInit(licenceDir, false) // زي إعادة تشغيل
	if st := LicenceStatusNow(); !st.OK || st.Edition != "full" {
		t.Fatalf("بعد إعادة التشغيل: %+v", st)
	}
	if st := LicenceActivate(testKeyOtherM); st.OK {
		t.Fatal("مفتاح جهاز تاني اتحمل")
	}
	if st := LicenceStatusNow(); !st.OK {
		t.Fatalf("مفتاح غلط لغي المفتاح الصح: %+v", st)
	}
}

func TestLicenceLegacyInstallStaysOpen(t *testing.T) {
	useTestMachine(t)
	t.Setenv("ADHAMGET_DATA", licenceDir) // نفس مجلد البيانات اللي البرنامج بيقراه
	os.WriteFile(filepath.Join(licenceDir, "downloads.json"), []byte(`{"items":[]}`), 0o644)
	if !licenceLegacyInstall() {
		t.Fatal("مش شايف إن ده تنصيب قديم")
	}
	LicenceInit(licenceDir, licenceLegacyInstall())
	st := LicenceStatusNow()
	if !st.OK || st.Code != "legacy" {
		t.Fatalf("تنصيب قديم عنده بيانات لازم يفضل مفتوح، طلع %+v", st)
	}
	// لو ملف الحالة اتعبث فيه، الاستثناء بيسقط
	b, _ := os.ReadFile(filepath.Join(licenceDir, "license.state"))
	tampered := strings.Replace(string(b), `"legacy":true`, `"legacy":true,"x":1`, 1)
	if tampered == string(b) {
		t.Fatalf("مش عارف أعبث في ملف الحالة: %s", b)
	}
	os.WriteFile(filepath.Join(licenceDir, "license.state"), []byte(tampered), 0o644)
	if st := LicenceStatusNow(); st.OK {
		t.Fatalf("ملف حالة متلاعب فيه فتح البرنامج: %+v", st)
	}
}

func TestLicenceGate(t *testing.T) {
	useTestMachine(t)
	LicenceInit(licenceDir, false)
	m := newMgr(t)
	srv := httptest.NewServer(LicenceGate(NewServer(m)))
	defer srv.Close()

	get := func(path string) *http.Response {
		client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}}
		resp, err := client.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	if r := get("/"); r.StatusCode != http.StatusFound || r.Header.Get("Location") != "/activate" {
		t.Fatalf("الصفحة الرئيسية لازم تحوّل للتفعيل، طلعت %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	r := get("/api/list")
	r.Body.Close()
	if r.StatusCode != http.StatusForbidden {
		t.Fatalf("الـAPI لازم يترفض قبل التفعيل، طلع %d", r.StatusCode)
	}
	r = get("/activate")
	body := make([]byte, 4096)
	n, _ := r.Body.Read(body)
	r.Body.Close()
	if r.StatusCode != http.StatusOK || !strings.Contains(string(body[:n]), "كود الجهاز") {
		t.Fatalf("صفحة التفعيل مش شغالة: %d", r.StatusCode)
	}

	// بعد التفعيل البوابة بتفتح
	if st := LicenceActivate(testKeyOK); !st.OK {
		t.Fatalf("التحميل فشل: %+v", st)
	}
	if r := get("/"); r.StatusCode != http.StatusOK {
		t.Fatalf("بعد التفعيل الصفحة الرئيسية لسه مقفولة: %d", r.StatusCode)
	}
	if r := get("/api/list"); r.StatusCode != http.StatusOK {
		t.Fatalf("بعد التفعيل الـAPI لسه مقفول: %d", r.StatusCode)
	}
}

// useTestMachineAt بتثبّت كود الجهاز ومجلد الترخيص على مجلد معيّن.
func useTestMachineAt(t *testing.T, dir string) {
	t.Helper()
	oldFn, oldDir := machineCodeFn, licenceDir
	machineCodeFn = func() string { return testMachine }
	licenceDir = dir
	t.Cleanup(func() { machineCodeFn, licenceDir = oldFn, oldDir })
}

// جهاز نضيف لازم يفضل مقفول حتى بعد ما البرنامج يكتب ملفاته بنفسه.
func TestLicenceFreshInstallStaysLockedAfterTheAppWritesItsFiles(t *testing.T) {
	dir := t.TempDir()
	useTestMachineAt(t, dir)
	if legacyDataPresent(dir) {
		t.Fatal("مجلد نضيف اتشاف كنسخة قديمة")
	}
	LicenceInit(dir, legacyDataPresent(dir))
	if st := LicenceStatusNow(); st.OK {
		t.Fatalf("تنصيب جديد اتفتح من أول مرة: %+v", st)
	}
	// البرنامج بيكتب ملفاته بنفسه أول ما يشتغل (downloads.json كل ٥ ثواني)
	for _, f := range []string{"downloads.json", "settings.json"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(`{"items":[]}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	LicenceInit(dir, legacyDataPresent(dir)) // إعادة تشغيل
	st := LicenceStatusNow()
	if st.OK {
		t.Fatalf("البرنامج فتح نفسه بعد ما كتب ملفاته: %+v", st)
	}
	if st.Code != "missing" {
		t.Fatalf("كود الترخيص غريب بعد إعادة التشغيل: %+v", st)
	}
	// ومهما اتنادى بـ legacy=true بعد كده، القرار مش بيتغير
	LicenceInit(dir, true)
	if st := LicenceStatusNow(); st.OK {
		t.Fatalf("القرار اتغير في تشغيل تاني: %+v", st)
	}
}

// القرار بيتاخد مرة واحدة: نسخة قديمة عندها بيانات بتفضل مفتوحة على طول.
func TestLicenceLegacyDecisionIsRecordedOnce(t *testing.T) {
	dir := t.TempDir()
	useTestMachineAt(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	LicenceInit(dir, legacyDataPresent(dir))
	if st := LicenceStatusNow(); !st.OK || st.Code != "legacy" {
		t.Fatalf("نسخة قديمة عندها بيانات لازم تفضل مفتوحة، طلعت %+v", st)
	}
	LicenceInit(dir, false) // تشغيل تاني: القرار المحفوظ هو اللي بيحكم
	if st := LicenceStatusNow(); !st.OK || st.Code != "legacy" {
		t.Fatalf("الاستثناء ضاع في تشغيل تاني: %+v", st)
	}
}

// ملف حالة متعبث فيه بيتكتب من جديد مقفول، مش بيفتح البرنامج.
func TestLicenceTamperedStateIsRewrittenLocked(t *testing.T) {
	dir := t.TempDir()
	useTestMachineAt(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "downloads.json"), []byte(`{"items":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	LicenceInit(dir, legacyDataPresent(dir))
	if st := LicenceStatusNow(); !st.OK {
		t.Fatalf("الاستثناء مش شغال: %+v", st)
	}
	statePath := filepath.Join(dir, "license.state")
	b, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, append([]byte("deadbeef\n"), b...), 0o644); err != nil {
		t.Fatal(err)
	}
	LicenceInit(dir, legacyDataPresent(dir))
	if st := LicenceStatusNow(); st.OK {
		t.Fatalf("ملف حالة متلاعب فيه فتح البرنامج: %+v", st)
	}
}
