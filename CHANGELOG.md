# Changelog

## 1.6.0 (2026-12-31): الواجهة بقت نافذة ويندوز أصلية — مفيش صفحة ويب جوه البرنامج

- **الواجهة اتكتبت من الأول** بنافذة ويندوز أصلية (Win32 عن طريق مكتبة `lxn/walk`).
  البرنامج مابقاش يفتح صفحة ويب جوه نفسه: مفيش متصفح، مفيش webview، ومفيش Edge app mode.
  ملفات الصفحة القديمة (`index.html`، `app.css`، `app.js`، `dl.html`، `dl.js`) اتشالت.
- كل حاجة كانت شغالة فضلت شغالة: التنزيل بأكتر من اتصال، الإيقاف والاستكمال، الطابور،
  تعديل الرابط، تنزيل الفيديو، واستقبال الروابط من إضافة المتصفح. الـAPI المحلي زي ما هو
  على `127.0.0.1:6412` عشان الإضافة تكمل شغل، ومسار `/` بقى سطر واحد بيقول إن الواجهة نافذة.
- **شاشة بداية** بشعار البرنامج وشريط متحرك، والشعار على النافذة وعلى الملف التنفيذي
  وعلى شريط المهام، ورقم النسخة ظاهر في عنوان النافذة وفي «حول».
- نافذة صغيرة لكل تنزيل زي IDM: الحجم، اللي اتنزل، السرعة، الوقت الباقي، دعم الاستكمال،
  خريطة أجزاء الملف، وجدول فيه سطر لكل اتصال. بتتقفل وتتفتح من زرار «نافذة التنزيل».
- الواجهة عربي أولاً والإنجليزي بزرار واحد، والاختيار بيتحفظ في الإعدادات.
- المحرك والـAPI لسه بيتبنوا وبيشتغلوا على لينكس وماك زي الأول، بس **النافذة على ويندوز بس**:
  واجهة تانية بتتصان على نظام تاني هي أسرع طريقة إن البرنامج يبوظ.
- النسخة القديمة بتتسطب فوق الجديدة عادي؛ التنزيلات والإعدادات زي ما هي.
- أمانة في الكلام: الواجهة اتجربت في بيئة اختبار (ويندوز تحت Wine على لينكس) بالنقر
  والماوس والكيبورد وشاشات لكل نافذة، ومحصلش تشغيل على جهاز ويندوز حقيقي. النص العربي
  في بيئة الاختبار بيطلع معكوس، فتشكيل العربي على ويندوز حقيقي لسه محتاج تجربة.

## 1.5.0 (2026-12-31): البرنامج بقى مفتوح المصدر فعلاً — قفل التفعيل اتشال

- **قفل التفعيل اتحذف خالص** من الكود ومن النسخة اللي بتنزل: البرنامج بيفتح على طول
  من غير مفتاح ومن غير كود جهاز، ومفيش صفحة تفعيل ولا بوابة على الصفحات والـAPI.
  ده كان صح لبرامج تانية بتتباع، لكن AdhamGet سورس مفتوح في ريبو بابلك، فقفل التفعيل
  فيه كان بيمنع الناس من استخدام البرنامج اللي المفروض إنهم يقدروا يبنوه ويشغلوه بنفسهم.
- اتحذف كل اللي كان موجود عشان القفل بس: `app/license.go` وملفات كود الجهاز لكل نظام،
  صفحة `licence.html`، اختبارات الترخيص، و`ci/lock-check.ps1`. مسارات `/activate`،
  `/api/licence` و`/api/licence/activate` مابقتش موجودة (بترجع 404)، وخيار
  `-licence-status` اتشال.
- ملفات `license.key` و`license.state` اللي عند مستخدمين قدام بتتساب مكانها ومابتتقريش
  ومابتأثرش على حاجة.
- CI على ويندوز بقى بيثبت العكس: البرنامج بيفتح من غير مفتاح، `/api/list` بيرد عادي،
  وصفحة التفعيل بترجع 404. اختبارات Go جديدة بتثبت نفس الحاجة (`app/open_test.go`).
- رقم النسخة بقى 1.5.0 في البرنامج وفي خصائص `AdhamGet.exe` و`AdhamGet-Setup.exe`.
- التسطيب فوق نسخة قديمة بيستبدل ملفات البرنامج بس؛ التنزيلات والإعدادات زي ما هي.

## 1.4.1 (2026-12-15): القفل بقى بيمسك فعلاً
- **إصلاح مهم:** استثناء «نسخة قديمة» كان بيتحسب من ملفات البرنامج بيكتبها بنفسه
  (downloads.json بيتكتب أول ما البرنامج يفتح). يعني أي جهاز يتسطّب عليه البرنامج
  ويشتغل مرة، بعدها بيفتح من غير مفتاح. دلوقتي القرار بيتاخد مرة واحدة أول ما النسخة
  تشتغل، من ملفات كانت موجودة قبلها، وبيتحفظ في license.state ومش بيتحسب تاني:
  جهاز جديد يفضل مقفول بعد إعادة التشغيل، و`-cli` بيفضل خارج بكود 3، والـAPI بيرجع 403،
  ومفيش ملف تحميل بيتكتب. اللي عنده بيانات من نسخة قديمة بيفضل مفتوح زي الأول.
