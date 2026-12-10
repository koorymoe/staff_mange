# الواجهة القديمة على سيرفر v2 — الخطة والتغطية

> طلب دازاي 12-10: الواجهة القديمة تبقى نفسها للموظفين، والباك اند يصير v2. **ماكو نشر على برود إلا بكلمته بعد ما يراجع.**
> هذا الملف يتولد: `python3 scripts/oldui/coverage.py > docs/OLD-UI-ON-V2.md`.

## كيف يشتغل

- `oldweb/` = واجهة `avg` نفسها بتعديلين: `API_URL=/api/v1/old`، والدخول يمر بدخول v2. السيرفر يقدّمها بـ`WEB_DIR=oldweb/dist`.
- تطبيق `oldui` = طبقة توافق: كل مسار قديم يتسجل **على فعل v2 الأصلي** وينادي مسار v2 الأصلي من الداخل (`fwd.go`) ويترجم الشكل بس —
  فالصلاحية والنطاق والتدقيق والكتابة كلها من تطبيق v2 نفسه. التوافق ما يگدر يفتح شي ما يفتحه v2.
- الصلاحيات من المنصب + اليدوي، مترجمة لأسماء القديم (`oldui/perms.go`) — القائمة تخفي الشاشة اللي ما إله.
- الشاشة اللي ما إلها مقابل بـv2 تطلع للمالك بس لحد ما يقرر (تبقى / تنشال / تنبني بـv2).

## الأرقام

- ✅ محوّل: **129**  ·  🔧 إله تطبيق بـv2 ويحتاج محوّل: **768**  ·  — ما إله مقابل بـv2 (قرارك): **136**  ·  ❓ ما مصنّف: **0**
- المجموع: **1033** مسار (من `oldweb/src`)

## حسب القسم

| القسم (القديم) | تطبيق v2 | ✅ | 🔧 | — | ❓ |
|---|---|---|---|---|---|
| `bookings` | bookings | 10 | 63 | 0 | 0 |
| `ai` | الذكاء (ماتركس والوكلاء القدماء) | 0 | 0 | 59 | 0 |
| `inventory` | tools/stock | 5 | 35 | 0 | 0 |
| `vehicles` | fleet | 3 | 31 | 0 | 0 |
| `employees` | accounts/employment | 3 | 27 | 0 | 0 |
| `projects` | projects | 0 | 28 | 0 | 0 |
| `training-center` | training | 0 | 26 | 0 | 0 |
| `gps` | gps | 0 | 23 | 0 | 0 |
| `leader-invoices` | finance | 0 | 21 | 0 | 0 |
| `me` | profile | 7 | 12 | 0 | 0 |
| `org` | org/orgdesk | 7 | 10 | 0 | 0 |
| `secretary` | السكرتير | 0 | 0 | 17 | 0 |
| `matrix` | ماتركس | 0 | 0 | 17 | 0 |
| `customer-app` | تطبيق الزبائن القديم (v2 إله customer/ منفصل) | 0 | 0 | 17 | 0 |
| `permissions` | authz | 2 | 12 | 0 | 0 |
| `remote-hours` | remotehours | 0 | 13 | 0 | 0 |
| `solar` | solar | 0 | 13 | 0 | 0 |
| `funds` | finance | 0 | 13 | 0 | 0 |
| `complaints` | quality | 9 | 3 | 0 | 0 |
| `attendance` | attendance | 5 | 6 | 0 | 0 |
| `procurement` | purchasing | 8 | 3 | 0 | 0 |
| `owner` | desk | 0 | 10 | 0 | 0 |
| `suppliers` | purchasing | 8 | 1 | 0 | 0 |
| `extra-tasks` | requests | 0 | 9 | 0 | 0 |
| `core` | authz | 1 | 8 | 0 | 0 |
| `staff-score` | evaluation | 0 | 8 | 0 | 0 |
| `leaves` | leaves | 5 | 3 | 0 | 0 |
| `quotations` | quotations | 0 | 8 | 0 | 0 |
| `solar-inquiries` | solar | 0 | 8 | 0 | 0 |
| `plan-sets` | design | 0 | 8 | 0 | 0 |
| `exhibitions` | media | 0 | 7 | 0 | 0 |
| `services` | services | 1 | 6 | 0 | 0 |
| `customers` | customers | 6 | 1 | 0 | 0 |
| `workplace-issues` | quality | 0 | 7 | 0 | 0 |
| `auth` | accounts | 1 | 5 | 0 | 0 |
| `stats-management` | desk | 0 | 6 | 0 | 0 |
| `quality-follow-ups` | quality | 0 | 6 | 0 | 0 |
| `duplicate-candidates` | customers | 0 | 6 | 0 | 0 |
| `it` | itassets | 0 | 6 | 0 | 0 |
| `network-cost` | costcalc | 0 | 6 | 0 | 0 |
| `tech-suppliers` | purchasing | 6 | 0 | 0 | 0 |
| `kpi` | evaluation | 0 | 6 | 0 | 0 |
| `training` | training | 0 | 6 | 0 | 0 |
| `privacy-policy` | regulations | 0 | 6 | 0 | 0 |
| `design-forms` | design | 0 | 6 | 0 | 0 |
| `rework` | quality | 0 | 6 | 0 | 0 |
| `design-sets` | design | 0 | 6 | 0 | 0 |
| `product-requests` | purchasing | 0 | 5 | 0 | 0 |
| `service-studies` | services | 0 | 5 | 0 | 0 |
| `products` | stock | 0 | 5 | 0 | 0 |
| `letters` | letters | 0 | 5 | 0 | 0 |
| `training-programs` | training | 0 | 5 | 0 | 0 |
| `achievements` | evaluation | 2 | 3 | 0 | 0 |
| `peer` | evaluation | 0 | 5 | 0 | 0 |
| `staff-ratings` | evaluation | 0 | 5 | 0 | 0 |
| `monitor-reviews` | evaluation | 0 | 5 | 0 | 0 |
| `justifications` | evaluation | 0 | 5 | 0 | 0 |
| `project-payments` | projects | 0 | 5 | 0 | 0 |
| `vehicle-missions` | fleet | 3 | 2 | 0 | 0 |
| `work-reports` | bookings | 0 | 5 | 0 | 0 |
| `manager-requests` | requests | 0 | 5 | 0 | 0 |
| `employee-stats` | evaluation | 0 | 5 | 0 | 0 |
| `wa` | whatsapp | 0 | 5 | 0 | 0 |
| `late-excuses` | attendance | 0 | 5 | 0 | 0 |
| `voice` | الأوامر الصوتية | 0 | 0 | 4 | 0 |
| `attendance-icon-requests` | attendance | 0 | 4 | 0 | 0 |
| `discipline` | regulations | 0 | 4 | 0 | 0 |
| `credits` | finance | 4 | 0 | 0 | 0 |
| `announcements` | announcements | 1 | 3 | 0 | 0 |
| `assistant` | المساعد | 0 | 0 | 4 | 0 |
| `dashboard` | desk | 0 | 4 | 0 | 0 |
| `service-prices` | services | 0 | 4 | 0 | 0 |
| `vip-customers` | customers | 1 | 3 | 0 | 0 |
| `booking-delete-requests` | bookings | 0 | 4 | 0 | 0 |
| `design-assets` | design | 0 | 4 | 0 | 0 |
| `supplier-relations` | purchasing | 4 | 0 | 0 | 0 |
| `vehicle-incidents` | fleet | 0 | 4 | 0 | 0 |
| `vehicle-bookings` | fleet | 4 | 0 | 0 | 0 |
| `matrix-courier` | ماتركس | 0 | 0 | 4 | 0 |
| `design-sections` | design | 0 | 4 | 0 | 0 |
| `tool-custody` | tools | 4 | 0 | 0 | 0 |
| `checklists` | bookings | 0 | 3 | 0 | 0 |
| `tech-showcase` | media | 0 | 3 | 0 | 0 |
| `finance` | finance | 0 | 3 | 0 | 0 |
| `security` | الأمان (الأجهزة) | 0 | 0 | 3 | 0 |
| `paperwork` | bookings | 0 | 3 | 0 | 0 |
| `location-pings` | fleet | 0 | 3 | 0 | 0 |
| `expenses` | finance | 3 | 0 | 0 | 0 |
| `car-wash` | fleet | 3 | 0 | 0 | 0 |
| `staff-requests` | requests | 0 | 3 | 0 | 0 |
| `performance-reviews` | evaluation | 0 | 3 | 0 | 0 |
| `project-work-types` | projects | 0 | 3 | 0 | 0 |
| `departments` | org | 0 | 3 | 0 | 0 |
| `kpi-criteria` | evaluation | 0 | 3 | 0 | 0 |
| `quality` | quality | 0 | 3 | 0 | 0 |
| `cart` | bookings | 0 | 3 | 0 | 0 |
| `notifications` | notifications | 3 | 0 | 0 | 0 |
| `device-maintenance` | repairs | 0 | 3 | 0 | 0 |
| `design-form` | design | 0 | 3 | 0 | 0 |
| `procurement-policy` | purchasing | 3 | 0 | 0 | 0 |
| `procurement-standards` | purchasing | 2 | 1 | 0 | 0 |
| `action-plans` | devplans | 0 | 3 | 0 | 0 |
| `push` | notifications | 0 | 3 | 0 | 0 |
| `vouchers` | finance | 3 | 0 | 0 | 0 |
| `maintenance-contracts` | contracts | 0 | 3 | 0 | 0 |
| `daily-reports` | bookings | 0 | 3 | 0 | 0 |
| `integrity` | evaluation | 0 | 3 | 0 | 0 |
| `quotation-templates` | quotations | 0 | 3 | 0 | 0 |
| `service-invoice-options` | services | 0 | 3 | 0 | 0 |
| `missions` | bookings | 0 | 3 | 0 | 0 |
| `geo` | geo | 0 | 2 | 0 | 0 |
| `product-procurements` | purchasing | 0 | 2 | 0 | 0 |
| `service-managers` | services | 0 | 2 | 0 | 0 |
| `audit-issues` | finance | 0 | 2 | 0 | 0 |
| `system` | system | 0 | 2 | 0 | 0 |
| `decor-rates` | costcalc | 0 | 2 | 0 | 0 |
| `quotation-terms` | quotations | 0 | 2 | 0 | 0 |
| `media` | media | 0 | 2 | 0 | 0 |
| `crew-ratings` | evaluation | 0 | 2 | 0 | 0 |
| `internal-backfill` | finance | 0 | 2 | 0 | 0 |
| `company-location` | attendance | 0 | 2 | 0 | 0 |
| `coordination-alerts` | bookings | 0 | 2 | 0 | 0 |
| `telegram-links` | بوت التلغرام | 0 | 0 | 2 | 0 |
| `bot-reports` | بوت التلغرام | 0 | 0 | 2 | 0 |
| `department-heads` | org | 0 | 2 | 0 | 0 |
| `duties` | org | 0 | 2 | 0 | 0 |
| `smart-kpi` | evaluation | 0 | 2 | 0 | 0 |
| `store-tools` | tools | 0 | 2 | 0 | 0 |
| `public` | صفحات عامة | 0 | 0 | 2 | 0 |
| `project-quote-watch` | projects | 0 | 2 | 0 | 0 |
| `maintenance-due` | contracts | 0 | 2 | 0 | 0 |
| `ideas` | ideas | 0 | 2 | 0 | 0 |
| `quotation-annex-templates` | quotations | 0 | 2 | 0 | 0 |
| `meeting-requests` | requests | 0 | 2 | 0 | 0 |
| `company-network` | attendance | 0 | 2 | 0 | 0 |
| `profile-surveys` | profile | 0 | 2 | 0 | 0 |
| `plan-files` | design | 0 | 2 | 0 | 0 |
| `work-type-images` | projects | 0 | 2 | 0 | 0 |
| `vehicle-drivers` | fleet | 0 | 2 | 0 | 0 |
| `fuel-cards` | fleet | 0 | 2 | 0 | 0 |
| `files` | files | 0 | 1 | 0 | 0 |
| `surveys` | bookings | 0 | 1 | 0 | 0 |
| `work-schedule` | attendance | 0 | 1 | 0 | 0 |
| `monitor` | مكتب المراقب القديم | 0 | 0 | 1 | 0 |
| `progress-reports` | projects | 0 | 1 | 0 | 0 |
| `skills` | services | 0 | 1 | 0 | 0 |
| `drill` | التمرين | 0 | 0 | 1 | 0 |
| `discipline-record` | regulations | 0 | 1 | 0 | 0 |
| `staff-points` | evaluation | 0 | 1 | 0 | 0 |
| `matrix-score` | ماتركس | 0 | 0 | 1 | 0 |
| `booking-survey-reports` | bookings | 0 | 1 | 0 | 0 |
| `late-audit` | attendance | 0 | 1 | 0 | 0 |
| `matrix-selfcheck` | ماتركس | 0 | 0 | 1 | 0 |
| `field-map` | bookings | 0 | 1 | 0 | 0 |
| `stats` | desk | 0 | 1 | 0 | 0 |
| `expense-types` | ? | 1 | 0 | 0 | 0 |
| `presence` | attendance | 0 | 1 | 0 | 0 |
| `survey-photos` | bookings | 0 | 1 | 0 | 0 |
| `quotation-by-project` | quotations | 0 | 1 | 0 | 0 |
| `free-work-reasons` | bookings | 0 | 1 | 0 | 0 |
| `system-price-catalog` | costcalc | 0 | 1 | 0 | 0 |
| `locate` | fleet | 0 | 1 | 0 | 0 |
| `monitor-desk` | مكتب المراقب القديم | 0 | 0 | 1 | 0 |
| `tech-contact` | bookings | 0 | 1 | 0 | 0 |
| `vehicle-parts` | fleet | 0 | 1 | 0 | 0 |
| `revisits` | bookings | 0 | 1 | 0 | 0 |
| `team-inventory` | tools | 0 | 1 | 0 | 0 |
| `job-duration-estimate` | bookings | 0 | 1 | 0 | 0 |
| `materials` | stock | 0 | 1 | 0 | 0 |
| `procurement-alerts` | purchasing | 1 | 0 | 0 | 0 |
| `procurement-quotes` | purchasing | 0 | 1 | 0 | 0 |
| `procurement-bias` | purchasing | 0 | 1 | 0 | 0 |
| `procurement-monthly` | purchasing | 0 | 1 | 0 | 0 |
| `field-timing` | bookings | 0 | 1 | 0 | 0 |
| `score-reviews` | evaluation | 0 | 1 | 0 | 0 |
| `project-monitor-actions` | projects | 0 | 1 | 0 | 0 |
| `sla` | bookings | 0 | 1 | 0 | 0 |
| `late-invoices` | finance | 0 | 1 | 0 | 0 |
| `route-plan` | bookings | 0 | 1 | 0 | 0 |
| `design-files` | design | 0 | 1 | 0 | 0 |
| `negligence` | evaluation | 0 | 1 | 0 | 0 |
| `project-candidates` | projects | 0 | 1 | 0 | 0 |

