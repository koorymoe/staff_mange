# نظام المولدات والكهرباء — نظام مستقل

نظام وحده، **مو جزء من نظام الشركة**. بس هو بنفس المستودع ويستعمل نفس الأساس (الدخول، الصلاحيات، التدقيق، الملفات):

| | نظام الشركة | نظام المولدات والكهرباء |
|---|---|---|
| السيرفر | `server/cmd/api` | `server/cmd/power` |
| المنفذ (محلي) | 4100 (بالـdocker 8080) | 4200 (بالـdocker **8090**) |
| القاعدة | قاعدته | **قاعدة ثانية** (بيها جداول الأساس والمولدات بس) |
| الحسابات | حسابات الشركة | **حسابات خاصة بيه** ومدير خاص بيه |
| الواجهة | `web/` (`npm run build`) | `web/power` (`npm run build:power` → `web/dist-power`) |
| كوكي الجلسة | `alm_session` | `pwr_session` (تشغّلهم سوا على نفس الجهاز بلا ما يطلّع واحد الثاني) |

## التجربة على جهازك (Docker)

```
git checkout generators-electricity
git pull
docker compose -f docker-compose.power.yml up -d --build
docker compose -f docker-compose.power.yml run --rm demo-power
```
الأمر الثاني يعبّي شهر شغل محاكى (5 مواقع، 6 مولدات، 22 قاطع، موردين، 5 فنيين، تقارير وأعطال وتوريد). ياخذ دقيقة تقريباً، ولازم يخلص بـ`✅ خلصت تجربة المولدات والكهرباء`.

افتح **http://localhost:8090**

| الحساب | كلمة السر | منو |
|---|---|---|
| `admin` | `Power-try-2026` | مدير نظام المولدات (يفتح الحسابات ويعطي الأدوار) |
| `demo.pw.sup` | `Demo-try-123` | مشرف المولدات والكهرباء |
| `demo.pw.supply` | `Demo-try-123` | التوريد |
| `demo.pw.ahmed` · `demo.pw.mustafa` · `demo.pw.haider` · `demo.pw.abbas` · `demo.pw.sajjad` | `Demo-try-123` | فنيين ميدانيين (يفتحلهم «مهامي» مباشرة) |

تأكد إنه اشتغل: `docker compose -f docker-compose.power.yml logs app | grep -E "👑|⚡"` لازم يطلع `👑 انفتح حساب المالك: admin` و`⚡ نظام المولدات والكهرباء شغال`.

| تريد | الأمر |
|---|---|
| توقفه (البيانات تبقى) | `docker compose -f docker-compose.power.yml down` |
| تمسح بيانات التجربة وتبدي من جديد | `docker compose -f docker-compose.power.yml down -v` |

> حساب المدير ينفتح **أول مرة بس** (لما القاعدة فاضية). إذا غيّرت `OWNER_PASSWORD` بعدين، ما يتغيّر — امسح القاعدة (`down -v`) أو غيّر الكلمة من داخل النظام.

## الأدوار

أول ما يدخل المدير «👥 الحسابات والصلاحيات» يضغط **⚙️ جهّز الأدوار** (إذا ما شغّل بيانات التجربة)، وبعدها يفتح حسابات:

| الدور | الرمز | شنو يفتح |
|---|---|---|
| مشرف المولدات والكهرباء | `power_sup` | `power.view` + `power.dispatch` + `power.manage` |
| التوريد | `power_supply` | `power.view` + `power.supply` |
| فني ميداني | `power_field` | `power.field` |

## بلا Docker (للمطوّر)

```
# السيرفر (قاعدة خاصة بيه)
cd server
DATABASE_URL='postgres://…/power?sslmode=disable' JWT_SECRET=<32 حرف أو أكثر> \
  OWNER_USERNAME=admin OWNER_PASSWORD=… WEB_DIR=../web/dist-power go run ./cmd/power   # المنفذ 4200

# الواجهة
cd web && npm run build:power        # أو للتطوير: npm run dev:power (5400، يحوّل /api لـ4200)

# بيانات التجربة
BASE=http://localhost:4200 DATABASE_URL='postgres://…/power?sslmode=disable' FILES_DIR=… \
  OWNER_USERNAME=admin OWNER_PASSWORD=… go run ./cmd/demo-power
```