- رقم النسخة في خصائص AdhamGet.exe و AdhamGet-Setup.exe بقى 1.4.1 (كان 1.2.0 في
  الخصائص بس، والريجستري والبرنامج بيقولوا 1.4.0).
- CI على ويندوز بقى بيثبت القفل بنفسه على كل نسخة: تسطيب صامت، تشغيل، إعادة تشغيل،
  والتأكد إن الجهاز لسه مقفول، وإن التحميل بيترفض، وإن استثناء النسخة القديمة لسه شغال.
- اختبارات Go جديدة: تنصيب جديد بيفضل مقفول بعد ما البرنامج يكتب ملفاته، والنسخة
  القديمة اللي عندها بيانات بتفضل مفتوحة.

## 1.4.0 (2026-12-08): التفعيل
- البرنامج بقى بيتقفل من غير مفتاح تفعيل صالح: أول مرة بتفتح شاشة فيها كود الجهاز
  وخانة المفتاح، وكل الصفحات والـAPI مقفولة قبل التفعيل (بترجع لصفحة التفعيل).
- المفتاح موقّع ومربوط بالجهاز وبالبرنامج: مفتاح برنامج تاني أو جهاز تاني بيترفض
  برسالة عربية واضحة. الشغل كله أوفلاين — مفيش سيرفر ولا اشتراك.
- اللي عنده نسخة قديمة وعنده بيانات (downloads.json أو settings.json): بيفضل مفتوح.
- `AdhamGet.exe -licence-status` بيطبع حالة الترخيص وكود الجهاز (JSON).
- اختبارات Go للمفاتيح والبوابة + CI على ويندوز: تنصيب جديد مقفول، الصفحة الرئيسية
  بتحوّل للتفعيل، الـAPI بيرفض، ولقطة شاشة لشاشة التفعيل.
- معاها شغل 1.3.0 اللي كان في السورس ومتنزلش: تحميل فيديو من لينك صفحة، ورفض الإعلانات،
  وامتداد 1.2.0 بيلاقي الفيديو في الصفحة.

What changed in each version and why. Dates come from the git history. Anything not tested is said so.

## Unreleased: video downloads, app 1.3.0 and extension 1.2.0 (2026-12-05, source only, not released)

Added
- **Video from a page link.** Add download > paste a page link (YouTube or any site yt-dlp reads) > "Find video" > pick a quality. The real video is offered and downloaded with yt-dlp; ffmpeg joins video and audio for HD. On Windows both tools are fetched on first use. On Linux/macOS, install ffmpeg yourself for HD (without it only ready-made file qualities are listed).
- **Ads are never offered.** Ad servers and ad paths are refused (doubleclick, IMA, VAST, /ads/, preroll and similar). On pages with several players the ad creatives are dropped and the real video is chosen; a clip of 30 seconds or less next to a much longer one is flagged.
- **Extension 1.2.0 finds the video on the page.** The toolbar badge counts real videos. The popup lists direct files (mp4, webm), HLS and DASH streams it saw, and a "page video" row that asks the app for qualities. Players inside ad containers (YouTube ad-showing, IMA, video-ads, JW Player, Video.js and others) and files they play are skipped.
- Settings: "Browser cookies" for sites that ask for a login or a bot check (passes the browser's cookies to yt-dlp).
- `adhamget -video <page link> [-q h720]` downloads a video from the command line.

Tested: see the README section "Video downloads". Not tested: YouTube end to end (blocked from the test server by YouTube's bot check), Windows, Firefox.

## Also unreleased (2026-12-03, source only)

Added
- "Problem? Email" with Adham's address in the app footer and in the download window when a download fails, in Arabic and English. The installer README has it too.

Tested: `go vet`, `go test`, a Linux build, a Windows cross compile, and headless Chrome screenshots of both pages (Arabic). Not tested on Windows. The installer and release zip were not rebuilt, so released builds do not have this yet.

## Extension 1.1.0 (2026-12-03)

Adham reported that the extension sometimes shows an error. He did not have the error text, so these fixes come from reading the code, not from reproducing his case.

Fixed
- Every failure said "Start the AdhamGet app first", even when the app was running and refused the link. Now there are separate messages: app not running, link not supported, app rejected the request, app not responding.
- Links that are not http or https (chrome://, blob:, data:, javascript:) are no longer sent to the app. The extension says so instead.
- Requests had no time limit and could hang. They now time out after 5 seconds and retry once.
- The popup used callbacks on the `browser` namespace, which Firefox does not support, so the status line and buttons could fail there. The popup and background script now use promises.
- Unchecked errors from the context menu and notification calls are now handled.

Tested: a Node script runs `background.js` against a mock server (bad scheme, HTTP 400, a 500 then success, a hang, app down). All cases pass.
Not tested: a real browser (Chrome, Edge, Brave, Firefox) or the real app. The installer and release zip still contain extension 1.0.0 until they are rebuilt.

## App 1.2.0 (2026-12-01)

Added
- A window for each download with size, downloaded amount, speed, time left, a map of the file parts and one row per connection. A Settings option turns it off.

Fixed
- Numbers in the Arabic download table showed in the wrong order (2026-11-30).

Tested on Linux only (`go test -race`, headless Chrome screenshots). Not tried on Windows.

## 1.0.0 (2026-11-30)

First version: segmented downloads, pause and resume, queue, Arabic and English interface, Windows installer, and the browser extension for Chrome, Edge, Brave and Firefox. Not tested on a real Windows machine.