## كل المسارات

<details><summary><code>achievements</code> (5)</summary>

- 🔧 `GET /achievements`
- ✅ `POST /achievements`
- ✅ `GET /achievements/mine`
- 🔧 `PUT /achievements/{}/review`
- 🔧 `GET /achievements/{}/voice/analysis`

</details>

<details><summary><code>action-plans</code> (3)</summary>

- 🔧 `GET /action-plans`
- 🔧 `GET /action-plans/employees`
- 🔧 `GET /action-plans/{}/notes`

</details>

<details><summary><code>ai</code> (59)</summary>

- — `GET /ai/actions`
- — `POST /ai/actions/kinds/{}/resume`
- — `POST /ai/actions/{}/undo`
- — `GET /ai/agent-names`
- — `GET /ai/agents`
- — `PUT /ai/agents/{}`
- — `PUT /ai/agents/{}/enabled`
- — `POST /ai/ask`
- — `GET /ai/autonomy`
- — `GET /ai/autonomy/crew`
- — `POST /ai/autonomy/crew/{}/undo`
- — `PUT /ai/budgets/{}`
- — `GET /ai/business`
- — `GET /ai/catalog`
- — `GET /ai/chain-learning`
- — `GET /ai/chain/{}`
- — `GET /ai/crew-recommendation`
- — `GET /ai/daily-trend`
- — `GET /ai/decisions{}`
- — `GET /ai/delay-risks`
- — `GET /ai/dialect`
- — `GET /ai/employee-ledger`
- — `GET /ai/employee-report`
- — `POST /ai/evals/run`
- — `GET /ai/feed`
- — `GET /ai/group-performance`
- — `GET /ai/guide`
- — `GET /ai/guide-rules`
- — `POST /ai/guide-rules`
- — `DELETE /ai/guide-rules/{}`
- — `PUT /ai/guide-rules/{}`
- — `GET /ai/health`
- — `GET /ai/late-focus`
- — `GET /ai/metrics`
- — `POST /ai/metrics/recompute`
- — `GET /ai/my-watch`
- — `GET /ai/new-employee-curves`
- — `GET /ai/opportunities`
- — `GET /ai/prediction-accuracy`
- — `POST /ai/process`
- — `GET /ai/projects`
- — `GET /ai/projects/{}`
- — `GET /ai/proposals`
- — `POST /ai/proposals/{}/approve`
- — `POST /ai/proposals/{}/reject`
- — `GET /ai/replacement-suggestions`
- — `GET /ai/role-chain`
- — `GET /ai/role-chain/roles`
- — `GET /ai/role-watch`
- — `GET /ai/signals{}`
- — `GET /ai/status`
- — `GET /ai/stock-forecast`
- — `GET /ai/suggest-accuracy`
- — `GET /ai/suggest/{}`
- — `GET /ai/suggestions`
- — `POST /ai/suggestions/{}/decide`
- — `GET /ai/usage`
- — `GET /ai/watch`
- — `GET /ai/weekly-report{}`

</details>

<details><summary><code>announcements</code> (4)</summary>

- ✅ `GET /announcements`
- 🔧 `POST /announcements`
- 🔧 `DELETE /announcements/{}`
- 🔧 `PUT /announcements/{}/active`

</details>

<details><summary><code>assistant</code> (4)</summary>

- — `POST /assistant/ask`
- — `GET /assistant/conversations`
- — `GET /assistant/conversations/employees`
- — `POST /assistant/manager-chat`

</details>

<details><summary><code>attendance</code> (11)</summary>

- 🔧 `POST /attendance/auto/{}/answer`
- 🔧 `GET /attendance/board`
- ✅ `POST /attendance/checkin`
- ✅ `POST /attendance/checkout`
- 🔧 `GET /attendance/claims`
- 🔧 `POST /attendance/claims/{}/decide`
- ✅ `GET /attendance/employee/{}`
- ✅ `GET /attendance/gate`
- 🔧 `GET /attendance/idle`
- ✅ `GET /attendance/open`
- 🔧 `GET /attendance/today-summary`

</details>

<details><summary><code>attendance-icon-requests</code> (4)</summary>

- 🔧 `GET /attendance-icon-requests`
- 🔧 `POST /attendance-icon-requests`
- 🔧 `PUT /attendance-icon-requests/{}/approve`
- 🔧 `PUT /attendance-icon-requests/{}/reject`

</details>

<details><summary><code>audit-issues</code> (2)</summary>

- 🔧 `GET /audit-issues`
- 🔧 `PUT /audit-issues/{}/resolve`

