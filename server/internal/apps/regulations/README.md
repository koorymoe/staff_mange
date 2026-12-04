# regulations — لائحة العمل: النص الرسمي بمواد وفقرات، وكل موظف يوافق على النص الحالي، وأي تعديل يطلب موافقة جديدة

**القواعد:** `docs/rules/REGULATIONS.md` (ت٦٩ — على قرار دازاي 10-30 «لائحة العمل»، والقديم `PolicyArticle`/`PrivacyPolicyPoint`/`PrivacyPolicyAcceptance`).

| القاعدة | شلون |
|---|---|
| ١.١ النص | خمس مواد بعشرين فقرة **بنص دازاي الرسمي** (منقول حرفياً من القديم 0413 بالترحيل 69). المادة السادسة (5 فقرات) مسودة **مطفية** |
| ١.٣ الموافقة | على **بصمة** النص الفعّال (SHA-256 للمواد والفقرات بالترتيب) — إذا تغيّر بالأثناء ترفض. سجل يُضاف بس |
| ٢ الإدارة | `regulations.manage` (عام بس): تعديل فقرة أو إضافتها **بسبب**، إطفاء/تشغيل فقرة أو مادة بسبب — بالسجل؛ أي تغيير = الكل يوافقون من جديد. «منو وافق على النص الحالي» |
| شغلي اليوم | بطاقة «📜 لائحة العمل تنتظر موافقتك» للي ما وافق على النص الحالي |

| الفعل | المسار |
|---|---|
| `regulations.read` (SelfOnly) | `GET /api/v1/me/regulations` · `POST /api/v1/me/regulations/accept` `{hash}` |
| `regulations.manage` | `GET /api/v1/regulations` · `GET …/signers` · `POST …/clauses` · `PUT …/clauses/{id}` · `POST …/{article|clause}/{id}/active` |

الصفحات: «لائحة العمل» `/me/regulations` · `/admin/regulations`.
