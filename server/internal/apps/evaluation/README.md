# evaluation — التقييم

**القواعد:** `docs/rules/EVALUATION.md` (معتمدة 12-03). **المرحلة أ** (هاي): البيانات الجديدة (القسم ٥) + التأكيد (٠.٥) + المشاكل (٠.١٢) + الشغل الإضافي (٠.١١). **ب)** الحسبة (المجموعات والأوزان والبنود والملاحظات والدوام والفلوس). **ج)** الشهر والاعتراض والصفحات.

**قواعد ثابتة:** المالك **ما ينقيّم أبداً** (`evaluated`: موظف فعّال مو المالك) · ماكو غرامات · كل شي بالتدقيق · ماكو حذف (trigger).

| القاعدة | شلون |
|---|---|
| ٥.١ نجوم بعد الحجز | `eval_ratings` (ترحيل 43) `source = crew` (الليدر الحالي يقيّم كل فني بحجزه) أو `leader` (**المنسّق اللي ثبّت الحجز** — آخر حدث `confirmed` — يقيّم الليدر). بعد الإنجاز وخلال **14 يوم**، **مرة وحدة** لكل (حجز، مقيّم، موظف). «تقييماتي» تطلع الحجوزات اللي بيها أحد ما تقيّم |
| ٠.٥ السلبي بالتأكيد | 1–2 نجمة **بسبب إجباري** وحالتها `pending` — **ما تنحسب**. مدير الإدارة أو نائبه (`evaluation.confirm` بنطاق وحداته) يأكد (`confirmed`) أو يقبل المبرر (`dismissed` بسبب). **اللي قيّم واللي عليه ما يأكدون** (الخدمة + `CHECK`). المحسوم ما يتغير (trigger). 3–5 نجوم `counted` |
| ٥.٢ تقييم دوري | المسؤول (`evaluation.team` — **موظفين وحداته بس**، وإلا 404)، المراقب (`evaluation.monitor` — الكل)، المالك (`source = owner`). ما تقيّم نفسك |
| ٥.٣ المهام الإضافية | `eval_tasks`: المسؤول يكلّف (مو نفسه، موعد من اليوم) ← الموظف «خلصت» ← المسؤول يأكد (مو صاحبها). **الدرجة من يوم «خلصت»: بموعدها 1، يوم تأخير 0.5، أكثر 0** (`TaskScore`). الإلغاء بسبب. المسكّرة ما تتغير |
| ٠.١٢ / ٥.٤ مشاكل الزملاء | `eval_problems`: أي موظف يسجّل مشكلة بين اثنين ← مدير الإدارة (طرف منها بنطاقه، **وهو مو طرف**) يحكم: **الغلطان واحد من الطرفين أو ماحد** (`CHECK`) — تنحسب بس عليه |
| ٥.٥ التقرير اليومي | `eval_reports`: تقرير واحد باليوم وينضاف بس. المسؤول يقيّم **المحتوى** مرة وحدة (`source = report`) |
| عذر التأخير | `eval_late_excuses`: ليوم من آخر 7 أيام، مرة لليوم ← المسؤول يقبل (التأخير ما ينحسب) أو يرفض بسبب |
| ٠.١١ / ٥.٧ الشغل الإضافي | `eval_extra_work`: المسؤول يعطي +1 لـ+5 بسبب، **والمجموع بالشهر لحد +5** (trigger). ما ينقّص أبداً |
| ٥.٦ الوقت القياسي | **المتعلَّم = وسيط** مدة الشغل (`started` ← `finished`) للحجوزات اللي بيها خدمة وحدة، آخر **90 يوم**، ويحتاج **5 حجوزات**. تعديل المالك يغلب، و«رجّعه للمتعلَّم» (`minutes = NULL`). السجل يبقى |
| ٥.٨ صندوق التأكيد | «⚖️ تنتظر تأكيدك»: السلبي والمشاكل بنطاقه. **تذكير يومي** بعددها لكل مأكِّد (`Sweep` بالفاحص — مرة باليوم) |
| ٠.٨ الموظف يشوف | النجوم اللي جاته **بالمصدر بلا اسم المقيّم** |

## الأفعال
| الفعل | منو | المسار |
|---|---|---|
| `evaluation.my` (SelfOnly) | الموظف | `GET /api/v1/me/evaluation` · `POST …/bookings/{id}/rate` · `POST …/tasks/{id}/claim` · `POST …/report` · `POST …/excuses` · `GET …/people` · `POST …/problems` |
| `evaluation.team` (بالوحدة) | المسؤول | `GET /api/v1/evaluation/team/people` · `POST …/team/ratings` · `GET/POST …/team/tasks` · `POST …/tasks/{id}/confirm\|cancel` · `GET …/team/reports` · `POST …/reports/{id}/rate` · `GET …/team/excuses` · `POST …/excuses/{id}/decide` · `POST …/team/extra` |
| `evaluation.confirm` (بالوحدة) | مدير الإدارة/نائبه | `GET /api/v1/evaluation/confirm` · `POST …/confirm/ratings/{id} {confirm, note}` · `POST …/confirm/problems/{id} {atFault, note}` |
| `evaluation.monitor` (Unscoped) | المراقب | `GET /api/v1/evaluation/monitor/people` · `POST …/monitor/ratings` |
| `evaluation.standard_times` (OwnerOnly) | المالك | `GET /api/v1/evaluation/standard-times` · `PUT …/{service} {minutes, reason}` |

## الواجهة
«تقييماتي» `/me/evaluation` · «تقييم فريقي» `/admin/eval-team` (تقييم، المهام، التقارير، الأعذار، شغل إضافي) · «تنتظر تأكيدك» `/admin/eval-confirm` · «تقييم المراقب» `/admin/eval-monitor` · «الأوقات القياسية» `/admin/standard-times`.