</details>

<details><summary><code>auth</code> (6)</summary>

- 🔧 `PUT /auth/change-password`
- 🔧 `GET /auth/command-accounts`
- 🔧 `PUT /auth/command-password`
- 🔧 `DELETE /auth/command-password/{}`
- ✅ `GET /auth/me`
- 🔧 `POST /auth/stealth`

</details>

<details><summary><code>booking-delete-requests</code> (4)</summary>

- 🔧 `GET /booking-delete-requests`
- 🔧 `GET /booking-delete-requests/counts`
- 🔧 `PUT /booking-delete-requests/{}/decide`
- 🔧 `PUT /booking-delete-requests/{}/needs-info`

</details>

<details><summary><code>booking-survey-reports</code> (1)</summary>

- 🔧 `POST /booking-survey-reports`

</details>

<details><summary><code>bookings</code> (73)</summary>

- ✅ `GET /bookings`
- ✅ `POST /bookings`
- 🔧 `GET /bookings/archived{}`
- 🔧 `GET /bookings/handover-candidates`
- 🔧 `GET /bookings/internal-paperwork`
- 🔧 `GET /bookings/internal{}`
- 🔧 `GET /bookings/locate`
- 🔧 `GET /bookings/manager-paperwork`
- ✅ `GET /bookings/paged`
- 🔧 `GET /bookings/pending-audit`
- 🔧 `GET /bookings/returned-from-projects`
- 🔧 `GET /bookings/service-paperwork`
- 🔧 `GET /bookings/stage-bucket`
- 🔧 `GET /bookings/stage-bucket-counts`
- ✅ `GET /bookings/station-counts`
- 🔧 `DELETE /bookings/{}`
- 🔧 `PUT /bookings/{}/accept`
- 🔧 `PUT /bookings/{}/arrived`
- ✅ `DELETE /bookings/{}/assign`
- ✅ `PUT /bookings/{}/assign`
- 🔧 `PUT /bookings/{}/audit`
- 🔧 `PUT /bookings/{}/complete`
- ✅ `PUT /bookings/{}/confirm`
- 🔧 `PUT /bookings/{}/confirmation-contacted`
- 🔧 `GET /bookings/{}/coordination-alerts`
- 🔧 `POST /bookings/{}/coordination-alerts`
- 🔧 `PUT /bookings/{}/coordination-alerts/resolve`
- 🔧 `PUT /bookings/{}/crew-notes`
- 🔧 `GET /bookings/{}/customer-signature`
- 🔧 `POST /bookings/{}/customer-signature`
- 🔧 `GET /bookings/{}/decor`
- 🔧 `POST /bookings/{}/decor`
- 🔧 `POST /bookings/{}/delete-request`
- 🔧 `PUT /bookings/{}/depart`
- 🔧 `PUT /bookings/{}/details`
- 🔧 `PUT /bookings/{}/handover`
- 🔧 `GET /bookings/{}/history`
- 🔧 `PUT /bookings/{}/internal-decor`
- 🔧 `PUT /bookings/{}/mark-survey`
- 🔧 `PUT /bookings/{}/materials-ready`
- 🔧 `POST /bookings/{}/partial-complete`
- 🔧 `PUT /bookings/{}/partial-job-link`
- 🔧 `PUT /bookings/{}/postpone`
- 🔧 `GET /bookings/{}/progress`
- 🔧 `PUT /bookings/{}/progress/review`
- 🔧 `PUT /bookings/{}/project-notes`
- 🔧 `PUT /bookings/{}/reopen`
- 🔧 `PUT /bookings/{}/restore`
- 🔧 `PUT /bookings/{}/resume`
- 🔧 `PUT /bookings/{}/resume-work`
- 🔧 `PUT /bookings/{}/return-handled`
- 🔧 `PUT /bookings/{}/return-to-crew`
- ✅ `PUT /bookings/{}/schedule`
- 🔧 `POST /bookings/{}/schedule-continuation`
- 🔧 `PUT /bookings/{}/seen`
- 🔧 `PUT /bookings/{}/send-to-survey`
- 🔧 `POST /bookings/{}/settle-legacy`
- ✅ `POST /bookings/{}/stage-proof`
- 🔧 `PUT /bookings/{}/start`
- 🔧 `PUT /bookings/{}/stop-work`
- 🔧 `GET /bookings/{}/suggested-crew`
- 🔧 `PUT /bookings/{}/supervisor`
- 🔧 `PUT /bookings/{}/tech/decide`
- 🔧 `PUT /bookings/{}/tech/{}`
- 🔧 `GET /bookings/{}/timeline`
- 🔧 `GET /bookings/{}/track`
- 🔧 `PUT /bookings/{}/type`
- 🔧 `PUT /bookings/{}/unstart`
- 🔧 `PUT /bookings/{}/unverify`
- 🔧 `GET /bookings/{}/visits`
- ✅ `PUT /bookings/{}/waiting`
- 🔧 `GET /bookings/{}/work-photos`
- 🔧 `GET /bookings/{}/work-window`

</details>

<details><summary><code>bot-reports</code> (2)</summary>

- — `GET /bot-reports`
- — `PATCH /bot-reports/{}`

</details>

<details><summary><code>car-wash</code> (3)</summary>

- ✅ `GET /car-wash`
- ✅ `DELETE /car-wash/{}`
- ✅ `POST /car-wash/{}`

</details>

<details><summary><code>cart</code> (3)</summary>

- 🔧 `GET /cart/booking/{}`
- 🔧 `POST /cart/booking/{}`
- 🔧 `DELETE /cart/{}`

</details>

<details><summary><code>checklists</code> (3)</summary>

- 🔧 `GET /checklists`
- 🔧 `POST /checklists`
- 🔧 `PUT /checklists/{}/photos`

</details>

<details><summary><code>company-location</code> (2)</summary>

- 🔧 `GET /company-location`
- 🔧 `PUT /company-location`

</details>

<details><summary><code>company-network</code> (2)</summary>

- 🔧 `GET /company-network`
- 🔧 `PUT /company-network`

</details>

<details><summary><code>complaints</code> (12)</summary>

- ✅ `GET /complaints`
- ✅ `POST /complaints`
- 🔧 `GET /complaints/stats`
- ✅ `PUT /complaints/{}`
- 🔧 `PUT /complaints/{}/audit`
- ✅ `PUT /complaints/{}/contact`
- ✅ `GET /complaints/{}/events`
- 🔧 `PUT /complaints/{}/link-booking`
- ✅ `PUT /complaints/{}/no-answer`
- ✅ `PUT /complaints/{}/no-answer-close`
- ✅ `PUT /complaints/{}/notes`
- ✅ `PUT /complaints/{}/resolve`

</details>

<details><summary><code>coordination-alerts</code> (2)</summary>

- 🔧 `GET /coordination-alerts/shifts`
- 🔧 `GET /coordination-alerts/summaries`

</details>

<details><summary><code>core</code> (9)</summary>

- 🔧 `GET /core/admin/log`
- 🔧 `GET /core/admin/tables`
- 🔧 `GET /core/admin/tables/{}`
- 🔧 `POST /core/admin/tables/{}/rows`
- 🔧 `PUT /core/admin/tables/{}/rows`
- 🔧 `GET /core/matrix`
- ✅ `GET /core/my-grants`
- 🔧 `GET /core/owner-grants`
- 🔧 `PUT /core/owner-grants/{}`

</details>

<details><summary><code>credits</code> (4)</summary>

- ✅ `GET /credits`
- ✅ `POST /credits`
- ✅ `GET /credits/{}/payments`
- ✅ `POST /credits/{}/payments`

</details>

<details><summary><code>crew-ratings</code> (2)</summary>

- 🔧 `POST /crew-ratings`
- 🔧 `GET /crew-ratings/pending`

</details>

<details><summary><code>customer-app</code> (17)</summary>

- — `GET /customer-app/accounts`
- — `GET /customer-app/accounts/{}/chat`
- — `GET /customer-app/branches`
- — `DELETE /customer-app/branches/{}`
- — `GET /customer-app/mail-status`
- — `POST /customer-app/mail-test`
- — `GET /customer-app/partners`
- — `POST /customer-app/partners`
- — `PUT /customer-app/partners/{}`
- — `GET /customer-app/promos`
- — `POST /customer-app/promos`
- — `POST /customer-app/promos/suggest`
- — `DELETE /customer-app/promos/{}`
- — `PUT /customer-app/promos/{}`
- — `GET /customer-app/ratings`
- — `GET /customer-app/services`
- — `PUT /customer-app/services/{}`

</details>

<details><summary><code>customers</code> (7)</summary>

- ✅ `GET /customers`
- ✅ `POST /customers`
- 🔧 `GET /customers/gps`
- ✅ `GET /customers/lookup`
- ✅ `GET /customers/page`
- ✅ `GET /customers/{}`
- ✅ `PUT /customers/{}`

</details>

<details><summary><code>daily-reports</code> (3)</summary>

- 🔧 `DELETE /daily-reports/{}`
- 🔧 `GET /daily-reports/{}/match`
- 🔧 `POST /daily-reports/{}/match-review`

</details>

<details><summary><code>dashboard</code> (4)</summary>

- 🔧 `GET /dashboard/finance-summary`
- 🔧 `GET /dashboard/summary`
- 🔧 `GET /dashboard/today`
- 🔧 `GET /dashboard/today-pulse`

</details>

<details><summary><code>decor-rates</code> (2)</summary>

- 🔧 `GET /decor-rates`
- 🔧 `PUT /decor-rates`

</details>

<details><summary><code>department-heads</code> (2)</summary>

- 🔧 `POST /department-heads`
- 🔧 `PUT /department-heads/{}`

</details>

<details><summary><code>departments</code> (3)</summary>

