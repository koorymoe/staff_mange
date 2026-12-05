# تجربة v2 على جهازك

النسخة تشتغل على جهازك بس، ببيانات وهمية. ما تلمس النظام الحالي ولا بياناته.

## مرة وحدة: نصّب Docker Desktop
- نزّله من **docker.com/products/docker-desktop** (ويندوز أو ماك)، نصّبه، وافتحه.
- انتظر لحد ما يگول إنه شغال (Engine running).

## ١) نزّل كود v2
**أسهل طريقة:** بـGitHub افتح المستودع `koorymoe/staff_mange` ← اختار الفرع **v2** ← زر **Code** ← **Download ZIP**، وفك الضغط.

أو إذا عندك git:
```
git clone -b v2 https://github.com/koorymoe/staff_mange.git alamani-v2
```

## ٢) شغّله
افتح PowerShell (أو Terminal بالماك) **داخل المجلد** اللي بيه ملف `docker-compose.yml`، واكتب:
```
docker compose up -d --build
```
أول مرة ياخذ 5–10 دقايق، لأنه يبني النظام. المرات الجاية ثواني.

## ٣) عبّي بيانات التجربة (مرة وحدة)
```
docker compose run --rm demo
```
يسوي الهيكل الجديد، و11 موظف بمناصبهم وصلاحياتهم، وخدمات وأسعار، و8 زبائن، و6 حجوزات (4 منهن مثبّتة اليوم وباچر)، وعرض سعر، وشكوى.

## ٤) افتح
**http://localhost:8080**

| الحساب | كلمة السر | منو |
|---|---|---|
| `owner` | `Amani-try-2026` | المالك (يشوف كلشي) |
| `demo.ops` | `Demo-try-123` | مدير العمليات |
| `demo.coord` | `Demo-try-123` | منسّقة الحجوزات |
| `demo.leader1` | `Demo-try-123` | ليدر — عنده حجزين اليوم |
| `demo.tech1` | `Demo-try-123` | فني |
| `demo.acc` | `Demo-try-123` | محاسبة |
| `demo.quality` | `Demo-try-123` | رئيس الجودة |
| `demo.store` | `Demo-try-123` | المخازن |

جرّب نفس الشغلة من أكثر من حساب، حتى تشوف كل واحد شنو يطلعله.

## أوامر تحتاجها
| تريد | الأمر |
|---|---|
| توقفه (البيانات تبقى) | `docker compose down` |
| ترجّعه | `docker compose up -d` |
| تحدّثه بعد تعديلات جديدة | نزّل الكود من جديد (أو `git pull`) ثم `docker compose up -d --build` |
| تمسح كلشي وتبدي من الصفر | `docker compose down -v` ثم الخطوات ٢ و٣ |

## إذا صار شي
- **«port is already allocated»:** شي ثاني على 8080. بـ`docker-compose.yml` غيّر `"8080:8080"` إلى `"8090:8080"` وافتح `localhost:8090`.
- **السجل:** `docker compose logs app`

> كلمات السر بهذا الملف للتجربة على جهازك بس — مو للنشر.
