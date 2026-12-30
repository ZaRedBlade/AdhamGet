AdhamGet 1.5  -  برنامج التنزيل من تطوير أدهم الزرقاني  /  by Adham Elzorkani
=====================================================================

التثبيت (Windows 10/11):
1) فك الضغط عن الملف، ثم شغّل AdhamGet-Setup.exe
   إذا ظهرت شاشة SmartScreen اضغط "More info" ثم "Run anyway"
   (البرنامج غير موقّع رقميًا، لأن التوقيع يحتاج شهادة مدفوعة).
2) اتبع نافذتين: تأكيد التثبيت، ثم هل تريد التشغيل التلقائي مع ويندوز.
3) افتح AdhamGet من قائمة ابدأ أو من أيقونة سطح المكتب.
   البرنامج مجاني ومفتوح المصدر: مفيش مفتاح تفعيل ولا كود جهاز ولا حساب — بيفتح على طول.
   السورس كامل على https://github.com/ZaRedBlade/AdhamGet

إضافة المتصفح / Browser extension:
* Chrome / Edge / Brave:
  افتح chrome://extensions (أو edge://extensions أو brave://extensions)
  فعّل Developer mode، اضغط Load unpacked، واختر المجلد Extension\Chrome-Edge-Brave
  (بعد التثبيت المجلد موجود أيضًا في %LOCALAPPDATA%\Programs\AdhamGet\extension\chromium).
* Firefox:
  افتح about:debugging#/runtime/this-firefox ثم Load Temporary Add-on
  واختر الملف manifest.json داخل Extension\Firefox. (مؤقتة: تُزال عند إغلاق فايرفوكس،
  لأن الإضافة الدائمة تحتاج توقيعًا من Mozilla.)
الاستخدام: كليك يمين على أي رابط > "التنزيل بواسطة AdhamGet"، أو أيقونة الإضافة في الشريط.
لازم البرنامج يكون شغال (بيشتغل على 127.0.0.1:6412 فقط، من جهازك).

المميزات: تنزيل مقسّم على حتى 32 اتصال، إيقاف واستئناف (حتى بعد إغلاق البرنامج)،
طابور، سرعة وزمن متبقي، وتعديل الرابط لو انتهت صلاحيته (زر "تعديل الرابط": يكمل من حيث وقف
لو الملف هو نفسه، ويبدأ من جديد لو اختلف).
الواجهة عربي افتراضيًا، وزر EN للإنجليزي.
السجلات (logs): قائمة ابدأ > AdhamGet logs  (أو %LOCALAPPDATA%\AdhamGet\logs\adhamget.log) — ملف يتدوّر تلقائيًا، وفيه كل أحداث التنزيل والأخطاء.
الإزالة: الإعدادات > التطبيقات، أو Uninstall AdhamGet من قائمة ابدأ.

لو حصلت مشكلة: راسل أدهم على Elbrensh9@gmail.com (اكتب نص الخطأ والمتصفح ونسخة ويندوز، وأرفق ملف السجل لو تحب).
Problem? Email Elbrensh9@gmail.com with the error text, your browser and Windows version.

English quick start: run AdhamGet-Setup.exe, open AdhamGet from the Start menu, load the extension
from the Extension folder (see steps above). Source code is in the Source folder
(Go 1.21+; GOOS=windows go build).
- ffmpeg for HD video is downloaded by the app the first time you merge video and audio (about 120 MB); yt-dlp is included.