- 🔧 `GET /departments`
- 🔧 `POST /departments`
- 🔧 `PUT /departments/{}`

</details>

<details><summary><code>design-assets</code> (4)</summary>

- 🔧 `GET /design-assets`
- 🔧 `POST /design-assets`
- 🔧 `GET /design-assets/categories`
- 🔧 `PUT /design-assets/{}/archive`

</details>

<details><summary><code>design-files</code> (1)</summary>

- 🔧 `DELETE /design-files/{}`

</details>

<details><summary><code>design-form</code> (3)</summary>

- 🔧 `PUT /design-form/questions/reorder`
- 🔧 `DELETE /design-form/questions/{}`
- 🔧 `PUT /design-form/questions/{}`

</details>

<details><summary><code>design-forms</code> (6)</summary>

- 🔧 `GET /design-forms`
- 🔧 `POST /design-forms`
- 🔧 `DELETE /design-forms/{}`
- 🔧 `GET /design-forms/{}/questions`
- 🔧 `POST /design-forms/{}/questions`
- 🔧 `GET /design-forms/{}/submissions`

</details>

<details><summary><code>design-sections</code> (4)</summary>

- 🔧 `POST /design-sections/{}/assign`
- 🔧 `POST /design-sections/{}/files`
- 🔧 `POST /design-sections/{}/review`
- 🔧 `POST /design-sections/{}/submit`

</details>

<details><summary><code>design-sets</code> (6)</summary>

- 🔧 `GET /design-sets`
- 🔧 `POST /design-sets`
- 🔧 `GET /design-sets/meta`
- 🔧 `GET /design-sets/{}`
- 🔧 `POST /design-sets/{}/archive`
- 🔧 `POST /design-sets/{}/sections`

</details>

<details><summary><code>device-maintenance</code> (3)</summary>

- 🔧 `GET /device-maintenance`
- 🔧 `POST /device-maintenance`
- 🔧 `PUT /device-maintenance/{}`

</details>

<details><summary><code>discipline</code> (4)</summary>

- 🔧 `GET /discipline`
- 🔧 `POST /discipline/adjust`
- 🔧 `GET /discipline/events{}`
- 🔧 `GET /discipline/today-headline`

</details>

<details><summary><code>discipline-record</code> (1)</summary>

- 🔧 `GET /discipline-record`

</details>

<details><summary><code>drill</code> (1)</summary>

- — `GET /drill/{}`

</details>

<details><summary><code>duplicate-candidates</code> (6)</summary>

- 🔧 `GET /duplicate-candidates`
- 🔧 `GET /duplicate-candidates/report`
- 🔧 `PUT /duplicate-candidates/{}/dismiss`
- 🔧 `POST /duplicate-candidates/{}/merge`
- 🔧 `GET /duplicate-candidates/{}/merge-preview`
- 🔧 `POST /duplicate-candidates/{}/request-delete`

</details>

<details><summary><code>duties</code> (2)</summary>

- 🔧 `GET /duties/me`
- 🔧 `GET /duties/{}`

</details>

<details><summary><code>employee-stats</code> (5)</summary>

- 🔧 `GET /employee-stats/curve/{}`
- 🔧 `GET /employee-stats/fragility`
- 🔧 `GET /employee-stats/money-ranking`
- 🔧 `GET /employee-stats/monthly`
- 🔧 `GET /employee-stats/revenue`

</details>

<details><summary><code>employees</code> (30)</summary>

- ✅ `GET /employees`
- 🔧 `POST /employees`
- 🔧 `GET /employees/archived`
- ✅ `GET /employees/match`
- 🔧 `GET /employees/my-admin-scope`
- ✅ `GET /employees/supervisors`
- 🔧 `GET /employees/suspended`
- 🔧 `PUT /employees/{}`
- 🔧 `GET /employees/{}/access`
- 🔧 `PUT /employees/{}/access`
- 🔧 `GET /employees/{}/access/roles`
- 🔧 `POST /employees/{}/access/roles`
- 🔧 `GET /employees/{}/admin-scope`
- 🔧 `PUT /employees/{}/admin-scope`
- 🔧 `PUT /employees/{}/ai-only-rating`
- 🔧 `PUT /employees/{}/all`
- 🔧 `POST /employees/{}/complete-training`
- 🔧 `GET /employees/{}/dossier`
- 🔧 `GET /employees/{}/driver-rating-summary`
- 🔧 `GET /employees/{}/handover`
- 🔧 `POST /employees/{}/handover`
- 🔧 `PUT /employees/{}/identity`
- 🔧 `GET /employees/{}/leader-skills`
- 🔧 `PUT /employees/{}/leader-skills`
- 🔧 `POST /employees/{}/link-historical`
- 🔧 `PUT /employees/{}/profile`
- 🔧 `PUT /employees/{}/reactivate`
- 🔧 `PUT /employees/{}/schedule`
- 🔧 `PUT /employees/{}/skills`
- 🔧 `PUT /employees/{}/suspend`

</details>

<details><summary><code>exhibitions</code> (7)</summary>

- 🔧 `GET /exhibitions`
- 🔧 `POST /exhibitions`
- 🔧 `PUT /exhibitions/{}/archive`
- 🔧 `PUT /exhibitions/{}/findings`
- 🔧 `PUT /exhibitions/{}/nominate`
- 🔧 `PUT /exhibitions/{}/photos`
- 🔧 `POST /exhibitions/{}/report`

</details>

<details><summary><code>expense-types</code> (1)</summary>

- ✅ `GET /expense-types`

</details>

<details><summary><code>expenses</code> (3)</summary>

- ✅ `GET /expenses`
- ✅ `POST /expenses`
- ✅ `PUT /expenses/{}/status`

</details>

<details><summary><code>extra-tasks</code> (9)</summary>

- 🔧 `GET /extra-tasks`
- 🔧 `POST /extra-tasks`
- 🔧 `GET /extra-tasks/mine{}`
- 🔧 `PUT /extra-tasks/{}/cancel`
- 🔧 `PUT /extra-tasks/{}/complete`
- 🔧 `PUT /extra-tasks/{}/extend`
- 🔧 `POST /extra-tasks/{}/remind`
- 🔧 `PUT /extra-tasks/{}/seen`
- 🔧 `PUT /extra-tasks/{}/start`

</details>

<details><summary><code>field-map</code> (1)</summary>

- 🔧 `GET /field-map`

</details>

<details><summary><code>field-timing</code> (1)</summary>

- 🔧 `GET /field-timing`

</details>

<details><summary><code>files</code> (1)</summary>

- 🔧 `GET /files/token`

</details>

<details><summary><code>finance</code> (3)</summary>

- 🔧 `GET /finance/daily-audit`
- 🔧 `GET /finance/daily-audit{}`
- 🔧 `GET /finance/gps-install-costs`

</details>

<details><summary><code>free-work-reasons</code> (1)</summary>

- 🔧 `GET /free-work-reasons`

</details>

<details><summary><code>fuel-cards</code> (2)</summary>

- 🔧 `GET /fuel-cards`
- 🔧 `PUT /fuel-cards`

</details>

<details><summary><code>funds</code> (13)</summary>

- 🔧 `GET /funds`
- 🔧 `GET /funds/balances`
- 🔧 `POST /funds/disburse`
- 🔧 `GET /funds/discharge-accounts`
- 🔧 `GET /funds/my-balance`
- 🔧 `POST /funds/settlements`
- 🔧 `POST /funds/settlements/for/{}`
- 🔧 `PUT /funds/settlements/{}/discharge`
- 🔧 `PUT /funds/settlements/{}/review`
- 🔧 `GET /funds/transactions/{}/receipt`
- 🔧 `GET /funds/transactions{}`
- 🔧 `PUT /funds/{}`
- 🔧 `POST /funds/{}/topup`

</details>

<details><summary><code>geo</code> (2)</summary>

- 🔧 `GET /geo/resolve-map-link`
- 🔧 `GET /geo/search`

</details>

<details><summary><code>gps</code> (23)</summary>

- 🔧 `GET /gps/customers`
- 🔧 `POST /gps/customers`
- 🔧 `GET /gps/devices`
- 🔧 `POST /gps/devices`
- 🔧 `PUT /gps/devices/{}`
- 🔧 `POST /gps/devices/{}/follow-up`
- 🔧 `GET /gps/maintenance`
- 🔧 `POST /gps/maintenance`
- 🔧 `PUT /gps/maintenance/{}`
- 🔧 `GET /gps/monitor-snapshot{}`
- 🔧 `GET /gps/renewals`
- 🔧 `POST /gps/renewals`
- 🔧 `PUT /gps/renewals/{}`
- 🔧 `GET /gps/settings`
- 🔧 `PUT /gps/settings`
- 🔧 `GET /gps/sims`
- 🔧 `POST /gps/sims`
- 🔧 `GET /gps/sims/available`
- 🔧 `POST /gps/sims/{}/assign`
- 🔧 `POST /gps/sims/{}/burn`
- 🔧 `POST /gps/sims/{}/release`
- 🔧 `GET /gps/stats`
- 🔧 `GET /gps/subscriptions/follow-up`

</details>

<details><summary><code>ideas</code> (2)</summary>

- 🔧 `GET /ideas`
- 🔧 `POST /ideas/{}/decide`

</details>

<details><summary><code>integrity</code> (3)</summary>

- 🔧 `GET /integrity`
- 🔧 `POST /integrity/run`
- 🔧 `GET /integrity/{}/sample`

</details>

<details><summary><code>internal-backfill</code> (2)</summary>

- 🔧 `GET /internal-backfill`
- 🔧 `POST /internal-backfill/{}`

</details>

<details><summary><code>inventory</code> (40)</summary>

