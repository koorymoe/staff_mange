# web — واجهة النظام (React + TS)

```
npm install
npm run dev          # http://localhost:5300 — يوكّل /api للسيرفر على 4100
npx tsc --noEmit -p tsconfig.app.json && npx eslint . && npm run build
```

## القواعد
- **سجل الصفحات** `src/lib/pages.ts`: كل صفحة بفعلها المطلوب وترتيب ثابت. القائمة والمسارات تتولد منه. الصفحة اللي ما تملك فعلها = «غير موجودة» **وما تنادي السيرفر**.
- **الأزرار** تظهر بس إذا `can('<الفعل>')` — الواجهة ما تنادي شي مو مسموح (403/404 يسجّل مخالفة).
- **الطلبات** من `src/lib/api.ts` بس (eslint يمنع `fetch` بغيره).
- **التحميل** بـ`useLoad` (يمنع جواب قديم يطمس الجديد، والتحديث بعدّاد).
- **ممنوع** `confirm/prompt/alert` — `askConfirm`/`askInput` من `ui/dialogs`، و`toast` من `ui/toast`.
- **التصميم** بالمتغيرات بـ`src/index.css`: الوضع الغامق يقلب المتغيرات بس، ماكو ألوان بالصفحات.
