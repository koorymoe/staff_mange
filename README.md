# نظام الأماني v2

إعادة بناء من الصفر.

- الخطة: [docs/PLAN.md](docs/PLAN.md)
- تعليمات الفريق: [AGENTS.md](AGENTS.md)
- الـAPI: `server/` — `cd server && go test ./...`
- **تجربة على جهازك:** [docs/TRY-LOCAL.md](docs/TRY-LOCAL.md) — `docker compose up -d --build` ثم `docker compose run --rm demo`

## النشر ورا بروكسي (Caddy)
عنوان الطالب ينقرا من `X-Real-IP` **بس** إذا الطلب جاي من بروكسي مسجّل بـ`TRUSTED_PROXIES` (عنوان أو CIDR، مفصولة بفاصلة). ورا Caddy على نفس الجهاز:

```
TRUSTED_PROXIES=127.0.0.1          # أو شبكة الحاويات، مثلاً 172.18.0.0/16
```
```
alamani.example {
	reverse_proxy 127.0.0.1:8080 {
		header_up X-Real-IP {remote_host}
	}
}
```
بدونه كل الناس تبين بعنوان البروكسي: قفل الدخول (5 غلطات) يصير لكل اللي يدخلون بنفس الاسم، وحد الدخول (10 بالدقيقة) للموقع كله، وبصمة الحضور من شبكة الشركة تشوف عنوان واحد. السيرفر يكتب تنبيه ⚠️ بسجله أول ما يجيه هيدر بروكسي من عنوان مو مسجّل، وقيمة غلط بـ`TRUSTED_PROXIES` توقفه من البداية.