- 🔧 `POST /inventory/after-checks`
- 🔧 `GET /inventory/after-checks/pending`
- 🔧 `GET /inventory/after-shortages`
- 🔧 `POST /inventory/after-shortages/justify`
- 🔧 `GET /inventory/booking-tool-checks`
- ✅ `POST /inventory/checks`
- 🔧 `GET /inventory/checks/booking/{}`
- 🔧 `GET /inventory/checks/follow`
- ✅ `GET /inventory/checks/mine`
- 🔧 `GET /inventory/checks/open`
- 🔧 `GET /inventory/checks/today`
- 🔧 `PUT /inventory/checks/{}/priority`
- 🔧 `POST /inventory/checks/{}/resolve`
- ✅ `GET /inventory/ondemand`
- 🔧 `POST /inventory/ondemand`
- 🔧 `PUT /inventory/ondemand/{}`
- ✅ `GET /inventory/personal`
- 🔧 `POST /inventory/personal`
- 🔧 `GET /inventory/personal-template`
- 🔧 `POST /inventory/personal-template`
- 🔧 `DELETE /inventory/personal-template/{}`
- 🔧 `DELETE /inventory/personal/{}`
- 🔧 `PUT /inventory/personal/{}`
- 🔧 `GET /inventory/personal{}`
- ✅ `POST /inventory/requests`
- 🔧 `DELETE /inventory/requests/{}`
- 🔧 `PUT /inventory/requests/{}/approve`
- 🔧 `PUT /inventory/requests/{}/reject`
- 🔧 `PUT /inventory/requests/{}/return`
- 🔧 `GET /inventory/requests{}`
- 🔧 `POST /inventory/stock-intake`
- 🔧 `GET /inventory/tool-events{}`
- 🔧 `DELETE /inventory/tool-exemptions`
- 🔧 `GET /inventory/tool-exemptions`
- 🔧 `POST /inventory/tool-exemptions`
- 🔧 `POST /inventory/vehicle`
- 🔧 `GET /inventory/vehicle-tool-checks`
- 🔧 `DELETE /inventory/vehicle/{}`
- 🔧 `PUT /inventory/vehicle/{}`
- 🔧 `GET /inventory/vehicle{}`

</details>

<details><summary><code>it</code> (6)</summary>

- 🔧 `GET /it/assets`
- 🔧 `POST /it/assets`
- 🔧 `PUT /it/assets/{}`
- 🔧 `GET /it/assets/{}/logs`
- 🔧 `POST /it/assets/{}/logs`
- 🔧 `GET /it/stats`

</details>

<details><summary><code>job-duration-estimate</code> (1)</summary>

- 🔧 `GET /job-duration-estimate`

</details>

<details><summary><code>justifications</code> (5)</summary>

- 🔧 `GET /justifications`
- 🔧 `POST /justifications/direct`
- 🔧 `GET /justifications/mine`
- 🔧 `POST /justifications/{}/answer`
- 🔧 `POST /justifications/{}/decide`

</details>

<details><summary><code>kpi</code> (6)</summary>

- 🔧 `GET /kpi`
- 🔧 `POST /kpi`
- 🔧 `GET /kpi/leaderboard-by-permission/{}`
- 🔧 `GET /kpi/leaderboard/{}{}`
- 🔧 `DELETE /kpi/{}`
- 🔧 `PUT /kpi/{}/cancel`

</details>

<details><summary><code>kpi-criteria</code> (3)</summary>

- 🔧 `GET /kpi-criteria`
- 🔧 `POST /kpi-criteria`
- 🔧 `DELETE /kpi-criteria/{}`

</details>

<details><summary><code>late-audit</code> (1)</summary>

- 🔧 `GET /late-audit`

</details>

<details><summary><code>late-excuses</code> (5)</summary>

- 🔧 `POST /late-excuses`
- 🔧 `GET /late-excuses/audit`
- 🔧 `GET /late-excuses/inbox`
- 🔧 `GET /late-excuses/mine`
- 🔧 `POST /late-excuses/{}/decide`

</details>

<details><summary><code>late-invoices</code> (1)</summary>

- 🔧 `GET /late-invoices`

</details>

<details><summary><code>leader-invoices</code> (21)</summary>

- 🔧 `GET /leader-invoices`
- 🔧 `POST /leader-invoices`
- 🔧 `POST /leader-invoices/camera-cost`
- 🔧 `GET /leader-invoices/camera-cost/options`
- 🔧 `GET /leader-invoices/delete-requests`
- 🔧 `POST /leader-invoices/delete-requests/{}/decide`
- 🔧 `POST /leader-invoices/estimate`
- 🔧 `POST /leader-invoices/internal`
- 🔧 `POST /leader-invoices/manual`
- 🔧 `GET /leader-invoices/page`
- 🔧 `POST /leader-invoices/service`
- 🔧 `PUT /leader-invoices/{}/adjust`
- 🔧 `GET /leader-invoices/{}/adjustments`
- 🔧 `PUT /leader-invoices/{}/approve`
- 🔧 `PUT /leader-invoices/{}/audit`
- 🔧 `POST /leader-invoices/{}/delete-request`
- 🔧 `PUT /leader-invoices/{}/external-number`
- 🔧 `PUT /leader-invoices/{}/monitor-decide`
- 🔧 `PUT /leader-invoices/{}/monitor-request`
- 🔧 `PUT /leader-invoices/{}/return`
- 🔧 `PUT /leader-invoices/{}/revoke`

</details>

<details><summary><code>leaves</code> (8)</summary>

- ✅ `POST /leaves`
- 🔧 `GET /leaves/inbox{}`
- ✅ `GET /leaves/mine`
- ✅ `GET /leaves/pending-count`
- 🔧 `GET /leaves/register`
- ✅ `DELETE /leaves/{}`
- ✅ `PUT /leaves/{}/decide`
- 🔧 `PUT /leaves/{}/preliminary`

</details>

<details><summary><code>letters</code> (5)</summary>

- 🔧 `GET /letters`
- 🔧 `POST /letters`
- 🔧 `GET /letters/addressees`
- 🔧 `GET /letters/mine`
- 🔧 `PUT /letters/{}/decide`

</details>

<details><summary><code>locate</code> (1)</summary>

- 🔧 `GET /locate`

</details>

<details><summary><code>location-pings</code> (3)</summary>

- 🔧 `POST /location-pings`
- 🔧 `POST /location-pings/batch`
- 🔧 `GET /location-pings/path`

</details>

<details><summary><code>maintenance-contracts</code> (3)</summary>

- 🔧 `GET /maintenance-contracts`
- 🔧 `POST /maintenance-contracts`
- 🔧 `PATCH /maintenance-contracts/{}`

</details>

<details><summary><code>maintenance-due</code> (2)</summary>

- 🔧 `GET /maintenance-due`
- 🔧 `POST /maintenance-due/{}/decision`

</details>

<details><summary><code>manager-requests</code> (5)</summary>

- 🔧 `GET /manager-requests`
- 🔧 `POST /manager-requests`
- 🔧 `GET /manager-requests/inventory-context`
- 🔧 `GET /manager-requests/mine`
- 🔧 `POST /manager-requests/{}/handle`

</details>

<details><summary><code>materials</code> (1)</summary>

- 🔧 `PUT /materials/{}/stock`

</details>

<details><summary><code>matrix</code> (17)</summary>

- — `GET /matrix/chats`
- — `POST /matrix/chats`
- — `DELETE /matrix/chats/{}`
- — `GET /matrix/chats/{}`
- — `POST /matrix/chats/{}/messages`
- — `POST /matrix/chats/{}/messages/{}/correct`
- — `GET /matrix/lessons`
- — `DELETE /matrix/lessons/{}`
- — `GET /matrix/lessons/{}{}`
- — `GET /matrix/missions`
- — `POST /matrix/missions`
- — `DELETE /matrix/missions/{}`
- — `GET /matrix/missions/{}`
- — `GET /matrix/orders`
- — `POST /matrix/orders`
- — `POST /matrix/orders/{}/cancel`
- — `POST /matrix/orders/{}/run`

</details>

<details><summary><code>matrix-courier</code> (4)</summary>

- — `GET /matrix-courier/inbox`
- — `POST /matrix-courier/seen`
- — `GET /matrix-courier/state`
- — `POST /matrix-courier/{}/delivered`

</details>

<details><summary><code>matrix-score</code> (1)</summary>

- — `POST /matrix-score/{}/cancel`

</details>

<details><summary><code>matrix-selfcheck</code> (1)</summary>

- — `GET /matrix-selfcheck`

</details>

<details><summary><code>me</code> (19)</summary>

- 🔧 `GET /me/bot-reports`
- 🔧 `POST /me/bot-reports`
- 🔧 `POST /me/bot-reports/{}/clarify`
- ✅ `POST /me/daily-report`
- ✅ `GET /me/daily-reports`
- 🔧 `PUT /me/email`
- 🔧 `GET /me/ideas`
- 🔧 `POST /me/ideas`
- 🔧 `PUT /me/language`
- 🔧 `GET /me/money-target`
- ✅ `GET /me/profile`
- 🔧 `POST /me/profile-survey`
- ✅ `GET /me/rating-duty`
- ✅ `POST /me/rating-duty`
- 🔧 `POST /me/station-excuses`
- 🔧 `GET /me/telegram`
- 🔧 `POST /me/telegram/link`
- ✅ `GET /me/view-permissions`
- ✅ `GET /me/work-gate`

</details>

<details><summary><code>media</code> (2)</summary>

- 🔧 `GET /media/briefs`
- 🔧 `PUT /media/briefs/{}`

</details>

<details><summary><code>meeting-requests</code> (2)</summary>

- 🔧 `POST /meeting-requests`
- 🔧 `GET /meeting-requests/mine`

</details>

<details><summary><code>missions</code> (3)</summary>

- 🔧 `GET /missions`
- 🔧 `GET /missions/my/{}`
- 🔧 `PUT /missions/{}/stage`

</details>

