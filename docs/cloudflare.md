# ☁️ Cloudflare قدّام النظام (12-15)

**ليش:** واي فاي مكتب بغداد چان يفتح الصفحة ويعلّگ بملف التشغيل الكبير
(~٣٢٠ كيلوبايت مضغوط)، والشريحة تفتح طبيعي. السيرفر بأوروبا، والطريق من
مزوّد الاشتراك إله ضعيف. Cloudflare عنده مركز ببغداد: ملفات `/assets/`
تنحفظ هناك وتنزل من قريب، والباقي يمشي على شبكتهم.

**الخطة المجانية تكفي.** والتراجع زر واحد (آخر الملف).

---

## ٠) حدّث Caddy على السيرفر (قبل تبديل الـnameservers)

ورا Cloudflare كل الطلبات توصل من عناوينهم. بلا هالتحديث، الخادم يشوف
الكل بعنوان واحد، و٨ محاولات دخول غلط من أي موظف تقفل الدخول على الباقين.

```bash
cd ~/staff_mange
git pull origin prod
docker compose up -d --force-recreate caddy
docker compose logs --tail=20 caddy      # لازم ماكو "error"
```

التحديث آمن حتى قبل Cloudflare: الطلب الي ما جاي من Cloudflare ياخذ عنوانه
الحقيقي مثل قبل.

## ١) الحساب والدومين

1. ادخل [dash.cloudflare.com](https://dash.cloudflare.com) وسوّي حساب (Sign up).
2. **Add a domain** ← اكتب `staffmanage.cc` ← **Quick scan for DNS records** ← اختار الخطة **Free**.

## ٢) سجلات DNS

Cloudflare يجيب السجلات الحالية بنفسه. تأكد منها:

| السجل | يأشّر على | السحابة |
|---|---|---|
| `A` باسم `staffmanage.cc` (أو `@`) | عنوان السيرفر | 🟠 Proxied |
| `www` (إذا موجود) | نفس الشي | 🟠 Proxied |
| دومين تطبيق الزبائن، إذا هو تحت `staffmanage.cc` | عنوان السيرفر | 🟠 Proxied |
| `ssh` (سجل جديد تضيفه) | عنوان السيرفر | ⚪ DNS only |
| إيميل (`MX`) وتحقق (`TXT`) | مثل ما هي | ما تتغير |

- **عنوان السيرفر** = نفس العنوان الي تدخل بيه بـssh، أو من لوحة Hetzner (Servers ← IPv4).
- ⚠️ **SSH:** Cloudflare ما يمرّر ssh. إذا تدخل بـ`ssh root@staffmanage.cc`، بعد التحويل
  ادخل بـ`ssh root@ssh.staffmanage.cc` (السجل الرمادي فوگ) أو بالعنوان مباشرة.

## ٣) الإعدادات (سوّيها قبل تبديل الـnameservers)

| وين | الإعداد | ليش |
|---|---|---|
| SSL/TLS ← Overview | **Full (strict)** | شهادة Caddy أصلية. لا تختار Flexible: الصفحة تدوّر بلا نهاية |
| SSL/TLS ← Edge Certificates | **Always Use HTTPS: Off** | Caddy يحوّل لـHTTPS بنفسه، والإطفاء يخلي تجديد شهادته يمشي |
| Speed ← Optimization | **Rocket Loader: Off** | يكسر النظام ويا حماية الصفحة (CSP) |
| Security ← Bots | **Bot Fight Mode: Off** | يحجب بوت التلغرام وواتساب والوكلاء |
| Caching ← Configuration | Browser Cache TTL: **Respect Existing Headers** | |

ماكو حاجة لقواعد كاش: nginx يكتب على `/assets/` كاش ٣٠ يوم (أسماؤها تتغير بكل
بناء)، فـCloudflare يحفظها ببغداد بنفسه. الصفحة نفسها و`sw.js` و`/api/` ما ينحفظن،
والملفات المرفوعة (`/api/files/`) عليها `private` فما تنحفظ عندهم.

## ٤) تبديل الـnameservers

1. Cloudflare يعطيك اثنين، مثل `xxx.ns.cloudflare.com` و`yyy.ns.cloudflare.com`.
2. ادخل على الشركة الي اشتريت منها الدومين ← إعدادات `staffmanage.cc` ← **Nameservers**
   ← **Custom** ← الصق الاثنين بدل القدام ← احفظ.
3. إذا **DNSSEC** مشغّل عندهم، اطفيه أول (وبعدين تشغّله من Cloudflare إذا تريد).
4. الانتظار: عادة من دقايق لساعات، وأحياناً لحد يوم. Cloudflare يبعث إيميل لمن يصير **Active**.

## ٥) تأكد

- على واي فاي المكتب افتح `https://staffmanage.cc/cdn-cgi/trace` ← السطر `colo=` يگول
  منين ديخدمك Cloudflare (`BGW` = بغداد).
- من أي جهاز: `curl -sI https://staffmanage.cc | grep -i "server\|cf-ray"` ← لازم `server: cloudflare`.
- سجّل دخول، جرّب كمال (الصوت)، وبسجل الجلسات شوف إن العنوان عنوانك الحقيقي،
  مو `172.x` أو `104.x`.

## إذا صار شي

- **التراجع:** Cloudflare ← DNS ← اضغط السحابة البرتقالية للسجل وخليها رمادية
  (**DNS only**). الموقع يرجع مباشر للسيرفر خلال دقايق، وتحديث Caddy يضل سليم.
- **مهلة ١٠٠ ثانية:** Cloudflare المجاني يقطع أي طلب يسكت أكثر من ١٠٠ث. بث كمال
  يرسل نبض كل ١٠ث فما يتأثر.
- **حجم الرفع:** حد Cloudflare المجاني ١٠٠ ميغا، وحد النظام ٢٥.
- **عناوين Cloudflare** مكتوبة بـ`Caddyfile` (من cloudflare.com/ips). تتغير نادراً جداً.