<details><summary><code>monitor</code> (1)</summary>

- — `GET /monitor/procurement-watch`

</details>

<details><summary><code>monitor-desk</code> (1)</summary>

- — `GET /monitor-desk/counts`

</details>

<details><summary><code>monitor-reviews</code> (5)</summary>

- 🔧 `GET /monitor-reviews`
- 🔧 `GET /monitor-reviews/cards`
- 🔧 `GET /monitor-reviews/counts`
- 🔧 `POST /monitor-reviews/{}/action`
- 🔧 `POST /monitor-reviews/{}/decide`

</details>

<details><summary><code>negligence</code> (1)</summary>

- 🔧 `GET /negligence`

</details>

<details><summary><code>network-cost</code> (6)</summary>

- 🔧 `POST /network-cost/calculate`
- 🔧 `GET /network-cost/items`
- 🔧 `GET /network-cost/prices`
- 🔧 `POST /network-cost/prices`
- 🔧 `DELETE /network-cost/prices/{}`
- 🔧 `PUT /network-cost/prices/{}`

</details>

<details><summary><code>notifications</code> (3)</summary>

- ✅ `GET /notifications`
- ✅ `POST /notifications/read-all`
- ✅ `POST /notifications/{}/read`

</details>

<details><summary><code>org</code> (17)</summary>

- 🔧 `POST /org/assign`
- 🔧 `POST /org/assignments/{}/end`
- ✅ `GET /org/chart`
- ✅ `GET /org/desk/{}`
- 🔧 `GET /org/directives`
- 🔧 `POST /org/directives`
- ✅ `GET /org/directives/mine`
- ✅ `POST /org/directives/{}/ack`
- 🔧 `POST /org/directives/{}/archive`
- 🔧 `GET /org/directors-ranking`
- ✅ `GET /org/me`
- ✅ `GET /org/my-items`
- 🔧 `GET /org/outputs`
- 🔧 `GET /org/plans/overview`
- ✅ `GET /org/regulations`
- 🔧 `GET /org/{}`
- 🔧 `PUT /org/{}/{}/clause`

</details>

<details><summary><code>owner</code> (10)</summary>

- 🔧 `GET /owner/backups{}`
- 🔧 `GET /owner/costs`
- 🔧 `GET /owner/deleted`
- 🔧 `POST /owner/deleted/{}/restore`
- 🔧 `GET /owner/migration/manifest.json{}`
- 🔧 `GET /owner/money-audit`
- 🔧 `GET /owner/money-split`
- 🔧 `PUT /owner/money-split`
- 🔧 `GET /owner/score-weights`
- 🔧 `PUT /owner/score-weights`

</details>

<details><summary><code>paperwork</code> (3)</summary>

- 🔧 `GET /paperwork/carryover`
- 🔧 `GET /paperwork/carryover/bookings`
- 🔧 `GET /paperwork/handover-bookings`

</details>

<details><summary><code>peer</code> (5)</summary>

- 🔧 `GET /peer/me`
- 🔧 `POST /peer/me`
- 🔧 `POST /peer/notes/{}/accept`
- 🔧 `POST /peer/notes/{}/followup`
- 🔧 `GET /peer/voice`

</details>

<details><summary><code>performance-reviews</code> (3)</summary>

- 🔧 `POST /performance-reviews`
- 🔧 `GET /performance-reviews/evaluator-leaderboard`
- 🔧 `GET /performance-reviews/my-bookings{}`

</details>

<details><summary><code>permissions</code> (14)</summary>

- 🔧 `GET /permissions`
- 🔧 `POST /permissions/apply-defaults-all`
- 🔧 `GET /permissions/audit-defaults`
- 🔧 `GET /permissions/audit-log`
- 🔧 `GET /permissions/audit-log{}`
- ✅ `GET /permissions/catalog`
- ✅ `GET /permissions/employee/{}`
- 🔧 `PUT /permissions/employee/{}`
- 🔧 `POST /permissions/employee/{}/apply-defaults`
- 🔧 `DELETE /permissions/exceptions`
- 🔧 `POST /permissions/exceptions`
- 🔧 `GET /permissions/role-defaults`
- 🔧 `GET /permissions/role-drift`
- 🔧 `POST /permissions/role-drift/{}/align`

</details>

<details><summary><code>plan-files</code> (2)</summary>

- 🔧 `DELETE /plan-files/{}`
- 🔧 `PUT /plan-files/{}/sheet`

</details>

<details><summary><code>plan-sets</code> (8)</summary>

- 🔧 `GET /plan-sets`
- 🔧 `POST /plan-sets`
- 🔧 `GET /plan-sets/meta`
- 🔧 `GET /plan-sets/{}`
- 🔧 `PUT /plan-sets/{}`
- 🔧 `POST /plan-sets/{}/archive`
- 🔧 `POST /plan-sets/{}/copy`
- 🔧 `POST /plan-sets/{}/files`

</details>

<details><summary><code>presence</code> (1)</summary>

- 🔧 `GET /presence/online`

</details>

<details><summary><code>privacy-policy</code> (6)</summary>

- 🔧 `GET /privacy-policy`
- 🔧 `POST /privacy-policy`
- 🔧 `POST /privacy-policy/accept`
- 🔧 `GET /privacy-policy/status`
- 🔧 `DELETE /privacy-policy/{}`
- 🔧 `PUT /privacy-policy/{}`

</details>

<details><summary><code>procurement</code> (11)</summary>

- ✅ `GET /procurement`
- ✅ `POST /procurement`
- ✅ `GET /procurement/alerts`
- 🔧 `GET /procurement/control`
- 🔧 `GET /procurement/prices`
- ✅ `GET /procurement/stats`
- ✅ `PUT /procurement/{}/fulfill`
- ✅ `POST /procurement/{}/remind`
- ✅ `POST /procurement/{}/review`
- ✅ `PUT /procurement/{}/status`
- 🔧 `PUT /procurement/{}/verify`

</details>

<details><summary><code>procurement-alerts</code> (1)</summary>

- ✅ `PUT /procurement-alerts/{}`

</details>

<details><summary><code>procurement-bias</code> (1)</summary>

- 🔧 `GET /procurement-bias`

</details>

<details><summary><code>procurement-monthly</code> (1)</summary>

- 🔧 `GET /procurement-monthly`

</details>

<details><summary><code>procurement-policy</code> (3)</summary>

- ✅ `GET /procurement-policy`
- ✅ `PUT /procurement-policy`
- ✅ `PUT /procurement-policy/ceiling`

</details>

<details><summary><code>procurement-quotes</code> (1)</summary>

- 🔧 `GET /procurement-quotes/{}`

</details>

<details><summary><code>procurement-standards</code> (3)</summary>

- ✅ `GET /procurement-standards`
- ✅ `PUT /procurement-standards`
- 🔧 `POST /procurement-standards/accept`

</details>

<details><summary><code>product-procurements</code> (2)</summary>

- 🔧 `GET /product-procurements`
- 🔧 `PUT /product-procurements/{}/settle`

</details>

<details><summary><code>product-requests</code> (5)</summary>

- 🔧 `GET /product-requests`
- 🔧 `POST /product-requests`
- 🔧 `PUT /product-requests/{}/approve`
- 🔧 `POST /product-requests/{}/fulfill`
- 🔧 `PUT /product-requests/{}/reject`

</details>

<details><summary><code>products</code> (5)</summary>

- 🔧 `GET /products`
- 🔧 `POST /products`
- 🔧 `POST /products/specs-suggest`
- 🔧 `DELETE /products/{}`
- 🔧 `PUT /products/{}`

</details>

<details><summary><code>profile-surveys</code> (2)</summary>

- 🔧 `GET /profile-surveys`
- 🔧 `POST /profile-surveys/{}/review`

</details>

<details><summary><code>progress-reports</code> (1)</summary>

- 🔧 `GET /progress-reports/recent`

</details>

<details><summary><code>project-candidates</code> (1)</summary>

- 🔧 `GET /project-candidates`

</details>

<details><summary><code>project-monitor-actions</code> (1)</summary>

- 🔧 `POST /project-monitor-actions/{}/revoke`

</details>

<details><summary><code>project-payments</code> (5)</summary>

- 🔧 `GET /project-payments/audit`
- 🔧 `GET /project-payments/overview`
- 🔧 `PUT /project-payments/{}/amount`
- 🔧 `POST /project-payments/{}/cancel`
- 🔧 `POST /project-payments/{}/verify`

</details>

<details><summary><code>project-quote-watch</code> (2)</summary>

- 🔧 `GET /project-quote-watch`
- 🔧 `POST /project-quote-watch/{}/action`

</details>

<details><summary><code>project-work-types</code> (3)</summary>

- 🔧 `GET /project-work-types`
- 🔧 `POST /project-work-types`
- 🔧 `DELETE /project-work-types/{}`

</details>

<details><summary><code>projects</code> (28)</summary>

- 🔧 `GET /projects`
- 🔧 `POST /projects`
- 🔧 `GET /projects/delays`
- 🔧 `GET /projects/delegated-to-me`
- 🔧 `GET /projects/media/open`
- 🔧 `GET /projects/monitor-watch`
- 🔧 `GET /projects/my-delays`
- 🔧 `GET /projects/stage-limits`
- 🔧 `PUT /projects/stage-limits`
- 🔧 `GET /projects/statistics`
- 🔧 `DELETE /projects/{}`
- 🔧 `GET /projects/{}`
- 🔧 `PUT /projects/{}`
- 🔧 `DELETE /projects/{}/contract`
- 🔧 `PUT /projects/{}/contract-value`
- 🔧 `POST /projects/{}/customer-contacted`
- 🔧 `POST /projects/{}/delay-reason`
- 🔧 `PUT /projects/{}/delegate`
- 🔧 `PUT /projects/{}/fill-info`
- 🔧 `POST /projects/{}/link-quotation`
- 🔧 `GET /projects/{}/media`
- 🔧 `POST /projects/{}/media`
- 🔧 `GET /projects/{}/payments`
- 🔧 `POST /projects/{}/payments`
- 🔧 `DELETE /projects/{}/purge`
- 🔧 `GET /projects/{}/quotation-candidates`
- 🔧 `PUT /projects/{}/restore`
- 🔧 `POST /projects/{}/waiting`

</details>

<details><summary><code>public</code> (2)</summary>

- — `GET /public/design-forms/{}`
- — `POST /public/design-forms/{}/submit`

</details>

<details><summary><code>push</code> (3)</summary>

- 🔧 `GET /push/key`
- 🔧 `POST /push/subscribe`
- 🔧 `POST /push/unsubscribe`

</details>

<details><summary><code>quality</code> (3)</summary>

- 🔧 `POST /quality/issues`
- 🔧 `PUT /quality/issues/{}`
- 🔧 `GET /quality/issues{}`

</details>

<details><summary><code>quality-follow-ups</code> (6)</summary>

- 🔧 `GET /quality-follow-ups`
- 🔧 `PUT /quality-follow-ups/{}`
- 🔧 `POST /quality-follow-ups/{}/inspect`
- 🔧 `PUT /quality-follow-ups/{}/link-booking`
- 🔧 `PUT /quality-follow-ups/{}/monitor-verdict`
- 🔧 `POST /quality-follow-ups/{}/verdict`

</details>

<details><summary><code>quotation-annex-templates</code> (2)</summary>

- 🔧 `GET /quotation-annex-templates`
- 🔧 `PUT /quotation-annex-templates`

</details>

<details><summary><code>quotation-by-project</code> (1)</summary>

- 🔧 `GET /quotation-by-project/{}`

</details>

<details><summary><code>quotation-templates</code> (3)</summary>

- 🔧 `GET /quotation-templates`
- 🔧 `POST /quotation-templates`
- 🔧 `POST /quotation-templates/{}/use`

</details>

<details><summary><code>quotation-terms</code> (2)</summary>

- 🔧 `GET /quotation-terms`
- 🔧 `PUT /quotation-terms`

</details>

<details><summary><code>quotations</code> (8)</summary>

- 🔧 `GET /quotations`
- 🔧 `POST /quotations`
- 🔧 `DELETE /quotations/{}`
- 🔧 `GET /quotations/{}`
- 🔧 `PUT /quotations/{}`
- 🔧 `POST /quotations/{}/images/pick`
- 🔧 `PUT /quotations/{}/profile`
- 🔧 `GET /quotations/{}/versions`

</details>

<details><summary><code>remote-hours</code> (13)</summary>

- 🔧 `GET /remote-hours`
- 🔧 `POST /remote-hours`
- 🔧 `GET /remote-hours/config`
- 🔧 `PUT /remote-hours/config`
- 🔧 `GET /remote-hours/history`
- 🔧 `GET /remote-hours/mine`
- 🔧 `POST /remote-hours/mine`
- 🔧 `PUT /remote-hours/plan`
- 🔧 `POST /remote-hours/reset`
- 🔧 `GET /remote-hours/summary`
- 🔧 `POST /remote-hours/timer/{}`
- 🔧 `DELETE /remote-hours/{}`
- 🔧 `PUT /remote-hours/{}`

</details>

<details><summary><code>revisits</code> (1)</summary>

- 🔧 `GET /revisits`

</details>

<details><summary><code>rework</code> (6)</summary>

- 🔧 `GET /rework`
- 🔧 `POST /rework`
- 🔧 `GET /rework/bookings`
- 🔧 `GET /rework/scans`
- 🔧 `POST /rework/{}/decide`
- 🔧 `POST /rework/{}/fix`

</details>

<details><summary><code>route-plan</code> (1)</summary>

- 🔧 `GET /route-plan`

</details>

<details><summary><code>score-reviews</code> (1)</summary>

- 🔧 `GET /score-reviews`

</details>

<details><summary><code>secretary</code> (17)</summary>

- — `POST /secretary/actions/{}/cancel`
- — `POST /secretary/actions/{}/confirm`
- — `GET /secretary/agenda`
- — `GET /secretary/conversations`
- — `POST /secretary/conversations`
- — `DELETE /secretary/conversations/{}`
- — `PATCH /secretary/conversations/{}`
- — `GET /secretary/history`
- — `POST /secretary/message`
- — `GET /secretary/notes`
- — `POST /secretary/notes`
- — `GET /secretary/notes/{}{}`
- — `GET /secretary/reminders`
- — `POST /secretary/reminders/{}/{}`
- — `GET /secretary/today`
- — `GET /secretary/voice-mode`
- — `PUT /secretary/voice-mode`

</details>

<details><summary><code>security</code> (3)</summary>

- — `POST /security/free-memory`
- — `POST /security/reset-attempts/{}`
- — `POST /security/unlock/{}`

</details>

<details><summary><code>service-invoice-options</code> (3)</summary>

- 🔧 `GET /service-invoice-options`
- 🔧 `PUT /service-invoice-options/{}`
- 🔧 `POST /service-invoice-options/{}/quote`

</details>

<details><summary><code>service-managers</code> (2)</summary>

- 🔧 `GET /service-managers`
- 🔧 `PUT /service-managers`

</details>

<details><summary><code>service-prices</code> (4)</summary>

- 🔧 `GET /service-prices/samples`
- 🔧 `PUT /service-prices/suggestions/{}/decide`
- 🔧 `PUT /service-prices/suggestions/{}/review`
- 🔧 `GET /service-prices/suggestions{}`

</details>

<details><summary><code>service-studies</code> (5)</summary>

- 🔧 `GET /service-studies`
- 🔧 `POST /service-studies`
- 🔧 `PUT /service-studies/{}/archive`
- 🔧 `PUT /service-studies/{}/assign`
- 🔧 `POST /service-studies/{}/reports`

</details>

<details><summary><code>services</code> (7)</summary>

- ✅ `GET /services`
- 🔧 `POST /services`
- 🔧 `DELETE /services/{}`
- 🔧 `PUT /services/{}/kind`
- 🔧 `PUT /services/{}/manager-paperwork`
- 🔧 `PUT /services/{}/rules`
- 🔧 `POST /services/{}/skills`

</details>

<details><summary><code>skills</code> (1)</summary>

- 🔧 `GET /skills`

</details>

<details><summary><code>sla</code> (1)</summary>

- 🔧 `GET /sla/board`

</details>

<details><summary><code>smart-kpi</code> (2)</summary>

- 🔧 `GET /smart-kpi/leaderboard{}`
- 🔧 `GET /smart-kpi/technician/{}{}`

</details>

<details><summary><code>solar</code> (13)</summary>

- 🔧 `POST /solar/components`
- 🔧 `DELETE /solar/components/{}`
- 🔧 `PUT /solar/components/{}`
- 🔧 `GET /solar/components{}`
- 🔧 `PUT /solar/installations/{}/contacted`
- 🔧 `GET /solar/installations{}`
- 🔧 `GET /solar/stats`
- 🔧 `POST /solar/systems`
- 🔧 `DELETE /solar/systems/{}`
- 🔧 `GET /solar/systems/{}`
- 🔧 `PUT /solar/systems/{}`
- 🔧 `POST /solar/systems/{}/process`
- 🔧 `GET /solar/systems{}`

</details>

<details><summary><code>solar-inquiries</code> (8)</summary>

- 🔧 `GET /solar-inquiries`
- 🔧 `POST /solar-inquiries`
- 🔧 `GET /solar-inquiries/config`
- 🔧 `PUT /solar-inquiries/config`
- 🔧 `GET /solar-inquiries/price-ranges`
- 🔧 `POST /solar-inquiries/{}/claim`
- 🔧 `POST /solar-inquiries/{}/contact`
- 🔧 `POST /solar-inquiries/{}/quality`

</details>

<details><summary><code>staff-points</code> (1)</summary>

- 🔧 `GET /staff-points`

</details>

<details><summary><code>staff-ratings</code> (5)</summary>

- 🔧 `GET /staff-ratings/audit-pending`
- 🔧 `GET /staff-ratings/booking/{}`
- 🔧 `GET /staff-ratings/coord-pending`
- 🔧 `GET /staff-ratings/periodic`
- 🔧 `POST /staff-ratings/{}`

</details>

<details><summary><code>staff-requests</code> (3)</summary>

- 🔧 `GET /staff-requests`
- 🔧 `POST /staff-requests`
- 🔧 `PUT /staff-requests/{}/status`

</details>

<details><summary><code>staff-score</code> (8)</summary>

- 🔧 `GET /staff-score`
- 🔧 `GET /staff-score/explain`
- 🔧 `GET /staff-score/me{}`
- 🔧 `GET /staff-score/peers`
- 🔧 `POST /staff-score/run`
- 🔧 `GET /staff-score/service-times`
- 🔧 `PUT /staff-score/service-times/{}`
- 🔧 `GET /staff-score/{}{}`

</details>

<details><summary><code>stats</code> (1)</summary>

- 🔧 `GET /stats`

</details>

<details><summary><code>stats-management</code> (6)</summary>

- 🔧 `GET /stats-management/daily{}`
- 🔧 `GET /stats-management/internal-works{}`
- 🔧 `GET /stats-management/month-compare`
- 🔧 `GET /stats-management/projects`
- 🔧 `GET /stats-management/projects/monthly`
- 🔧 `GET /stats-management/weekly`

</details>

<details><summary><code>store-tools</code> (2)</summary>

- 🔧 `POST /store-tools/issued/{}/return`
- 🔧 `POST /store-tools/{}/issue`

</details>

<details><summary><code>supplier-relations</code> (4)</summary>

- ✅ `GET /supplier-relations`
- ✅ `PUT /supplier-relations/policy`
- ✅ `POST /supplier-relations/{}/{}/contact`
- ✅ `GET /supplier-relations/{}/{}/timeline`

</details>

<details><summary><code>suppliers</code> (9)</summary>

- ✅ `GET /suppliers`
- ✅ `POST /suppliers`
- ✅ `GET /suppliers/scores`
- ✅ `GET /suppliers/specialties`
- ✅ `POST /suppliers/specialties`
- 🔧 `DELETE /suppliers/specialties/{}`
- ✅ `DELETE /suppliers/{}`
- ✅ `PUT /suppliers/{}`
- ✅ `POST /suppliers/{}/rate`

</details>

<details><summary><code>survey-photos</code> (1)</summary>

- 🔧 `GET /survey-photos`

</details>

<details><summary><code>surveys</code> (1)</summary>

- 🔧 `GET /surveys`

</details>

<details><summary><code>system</code> (2)</summary>

- 🔧 `GET /system/switches`
- 🔧 `PUT /system/switches/{}`

</details>

<details><summary><code>system-price-catalog</code> (1)</summary>

- 🔧 `GET /system-price-catalog`

</details>

<details><summary><code>team-inventory</code> (1)</summary>

- 🔧 `GET /team-inventory/checks`

</details>

<details><summary><code>tech-contact</code> (1)</summary>

- 🔧 `GET /tech-contact/reports`

</details>

<details><summary><code>tech-showcase</code> (3)</summary>

- 🔧 `GET /tech-showcase`
- 🔧 `POST /tech-showcase`
- 🔧 `PUT /tech-showcase/{}/media`

</details>

<details><summary><code>tech-suppliers</code> (6)</summary>

- ✅ `GET /tech-suppliers`
- ✅ `POST /tech-suppliers`
- ✅ `PUT /tech-suppliers/access/{}`
- ✅ `GET /tech-suppliers/can`
- ✅ `GET /tech-suppliers/mine`
- ✅ `DELETE /tech-suppliers/{}`

</details>

<details><summary><code>telegram-links</code> (2)</summary>

- — `GET /telegram-links`
- — `DELETE /telegram-links/{}`

</details>

<details><summary><code>tool-custody</code> (4)</summary>

- ✅ `GET /tool-custody`
- ✅ `POST /tool-custody/take`
- ✅ `POST /tool-custody/{}/return`
- ✅ `POST /tool-custody/{}/verify`

</details>

<details><summary><code>training</code> (6)</summary>

- 🔧 `GET /training/assignments/{}`
- 🔧 `PUT /training/assignments/{}`
- 🔧 `POST /training/materials`
- 🔧 `GET /training/materials/mine`
- 🔧 `DELETE /training/materials/{}`
- 🔧 `GET /training/materials{}`

</details>

<details><summary><code>training-center</code> (26)</summary>

- 🔧 `GET /training-center/curriculum`
- 🔧 `POST /training-center/curriculum`
- 🔧 `DELETE /training-center/curriculum/{}`
- 🔧 `POST /training-center/curriculum/{}/audiences`
- 🔧 `GET /training-center/employees/{}/trained`
- 🔧 `POST /training-center/exams`
- 🔧 `GET /training-center/exams/report`
- 🔧 `GET /training-center/insights`
- 🔧 `GET /training-center/matching`
- 🔧 `GET /training-center/mentors`
- 🔧 `PUT /training-center/mentors/{}`
- 🔧 `GET /training-center/my-exam`
- 🔧 `POST /training-center/my-exam/start`
- 🔧 `POST /training-center/my-exam/submit`
- 🔧 `POST /training-center/needs`
- 🔧 `POST /training-center/needs/{}/{}`
- 🔧 `GET /training-center/plans`
- 🔧 `POST /training-center/plans`
- 🔧 `DELETE /training-center/plans/{}`
- 🔧 `POST /training-center/plans/{}/inspect`
- 🔧 `GET /training-center/questions`
- 🔧 `POST /training-center/questions`
- 🔧 `POST /training-center/questions/generate`
- 🔧 `DELETE /training-center/questions/{}`
- 🔧 `POST /training-center/questions/{}/approve`
- 🔧 `GET /training-center/tracks`

</details>

<details><summary><code>training-programs</code> (5)</summary>

- 🔧 `GET /training-programs`
- 🔧 `POST /training-programs`
- 🔧 `DELETE /training-programs/{}`
- 🔧 `PUT /training-programs/{}`
- 🔧 `PUT /training-programs/{}/complete`

</details>

<details><summary><code>vehicle-bookings</code> (4)</summary>

- ✅ `GET /vehicle-bookings`
- ✅ `POST /vehicle-bookings`
- ✅ `PUT /vehicle-bookings/{}/cancel`
- ✅ `PUT /vehicle-bookings/{}/decide`

</details>

<details><summary><code>vehicle-drivers</code> (2)</summary>

- 🔧 `GET /vehicle-drivers`
- 🔧 `PUT /vehicle-drivers/{}`

</details>

<details><summary><code>vehicle-incidents</code> (4)</summary>

- 🔧 `PUT /vehicle-incidents/{}`
- 🔧 `GET /vehicle-incidents/{}/attachments`
- 🔧 `POST /vehicle-incidents/{}/attachments`
- 🔧 `DELETE /vehicle-incidents/{}/attachments/{}`

</details>

<details><summary><code>vehicle-missions</code> (5)</summary>

- ✅ `GET /vehicle-missions`
- ✅ `POST /vehicle-missions`
- ✅ `PUT /vehicle-missions/{}/end`
- 🔧 `POST /vehicle-missions/{}/rating`
- 🔧 `POST /vehicle-missions/{}/tool-check`

</details>

<details><summary><code>vehicle-parts</code> (1)</summary>

- 🔧 `PUT /vehicle-parts/{}/replace`

</details>

<details><summary><code>vehicles</code> (34)</summary>

- ✅ `GET /vehicles`
- 🔧 `POST /vehicles`
- ✅ `GET /vehicles/alerts`
- 🔧 `GET /vehicles/dashboard`
- 🔧 `GET /vehicles/fuel-stats/by-employee{}`
- ✅ `GET /vehicles/options`
- 🔧 `GET /vehicles/ratings/technician-summary{}`
- 🔧 `GET /vehicles/ratings/vehicle-summary{}`
- 🔧 `GET /vehicles/ratings/wash-monthly`
- 🔧 `GET /vehicles/tracking`
- 🔧 `PUT /vehicles/tracking/day`
- 🔧 `POST /vehicles/tracking/merge`
- 🔧 `DELETE /vehicles/{}`
- 🔧 `PUT /vehicles/{}`
- 🔧 `GET /vehicles/{}/documents`
- 🔧 `POST /vehicles/{}/documents`
- 🔧 `DELETE /vehicles/{}/documents/{}`
- 🔧 `GET /vehicles/{}/expense-summary{}`
- 🔧 `GET /vehicles/{}/incidents`
- 🔧 `POST /vehicles/{}/incidents`
- 🔧 `GET /vehicles/{}/logs`
- 🔧 `POST /vehicles/{}/logs`
- 🔧 `DELETE /vehicles/{}/logs/{}`
- 🔧 `PUT /vehicles/{}/logs/{}`
- 🔧 `GET /vehicles/{}/logs/{}/receipt-photo`
- 🔧 `GET /vehicles/{}/monthly-status`
- 🔧 `POST /vehicles/{}/monthly-status`
- 🔧 `GET /vehicles/{}/parts`
- 🔧 `POST /vehicles/{}/parts`
- 🔧 `GET /vehicles/{}/photos`
- 🔧 `POST /vehicles/{}/photos`
- 🔧 `DELETE /vehicles/{}/photos/{}`
- 🔧 `POST /vehicles/{}/ratings`
- 🔧 `GET /vehicles/{}/ratings{}`

</details>

<details><summary><code>vip-customers</code> (4)</summary>

- 🔧 `GET /vip-customers`
- 🔧 `POST /vip-customers`
- ✅ `GET /vip-customers/ids`
- 🔧 `DELETE /vip-customers/{}`

</details>

<details><summary><code>voice</code> (4)</summary>

- — `POST /voice/compare/{}`
- — `DELETE /voice/terms`
- — `GET /voice/terms`
- — `POST /voice/terms`

</details>

<details><summary><code>vouchers</code> (3)</summary>

- ✅ `GET /vouchers`
- ✅ `POST /vouchers`
- ✅ `POST /vouchers/{}/cancel`

</details>

<details><summary><code>wa</code> (5)</summary>

- 🔧 `GET /wa/actions`
- 🔧 `POST /wa/actions/{}/undo`
- 🔧 `GET /wa/conversations`
- 🔧 `POST /wa/sandbox/start`
- 🔧 `POST /wa/sandbox/{}/say`

</details>

<details><summary><code>work-reports</code> (5)</summary>

- 🔧 `GET /work-reports`
- 🔧 `POST /work-reports`
- 🔧 `GET /work-reports/by-booking`
- 🔧 `GET /work-reports/counts`
- 🔧 `PUT /work-reports/{}/review`

</details>

<details><summary><code>work-schedule</code> (1)</summary>

- 🔧 `GET /work-schedule`

</details>

<details><summary><code>work-type-images</code> (2)</summary>

- 🔧 `GET /work-type-images`
- 🔧 `POST /work-type-images`

</details>

<details><summary><code>workplace-issues</code> (7)</summary>

- 🔧 `GET /workplace-issues`
- 🔧 `POST /workplace-issues`
- 🔧 `GET /workplace-issues/{}`
- 🔧 `POST /workplace-issues/{}/analyze`
- 🔧 `POST /workplace-issues/{}/decide`
- 🔧 `POST /workplace-issues/{}/entries`
- 🔧 `POST /workplace-issues/{}/party-followup`

</details>

