package database

// ═══ تحديثات مولّدة من الموديلات (🏴‍☠️ ون بيس 11-10) ═══
// لا تكتب هنا بإيدك: عدّل الموديل بـinternal/models، وشغّل
//
//	DATABASE_URL=… go run ./cmd/makemigration -name وصف_قصير
//
// والأداة تضيف التحديث هنا. الحذف أو تغيير شي موجود ما يتولّد — يطلع تنبيه وينتظر موافقة.
func autoMigrations() []Migration {
	return []Migration{
		{
			Version: "0471_admin_edit_log",
			SQL: `
			CREATE SEQUENCE IF NOT EXISTS "AdminEditLog_id_seq";
			CREATE TABLE IF NOT EXISTS "AdminEditLog" (
	"id" bigint DEFAULT nextval('"AdminEditLog_id_seq"'::regclass) NOT NULL,
	"tableName" text NOT NULL,
	"action" text NOT NULL,
	"rowKey" jsonb NOT NULL,
	"before" jsonb,
	"after" jsonb,
	"byId" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "AdminEditLog" ADD CONSTRAINT "AdminEditLog_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "AdminEditLog_table_idx" ON public."AdminEditLog" USING btree ("tableName", "createdAt" DESC);
			ALTER SEQUENCE "AdminEditLog_id_seq" OWNED BY "AdminEditLog"."id";
		`,
		},
		{
			Version: "0487_permission_revoke",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PermissionRevoke" (
	"employeeId" text NOT NULL,
	"permission" text NOT NULL,
	"revokedById" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "PermissionRevoke" ADD CONSTRAINT "PermissionRevoke_pkey" PRIMARY KEY ("employeeId", permission);
			ALTER TABLE "PermissionRevoke" ADD CONSTRAINT "PermissionRevoke_employeeId_fkey" FOREIGN KEY ("employeeId") REFERENCES "Employee"(id) ON DELETE CASCADE;
		`,
		},
		{
			Version: "0488_add_matrix_order",
			SQL: `
			CREATE TABLE IF NOT EXISTS "MatrixOrder" (
	"id" text NOT NULL,
	"actorId" text NOT NULL,
	"text" text NOT NULL,
	"status" text DEFAULT 'PROPOSED'::text NOT NULL,
	"actions" jsonb DEFAULT '[]'::jsonb NOT NULL,
	"reply" text,
	"createdAt" timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
	"doneAt" timestamp without time zone
);
			ALTER TABLE "MatrixOrder" ADD CONSTRAINT "MatrixOrder_pkey" PRIMARY KEY (id);
			ALTER TABLE "MatrixOrder" ADD CONSTRAINT "MatrixOrder_actorId_fkey" FOREIGN KEY ("actorId") REFERENCES "Employee"(id) ON DELETE CASCADE;
		`,
		},
		{
			Version: "0489_employee_off_system_work",
			SQL: `
			ALTER TABLE "Employee" ADD COLUMN IF NOT EXISTS "offSystemWork" boolean DEFAULT false NOT NULL;
		`,
		},
		{
			Version: "0491_project_waiting_customer",
			SQL: `
			ALTER TABLE "Project" ADD COLUMN IF NOT EXISTS "waitingCustomerSince" timestamp without time zone;
			ALTER TABLE "Project" ADD COLUMN IF NOT EXISTS "waitingCustomerNote" text;
			ALTER TABLE "Project" ADD COLUMN IF NOT EXISTS "waitingCustomerById" text;
		`,
		},
		{
			Version: "0492_seed_once",
			SQL: `
			CREATE TABLE IF NOT EXISTS "SeedOnce" (
	"key" text NOT NULL,
	"doneAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "SeedOnce" ADD CONSTRAINT "SeedOnce_pkey" PRIMARY KEY (key);
		`,
		},
		{
			Version: "0493_delete_log",
			SQL: `
			CREATE TABLE IF NOT EXISTS "DeleteLog" (
	"id" text NOT NULL,
	"tableName" text NOT NULL,
	"rowId" text NOT NULL,
	"actorId" text,
	"route" text NOT NULL,
	"data" jsonb NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "DeleteLog" ADD CONSTRAINT "DeleteLog_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "DeleteLog_table_row_idx" ON public."DeleteLog" USING btree ("tableName", "rowId");
		`,
		},
		{
			Version: "0494_booking_assignment_seen",
			SQL: `
			ALTER TABLE "BookingAssignment" ADD COLUMN IF NOT EXISTS "seenAt" timestamp with time zone;
		`,
		},
		{
			Version: "0495_training_curriculum_audiences",
			SQL: `
			ALTER TABLE "TrainingCurriculum" ADD COLUMN IF NOT EXISTS "audiences" text[];
		`,
		},
		{
			Version: "0496_training_curriculum_assignees",
			SQL: `
			ALTER TABLE "TrainingCurriculum" ADD COLUMN IF NOT EXISTS "assignees" text[];
		`,
		},
		{
			Version: "0500_wa_conversation_inbound",
			SQL: `
			ALTER TABLE "WaConversation" ADD COLUMN IF NOT EXISTS "inbound" boolean DEFAULT false NOT NULL;
		`,
		},
		{
			// (دازاي 11-16) «ما أتقيّم من قبل البشر — بس ماتركس يقرا تقاريري ويقيّمني»
			Version: "0501_employee_ai_only_rating",
			SQL: `
			ALTER TABLE "Employee" ADD COLUMN IF NOT EXISTS "aiOnlyRating" boolean DEFAULT false NOT NULL;
		`,
		},
		{
			// (دازاي 11-16) «غيرنه دوره… الاشعارات القديمه بعدها ضاهره اله — لازم تضهرله بس
			// الاشعارات الجديدة، وهاي طبقها ع كل واحد يتغير دوره». تريگر على Employee: أي تغيير
			// بالدور أو علامة الليدر — من أي شاشة — يختم roleChangedAt، وقائمة الإشعارات
			// وعدّادها يعرضن بس الي بعده. القديم ما ينحذف (يبقى بالقاعدة)، بس ما يطلع.
			Version: "0502_employee_role_changed_at",
			SQL: `
			ALTER TABLE "Employee" ADD COLUMN IF NOT EXISTS "roleChangedAt" timestamp without time zone;
			CREATE OR REPLACE FUNCTION employee_role_changed() RETURNS trigger AS $fn$
			BEGIN
				IF NEW.role IS DISTINCT FROM OLD.role OR NEW."isLeader" IS DISTINCT FROM OLD."isLeader" THEN
					NEW."roleChangedAt" := CURRENT_TIMESTAMP;
				END IF;
				RETURN NEW;
			END
			$fn$ LANGUAGE plpgsql;
			DROP TRIGGER IF EXISTS employee_role_changed_trg ON "Employee";
			CREATE TRIGGER employee_role_changed_trg BEFORE UPDATE ON "Employee"
				FOR EACH ROW EXECUTE FUNCTION employee_role_changed();
		`,
		},
		{
			// (دازاي 11-16) «التقييم حسب كل دور»: التريگر يحفظ الدور القبلي ويا تاريخ التغيير، حتى
			// تقييم الشهر ينقسم: الدور القديم لحد roleChangedAt، والجديد من بعده.
			Version: "0503_employee_prev_role",
			SQL: `
			ALTER TABLE "Employee" ADD COLUMN IF NOT EXISTS "prevRole" text;
			ALTER TABLE "Employee" ADD COLUMN IF NOT EXISTS "prevIsLeader" boolean;
			CREATE OR REPLACE FUNCTION employee_role_changed() RETURNS trigger AS $fn$
			BEGIN
				IF NEW.role IS DISTINCT FROM OLD.role OR NEW."isLeader" IS DISTINCT FROM OLD."isLeader" THEN
					NEW."roleChangedAt" := CURRENT_TIMESTAMP;
					NEW."prevRole" := OLD.role::text;
					NEW."prevIsLeader" := OLD."isLeader";
				END IF;
				RETURN NEW;
			END
			$fn$ LANGUAGE plpgsql;
		`,
		},
		{
			// (دازاي 11-16) تقي تغيّر دوره (إداري الكوادر ← فني ليدر) قبل ما ينبني التريگر —
			// دازاي: «اعتمد تاريخ اليوم». بداية ١٦ تشرين الثاني بتوقيت بغداد = 21:00 UTC من ١٥.
			Version: "0504_data_role_change_taqi",
			SQL: `
			UPDATE "Employee" SET "roleChangedAt" = '2026-11-15 21:00:00', "prevRole" = 'HR_COORDINATOR', "prevIsLeader" = false
			WHERE name = 'تقي يوسف عبيد' AND "roleChangedAt" IS NULL AND role::text = 'TECHNICIAN';
		`,
		},
		{
			// (11-17 — طلب ماتركس لإداري الكميات) «تذكير على طلبات المواد المعلّقة الي طال عمرها»
			Version: "0505_procurement_reminded_at",
			SQL: `
			ALTER TABLE "ProcurementRequest" ADD COLUMN IF NOT EXISTS "remindedAt" timestamp without time zone;
		`,
		},
		{
			// (دازاي 11-17) «أسعار اشتراك GPS تدخل بالتجديد»: كل طلب تجديد ياخذ سعر نوعه وقت الطلب.
			Version: "0506_gps_renewal_price",
			SQL: `
			ALTER TABLE "GpsRenewalRequest" ADD COLUMN IF NOT EXISTS price double precision;
		`,
		},
		{
			// (بلاغ #50 — دازاي 11-18، خيار B) الحجز ينفتح للمنسّق من «تجهيز المنتجات» —
			// المشاريع الي هسه بالتجهيز ينفتح حجزها هم (الجديدة يفتحها الكود).
			Version: "0507_data_project_prepare_unlock",
			SQL: `
			UPDATE "Booking" b SET "projectExecutionAt" = now(), "updatedAt" = now()
			FROM "Project" p
			WHERE p."bookingId" = b.id AND p.stage = '5. تجهيز المنتجات' AND b."projectExecutionAt" IS NULL;
		`,
		},
		{
			// (دازاي 11-18) التدريب ما يحبس الموظف عن شغله: المدير يجدول وقت يومي (بغداد HH:MM)
			// يطلعله بيه تنبيه التدريب، وبقية الوقت يشتغل عادي.
			Version: "0508_employee_training_window",
			SQL: `
			ALTER TABLE "Employee" ADD COLUMN IF NOT EXISTS "trainingFrom" text;
			ALTER TABLE "Employee" ADD COLUMN IF NOT EXISTS "trainingTo" text;
		`,
		},
		{
			// (دازاي 11-18 — التقييم الجديد للفني) السلبي ما ينحسب إلا بعد تأكيد المسؤول:
			// تقييم الليدر السيء ← مدير الإدارة/نائبه؛ المشكلة الوظيفية ← منو الغلطان؛
			// نقص العدّة بعد الشغل ← إداري الكميات يگول «مبرَّر».
			Version: "0509_score_review",
			SQL: `
			ALTER TABLE "CrewRating" ADD COLUMN IF NOT EXISTS "reviewStatus" text;
			ALTER TABLE "CrewRating" ADD COLUMN IF NOT EXISTS "reviewedById" text;
			ALTER TABLE "CrewRating" ADD COLUMN IF NOT EXISTS "reviewedAt" timestamp with time zone;
			ALTER TABLE "WorkplaceIssue" ADD COLUMN IF NOT EXISTS "faultEmployeeId" text;
			ALTER TABLE "WorkplaceIssue" ADD COLUMN IF NOT EXISTS "faultDecided" boolean NOT NULL DEFAULT false;
			ALTER TABLE "WorkplaceIssue" ADD COLUMN IF NOT EXISTS "faultById" text;
			ALTER TABLE "WorkplaceIssue" ADD COLUMN IF NOT EXISTS "faultAt" timestamp with time zone;
			ALTER TABLE "BookingAfterInventory" ADD COLUMN IF NOT EXISTS "justifiedById" text;
			ALTER TABLE "BookingAfterInventory" ADD COLUMN IF NOT EXISTS "justifiedAt" timestamp with time zone;
		`,
		},
		{
			// (دازاي 11-18 — تقييم الليدر) الوقت القياسي لكل خدمة: ماتركس يحسبه من الشغل الفعلي،
			// والمالك/مدير النظام يگدر يعدّله. صف هنا = تعديل يدوي يغلب المحسوب.
			Version: "0510_service_standard_time",
			SQL: `
			CREATE TABLE IF NOT EXISTS "ServiceStandardTime" (
				"serviceId" text PRIMARY KEY REFERENCES "Service"(id) ON DELETE CASCADE,
				minutes integer NOT NULL CHECK (minutes BETWEEN 5 AND 1440),
				"setById" text,
				"setAt" timestamp with time zone NOT NULL DEFAULT now()
			);
		`,
		},
		{
			Version: "0511_training_match_items",
			SQL: `
			ALTER TABLE "TrainingMatch" ADD COLUMN IF NOT EXISTS "items" text[] DEFAULT '{}'::text[] NOT NULL;
		`,
		},
		{
			// (دازاي 11-19) «هوه يومية ينعاد الشغل مالته نفسه شلون تأخر يوم؟» — واجب يومي 🔁
			// بالخطة ما إله موعد ولا «متأخر»: درجته من نقاط ماتركس لشغل صاحبه بالشهر.
			Version: "0511_org_plan_item_recurring",
			SQL: `
			ALTER TABLE "OrgPlanItem" ADD COLUMN IF NOT EXISTS recurring boolean NOT NULL DEFAULT false;
		`,
		},
		{
			// البنود الحالية الي مكتوب بيها إنها كل يوم، وبنود مدير سلاسل التوريد لهالشهر (دازاي 11-19 «كلها يومية»)
			Version: "0512_data_plan_items_recurring",
			SQL: `
			UPDATE "OrgPlanItem" SET recurring = true
			WHERE NOT recurring AND (title ~ '(كل يوم|يومي|يومياً|يومية|اليوم واليوم التالي)'
			   OR "ownerId" IN (SELECT id FROM "Employee" WHERE name = 'علي اركان حسين')
			      AND "planId" IN (SELECT id FROM "OrgPlan" WHERE period = '2026-11'));
		`,
		},
		{
			// (دازاي 11-19) «البشر ميكدرون يقيموني لان شغلي برمجة… تأكد انت وأشّرهن»:
			// 💻 شغله برّا النظام + 🤖 تقييم ماتركس بس.
			Version: "0513_data_programmer_flags",
			SQL: `
			UPDATE "Employee" SET "offSystemWork" = true, "aiOnlyRating" = true
			WHERE name = 'مصطفى محمد يونس' AND status = 'ACTIVE';
		`,
		},
		{
			// (دازاي 11-19) «ما اتحدد بجدول دوام، أداوم براحتي — المفروض ما أتحاسب ع دوام»
			Version: "0514_data_programmer_flexible",
			SQL: `
			UPDATE "Employee" SET "flexibleHours" = true WHERE name = 'مصطفى محمد يونس' AND status = 'ACTIVE' AND NOT "flexibleHours";
		`,
		},
		{
			Version: "0515_station_excuse",
			SQL: `
			CREATE TABLE IF NOT EXISTS "StationExcuse" (
	"id" text NOT NULL,
	"bookingId" text NOT NULL,
	"stationKey" text NOT NULL,
	"employeeId" text NOT NULL,
	"reason" text NOT NULL,
	"status" text DEFAULT 'PENDING'::text NOT NULL,
	"decidedById" text,
	"decidedAt" timestamp with time zone,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "StationExcuse" ADD CONSTRAINT "StationExcuse_pkey" PRIMARY KEY (id);
			ALTER TABLE "StationExcuse" ADD CONSTRAINT "StationExcuse_bookingId_stationKey_employeeId_key" UNIQUE ("bookingId", "stationKey", "employeeId");
			ALTER TABLE "StationExcuse" ADD CONSTRAINT "StationExcuse_bookingId_fkey" FOREIGN KEY ("bookingId") REFERENCES "Booking"(id) ON DELETE CASCADE;
			ALTER TABLE "StationExcuse" ADD CONSTRAINT "StationExcuse_employeeId_fkey" FOREIGN KEY ("employeeId") REFERENCES "Employee"(id) ON DELETE CASCADE;
		`,
		},
		{
			Version: "0516_maintenance_decision",
			SQL: `
			CREATE TABLE IF NOT EXISTS "MaintenanceDecision" (
	"id" text NOT NULL,
	"customerId" text NOT NULL,
	"decision" text NOT NULL,
	"note" text,
	"hiddenUntil" timestamp with time zone NOT NULL,
	"byId" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "MaintenanceDecision" ADD CONSTRAINT "MaintenanceDecision_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "MaintenanceDecision_customer_idx" ON public."MaintenanceDecision" USING btree ("customerId", "hiddenUntil" DESC);
			ALTER TABLE "MaintenanceDecision" ADD CONSTRAINT "MaintenanceDecision_customerId_fkey" FOREIGN KEY ("customerId") REFERENCES "Customer"(id) ON DELETE CASCADE;
		`,
		},
		{
			Version: "0517_employee_idea",
			SQL: `
			CREATE TABLE IF NOT EXISTS "EmployeeIdea" (
	"id" text NOT NULL,
	"employeeId" text NOT NULL,
	"text" text NOT NULL,
	"category" text DEFAULT 'OTHER'::text NOT NULL,
	"status" text DEFAULT 'NEW'::text NOT NULL,
	"reply" text,
	"decidedById" text,
	"decidedAt" timestamp with time zone,
	"escalatedAt" timestamp with time zone,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "EmployeeIdea" ADD CONSTRAINT "EmployeeIdea_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "EmployeeIdea_status_idx" ON public."EmployeeIdea" USING btree (status, "createdAt" DESC);
			ALTER TABLE "EmployeeIdea" ADD CONSTRAINT "EmployeeIdea_employeeId_fkey" FOREIGN KEY ("employeeId") REFERENCES "Employee"(id) ON DELETE CASCADE;
		`,
		},
		{
			// (دازاي 11-21) «فواتير الجي بي اس… تترحل كبل لمسؤول الخدمة» — الخدمة الي اسمها
			// GPS تتأشّر نوعها جي بي اس وورقها على مسؤولها (إذا ما متأشّرة قبل).
			Version: "0518_data_gps_service_kind",
			SQL: `
			UPDATE "Service" SET "serviceKind" = 'GPS', "managerHandlesPaperwork" = true
				WHERE upper(trim(name)) = 'GPS' AND "serviceKind" IS NULL;
		`,
		},
		{
			// (ل) 11-22 دازاي: حزمة العرض صارت نوع واحد (10.1) — ملفات 10.2/10.3/10.4 تنضم إله.
			Version: "0519_data_plan_render_single_type",
			SQL: `
			UPDATE "PlanFile" SET
				title = CASE WHEN title = "typeCode" THEN '10.1' ELSE title END,
				"typeCode" = '10.1'
			WHERE "typeCode" IN ('10.2', '10.3', '10.4');
		`,
		},
		{
			Version: "0520_plan_sheet_extra",
			SQL: `
			ALTER TABLE "PlanFile" ADD COLUMN IF NOT EXISTS "sheetExtra" jsonb DEFAULT '[]'::jsonb NOT NULL;
		`,
		},
		{
			Version: "0521_plan_set_sheet_project",
			SQL: `
			ALTER TABLE "PlanSet" ADD COLUMN IF NOT EXISTS "sheetProjectName" text;
			ALTER TABLE "PlanSet" ADD COLUMN IF NOT EXISTS "sheetProjectAddress" text;
		`,
		},
		{
			Version: "0522_tech_contact_report",
			SQL: `
			ALTER TABLE "Booking" ADD COLUMN IF NOT EXISTS "techContactNote" text;
			ALTER TABLE "Booking" ADD COLUMN IF NOT EXISTS "techContactKpiAt" timestamp with time zone;
			ALTER TABLE "SolarInquiry" ADD COLUMN IF NOT EXISTS "techContactKpiAt" timestamp with time zone;
		`,
		},
		{
			Version: "0523_money_split_config",
			SQL: `
			CREATE TABLE IF NOT EXISTS "MoneySplitConfig" (
	"id" integer DEFAULT 1 NOT NULL,
	"statsLeaderPct" numeric DEFAULT 50 NOT NULL,
	"statsTechPct" numeric DEFAULT 50 NOT NULL,
	"statsNoLeaderTechPct" numeric DEFAULT 30 NOT NULL,
	"revenueLeaderPct" numeric DEFAULT 40 NOT NULL,
	"revenueTechPct" numeric DEFAULT 30 NOT NULL,
	"revenueTechEach" boolean DEFAULT false NOT NULL,
	"updatedById" text,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "MoneySplitConfig" ADD CONSTRAINT "MoneySplitConfig_pkey" PRIMARY KEY (id);
			ALTER TABLE "MoneySplitConfig" ADD CONSTRAINT "money_split_single_row" CHECK ((id = 1));
			ALTER TABLE "MoneySplitConfig" ADD CONSTRAINT "MoneySplitConfig_updatedById_fkey" FOREIGN KEY ("updatedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
		`,
		},
		{
			// (ل) 11-24 بلاغ #58: التقني الي حط الحجز «بالانتظار» أو أجّله بملاحظة قبل 11-23 فعلياً اتصل —
			// من 11-23 هالشي ينحسب «تم الاتصال» بروحه، بس القديم ما انعلّم فيبقى رقم أحمر وهمي.
			Version: "0524_data_tech_contact_backfill",
			SQL: `
			UPDATE "Booking" b SET
				"techContactedAt" = CASE WHEN b."waitingNote" IS NOT NULL AND b."waitingSince" >= b."handoverAt" THEN b."waitingSince" ELSE b."lastPostponedAt" END,
				"techContactNote" = COALESCE(b."techContactNote", CASE WHEN b."waitingNote" IS NOT NULL AND b."waitingSince" >= b."handoverAt" THEN b."waitingNote" ELSE b."postponeReason" END)
			WHERE b."handoverToId" IS NOT NULL AND b."techContactedAt" IS NULL
			  AND ((b."waitingNote" IS NOT NULL AND b."waitingSince" >= b."handoverAt")
			    OR (b."postponeReason" IS NOT NULL AND b."lastPostponedAt" >= b."handoverAt"));
		`,
		},
		{
			Version: "0525_service_invoice_options",
			SQL: `
			CREATE TABLE IF NOT EXISTS "ServiceInvoiceOption" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"serviceId" text NOT NULL,
	"label" text NOT NULL,
	"unit" text DEFAULT 'قطعة'::text NOT NULL,
	"unitPrice" numeric DEFAULT 0 NOT NULL,
	"sortOrder" integer DEFAULT 0 NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "ServiceInvoiceRule" (
	"serviceId" text NOT NULL,
	"minWork" numeric DEFAULT 0 NOT NULL,
	"updatedById" text,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "ServiceInvoiceOption" ADD CONSTRAINT "ServiceInvoiceOption_pkey" PRIMARY KEY (id);
			ALTER TABLE "ServiceInvoiceRule" ADD CONSTRAINT "ServiceInvoiceRule_pkey" PRIMARY KEY ("serviceId");
			CREATE INDEX IF NOT EXISTS "ServiceInvoiceOption_service_idx" ON public."ServiceInvoiceOption" USING btree ("serviceId", "sortOrder");
			ALTER TABLE "ServiceInvoiceOption" ADD CONSTRAINT "service_invoice_option_price_ok" CHECK (("unitPrice" >= (0)::numeric));
			ALTER TABLE "ServiceInvoiceRule" ADD CONSTRAINT "service_invoice_rule_min_ok" CHECK (("minWork" >= (0)::numeric));
			ALTER TABLE "ServiceInvoiceOption" ADD CONSTRAINT "ServiceInvoiceOption_serviceId_fkey" FOREIGN KEY ("serviceId") REFERENCES "Service"(id) ON DELETE CASCADE;
			ALTER TABLE "ServiceInvoiceRule" ADD CONSTRAINT "ServiceInvoiceRule_serviceId_fkey" FOREIGN KEY ("serviceId") REFERENCES "Service"(id) ON DELETE CASCADE;
			ALTER TABLE "ServiceInvoiceRule" ADD CONSTRAINT "ServiceInvoiceRule_updatedById_fkey" FOREIGN KEY ("updatedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
		`,
		},
		{
			Version: "0526_company_costs",
			SQL: `
			CREATE TABLE IF NOT EXISTS "CostConfig" (
	"id" integer DEFAULT 1 NOT NULL,
	"marginPct" numeric DEFAULT 0 NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "CostEmployee" (
	"employeeId" text NOT NULL,
	"kind" text DEFAULT 'EARNER'::text NOT NULL,
	"shift" text,
	"salary" numeric DEFAULT 0 NOT NULL,
	"hoursPerDay" numeric DEFAULT 8 NOT NULL,
	"daysPerMonth" numeric DEFAULT 26 NOT NULL,
	"leaveDays" numeric DEFAULT 0 NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "CostExpense" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"month" text NOT NULL,
	"kind" text NOT NULL,
	"amount" numeric NOT NULL,
	"note" text,
	"createdById" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "DowntimePeriod" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"startDate" date NOT NULL,
	"endDate" date NOT NULL,
	"reason" text NOT NULL,
	"createdById" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "CostConfig" ADD CONSTRAINT "CostConfig_pkey" PRIMARY KEY (id);
			ALTER TABLE "CostEmployee" ADD CONSTRAINT "CostEmployee_pkey" PRIMARY KEY ("employeeId");
			ALTER TABLE "CostExpense" ADD CONSTRAINT "CostExpense_pkey" PRIMARY KEY (id);
			ALTER TABLE "DowntimePeriod" ADD CONSTRAINT "DowntimePeriod_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "CostExpense_month_idx" ON public."CostExpense" USING btree (month);
			ALTER TABLE "CostConfig" ADD CONSTRAINT "cost_config_single_row" CHECK ((id = 1));
			ALTER TABLE "CostConfig" ADD CONSTRAINT "cost_config_margin_ok" CHECK ((("marginPct" >= (0)::numeric) AND ("marginPct" <= (500)::numeric)));
			ALTER TABLE "CostEmployee" ADD CONSTRAINT "cost_employee_kind_ok" CHECK ((kind = ANY (ARRAY['EARNER'::text, 'ADMIN'::text, 'BOOKING_ADMIN'::text])));
			ALTER TABLE "CostEmployee" ADD CONSTRAINT "cost_employee_shift_ok" CHECK (((shift IS NULL) OR (shift = ANY (ARRAY['MORNING'::text, 'EVENING'::text]))));
			ALTER TABLE "CostEmployee" ADD CONSTRAINT "cost_employee_numbers_ok" CHECK (((salary >= (0)::numeric) AND ("hoursPerDay" > (0)::numeric) AND ("daysPerMonth" > (0)::numeric) AND ("leaveDays" >= (0)::numeric)));
			ALTER TABLE "CostExpense" ADD CONSTRAINT "cost_expense_kind_ok" CHECK ((kind = ANY (ARRAY['FUEL'::text, 'VEHICLE'::text, 'TOOLS'::text, 'OTHER'::text])));
			ALTER TABLE "CostExpense" ADD CONSTRAINT "cost_expense_amount_ok" CHECK ((amount >= (0)::numeric));
			ALTER TABLE "CostExpense" ADD CONSTRAINT "cost_expense_month_ok" CHECK ((month ~ '^[0-9]{4}-[0-9]{2}$'::text));
			ALTER TABLE "DowntimePeriod" ADD CONSTRAINT "downtime_period_range_ok" CHECK (("endDate" >= "startDate"));
			ALTER TABLE "CostEmployee" ADD CONSTRAINT "CostEmployee_employeeId_fkey" FOREIGN KEY ("employeeId") REFERENCES "Employee"(id) ON DELETE CASCADE;
			ALTER TABLE "CostExpense" ADD CONSTRAINT "CostExpense_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "DowntimePeriod" ADD CONSTRAINT "DowntimePeriod_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id) ON DELETE SET NULL;
		`,
		},
		{
			Version: "0527_rework_claims",
			SQL: `
			CREATE TABLE IF NOT EXISTS "ReworkAdjustment" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"claimId" text NOT NULL,
	"employeeId" text NOT NULL,
	"amount" numeric NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "ReworkClaim" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"fixBookingId" text NOT NULL,
	"originalBookingId" text NOT NULL,
	"note" text NOT NULL,
	"status" text DEFAULT 'PENDING'::text NOT NULL,
	"hours" numeric,
	"amount" numeric,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"decidedById" text,
	"decidedAt" timestamp with time zone,
	"decisionNote" text
);
			ALTER TABLE "ReworkAdjustment" ADD CONSTRAINT "ReworkAdjustment_pkey" PRIMARY KEY (id);
			ALTER TABLE "ReworkClaim" ADD CONSTRAINT "ReworkClaim_pkey" PRIMARY KEY (id);
			ALTER TABLE "ReworkClaim" ADD CONSTRAINT "ReworkClaim_fixBookingId_key" UNIQUE ("fixBookingId");
			CREATE INDEX IF NOT EXISTS "ReworkAdjustment_emp_idx" ON public."ReworkAdjustment" USING btree ("employeeId", "createdAt");
			ALTER TABLE "ReworkClaim" ADD CONSTRAINT "rework_claim_status_ok" CHECK ((status = ANY (ARRAY['PENDING'::text, 'APPROVED'::text, 'REJECTED'::text])));
			ALTER TABLE "ReworkClaim" ADD CONSTRAINT "rework_claim_distinct" CHECK (("fixBookingId" <> "originalBookingId"));
			ALTER TABLE "ReworkAdjustment" ADD CONSTRAINT "ReworkAdjustment_claimId_fkey" FOREIGN KEY ("claimId") REFERENCES "ReworkClaim"(id) ON DELETE CASCADE;
			ALTER TABLE "ReworkAdjustment" ADD CONSTRAINT "ReworkAdjustment_employeeId_fkey" FOREIGN KEY ("employeeId") REFERENCES "Employee"(id) ON DELETE CASCADE;
			ALTER TABLE "ReworkClaim" ADD CONSTRAINT "ReworkClaim_fixBookingId_fkey" FOREIGN KEY ("fixBookingId") REFERENCES "Booking"(id) ON DELETE CASCADE;
			ALTER TABLE "ReworkClaim" ADD CONSTRAINT "ReworkClaim_originalBookingId_fkey" FOREIGN KEY ("originalBookingId") REFERENCES "Booking"(id) ON DELETE CASCADE;
			ALTER TABLE "ReworkClaim" ADD CONSTRAINT "ReworkClaim_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "ReworkClaim" ADD CONSTRAINT "ReworkClaim_decidedById_fkey" FOREIGN KEY ("decidedById") REFERENCES "Employee"(id);
		`,
		},
		{
			Version: "0528_cost_employee_base_salary",
			SQL: `
			ALTER TABLE "CostEmployee" ADD COLUMN IF NOT EXISTS "baseSalary" numeric DEFAULT 350000 NOT NULL;
		`,
		},
		{
			Version: "0529_tool_custody",
			SQL: `
			ALTER TABLE "ToolRequest" ADD COLUMN IF NOT EXISTS "takenAt" timestamp with time zone;
			ALTER TABLE "ToolRequest" ADD COLUMN IF NOT EXISTS "selfCheckout" boolean DEFAULT false NOT NULL;
			ALTER TABLE "ToolRequest" ADD COLUMN IF NOT EXISTS "returnRequestedAt" timestamp with time zone;
			ALTER TABLE "ToolRequest" ADD COLUMN IF NOT EXISTS "returnPhoto" text;
			ALTER TABLE "ToolRequest" ADD COLUMN IF NOT EXISTS "returnNote" text;
			ALTER TABLE "ToolRequest" ADD COLUMN IF NOT EXISTS "verifiedById" text;
			ALTER TABLE "ToolRequest" ADD COLUMN IF NOT EXISTS "verifiedAt" timestamp with time zone;
			ALTER TABLE "ToolRequest" ADD COLUMN IF NOT EXISTS "verifyNote" text;
			ALTER TABLE "ToolRequest" ADD CONSTRAINT "ToolRequest_verifiedById_fkey" FOREIGN KEY ("verifiedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
		`,
		},
		{
			Version: "0530_extra_task_estimates",
			SQL: `
			ALTER TABLE "ExtraTask" ADD COLUMN IF NOT EXISTS "estimatedMinutes" integer;
			ALTER TABLE "ExtraTask" ADD COLUMN IF NOT EXISTS "estimatedCost" numeric;
		`,
		},
		{
			Version: "0531_payment_vouchers",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PaymentVoucher" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"number" bigint NOT NULL,
	"targetKind" text NOT NULL,
	"projectId" text,
	"bookingId" text,
	"externalName" text,
	"purpose" text NOT NULL,
	"amount" numeric NOT NULL,
	"paidAt" timestamp with time zone DEFAULT now() NOT NULL,
	"recipientKind" text NOT NULL,
	"recipientEmployeeId" text,
	"note" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"cancelledAt" timestamp with time zone,
	"cancelledById" text,
	"cancelReason" text
);
			ALTER TABLE "PaymentVoucher" ADD CONSTRAINT "PaymentVoucher_pkey" PRIMARY KEY (id);
			ALTER TABLE "PaymentVoucher" ADD CONSTRAINT "PaymentVoucher_number_key" UNIQUE (number);
			CREATE INDEX IF NOT EXISTS "PaymentVoucher_paidAt_idx" ON public."PaymentVoucher" USING btree ("paidAt" DESC);
			ALTER TABLE "PaymentVoucher" ADD CONSTRAINT "payment_voucher_amount_ok" CHECK ((amount > (0)::numeric));
			ALTER TABLE "PaymentVoucher" ADD CONSTRAINT "payment_voucher_target_ok" CHECK (((("targetKind" = 'PROJECT'::text) AND ("projectId" IS NOT NULL)) OR (("targetKind" = 'BOOKING'::text) AND ("bookingId" IS NOT NULL)) OR (("targetKind" = 'EXTERNAL'::text) AND ("externalName" IS NOT NULL))));
			ALTER TABLE "PaymentVoucher" ADD CONSTRAINT "payment_voucher_recipient_ok" CHECK (((("recipientKind" = 'EMPLOYEE'::text) AND ("recipientEmployeeId" IS NOT NULL)) OR ("recipientKind" = 'CASHIER'::text)));
			ALTER TABLE "PaymentVoucher" ADD CONSTRAINT "PaymentVoucher_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "Project"(id) ON DELETE SET NULL;
			ALTER TABLE "PaymentVoucher" ADD CONSTRAINT "PaymentVoucher_bookingId_fkey" FOREIGN KEY ("bookingId") REFERENCES "Booking"(id) ON DELETE SET NULL;
			ALTER TABLE "PaymentVoucher" ADD CONSTRAINT "PaymentVoucher_recipientEmployeeId_fkey" FOREIGN KEY ("recipientEmployeeId") REFERENCES "Employee"(id);
			ALTER TABLE "PaymentVoucher" ADD CONSTRAINT "PaymentVoucher_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PaymentVoucher" ADD CONSTRAINT "PaymentVoucher_cancelledById_fkey" FOREIGN KEY ("cancelledById") REFERENCES "Employee"(id);
		`,
		},
		{
			Version: "0532_solar_inquiry_intake",
			SQL: `
			ALTER TABLE "SolarInquiry" ADD COLUMN IF NOT EXISTS "intake" jsonb DEFAULT '{}'::jsonb NOT NULL;
			ALTER TABLE "SolarInquiry" ADD COLUMN IF NOT EXISTS "siteVisitAt" timestamp with time zone;
		`,
		},
		{
			Version: "0533_solar_inquiry_answered",
			SQL: `
			ALTER TABLE "SolarInquiry" ADD COLUMN IF NOT EXISTS "answeredAt" timestamp with time zone;
		`,
		},
		{
			Version: "0534_remote_hours_config",
			SQL: `
			CREATE TABLE IF NOT EXISTS "RemoteHoursConfig" (
	"id" integer DEFAULT 1 NOT NULL,
	"periodStartDay" integer DEFAULT 26 NOT NULL,
	"closeDay" integer DEFAULT 25 NOT NULL,
	"closeHour" integer DEFAULT 23 NOT NULL,
	"updatedById" text,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "RemoteHoursConfig" ADD CONSTRAINT "RemoteHoursConfig_pkey" PRIMARY KEY (id);
			ALTER TABLE "RemoteHoursConfig" ADD CONSTRAINT "RemoteHoursConfig_one_row" CHECK ((id = 1));
			ALTER TABLE "RemoteHoursConfig" ADD CONSTRAINT "RemoteHoursConfig_start_check" CHECK ((("periodStartDay" >= 1) AND ("periodStartDay" <= 28)));
			ALTER TABLE "RemoteHoursConfig" ADD CONSTRAINT "RemoteHoursConfig_close_check" CHECK ((("closeDay" >= 1) AND ("closeDay" <= 28)));
			ALTER TABLE "RemoteHoursConfig" ADD CONSTRAINT "RemoteHoursConfig_hour_check" CHECK ((("closeHour" >= 0) AND ("closeHour" <= 23)));
			ALTER TABLE "RemoteHoursConfig" ADD CONSTRAINT "RemoteHoursConfig_updatedById_fkey" FOREIGN KEY ("updatedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
		`,
		},
		{
			Version: "0535_quotation_customer_signature",
			SQL: `
			ALTER TABLE "Quotation" ADD COLUMN IF NOT EXISTS "customerSignature" boolean DEFAULT false NOT NULL;
		`,
		},
		{
			Version: "0536_survey_photo_followup",
			SQL: `
			ALTER TABLE "SurveyPhoto" ADD COLUMN IF NOT EXISTS "kind" text DEFAULT 'SURVEY'::text NOT NULL;
			ALTER TABLE "SurveyPhoto" ADD COLUMN IF NOT EXISTS "stage" text;
		`,
		},
		{
			Version: "0537_solar_intake_config",
			SQL: `
			CREATE TABLE IF NOT EXISTS "SolarIntakeConfig" (
	"id" integer DEFAULT 1 NOT NULL,
	"appliances" jsonb DEFAULT '[]'::jsonb NOT NULL,
	"bands" jsonb DEFAULT '[]'::jsonb NOT NULL,
	"updatedById" text,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "SolarIntakeConfig" ADD CONSTRAINT "SolarIntakeConfig_pkey" PRIMARY KEY (id);
			ALTER TABLE "SolarIntakeConfig" ADD CONSTRAINT "SolarIntakeConfig_one_row" CHECK ((id = 1));
			ALTER TABLE "SolarIntakeConfig" ADD CONSTRAINT "SolarIntakeConfig_updatedById_fkey" FOREIGN KEY ("updatedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
		`,
		},
		{
			// (دازاي 11-27) شهر الشركة ٢٦ ← ٢٥: الفترة تنسمّى بشهر نهايتها (يوم ٢٦ وبعده = الشهر الجاي)
			Version: "0538_company_period_function",
			SQL: `
			CREATE OR REPLACE FUNCTION company_period(d date)
			RETURNS text LANGUAGE sql IMMUTABLE PARALLEL SAFE AS
			$$ SELECT CASE WHEN extract(day FROM d) >= 26 THEN to_char(d + interval '1 month', 'YYYY-MM') ELSE to_char(d, 'YYYY-MM') END $$;
		`,
		},
		{
			Version: "0539_score_weight_config",
			SQL: `
			CREATE TABLE IF NOT EXISTS "ScoreWeightConfig" (
	"id" integer DEFAULT 1 NOT NULL,
	"weights" jsonb DEFAULT '{}'::jsonb NOT NULL,
	"updatedById" text,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "ScoreWeightConfig" ADD CONSTRAINT "ScoreWeightConfig_pkey" PRIMARY KEY (id);
			ALTER TABLE "ScoreWeightConfig" ADD CONSTRAINT "ScoreWeightConfig_one_row" CHECK ((id = 1));
			ALTER TABLE "ScoreWeightConfig" ADD CONSTRAINT "ScoreWeightConfig_updatedById_fkey" FOREIGN KEY ("updatedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
		`,
		},
		{
			// (دازاي 11-28) أبو الجودة يسجّل الخطأ من الاتصال/الشكوى قبل لا ينعرف حجز التصحيح — ينربط بعدين
			Version: "0540_rework_fix_optional",
			SQL: `
			ALTER TABLE "ReworkClaim" ALTER COLUMN "fixBookingId" DROP NOT NULL;
		`,
		},
		{
			Version: "0541_employee_email",
			SQL: `
			ALTER TABLE "Employee" ADD COLUMN IF NOT EXISTS "email" text;
		`,
		},
		{
			Version: "0542_data_service_prices_permission",
			SQL: `
			INSERT INTO "Permission" (id, name, label) VALUES (gen_random_uuid()::text, 'service_prices', 'تفاصيل فاتورة الخدمات (البنود والأسعار)') ON CONFLICT (name) DO NOTHING;
		`,
		},
		{
			Version: "0543_service_invoice_min_tiers",
			SQL: `
			ALTER TABLE "ServiceInvoiceRule" ADD COLUMN IF NOT EXISTS "minTiers" jsonb DEFAULT '[]'::jsonb NOT NULL;
		`,
		},
		{
			Version: "0544_data_company_costs_permission",
			SQL: `
			INSERT INTO "Permission" (id, name, label) VALUES (gen_random_uuid()::text, 'company_costs', 'الرواتب والتكاليف والأهداف (ساعات الموظف وراتبه وهدفه اليومي)') ON CONFLICT (name) DO NOTHING;
		`,
		},
		{
			Version: "0545_money_targets_manual",
			SQL: `
			ALTER TABLE "CostConfig" ADD COLUMN IF NOT EXISTS "shiftTargets" jsonb DEFAULT '{}'::jsonb NOT NULL;
			ALTER TABLE "CostEmployee" ADD COLUMN IF NOT EXISTS "dailyTarget" numeric DEFAULT 0 NOT NULL;
		`,
		},
		{
			Version: "0546_data_oversight_view_permission",
			SQL: `
			INSERT INTO "Permission" (id, name, label) VALUES (gen_random_uuid()::text, 'oversight_view', 'رقابة وتدقيق — مشاهدة وتقارير (كل شاشات الرقابة والتدقيق، بلا تعديل)') ON CONFLICT (name) DO NOTHING;
		`,
		},
		{
			Version: "0547_action_plans",
			SQL: `
			CREATE TABLE IF NOT EXISTS "ActionPlan" (
	"id" text NOT NULL,
	"employeeId" text NOT NULL,
	"problem" text NOT NULL,
	"details" text DEFAULT ''::text NOT NULL,
	"source" text DEFAULT 'MANAGER'::text NOT NULL,
	"target" text NOT NULL,
	"steps" text DEFAULT ''::text NOT NULL,
	"startDate" date DEFAULT CURRENT_DATE NOT NULL,
	"dueDate" date NOT NULL,
	"status" text DEFAULT 'OPEN'::text NOT NULL,
	"outcome" text,
	"nextAction" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"closedById" text,
	"closedAt" timestamp with time zone
);
			CREATE TABLE IF NOT EXISTS "ActionPlanNote" (
	"id" text NOT NULL,
	"planId" text NOT NULL,
	"note" text NOT NULL,
	"byId" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "ActionPlan" ADD CONSTRAINT "ActionPlan_pkey" PRIMARY KEY (id);
			ALTER TABLE "ActionPlanNote" ADD CONSTRAINT "ActionPlanNote_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "ActionPlan_employee_idx" ON public."ActionPlan" USING btree ("employeeId", "createdAt");
			CREATE INDEX IF NOT EXISTS "ActionPlan_status_idx" ON public."ActionPlan" USING btree (status, "dueDate");
			CREATE INDEX IF NOT EXISTS "ActionPlanNote_plan_idx" ON public."ActionPlanNote" USING btree ("planId", "createdAt");
			ALTER TABLE "ActionPlan" ADD CONSTRAINT "ActionPlan_problem_check" CHECK ((problem = ANY (ARRAY['SLOW'::text, 'ACCURACY'::text, 'TIME_WASTE'::text, 'BEHAVIOR'::text, 'OTHER'::text])));
			ALTER TABLE "ActionPlan" ADD CONSTRAINT "ActionPlan_source_check" CHECK ((source = ANY (ARRAY['MATRIX'::text, 'MANAGER'::text, 'OWNER'::text])));
			ALTER TABLE "ActionPlan" ADD CONSTRAINT "ActionPlan_status_check" CHECK ((status = ANY (ARRAY['OPEN'::text, 'RESOLVED'::text, 'NOT_RESOLVED'::text])));
			ALTER TABLE "ActionPlan" ADD CONSTRAINT "ActionPlan_closedById_fkey" FOREIGN KEY ("closedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "ActionPlan" ADD CONSTRAINT "ActionPlan_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id) ON DELETE RESTRICT;
			ALTER TABLE "ActionPlan" ADD CONSTRAINT "ActionPlan_employeeId_fkey" FOREIGN KEY ("employeeId") REFERENCES "Employee"(id) ON DELETE CASCADE;
			ALTER TABLE "ActionPlanNote" ADD CONSTRAINT "ActionPlanNote_byId_fkey" FOREIGN KEY ("byId") REFERENCES "Employee"(id) ON DELETE RESTRICT;
			ALTER TABLE "ActionPlanNote" ADD CONSTRAINT "ActionPlanNote_planId_fkey" FOREIGN KEY ("planId") REFERENCES "ActionPlan"(id) ON DELETE CASCADE;
		`,
		},
		{
			Version: "0548_data_solar_prices_permission",
			SQL: `
			INSERT INTO "Permission" (id, name, label) VALUES (gen_random_uuid()::text, 'solar_prices', 'استفسارات الطاقة الشمسية: الأسعار واستهلاك الأجهزة') ON CONFLICT (name) DO NOTHING;
		`,
		},
		{
			// (دازاي 11-29) فترة الشركة رجعت الشهر الميلادي (١ ← آخر الشهر)
			Version: "0549_company_period_calendar",
			SQL: `
			CREATE OR REPLACE FUNCTION company_period(d date)
			RETURNS text LANGUAGE sql IMMUTABLE PARALLEL SAFE AS
			$$ SELECT to_char(d, 'YYYY-MM') $$;
		`,
		},
		{
			Version: "0550_company_network",
			SQL: `
			CREATE TABLE IF NOT EXISTS "CompanyNetwork" (
	"id" integer DEFAULT 1 NOT NULL,
	"ips" jsonb DEFAULT '[]'::jsonb NOT NULL,
	"updatedById" text,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "NetworkPresence" (
	"employeeId" text NOT NULL,
	"day" date NOT NULL,
	"firstSeen" timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
	"lastSeen" timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);
			ALTER TABLE "CompanyNetwork" ADD CONSTRAINT "CompanyNetwork_pkey" PRIMARY KEY (id);
			ALTER TABLE "NetworkPresence" ADD CONSTRAINT "NetworkPresence_pkey" PRIMARY KEY ("employeeId", day);
			ALTER TABLE "CompanyNetwork" ADD CONSTRAINT "company_network_single_row" CHECK ((id = 1));
			ALTER TABLE "NetworkPresence" ADD CONSTRAINT "NetworkPresence_employeeId_fkey" FOREIGN KEY ("employeeId") REFERENCES "Employee"(id) ON DELETE CASCADE;
		`,
		},
		{
			Version: "0551_quotation_profile",
			SQL: `
			ALTER TABLE "Quotation" ADD COLUMN IF NOT EXISTS "profile" jsonb;
		`,
		},
		{
			Version: "0552_quotation_tax",
			SQL: `
			ALTER TABLE "Quotation" ADD COLUMN IF NOT EXISTS "taxPercent" double precision DEFAULT 0 NOT NULL;
			ALTER TABLE "Quotation" ADD COLUMN IF NOT EXISTS "taxValue" double precision DEFAULT 0 NOT NULL;
		`,
		},
		{
			Version: "0553_rework_detector",
			SQL: `
			CREATE TABLE IF NOT EXISTS "ReworkScan" (
	"fixBookingId" text NOT NULL,
	"originalBookingId" text NOT NULL,
	"verdict" text NOT NULL,
	"reason" text,
	"claimId" text,
	"scannedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "ReworkScan" ADD CONSTRAINT "ReworkScan_pkey" PRIMARY KEY ("fixBookingId");
			ALTER TABLE "ReworkScan" ADD CONSTRAINT "rework_scan_verdict_ok" CHECK ((verdict = ANY (ARRAY['PREV_CREW'::text, 'NOT_CREW'::text, 'UNKNOWN'::text, 'SAME_CREW'::text])));
			ALTER TABLE "ReworkScan" ADD CONSTRAINT "ReworkScan_fixBookingId_fkey" FOREIGN KEY ("fixBookingId") REFERENCES "Booking"(id) ON DELETE CASCADE;
			ALTER TABLE "ReworkScan" ADD CONSTRAINT "ReworkScan_originalBookingId_fkey" FOREIGN KEY ("originalBookingId") REFERENCES "Booking"(id) ON DELETE CASCADE;
			ALTER TABLE "ReworkScan" ADD CONSTRAINT "ReworkScan_claimId_fkey" FOREIGN KEY ("claimId") REFERENCES "ReworkClaim"(id) ON DELETE SET NULL;
		`,
		},
		{
			Version: "0554_booking_partner",
			SQL: `
			ALTER TABLE "Booking" ADD COLUMN IF NOT EXISTS "partnerId" text;
			CREATE TABLE IF NOT EXISTS "BookingPartner" (
	"id" text NOT NULL,
	"name" text NOT NULL,
	"keyHash" text NOT NULL,
	"keyHint" text NOT NULL,
	"active" boolean DEFAULT true NOT NULL,
	"createdById" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"lastUsedAt" timestamp with time zone,
	"bookings" integer DEFAULT 0 NOT NULL
);
			ALTER TABLE "BookingPartner" ADD CONSTRAINT "BookingPartner_pkey" PRIMARY KEY (id);
			ALTER TABLE "BookingPartner" ADD CONSTRAINT "BookingPartner_keyHash_key" UNIQUE ("keyHash");
			ALTER TABLE "Booking" ADD CONSTRAINT "Booking_partnerId_fkey" FOREIGN KEY ("partnerId") REFERENCES "BookingPartner"(id) ON DELETE SET NULL;
		`,
		},
		{
			// (12-04 بلاغ #67) اللي يضيف المشروع **يقترح** الشخص الي يتوجّه إله —
			// اقتراح بس: ما يوجّه المشروع ولا يعطي صلاحية، والاختيار الأخير
			// للإدارة بـ«توجيه المشروع». صاحب الاقتراح = "createdByEmployeeId".
			Version: "0555_project_suggested_delegate",
			SQL: `
			ALTER TABLE "Project" ADD COLUMN IF NOT EXISTS "suggestedDelegateId" text REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "Project" ADD COLUMN IF NOT EXISTS "suggestedDelegateNote" text;
		`,
		},
		{
			// (12-06 بلاغ #73) «عمل داخلي للديكور»: الحجز المحوّل لشعبة يشتغلها جوه الشركة.
			// DECOR بس هسه — فاضي = مو محوّل (الشغل الداخلي العادي).
			Version: "0556_booking_in_house_division",
			SQL: `
			ALTER TABLE "Booking" ADD COLUMN IF NOT EXISTS "inHouseDivision" text;
		`,
		},
		{
			// (12-07) 🗣️ كمال يحچي: وضع الصوت لكل مدير — يتشغّل بطلبه ويضل لحد «بس كتابة».
			Version: "0557_secretary_voice_mode",
			SQL: `
			CREATE TABLE IF NOT EXISTS "SecretaryVoice" (
	"employeeId" text NOT NULL,
	"voiceMode" boolean DEFAULT false NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "SecretaryVoice" ADD CONSTRAINT "SecretaryVoice_pkey" PRIMARY KEY ("employeeId");
			ALTER TABLE "SecretaryVoice" ADD CONSTRAINT "SecretaryVoice_employeeId_fkey" FOREIGN KEY ("employeeId") REFERENCES "Employee"(id) ON DELETE CASCADE;
		`,
		},
		{
			Version: "0558_elec_design",
			SQL: `
			CREATE TABLE IF NOT EXISTS "ElecDesign" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"code" text NOT NULL,
	"title" text NOT NULL,
	"projectId" text,
	"planSetId" text,
	"designerId" text NOT NULL,
	"inputs" jsonb DEFAULT '{}'::jsonb NOT NULL,
	"overrides" jsonb DEFAULT '{}'::jsonb NOT NULL,
	"snapshot" jsonb,
	"status" text DEFAULT 'draft'::text NOT NULL,
	"submittedAt" timestamp with time zone,
	"reviewedById" text,
	"reviewedAt" timestamp with time zone,
	"reviewNote" text,
	"archivedAt" timestamp with time zone,
	"archivedById" text,
	"archiveReason" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "ElecSuggestion" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"designId" text NOT NULL,
	"section" text NOT NULL,
	"code" text NOT NULL,
	"level" text NOT NULL,
	"text" text NOT NULL,
	"why" text NOT NULL,
	"apply" jsonb,
	"decision" text DEFAULT 'pending'::text NOT NULL,
	"decidedById" text,
	"decidedAt" timestamp with time zone,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "ElecDesign" ADD CONSTRAINT "ElecDesign_pkey" PRIMARY KEY (id);
			ALTER TABLE "ElecDesign" ADD CONSTRAINT "ElecDesign_code_key" UNIQUE (code);
			ALTER TABLE "ElecSuggestion" ADD CONSTRAINT "ElecSuggestion_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "ElecDesign_designer_idx" ON public."ElecDesign" USING btree ("designerId") WHERE ("archivedAt" IS NULL);
			CREATE INDEX IF NOT EXISTS "ElecDesign_status_idx" ON public."ElecDesign" USING btree (status) WHERE ("archivedAt" IS NULL);
			CREATE INDEX IF NOT EXISTS "ElecSuggestion_design_idx" ON public."ElecSuggestion" USING btree ("designId");
			ALTER TABLE "ElecDesign" ADD CONSTRAINT "ElecDesign_status_check" CHECK ((status = ANY (ARRAY['draft'::text, 'review'::text, 'approved'::text, 'returned'::text])));
			ALTER TABLE "ElecDesign" ADD CONSTRAINT "ElecDesign_title_check" CHECK (((char_length(title) >= 2) AND (char_length(title) <= 200)));
			ALTER TABLE "ElecDesign" ADD CONSTRAINT "ElecDesign_inputs_check" CHECK ((jsonb_typeof(inputs) = 'object'::text));
			ALTER TABLE "ElecDesign" ADD CONSTRAINT "ElecDesign_overrides_check" CHECK ((jsonb_typeof(overrides) = 'object'::text));
			ALTER TABLE "ElecDesign" ADD CONSTRAINT "ElecDesign_reviewer_check" CHECK ((("reviewedById" IS NULL) OR ("reviewedById" <> "designerId")));
			ALTER TABLE "ElecDesign" ADD CONSTRAINT "ElecDesign_archive_check" CHECK ((("archivedAt" IS NULL) OR (("archivedById" IS NOT NULL) AND (char_length("archiveReason") >= 3))));
			ALTER TABLE "ElecSuggestion" ADD CONSTRAINT "ElecSuggestion_level_check" CHECK ((level = ANY (ARRAY['info'::text, 'warn'::text, 'danger'::text])));
			ALTER TABLE "ElecSuggestion" ADD CONSTRAINT "ElecSuggestion_decision_check" CHECK ((decision = ANY (ARRAY['pending'::text, 'accepted'::text, 'ignored'::text, 'stale'::text])));
			ALTER TABLE "ElecDesign" ADD CONSTRAINT "ElecDesign_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "Project"(id) ON DELETE SET NULL;
			ALTER TABLE "ElecDesign" ADD CONSTRAINT "ElecDesign_planSetId_fkey" FOREIGN KEY ("planSetId") REFERENCES "PlanSet"(id) ON DELETE SET NULL;
			ALTER TABLE "ElecDesign" ADD CONSTRAINT "ElecDesign_designerId_fkey" FOREIGN KEY ("designerId") REFERENCES "Employee"(id);
			ALTER TABLE "ElecDesign" ADD CONSTRAINT "ElecDesign_reviewedById_fkey" FOREIGN KEY ("reviewedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "ElecDesign" ADD CONSTRAINT "ElecDesign_archivedById_fkey" FOREIGN KEY ("archivedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "ElecSuggestion" ADD CONSTRAINT "ElecSuggestion_designId_fkey" FOREIGN KEY ("designId") REFERENCES "ElecDesign"(id);
			ALTER TABLE "ElecSuggestion" ADD CONSTRAINT "ElecSuggestion_decidedById_fkey" FOREIGN KEY ("decidedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
		`,
		},
		{
			Version: "0559_command_pm",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmBilling" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"title" text NOT NULL,
	"kind" text DEFAULT 'progress'::text NOT NULL,
	"amount" numeric(14,0) NOT NULL,
	"dueDate" date,
	"status" text DEFAULT 'planned'::text NOT NULL,
	"invoicedAt" timestamp with time zone,
	"paidAt" timestamp with time zone,
	"paidAmount" numeric(14,0) DEFAULT 0 NOT NULL,
	"note" text,
	"createdById" text NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "PmBoqItem" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"code" text NOT NULL,
	"section" text DEFAULT ''::text NOT NULL,
	"description" text NOT NULL,
	"unit" text NOT NULL,
	"qty" numeric(14,3) NOT NULL,
	"unitCost" numeric(14,0) DEFAULT 0 NOT NULL,
	"unitPrice" numeric(14,0) DEFAULT 0 NOT NULL,
	"doneQty" numeric(14,3) DEFAULT 0 NOT NULL,
	"taskId" text,
	"archivedAt" timestamp with time zone,
	"archivedById" text,
	"archiveReason" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "PmChange" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"code" text NOT NULL,
	"title" text NOT NULL,
	"reason" text NOT NULL,
	"amount" numeric(14,0) DEFAULT 0 NOT NULL,
	"days" integer DEFAULT 0 NOT NULL,
	"status" text DEFAULT 'pending'::text NOT NULL,
	"requestedById" text NOT NULL,
	"decidedById" text,
	"decidedAt" timestamp with time zone,
	"decisionNote" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "PmCost" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"spentOn" date NOT NULL,
	"category" text NOT NULL,
	"description" text NOT NULL,
	"amount" numeric(14,0) NOT NULL,
	"vendor" text,
	"boqItemId" text,
	"createdById" text NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "PmDailyLog" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"logDate" date NOT NULL,
	"workers" integer DEFAULT 0 NOT NULL,
	"weather" text,
	"summary" text NOT NULL,
	"problems" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "PmEvent" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"actorId" text NOT NULL,
	"action" text NOT NULL,
	"detail" text DEFAULT ''::text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "PmProject" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"code" text NOT NULL,
	"name" text NOT NULL,
	"kind" text DEFAULT 'solar'::text NOT NULL,
	"status" text DEFAULT 'lead'::text NOT NULL,
	"clientName" text NOT NULL,
	"clientPhone" text,
	"customerId" text,
	"companyProjectId" text,
	"siteAddress" text,
	"managerId" text,
	"contractValue" numeric(14,0) DEFAULT 0 NOT NULL,
	"advancePct" numeric(5,2) DEFAULT 0 NOT NULL,
	"retentionPct" numeric(5,2) DEFAULT 0 NOT NULL,
	"startDate" date,
	"endDate" date,
	"notes" text,
	"createdById" text NOT NULL,
	"archivedAt" timestamp with time zone,
	"archivedById" text,
	"archiveReason" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "PmRisk" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"kind" text DEFAULT 'risk'::text NOT NULL,
	"title" text NOT NULL,
	"detail" text,
	"probability" integer DEFAULT 3 NOT NULL,
	"impact" integer DEFAULT 3 NOT NULL,
	"ownerId" text,
	"mitigation" text,
	"dueDate" date,
	"status" text DEFAULT 'open'::text NOT NULL,
	"closedAt" timestamp with time zone,
	"closedById" text,
	"closeNote" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "PmTask" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"code" text NOT NULL,
	"name" text NOT NULL,
	"weight" numeric(8,2) DEFAULT 1 NOT NULL,
	"plannedStart" date NOT NULL,
	"plannedEnd" date NOT NULL,
	"actualStart" date,
	"actualEnd" date,
	"progress" integer DEFAULT 0 NOT NULL,
	"ownerId" text,
	"predecessorId" text,
	"sortOrder" integer DEFAULT 0 NOT NULL,
	"archivedAt" timestamp with time zone,
	"archivedById" text,
	"archiveReason" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "PmBilling" ADD CONSTRAINT "PmBilling_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmBoqItem" ADD CONSTRAINT "PmBoqItem_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "PmBoqItem_code_uq" ON public."PmBoqItem" USING btree ("projectId", code) WHERE ("archivedAt" IS NULL);
			ALTER TABLE "PmChange" ADD CONSTRAINT "PmChange_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmChange" ADD CONSTRAINT "PmChange_project_code_key" UNIQUE ("projectId", code);
			ALTER TABLE "PmCost" ADD CONSTRAINT "PmCost_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmDailyLog" ADD CONSTRAINT "PmDailyLog_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmDailyLog" ADD CONSTRAINT "PmDailyLog_project_day_key" UNIQUE ("projectId", "logDate");
			ALTER TABLE "PmEvent" ADD CONSTRAINT "PmEvent_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmProject" ADD CONSTRAINT "PmProject_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmProject" ADD CONSTRAINT "PmProject_code_key" UNIQUE (code);
			ALTER TABLE "PmRisk" ADD CONSTRAINT "PmRisk_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmTask" ADD CONSTRAINT "PmTask_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "PmBilling_project_idx" ON public."PmBilling" USING btree ("projectId") WHERE ("voidedAt" IS NULL);
			CREATE INDEX IF NOT EXISTS "PmCost_project_idx" ON public."PmCost" USING btree ("projectId") WHERE ("voidedAt" IS NULL);
			CREATE INDEX IF NOT EXISTS "PmEvent_project_idx" ON public."PmEvent" USING btree ("projectId", "createdAt" DESC);
			CREATE INDEX IF NOT EXISTS "PmProject_status_idx" ON public."PmProject" USING btree (status) WHERE ("archivedAt" IS NULL);
			CREATE INDEX IF NOT EXISTS "PmRisk_project_idx" ON public."PmRisk" USING btree ("projectId") WHERE (status = 'open'::text);
			CREATE INDEX IF NOT EXISTS "PmTask_project_idx" ON public."PmTask" USING btree ("projectId") WHERE ("archivedAt" IS NULL);
			ALTER TABLE "PmBilling" ADD CONSTRAINT "PmBilling_title_check" CHECK (((char_length(title) >= 2) AND (char_length(title) <= 200)));
			ALTER TABLE "PmBilling" ADD CONSTRAINT "PmBilling_kind_check" CHECK ((kind = ANY (ARRAY['advance'::text, 'progress'::text, 'final'::text, 'retention'::text, 'variation'::text])));
			ALTER TABLE "PmBilling" ADD CONSTRAINT "PmBilling_status_check" CHECK ((status = ANY (ARRAY['planned'::text, 'invoiced'::text, 'paid'::text])));
			ALTER TABLE "PmBilling" ADD CONSTRAINT "PmBilling_amount_check" CHECK (((amount > (0)::numeric) AND ("paidAmount" >= (0)::numeric) AND ("paidAmount" <= amount)));
			ALTER TABLE "PmBilling" ADD CONSTRAINT "PmBilling_paid_check" CHECK (((status <> 'paid'::text) OR (("paidAt" IS NOT NULL) AND ("paidAmount" > (0)::numeric))));
			ALTER TABLE "PmBilling" ADD CONSTRAINT "PmBilling_invoiced_check" CHECK (((status = 'planned'::text) OR ("invoicedAt" IS NOT NULL)));
			ALTER TABLE "PmBilling" ADD CONSTRAINT "PmBilling_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (char_length("voidReason") >= 3))));
			ALTER TABLE "PmBoqItem" ADD CONSTRAINT "PmBoqItem_archive_check" CHECK ((("archivedAt" IS NULL) OR (("archivedById" IS NOT NULL) AND (char_length("archiveReason") >= 3))));
			ALTER TABLE "PmBoqItem" ADD CONSTRAINT "PmBoqItem_description_check" CHECK (((char_length(description) >= 2) AND (char_length(description) <= 500)));
			ALTER TABLE "PmBoqItem" ADD CONSTRAINT "PmBoqItem_unit_check" CHECK (((char_length(unit) >= 1) AND (char_length(unit) <= 20)));
			ALTER TABLE "PmBoqItem" ADD CONSTRAINT "PmBoqItem_code_check" CHECK (((char_length(code) >= 1) AND (char_length(code) <= 30)));
			ALTER TABLE "PmBoqItem" ADD CONSTRAINT "PmBoqItem_qty_check" CHECK (((qty > (0)::numeric) AND ("doneQty" >= (0)::numeric) AND ("unitCost" >= (0)::numeric) AND ("unitPrice" >= (0)::numeric)));
			ALTER TABLE "PmChange" ADD CONSTRAINT "PmChange_title_check" CHECK (((char_length(title) >= 2) AND (char_length(title) <= 200)));
			ALTER TABLE "PmChange" ADD CONSTRAINT "PmChange_reason_check" CHECK (((char_length(reason) >= 3) AND (char_length(reason) <= 2000)));
			ALTER TABLE "PmChange" ADD CONSTRAINT "PmChange_status_check" CHECK ((status = ANY (ARRAY['pending'::text, 'approved'::text, 'rejected'::text])));
			ALTER TABLE "PmChange" ADD CONSTRAINT "PmChange_decided_check" CHECK (((status = 'pending'::text) = ("decidedAt" IS NULL)) AND ((status = 'pending'::text) OR ("decidedById" IS NOT NULL)));
			ALTER TABLE "PmChange" ADD CONSTRAINT "PmChange_days_check" CHECK (((days >= '-365'::integer) AND (days <= 3650)));
			ALTER TABLE "PmCost" ADD CONSTRAINT "PmCost_description_check" CHECK (((char_length(description) >= 2) AND (char_length(description) <= 300)));
			ALTER TABLE "PmCost" ADD CONSTRAINT "PmCost_category_check" CHECK ((category = ANY (ARRAY['material'::text, 'labor'::text, 'equipment'::text, 'subcontract'::text, 'transport'::text, 'overhead'::text, 'other'::text])));
			ALTER TABLE "PmCost" ADD CONSTRAINT "PmCost_amount_check" CHECK ((amount > (0)::numeric));
			ALTER TABLE "PmCost" ADD CONSTRAINT "PmCost_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (char_length("voidReason") >= 3))));
			ALTER TABLE "PmDailyLog" ADD CONSTRAINT "PmDailyLog_summary_check" CHECK (((char_length(summary) >= 3) AND (char_length(summary) <= 4000)));
			ALTER TABLE "PmDailyLog" ADD CONSTRAINT "PmDailyLog_workers_check" CHECK (((workers >= 0) AND (workers <= 5000)));
			ALTER TABLE "PmEvent" ADD CONSTRAINT "PmEvent_action_check" CHECK (((char_length(action) >= 2) AND (char_length(action) <= 80)));
			ALTER TABLE "PmProject" ADD CONSTRAINT "PmProject_archive_check" CHECK ((("archivedAt" IS NULL) OR (("archivedById" IS NOT NULL) AND (char_length("archiveReason") >= 3))));
			ALTER TABLE "PmProject" ADD CONSTRAINT "PmProject_name_check" CHECK (((char_length(name) >= 3) AND (char_length(name) <= 200)));
			ALTER TABLE "PmProject" ADD CONSTRAINT "PmProject_clientName_check" CHECK (((char_length("clientName") >= 2) AND (char_length("clientName") <= 200)));
			ALTER TABLE "PmProject" ADD CONSTRAINT "PmProject_kind_check" CHECK ((kind = ANY (ARRAY['solar'::text, 'electrical'::text, 'construction'::text, 'finishing'::text, 'maintenance'::text, 'real_estate'::text, 'other'::text])));
			ALTER TABLE "PmProject" ADD CONSTRAINT "PmProject_status_check" CHECK ((status = ANY (ARRAY['lead'::text, 'tender'::text, 'contracted'::text, 'active'::text, 'on_hold'::text, 'closing'::text, 'closed'::text, 'cancelled'::text])));
			ALTER TABLE "PmProject" ADD CONSTRAINT "PmProject_money_check" CHECK ((("contractValue" >= (0)::numeric) AND ("advancePct" >= (0)::numeric) AND ("advancePct" <= (100)::numeric) AND ("retentionPct" >= (0)::numeric) AND ("retentionPct" <= (30)::numeric)));
			ALTER TABLE "PmProject" ADD CONSTRAINT "PmProject_dates_check" CHECK ((("startDate" IS NULL) OR ("endDate" IS NULL) OR ("endDate" >= "startDate")));
			ALTER TABLE "PmRisk" ADD CONSTRAINT "PmRisk_title_check" CHECK (((char_length(title) >= 3) AND (char_length(title) <= 200)));
			ALTER TABLE "PmRisk" ADD CONSTRAINT "PmRisk_kind_check" CHECK ((kind = ANY (ARRAY['risk'::text, 'issue'::text])));
			ALTER TABLE "PmRisk" ADD CONSTRAINT "PmRisk_status_check" CHECK ((status = ANY (ARRAY['open'::text, 'closed'::text])));
			ALTER TABLE "PmRisk" ADD CONSTRAINT "PmRisk_score_check" CHECK (((probability >= 1) AND (probability <= 5) AND (impact >= 1) AND (impact <= 5)));
			ALTER TABLE "PmRisk" ADD CONSTRAINT "PmRisk_closed_check" CHECK (((status = 'open'::text) OR (("closedAt" IS NOT NULL) AND ("closedById" IS NOT NULL) AND (char_length("closeNote") >= 3))));
			ALTER TABLE "PmTask" ADD CONSTRAINT "PmTask_archive_check" CHECK ((("archivedAt" IS NULL) OR (("archivedById" IS NOT NULL) AND (char_length("archiveReason") >= 3))));
			ALTER TABLE "PmTask" ADD CONSTRAINT "PmTask_name_check" CHECK (((char_length(name) >= 2) AND (char_length(name) <= 200)));
			ALTER TABLE "PmTask" ADD CONSTRAINT "PmTask_code_check" CHECK (((char_length(code) >= 1) AND (char_length(code) <= 20)));
			ALTER TABLE "PmTask" ADD CONSTRAINT "PmTask_weight_check" CHECK ((weight > (0)::numeric));
			ALTER TABLE "PmTask" ADD CONSTRAINT "PmTask_progress_check" CHECK (((progress >= 0) AND (progress <= 100)));
			ALTER TABLE "PmTask" ADD CONSTRAINT "PmTask_planned_check" CHECK (("plannedEnd" >= "plannedStart"));
			ALTER TABLE "PmTask" ADD CONSTRAINT "PmTask_actual_check" CHECK ((("actualStart" IS NULL) OR ("actualEnd" IS NULL) OR ("actualEnd" >= "actualStart")));
			ALTER TABLE "PmTask" ADD CONSTRAINT "PmTask_done_check" CHECK (((progress < 100) OR ("actualEnd" IS NOT NULL)));
			ALTER TABLE "PmTask" ADD CONSTRAINT "PmTask_pred_check" CHECK ((("predecessorId" IS NULL) OR ("predecessorId" <> id)));
			ALTER TABLE "PmBilling" ADD CONSTRAINT "PmBilling_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmBilling" ADD CONSTRAINT "PmBilling_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmBilling" ADD CONSTRAINT "PmBilling_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "PmBoqItem" ADD CONSTRAINT "PmBoqItem_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmBoqItem" ADD CONSTRAINT "PmBoqItem_taskId_fkey" FOREIGN KEY ("taskId") REFERENCES "PmTask"(id) ON DELETE SET NULL;
			ALTER TABLE "PmBoqItem" ADD CONSTRAINT "PmBoqItem_archivedById_fkey" FOREIGN KEY ("archivedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "PmChange" ADD CONSTRAINT "PmChange_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmChange" ADD CONSTRAINT "PmChange_requestedById_fkey" FOREIGN KEY ("requestedById") REFERENCES "Employee"(id);
			ALTER TABLE "PmChange" ADD CONSTRAINT "PmChange_decidedById_fkey" FOREIGN KEY ("decidedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "PmCost" ADD CONSTRAINT "PmCost_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmCost" ADD CONSTRAINT "PmCost_boqItemId_fkey" FOREIGN KEY ("boqItemId") REFERENCES "PmBoqItem"(id) ON DELETE SET NULL;
			ALTER TABLE "PmCost" ADD CONSTRAINT "PmCost_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmCost" ADD CONSTRAINT "PmCost_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "PmDailyLog" ADD CONSTRAINT "PmDailyLog_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmDailyLog" ADD CONSTRAINT "PmDailyLog_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmEvent" ADD CONSTRAINT "PmEvent_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmEvent" ADD CONSTRAINT "PmEvent_actorId_fkey" FOREIGN KEY ("actorId") REFERENCES "Employee"(id);
			ALTER TABLE "PmProject" ADD CONSTRAINT "PmProject_customerId_fkey" FOREIGN KEY ("customerId") REFERENCES "Customer"(id) ON DELETE SET NULL;
			ALTER TABLE "PmProject" ADD CONSTRAINT "PmProject_companyProjectId_fkey" FOREIGN KEY ("companyProjectId") REFERENCES "Project"(id) ON DELETE SET NULL;
			ALTER TABLE "PmProject" ADD CONSTRAINT "PmProject_managerId_fkey" FOREIGN KEY ("managerId") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "PmProject" ADD CONSTRAINT "PmProject_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmProject" ADD CONSTRAINT "PmProject_archivedById_fkey" FOREIGN KEY ("archivedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "PmRisk" ADD CONSTRAINT "PmRisk_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmRisk" ADD CONSTRAINT "PmRisk_ownerId_fkey" FOREIGN KEY ("ownerId") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "PmRisk" ADD CONSTRAINT "PmRisk_closedById_fkey" FOREIGN KEY ("closedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "PmRisk" ADD CONSTRAINT "PmRisk_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmTask" ADD CONSTRAINT "PmTask_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmTask" ADD CONSTRAINT "PmTask_ownerId_fkey" FOREIGN KEY ("ownerId") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "PmTask" ADD CONSTRAINT "PmTask_predecessorId_fkey" FOREIGN KEY ("predecessorId") REFERENCES "PmTask"(id) ON DELETE SET NULL;
			ALTER TABLE "PmTask" ADD CONSTRAINT "PmTask_archivedById_fkey" FOREIGN KEY ("archivedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
		`,
		},
		{
			Version: "0560_command_contracting",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmBond" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"subcontractId" text,
	"direction" text DEFAULT 'given'::text NOT NULL,
	"kind" text DEFAULT 'performance'::text NOT NULL,
	"issuer" text NOT NULL,
	"number" text,
	"amount" numeric(14,0) NOT NULL,
	"issuedOn" date,
	"expiresOn" date NOT NULL,
	"status" text DEFAULT 'active'::text NOT NULL,
	"releasedAt" timestamp with time zone,
	"releasedById" text,
	"releaseNote" text,
	"note" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "PmCertificate" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"subcontractId" text,
	"seq" integer NOT NULL,
	"periodEnd" date NOT NULL,
	"grossToDate" numeric(14,0) NOT NULL,
	"prevGross" numeric(14,0) NOT NULL,
	"thisGross" numeric(14,0) NOT NULL,
	"retention" numeric(14,0) DEFAULT 0 NOT NULL,
	"advanceRecovery" numeric(14,0) DEFAULT 0 NOT NULL,
	"deductions" numeric(14,0) DEFAULT 0 NOT NULL,
	"net" numeric(14,0) NOT NULL,
	"status" text DEFAULT 'draft'::text NOT NULL,
	"note" text,
	"approvedAt" timestamp with time zone,
	"approvedById" text,
	"billingId" text,
	"paidAmount" numeric(14,0) DEFAULT 0 NOT NULL,
	"paidAt" timestamp with time zone,
	"createdById" text NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "PmParty" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"name" text NOT NULL,
	"trade" text DEFAULT 'general'::text NOT NULL,
	"phone" text,
	"note" text,
	"createdById" text NOT NULL,
	"archivedAt" timestamp with time zone,
	"archivedById" text,
	"archiveReason" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "PmSubcontract" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"partyId" text NOT NULL,
	"code" text NOT NULL,
	"title" text NOT NULL,
	"scope" text,
	"value" numeric(14,0) NOT NULL,
	"retentionPct" numeric(5,2) DEFAULT 0 NOT NULL,
	"advanceAmount" numeric(14,0) DEFAULT 0 NOT NULL,
	"startDate" date,
	"endDate" date,
	"status" text DEFAULT 'active'::text NOT NULL,
	"retentionReleasedAt" timestamp with time zone,
	"retentionReleasedById" text,
	"retentionReleased" numeric(14,0) DEFAULT 0 NOT NULL,
	"createdById" text NOT NULL,
	"archivedAt" timestamp with time zone,
	"archivedById" text,
	"archiveReason" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "PmBond" ADD CONSTRAINT "PmBond_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmCertificate" ADD CONSTRAINT "PmCertificate_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "PmCertificate_seq_uq" ON public."PmCertificate" USING btree ("projectId", COALESCE("subcontractId", ''::text), seq);
			ALTER TABLE "PmParty" ADD CONSTRAINT "PmParty_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "PmParty_name_uq" ON public."PmParty" USING btree (lower(name)) WHERE ("archivedAt" IS NULL);
			ALTER TABLE "PmSubcontract" ADD CONSTRAINT "PmSubcontract_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmSubcontract" ADD CONSTRAINT "PmSubcontract_project_code_key" UNIQUE ("projectId", code);
			CREATE INDEX IF NOT EXISTS "PmBond_project_idx" ON public."PmBond" USING btree ("projectId") WHERE (status = 'active'::text);
			CREATE INDEX IF NOT EXISTS "PmCertificate_project_idx" ON public."PmCertificate" USING btree ("projectId") WHERE ("voidedAt" IS NULL);
			CREATE INDEX IF NOT EXISTS "PmSubcontract_project_idx" ON public."PmSubcontract" USING btree ("projectId") WHERE ("archivedAt" IS NULL);
			ALTER TABLE "PmBond" ADD CONSTRAINT "PmBond_issuer_check" CHECK (((char_length(issuer) >= 2) AND (char_length(issuer) <= 200)));
			ALTER TABLE "PmBond" ADD CONSTRAINT "PmBond_direction_check" CHECK ((direction = ANY (ARRAY['given'::text, 'received'::text])));
			ALTER TABLE "PmBond" ADD CONSTRAINT "PmBond_kind_check" CHECK ((kind = ANY (ARRAY['bid'::text, 'performance'::text, 'advance'::text, 'retention'::text, 'other'::text])));
			ALTER TABLE "PmBond" ADD CONSTRAINT "PmBond_status_check" CHECK ((status = ANY (ARRAY['active'::text, 'released'::text])));
			ALTER TABLE "PmBond" ADD CONSTRAINT "PmBond_amount_check" CHECK ((amount > (0)::numeric));
			ALTER TABLE "PmBond" ADD CONSTRAINT "PmBond_dates_check" CHECK ((("issuedOn" IS NULL) OR ("expiresOn" >= "issuedOn")));
			ALTER TABLE "PmBond" ADD CONSTRAINT "PmBond_released_check" CHECK (((status = 'active'::text) OR (("releasedAt" IS NOT NULL) AND ("releasedById" IS NOT NULL) AND (char_length("releaseNote") >= 3))));
			ALTER TABLE "PmCertificate" ADD CONSTRAINT "PmCertificate_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (char_length("voidReason") >= 3))));
			ALTER TABLE "PmCertificate" ADD CONSTRAINT "PmCertificate_status_check" CHECK ((status = ANY (ARRAY['draft'::text, 'approved'::text, 'paid'::text])));
			ALTER TABLE "PmCertificate" ADD CONSTRAINT "PmCertificate_math_check" CHECK ((("thisGross" = ("grossToDate" - "prevGross")) AND ("thisGross" >= (0)::numeric) AND (retention >= (0)::numeric) AND ("advanceRecovery" >= (0)::numeric) AND (deductions >= (0)::numeric) AND (net = ((("thisGross" - retention) - "advanceRecovery") - deductions)) AND (net >= (0)::numeric)));
			ALTER TABLE "PmCertificate" ADD CONSTRAINT "PmCertificate_paid_check" CHECK ((("paidAmount" >= (0)::numeric) AND ("paidAmount" <= net) AND ((status <> 'paid'::text) OR ("paidAt" IS NOT NULL))));
			ALTER TABLE "PmCertificate" ADD CONSTRAINT "PmCertificate_approved_check" CHECK (((status = 'draft'::text) OR (("approvedAt" IS NOT NULL) AND ("approvedById" IS NOT NULL))));
			ALTER TABLE "PmCertificate" ADD CONSTRAINT "PmCertificate_client_bill_check" CHECK ((("subcontractId" IS NULL) OR ("billingId" IS NULL)));
			ALTER TABLE "PmParty" ADD CONSTRAINT "PmParty_archive_check" CHECK ((("archivedAt" IS NULL) OR (("archivedById" IS NOT NULL) AND (char_length("archiveReason") >= 3))));
			ALTER TABLE "PmParty" ADD CONSTRAINT "PmParty_name_check" CHECK (((char_length(name) >= 2) AND (char_length(name) <= 200)));
			ALTER TABLE "PmParty" ADD CONSTRAINT "PmParty_trade_check" CHECK ((trade = ANY (ARRAY['general'::text, 'civil'::text, 'electrical'::text, 'solar'::text, 'mechanical'::text, 'plumbing'::text, 'finishing'::text, 'steel'::text, 'supplier'::text, 'other'::text])));
			ALTER TABLE "PmSubcontract" ADD CONSTRAINT "PmSubcontract_archive_check" CHECK ((("archivedAt" IS NULL) OR (("archivedById" IS NOT NULL) AND (char_length("archiveReason") >= 3))));
			ALTER TABLE "PmSubcontract" ADD CONSTRAINT "PmSubcontract_title_check" CHECK (((char_length(title) >= 2) AND (char_length(title) <= 200)));
			ALTER TABLE "PmSubcontract" ADD CONSTRAINT "PmSubcontract_status_check" CHECK ((status = ANY (ARRAY['active'::text, 'completed'::text, 'terminated'::text])));
			ALTER TABLE "PmSubcontract" ADD CONSTRAINT "PmSubcontract_money_check" CHECK (((value > (0)::numeric) AND ("advanceAmount" >= (0)::numeric) AND ("advanceAmount" <= value) AND ("retentionPct" >= (0)::numeric) AND ("retentionPct" <= (30)::numeric) AND ("retentionReleased" >= (0)::numeric)));
			ALTER TABLE "PmSubcontract" ADD CONSTRAINT "PmSubcontract_dates_check" CHECK ((("startDate" IS NULL) OR ("endDate" IS NULL) OR ("endDate" >= "startDate")));
			ALTER TABLE "PmSubcontract" ADD CONSTRAINT "PmSubcontract_release_check" CHECK ((("retentionReleasedAt" IS NULL) OR ("retentionReleasedById" IS NOT NULL)));
			ALTER TABLE "PmBond" ADD CONSTRAINT "PmBond_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmBond" ADD CONSTRAINT "PmBond_subcontractId_fkey" FOREIGN KEY ("subcontractId") REFERENCES "PmSubcontract"(id);
			ALTER TABLE "PmBond" ADD CONSTRAINT "PmBond_releasedById_fkey" FOREIGN KEY ("releasedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "PmBond" ADD CONSTRAINT "PmBond_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmCertificate" ADD CONSTRAINT "PmCertificate_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmCertificate" ADD CONSTRAINT "PmCertificate_subcontractId_fkey" FOREIGN KEY ("subcontractId") REFERENCES "PmSubcontract"(id);
			ALTER TABLE "PmCertificate" ADD CONSTRAINT "PmCertificate_billingId_fkey" FOREIGN KEY ("billingId") REFERENCES "PmBilling"(id);
			ALTER TABLE "PmCertificate" ADD CONSTRAINT "PmCertificate_approvedById_fkey" FOREIGN KEY ("approvedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "PmCertificate" ADD CONSTRAINT "PmCertificate_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmCertificate" ADD CONSTRAINT "PmCertificate_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "PmParty" ADD CONSTRAINT "PmParty_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmParty" ADD CONSTRAINT "PmParty_archivedById_fkey" FOREIGN KEY ("archivedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "PmSubcontract" ADD CONSTRAINT "PmSubcontract_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmSubcontract" ADD CONSTRAINT "PmSubcontract_partyId_fkey" FOREIGN KEY ("partyId") REFERENCES "PmParty"(id);
			ALTER TABLE "PmSubcontract" ADD CONSTRAINT "PmSubcontract_retentionReleasedById_fkey" FOREIGN KEY ("retentionReleasedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "PmSubcontract" ADD CONSTRAINT "PmSubcontract_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmSubcontract" ADD CONSTRAINT "PmSubcontract_archivedById_fkey" FOREIGN KEY ("archivedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
		`,
		},
		{
			Version: "0561_command_realestate",
			SQL: `
			CREATE TABLE IF NOT EXISTS "ReCharge" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"leaseId" text NOT NULL,
	"kind" text DEFAULT 'rent'::text NOT NULL,
	"periodFrom" date,
	"periodTo" date,
	"dueDate" date NOT NULL,
	"amount" numeric(14,0) NOT NULL,
	"note" text,
	"createdById" text NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "ReEvent" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"propertyId" text NOT NULL,
	"actorId" text NOT NULL,
	"action" text NOT NULL,
	"detail" text DEFAULT ''::text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "ReExpense" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"propertyId" text NOT NULL,
	"unitId" text,
	"spentOn" date NOT NULL,
	"category" text NOT NULL,
	"description" text NOT NULL,
	"amount" numeric(14,0) NOT NULL,
	"chargeTo" text DEFAULT 'owner'::text NOT NULL,
	"vendor" text,
	"createdById" text NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "ReLease" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"unitId" text NOT NULL,
	"code" text NOT NULL,
	"tenantName" text NOT NULL,
	"tenantPhone" text,
	"startDate" date NOT NULL,
	"endDate" date NOT NULL,
	"monthlyRent" numeric(14,0) NOT NULL,
	"cycleMonths" integer DEFAULT 1 NOT NULL,
	"deposit" numeric(14,0) DEFAULT 0 NOT NULL,
	"depositRefunded" numeric(14,0) DEFAULT 0 NOT NULL,
	"status" text DEFAULT 'active'::text NOT NULL,
	"endedOn" date,
	"endedById" text,
	"endNote" text,
	"notes" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "RePayment" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"chargeId" text NOT NULL,
	"amount" numeric(14,0) NOT NULL,
	"paidOn" date NOT NULL,
	"method" text DEFAULT 'cash'::text NOT NULL,
	"note" text,
	"createdById" text NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "RePayout" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"propertyId" text NOT NULL,
	"amount" numeric(14,0) NOT NULL,
	"paidOn" date NOT NULL,
	"method" text DEFAULT 'cash'::text NOT NULL,
	"note" text,
	"createdById" text NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "ReProperty" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"code" text NOT NULL,
	"name" text NOT NULL,
	"kind" text DEFAULT 'residential'::text NOT NULL,
	"ownerName" text NOT NULL,
	"ownerPhone" text,
	"customerId" text,
	"address" text,
	"mgmtFeePct" numeric(5,2) DEFAULT 0 NOT NULL,
	"notes" text,
	"createdById" text NOT NULL,
	"archivedAt" timestamp with time zone,
	"archivedById" text,
	"archiveReason" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "ReUnit" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"propertyId" text NOT NULL,
	"code" text NOT NULL,
	"kind" text DEFAULT 'apartment'::text NOT NULL,
	"area" numeric(10,2),
	"rooms" integer,
	"askingRent" numeric(14,0) DEFAULT 0 NOT NULL,
	"notes" text,
	"archivedAt" timestamp with time zone,
	"archivedById" text,
	"archiveReason" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "ReCharge" ADD CONSTRAINT "ReCharge_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "ReCharge_period_uq" ON public."ReCharge" USING btree ("leaseId", "periodFrom") WHERE ((kind = 'rent'::text) AND ("voidedAt" IS NULL));
			ALTER TABLE "ReEvent" ADD CONSTRAINT "ReEvent_pkey" PRIMARY KEY (id);
			ALTER TABLE "ReExpense" ADD CONSTRAINT "ReExpense_pkey" PRIMARY KEY (id);
			ALTER TABLE "ReLease" ADD CONSTRAINT "ReLease_pkey" PRIMARY KEY (id);
			ALTER TABLE "ReLease" ADD CONSTRAINT "ReLease_code_key" UNIQUE (code);
			CREATE UNIQUE INDEX IF NOT EXISTS "ReLease_active_uq" ON public."ReLease" USING btree ("unitId") WHERE (status = 'active'::text);
			ALTER TABLE "RePayment" ADD CONSTRAINT "RePayment_pkey" PRIMARY KEY (id);
			ALTER TABLE "RePayout" ADD CONSTRAINT "RePayout_pkey" PRIMARY KEY (id);
			ALTER TABLE "ReProperty" ADD CONSTRAINT "ReProperty_pkey" PRIMARY KEY (id);
			ALTER TABLE "ReProperty" ADD CONSTRAINT "ReProperty_code_key" UNIQUE (code);
			ALTER TABLE "ReUnit" ADD CONSTRAINT "ReUnit_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "ReUnit_code_uq" ON public."ReUnit" USING btree ("propertyId", code) WHERE ("archivedAt" IS NULL);
			CREATE INDEX IF NOT EXISTS "ReCharge_due_idx" ON public."ReCharge" USING btree ("dueDate") WHERE ("voidedAt" IS NULL);
			CREATE INDEX IF NOT EXISTS "ReEvent_property_idx" ON public."ReEvent" USING btree ("propertyId", "createdAt" DESC);
			CREATE INDEX IF NOT EXISTS "ReExpense_property_idx" ON public."ReExpense" USING btree ("propertyId") WHERE ("voidedAt" IS NULL);
			CREATE INDEX IF NOT EXISTS "RePayment_charge_idx" ON public."RePayment" USING btree ("chargeId") WHERE ("voidedAt" IS NULL);
			CREATE INDEX IF NOT EXISTS "RePayout_property_idx" ON public."RePayout" USING btree ("propertyId") WHERE ("voidedAt" IS NULL);
			ALTER TABLE "ReCharge" ADD CONSTRAINT "ReCharge_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (char_length("voidReason") >= 3))));
			ALTER TABLE "ReCharge" ADD CONSTRAINT "ReCharge_kind_check" CHECK ((kind = ANY (ARRAY['rent'::text, 'deposit'::text, 'service'::text, 'other'::text])));
			ALTER TABLE "ReCharge" ADD CONSTRAINT "ReCharge_amount_check" CHECK ((amount > (0)::numeric));
			ALTER TABLE "ReCharge" ADD CONSTRAINT "ReCharge_period_check" CHECK (((kind <> 'rent'::text) OR (("periodFrom" IS NOT NULL) AND ("periodTo" IS NOT NULL) AND ("periodTo" >= "periodFrom"))));
			ALTER TABLE "ReEvent" ADD CONSTRAINT "ReEvent_action_check" CHECK (((char_length(action) >= 2) AND (char_length(action) <= 80)));
			ALTER TABLE "ReExpense" ADD CONSTRAINT "ReExpense_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (char_length("voidReason") >= 3))));
			ALTER TABLE "ReExpense" ADD CONSTRAINT "ReExpense_description_check" CHECK (((char_length(description) >= 2) AND (char_length(description) <= 300)));
			ALTER TABLE "ReExpense" ADD CONSTRAINT "ReExpense_category_check" CHECK ((category = ANY (ARRAY['maintenance'::text, 'utility'::text, 'tax'::text, 'insurance'::text, 'cleaning'::text, 'commission'::text, 'other'::text])));
			ALTER TABLE "ReExpense" ADD CONSTRAINT "ReExpense_charge_to_check" CHECK (("chargeTo" = ANY (ARRAY['owner'::text, 'company'::text])));
			ALTER TABLE "ReExpense" ADD CONSTRAINT "ReExpense_amount_check" CHECK ((amount > (0)::numeric));
			ALTER TABLE "ReLease" ADD CONSTRAINT "ReLease_tenantName_check" CHECK (((char_length("tenantName") >= 2) AND (char_length("tenantName") <= 200)));
			ALTER TABLE "ReLease" ADD CONSTRAINT "ReLease_status_check" CHECK ((status = ANY (ARRAY['active'::text, 'ended'::text])));
			ALTER TABLE "ReLease" ADD CONSTRAINT "ReLease_cycle_check" CHECK (("cycleMonths" = ANY (ARRAY[1, 3, 6, 12])));
			ALTER TABLE "ReLease" ADD CONSTRAINT "ReLease_money_check" CHECK ((("monthlyRent" > (0)::numeric) AND (deposit >= (0)::numeric) AND ("depositRefunded" >= (0)::numeric) AND ("depositRefunded" <= deposit)));
			ALTER TABLE "ReLease" ADD CONSTRAINT "ReLease_dates_check" CHECK (("endDate" > "startDate"));
			ALTER TABLE "ReLease" ADD CONSTRAINT "ReLease_ended_check" CHECK (((status = 'active'::text) OR (("endedOn" IS NOT NULL) AND ("endedById" IS NOT NULL) AND (char_length("endNote") >= 3))));
			ALTER TABLE "RePayment" ADD CONSTRAINT "RePayment_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (char_length("voidReason") >= 3))));
			ALTER TABLE "RePayment" ADD CONSTRAINT "RePayment_method_check" CHECK ((method = ANY (ARRAY['cash'::text, 'transfer'::text, 'cheque'::text])));
			ALTER TABLE "RePayment" ADD CONSTRAINT "RePayment_amount_check" CHECK ((amount > (0)::numeric));
			ALTER TABLE "RePayout" ADD CONSTRAINT "RePayout_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (char_length("voidReason") >= 3))));
			ALTER TABLE "RePayout" ADD CONSTRAINT "RePayout_method_check" CHECK ((method = ANY (ARRAY['cash'::text, 'transfer'::text, 'cheque'::text])));
			ALTER TABLE "RePayout" ADD CONSTRAINT "RePayout_amount_check" CHECK ((amount > (0)::numeric));
			ALTER TABLE "ReProperty" ADD CONSTRAINT "ReProperty_archive_check" CHECK ((("archivedAt" IS NULL) OR (("archivedById" IS NOT NULL) AND (char_length("archiveReason") >= 3))));
			ALTER TABLE "ReProperty" ADD CONSTRAINT "ReProperty_name_check" CHECK (((char_length(name) >= 2) AND (char_length(name) <= 200)));
			ALTER TABLE "ReProperty" ADD CONSTRAINT "ReProperty_ownerName_check" CHECK (((char_length("ownerName") >= 2) AND (char_length("ownerName") <= 200)));
			ALTER TABLE "ReProperty" ADD CONSTRAINT "ReProperty_kind_check" CHECK ((kind = ANY (ARRAY['residential'::text, 'commercial'::text, 'mixed'::text, 'land'::text, 'other'::text])));
			ALTER TABLE "ReProperty" ADD CONSTRAINT "ReProperty_fee_check" CHECK ((("mgmtFeePct" >= (0)::numeric) AND ("mgmtFeePct" <= (50)::numeric)));
			ALTER TABLE "ReUnit" ADD CONSTRAINT "ReUnit_archive_check" CHECK ((("archivedAt" IS NULL) OR (("archivedById" IS NOT NULL) AND (char_length("archiveReason") >= 3))));
			ALTER TABLE "ReUnit" ADD CONSTRAINT "ReUnit_code_check" CHECK (((char_length(code) >= 1) AND (char_length(code) <= 30)));
			ALTER TABLE "ReUnit" ADD CONSTRAINT "ReUnit_kind_check" CHECK ((kind = ANY (ARRAY['apartment'::text, 'house'::text, 'shop'::text, 'office'::text, 'warehouse'::text, 'floor'::text, 'land'::text, 'other'::text])));
			ALTER TABLE "ReUnit" ADD CONSTRAINT "ReUnit_num_check" CHECK ((("askingRent" >= (0)::numeric) AND ((area IS NULL) OR (area > (0)::numeric)) AND ((rooms IS NULL) OR ((rooms >= 0) AND (rooms <= 100)))));
			ALTER TABLE "ReCharge" ADD CONSTRAINT "ReCharge_leaseId_fkey" FOREIGN KEY ("leaseId") REFERENCES "ReLease"(id);
			ALTER TABLE "ReCharge" ADD CONSTRAINT "ReCharge_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "ReCharge" ADD CONSTRAINT "ReCharge_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "ReEvent" ADD CONSTRAINT "ReEvent_propertyId_fkey" FOREIGN KEY ("propertyId") REFERENCES "ReProperty"(id);
			ALTER TABLE "ReEvent" ADD CONSTRAINT "ReEvent_actorId_fkey" FOREIGN KEY ("actorId") REFERENCES "Employee"(id);
			ALTER TABLE "ReExpense" ADD CONSTRAINT "ReExpense_propertyId_fkey" FOREIGN KEY ("propertyId") REFERENCES "ReProperty"(id);
			ALTER TABLE "ReExpense" ADD CONSTRAINT "ReExpense_unitId_fkey" FOREIGN KEY ("unitId") REFERENCES "ReUnit"(id);
			ALTER TABLE "ReExpense" ADD CONSTRAINT "ReExpense_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "ReExpense" ADD CONSTRAINT "ReExpense_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "ReLease" ADD CONSTRAINT "ReLease_unitId_fkey" FOREIGN KEY ("unitId") REFERENCES "ReUnit"(id);
			ALTER TABLE "ReLease" ADD CONSTRAINT "ReLease_endedById_fkey" FOREIGN KEY ("endedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "ReLease" ADD CONSTRAINT "ReLease_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "RePayment" ADD CONSTRAINT "RePayment_chargeId_fkey" FOREIGN KEY ("chargeId") REFERENCES "ReCharge"(id);
			ALTER TABLE "RePayment" ADD CONSTRAINT "RePayment_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "RePayment" ADD CONSTRAINT "RePayment_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "RePayout" ADD CONSTRAINT "RePayout_propertyId_fkey" FOREIGN KEY ("propertyId") REFERENCES "ReProperty"(id);
			ALTER TABLE "RePayout" ADD CONSTRAINT "RePayout_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "RePayout" ADD CONSTRAINT "RePayout_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "ReProperty" ADD CONSTRAINT "ReProperty_customerId_fkey" FOREIGN KEY ("customerId") REFERENCES "Customer"(id) ON DELETE SET NULL;
			ALTER TABLE "ReProperty" ADD CONSTRAINT "ReProperty_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "ReProperty" ADD CONSTRAINT "ReProperty_archivedById_fkey" FOREIGN KEY ("archivedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "ReUnit" ADD CONSTRAINT "ReUnit_propertyId_fkey" FOREIGN KEY ("propertyId") REFERENCES "ReProperty"(id);
			ALTER TABLE "ReUnit" ADD CONSTRAINT "ReUnit_archivedById_fkey" FOREIGN KEY ("archivedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
		`,
		},
		{
			// (12-10 — المرحلة ١ من البناء على v2) الصلاحيات من مصدرين: المنصب (ويا أدوار
			// المناصب) والمنحة المباشرة. جداول جديدة بس — ولا شي موجود يتغيّر. المرآة على
			// "EmployeePermission" تخلّي المنح تتبع الشاشات الحالية، وما توقف أي حفظ.
			Version: "0562_authz_v2_permissions",
			SQL: `
			CREATE TABLE IF NOT EXISTS "AuthzGrant" (
	"id" text DEFAULT gen_random_uuid() NOT NULL,
	"employeeId" text NOT NULL,
	"permission" text NOT NULL,
	"scope" text DEFAULT 'global'::text NOT NULL,
	"unitId" text,
	"source" text NOT NULL,
	"reason" text NOT NULL,
	"validFrom" timestamp with time zone DEFAULT now() NOT NULL,
	"validUntil" timestamp with time zone,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"createdById" text,
	"revokedAt" timestamp with time zone,
	"revokedById" text,
	"revokeReason" text
);
			CREATE TABLE IF NOT EXISTS "AuthzPositionRole" (
	"id" text DEFAULT gen_random_uuid() NOT NULL,
	"roleId" text NOT NULL,
	"divisionId" text,
	"unitId" text,
	"position" text,
	"includeUnits" boolean DEFAULT false NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"createdById" text,
	"endedAt" timestamp with time zone,
	"endedById" text,
	"endReason" text
);
			CREATE TABLE IF NOT EXISTS "AuthzRole" (
	"id" text DEFAULT gen_random_uuid() NOT NULL,
	"name" text NOT NULL,
	"description" text DEFAULT ''::text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"createdById" text,
	"retiredAt" timestamp with time zone,
	"retiredById" text
);
			CREATE TABLE IF NOT EXISTS "AuthzRolePermission" (
	"id" text DEFAULT gen_random_uuid() NOT NULL,
	"roleId" text NOT NULL,
	"permission" text NOT NULL,
	"addedAt" timestamp with time zone DEFAULT now() NOT NULL,
	"addedById" text,
	"removedAt" timestamp with time zone,
	"removedById" text
);
			SET check_function_bodies = off;
			CREATE OR REPLACE FUNCTION public.authz_grant_guard()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
	IF TG_OP = 'DELETE' THEN
		-- حذف الموظف نفسه (CASCADE) بس يعبر؛ غيره ممنوع
		IF pg_trigger_depth() > 1 THEN RETURN OLD; END IF;
		RAISE EXCEPTION 'المنحة ما تنحذف — تنسحب بتاريخ وسبب';
	END IF;
	IF OLD."revokedAt" IS NOT NULL THEN
		RAISE EXCEPTION 'منحة مسحوبة ما تتعدّل';
	END IF;
	IF NEW."employeeId" IS DISTINCT FROM OLD."employeeId" OR NEW.permission IS DISTINCT FROM OLD.permission
		OR NEW.scope IS DISTINCT FROM OLD.scope OR NEW."unitId" IS DISTINCT FROM OLD."unitId"
		OR NEW.source IS DISTINCT FROM OLD.source OR NEW.reason IS DISTINCT FROM OLD.reason
		OR NEW."validFrom" IS DISTINCT FROM OLD."validFrom" OR NEW."createdAt" IS DISTINCT FROM OLD."createdAt"
		OR NEW."createdById" IS DISTINCT FROM OLD."createdById" THEN
		RAISE EXCEPTION 'المنحة ما تتعدّل — تنسحب وتنعطى جديدة';
	END IF;
	RETURN NEW;
END $function$
;
			CREATE OR REPLACE FUNCTION public.authz_mirror_ep()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
DECLARE
	emp TEXT := COALESCE(NEW."employeeId", OLD."employeeId");
	pid TEXT := COALESCE(NEW."permissionId", OLD."permissionId");
	pname TEXT;
	actor TEXT;
BEGIN
	-- (المرحلة ١أ) المرآة تشتغل وقت الحفظ (مؤجلة)، فالشاشة القديمة الي تمسح وترجع
	-- الصلاحيات بنفس الحفظ ما تخلّي حركات وهمية. وأي خطأ هنا ما يوقف الحفظ الأصلي.
	BEGIN
		SELECT name INTO pname FROM "Permission" WHERE id = pid;
		IF pname IS NULL OR NOT EXISTS (SELECT 1 FROM "Employee" WHERE id = emp) THEN RETURN NULL; END IF;
		SELECT id INTO actor FROM "Employee" WHERE id = NULLIF(current_setting('app.actor', true), '');
		IF EXISTS (SELECT 1 FROM "EmployeePermission" ep WHERE ep."employeeId" = emp AND ep."permissionId" = pid) THEN
			IF NOT EXISTS (SELECT 1 FROM "OrgPermissionGrant" g WHERE g."employeeId" = emp AND g.permission = pname)
				AND NOT EXISTS (SELECT 1 FROM "AuthzGrant" a WHERE a."employeeId" = emp AND a.permission = pname
					AND a."revokedAt" IS NULL) THEN
				INSERT INTO "AuthzGrant" ("employeeId", permission, source, reason, "createdById")
				VALUES (emp, pname, 'MIRROR', 'مُنحت من شاشات الصلاحيات الحالية', actor)
				ON CONFLICT DO NOTHING;
			END IF;
		ELSE
			UPDATE "AuthzGrant" SET "revokedAt" = now(), "revokedById" = actor,
				"revokeReason" = 'سُحبت من شاشات الصلاحيات الحالية'
			WHERE "employeeId" = emp AND permission = pname AND "revokedAt" IS NULL;
		END IF;
	EXCEPTION WHEN others THEN
		RAISE WARNING 'authz_mirror_ep: %', SQLERRM;
	END;
	RETURN NULL;
END $function$
;
			CREATE OR REPLACE FUNCTION public.authz_no_delete()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
	-- حذف صاحب الصف (CASCADE) بس يعبر؛ السجل غير هيچ ما ينحذف
	IF pg_trigger_depth() > 1 THEN RETURN OLD; END IF;
	RAISE EXCEPTION '% ما ينحذف — ينتهي بتاريخ ويبقى بالسجل', TG_TABLE_NAME;
END $function$
;
			RESET check_function_bodies;
			ALTER TABLE "AuthzGrant" ADD CONSTRAINT "AuthzGrant_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "AuthzGrant_live_uq" ON public."AuthzGrant" USING btree ("employeeId", permission) WHERE (("revokedAt" IS NULL) AND (source = ANY (ARRAY['BASELINE'::text, 'MIRROR'::text])));
			ALTER TABLE "AuthzPositionRole" ADD CONSTRAINT "AuthzPositionRole_pkey" PRIMARY KEY (id);
			ALTER TABLE "AuthzRole" ADD CONSTRAINT "AuthzRole_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "AuthzRole_name_uq" ON public."AuthzRole" USING btree (name) WHERE ("retiredAt" IS NULL);
			ALTER TABLE "AuthzRolePermission" ADD CONSTRAINT "AuthzRolePermission_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "AuthzRolePermission_live_uq" ON public."AuthzRolePermission" USING btree ("roleId", permission) WHERE ("removedAt" IS NULL);
			CREATE INDEX IF NOT EXISTS "AuthzGrant_emp" ON public."AuthzGrant" USING btree ("employeeId") WHERE ("revokedAt" IS NULL);
			CREATE INDEX IF NOT EXISTS "AuthzPositionRole_live" ON public."AuthzPositionRole" USING btree ("roleId") WHERE ("endedAt" IS NULL);
			ALTER TABLE "AuthzGrant" ADD CONSTRAINT "AuthzGrant_scope_check" CHECK ((scope = ANY (ARRAY['global'::text, 'unit'::text, 'subtree'::text, 'self'::text])));
			ALTER TABLE "AuthzGrant" ADD CONSTRAINT "AuthzGrant_source_check" CHECK ((source = ANY (ARRAY['BASELINE'::text, 'MIRROR'::text, 'MANUAL'::text])));
			ALTER TABLE "AuthzPositionRole" ADD CONSTRAINT "AuthzPositionRole_position_check" CHECK (("position" = ANY (ARRAY['DIRECTOR'::text, 'DEPUTY'::text, 'MEMBER'::text])));
			ALTER TABLE "AuthzGrant" ADD CONSTRAINT "AuthzGrant_employeeId_fkey" FOREIGN KEY ("employeeId") REFERENCES "Employee"(id) ON DELETE CASCADE;
			ALTER TABLE "AuthzPositionRole" ADD CONSTRAINT "AuthzPositionRole_roleId_fkey" FOREIGN KEY ("roleId") REFERENCES "AuthzRole"(id);
			ALTER TABLE "AuthzPositionRole" ADD CONSTRAINT "AuthzPositionRole_divisionId_fkey" FOREIGN KEY ("divisionId") REFERENCES "OrgDivision"(id);
			ALTER TABLE "AuthzPositionRole" ADD CONSTRAINT "AuthzPositionRole_unitId_fkey" FOREIGN KEY ("unitId") REFERENCES "OrgUnit"(id);
			ALTER TABLE "AuthzRolePermission" ADD CONSTRAINT "AuthzRolePermission_roleId_fkey" FOREIGN KEY ("roleId") REFERENCES "AuthzRole"(id);
			CREATE TRIGGER audit_trail_row AFTER INSERT OR DELETE OR UPDATE ON public."AuthzGrant" FOR EACH ROW EXECUTE FUNCTION audit_trail_capture();
			CREATE TRIGGER authz_grant_guard_trg BEFORE DELETE OR UPDATE ON public."AuthzGrant" FOR EACH ROW EXECUTE FUNCTION authz_grant_guard();
			CREATE TRIGGER audit_trail_row AFTER INSERT OR DELETE OR UPDATE ON public."AuthzPositionRole" FOR EACH ROW EXECUTE FUNCTION audit_trail_capture();
			CREATE TRIGGER authz_no_delete_trg BEFORE DELETE ON public."AuthzPositionRole" FOR EACH ROW EXECUTE FUNCTION authz_no_delete();
			CREATE TRIGGER audit_trail_row AFTER INSERT OR DELETE OR UPDATE ON public."AuthzRole" FOR EACH ROW EXECUTE FUNCTION audit_trail_capture();
			CREATE TRIGGER authz_no_delete_trg BEFORE DELETE ON public."AuthzRole" FOR EACH ROW EXECUTE FUNCTION authz_no_delete();
			CREATE TRIGGER audit_trail_row AFTER INSERT OR DELETE OR UPDATE ON public."AuthzRolePermission" FOR EACH ROW EXECUTE FUNCTION audit_trail_capture();
			CREATE TRIGGER authz_no_delete_trg BEFORE DELETE ON public."AuthzRolePermission" FOR EACH ROW EXECUTE FUNCTION authz_no_delete();
			CREATE CONSTRAINT TRIGGER authz_mirror AFTER INSERT OR DELETE ON public."EmployeePermission" DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION authz_mirror_ep();
		`,
		},
		{
			// (12-10 — المرحلة ٢ من البناء على v2) سجل التدقيق الموحّد: سطر لكل كتابة ولكل رفض
			// يمر على النواة. جدول جديد بس، يُضاف إليه بس.
			Version: "0563_audit_log",
			SQL: `
			CREATE TABLE IF NOT EXISTS "AuditLog" (
	"id" text DEFAULT gen_random_uuid() NOT NULL,
	"at" timestamp with time zone DEFAULT now() NOT NULL,
	"actorId" text,
	"actorKind" text DEFAULT 'employee'::text NOT NULL,
	"stealth" boolean DEFAULT false NOT NULL,
	"action" text NOT NULL,
	"method" text NOT NULL,
	"pattern" text NOT NULL,
	"targetId" text,
	"outcome" text NOT NULL,
	"status" integer NOT NULL,
	"ip" text
);
			SET check_function_bodies = off;
			CREATE OR REPLACE FUNCTION public.audit_log_immutable()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
	RAISE EXCEPTION 'سجل التدقيق يُضاف إليه فقط — لا يُعدَّل ولا يُحذف';
END $function$
;
			RESET check_function_bodies;
			ALTER TABLE "AuditLog" ADD CONSTRAINT "AuditLog_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "AuditLog_at" ON public."AuditLog" USING btree (at DESC);
			CREATE INDEX IF NOT EXISTS "AuditLog_actor_at" ON public."AuditLog" USING btree ("actorId", at DESC);
			CREATE INDEX IF NOT EXISTS "AuditLog_action_at" ON public."AuditLog" USING btree (action, at DESC);
			ALTER TABLE "AuditLog" ADD CONSTRAINT "AuditLog_outcome_check" CHECK ((outcome = ANY (ARRAY['ok'::text, 'denied'::text, 'failed'::text])));
			CREATE TRIGGER audit_log_no_change BEFORE DELETE OR UPDATE ON public."AuditLog" FOR EACH ROW EXECUTE FUNCTION audit_log_immutable();
			CREATE TRIGGER audit_log_no_truncate BEFORE TRUNCATE ON public."AuditLog" FOR EACH STATEMENT EXECUTE FUNCTION audit_log_immutable();
		`,
		},
		{
			Version: "0564_command_sales",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmReservation" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"unitId" text NOT NULL,
	"buyerName" text NOT NULL,
	"buyerPhone" text,
	"deposit" numeric(14,0) DEFAULT 0 NOT NULL,
	"expiresOn" date NOT NULL,
	"status" text DEFAULT 'active'::text NOT NULL,
	"closedAt" timestamp with time zone,
	"closedById" text,
	"closeNote" text,
	"note" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "PmSale" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"unitId" text NOT NULL,
	"code" text NOT NULL,
	"buyerName" text NOT NULL,
	"buyerPhone" text,
	"customerId" text,
	"price" numeric(14,0) NOT NULL,
	"saleDate" date NOT NULL,
	"brokerName" text,
	"brokerPct" numeric(5,2) DEFAULT 0 NOT NULL,
	"status" text DEFAULT 'active'::text NOT NULL,
	"deliveredOn" date,
	"deliveryNote" text,
	"cancelledAt" timestamp with time zone,
	"cancelledById" text,
	"cancelReason" text,
	"note" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "PmSaleInstallment" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"saleId" text NOT NULL,
	"seq" integer NOT NULL,
	"label" text NOT NULL,
	"dueKind" text DEFAULT 'date'::text NOT NULL,
	"dueDate" date,
	"taskId" text,
	"amount" numeric(14,0) NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "PmSaleReceipt" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"installmentId" text NOT NULL,
	"amount" numeric(14,0) NOT NULL,
	"paidOn" date NOT NULL,
	"method" text DEFAULT 'cash'::text NOT NULL,
	"note" text,
	"createdById" text NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "PmSaleUnit" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"code" text NOT NULL,
	"block" text,
	"floor" integer,
	"kind" text DEFAULT 'apartment'::text NOT NULL,
	"area" numeric(10,2),
	"rooms" integer,
	"facing" text,
	"basePrice" numeric(14,0) NOT NULL,
	"notes" text,
	"archivedAt" timestamp with time zone,
	"archivedById" text,
	"archiveReason" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "PmReservation" ADD CONSTRAINT "PmReservation_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "PmReservation_active_uq" ON public."PmReservation" USING btree ("unitId") WHERE (status = 'active'::text);
			ALTER TABLE "PmSale" ADD CONSTRAINT "PmSale_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmSale" ADD CONSTRAINT "PmSale_code_key" UNIQUE (code);
			CREATE UNIQUE INDEX IF NOT EXISTS "PmSale_active_uq" ON public."PmSale" USING btree ("unitId") WHERE (status = 'active'::text);
			ALTER TABLE "PmSaleInstallment" ADD CONSTRAINT "PmSaleInstallment_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "PmSaleInstallment_seq_uq" ON public."PmSaleInstallment" USING btree ("saleId", seq) WHERE ("voidedAt" IS NULL);
			ALTER TABLE "PmSaleReceipt" ADD CONSTRAINT "PmSaleReceipt_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmSaleUnit" ADD CONSTRAINT "PmSaleUnit_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "PmSaleUnit_code_uq" ON public."PmSaleUnit" USING btree ("projectId", code) WHERE ("archivedAt" IS NULL);
			CREATE INDEX IF NOT EXISTS "PmSaleReceipt_inst_idx" ON public."PmSaleReceipt" USING btree ("installmentId") WHERE ("voidedAt" IS NULL);
			ALTER TABLE "PmReservation" ADD CONSTRAINT "PmReservation_buyerName_check" CHECK (((char_length("buyerName") >= 2) AND (char_length("buyerName") <= 200)));
			ALTER TABLE "PmReservation" ADD CONSTRAINT "PmReservation_status_check" CHECK ((status = ANY (ARRAY['active'::text, 'converted'::text, 'expired'::text, 'cancelled'::text])));
			ALTER TABLE "PmReservation" ADD CONSTRAINT "PmReservation_deposit_check" CHECK ((deposit >= (0)::numeric));
			ALTER TABLE "PmReservation" ADD CONSTRAINT "PmReservation_closed_check" CHECK (((status = 'active'::text) OR (("closedAt" IS NOT NULL) AND ("closedById" IS NOT NULL))));
			ALTER TABLE "PmSale" ADD CONSTRAINT "PmSale_buyerName_check" CHECK (((char_length("buyerName") >= 2) AND (char_length("buyerName") <= 200)));
			ALTER TABLE "PmSale" ADD CONSTRAINT "PmSale_status_check" CHECK ((status = ANY (ARRAY['active'::text, 'cancelled'::text])));
			ALTER TABLE "PmSale" ADD CONSTRAINT "PmSale_money_check" CHECK (((price > (0)::numeric) AND ("brokerPct" >= (0)::numeric) AND ("brokerPct" <= (10)::numeric)));
			ALTER TABLE "PmSale" ADD CONSTRAINT "PmSale_cancel_check" CHECK (((status = 'active'::text) OR (("cancelledAt" IS NOT NULL) AND ("cancelledById" IS NOT NULL) AND (char_length("cancelReason") >= 3))));
			ALTER TABLE "PmSale" ADD CONSTRAINT "PmSale_delivered_check" CHECK ((("deliveredOn" IS NULL) OR ("deliveredOn" >= "saleDate")));
			ALTER TABLE "PmSaleInstallment" ADD CONSTRAINT "PmSaleInstallment_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (char_length("voidReason") >= 3))));
			ALTER TABLE "PmSaleInstallment" ADD CONSTRAINT "PmSaleInstallment_label_check" CHECK (((char_length(label) >= 2) AND (char_length(label) <= 120)));
			ALTER TABLE "PmSaleInstallment" ADD CONSTRAINT "PmSaleInstallment_due_check" CHECK ((((("dueKind" = 'date'::text) AND ("dueDate" IS NOT NULL)) OR (("dueKind" = 'milestone'::text) AND ("taskId" IS NOT NULL)))));
			ALTER TABLE "PmSaleInstallment" ADD CONSTRAINT "PmSaleInstallment_kind_check" CHECK (("dueKind" = ANY (ARRAY['date'::text, 'milestone'::text])));
			ALTER TABLE "PmSaleInstallment" ADD CONSTRAINT "PmSaleInstallment_amount_check" CHECK ((amount > (0)::numeric));
			ALTER TABLE "PmSaleReceipt" ADD CONSTRAINT "PmSaleReceipt_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (char_length("voidReason") >= 3))));
			ALTER TABLE "PmSaleReceipt" ADD CONSTRAINT "PmSaleReceipt_method_check" CHECK ((method = ANY (ARRAY['cash'::text, 'transfer'::text, 'cheque'::text])));
			ALTER TABLE "PmSaleReceipt" ADD CONSTRAINT "PmSaleReceipt_amount_check" CHECK ((amount > (0)::numeric));
			ALTER TABLE "PmSaleUnit" ADD CONSTRAINT "PmSaleUnit_archive_check" CHECK ((("archivedAt" IS NULL) OR (("archivedById" IS NOT NULL) AND (char_length("archiveReason") >= 3))));
			ALTER TABLE "PmSaleUnit" ADD CONSTRAINT "PmSaleUnit_code_check" CHECK (((char_length(code) >= 1) AND (char_length(code) <= 30)));
			ALTER TABLE "PmSaleUnit" ADD CONSTRAINT "PmSaleUnit_kind_check" CHECK ((kind = ANY (ARRAY['apartment'::text, 'house'::text, 'villa'::text, 'shop'::text, 'office'::text, 'land'::text, 'other'::text])));
			ALTER TABLE "PmSaleUnit" ADD CONSTRAINT "PmSaleUnit_num_check" CHECK ((("basePrice" > (0)::numeric) AND ((area IS NULL) OR (area > (0)::numeric)) AND ((rooms IS NULL) OR ((rooms >= 0) AND (rooms <= 100))) AND ((floor IS NULL) OR ((floor >= '-5'::integer) AND (floor <= 200)))));
			ALTER TABLE "PmReservation" ADD CONSTRAINT "PmReservation_unitId_fkey" FOREIGN KEY ("unitId") REFERENCES "PmSaleUnit"(id);
			ALTER TABLE "PmReservation" ADD CONSTRAINT "PmReservation_closedById_fkey" FOREIGN KEY ("closedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "PmReservation" ADD CONSTRAINT "PmReservation_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmSale" ADD CONSTRAINT "PmSale_unitId_fkey" FOREIGN KEY ("unitId") REFERENCES "PmSaleUnit"(id);
			ALTER TABLE "PmSale" ADD CONSTRAINT "PmSale_customerId_fkey" FOREIGN KEY ("customerId") REFERENCES "Customer"(id) ON DELETE SET NULL;
			ALTER TABLE "PmSale" ADD CONSTRAINT "PmSale_cancelledById_fkey" FOREIGN KEY ("cancelledById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "PmSale" ADD CONSTRAINT "PmSale_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmSaleInstallment" ADD CONSTRAINT "PmSaleInstallment_saleId_fkey" FOREIGN KEY ("saleId") REFERENCES "PmSale"(id);
			ALTER TABLE "PmSaleInstallment" ADD CONSTRAINT "PmSaleInstallment_taskId_fkey" FOREIGN KEY ("taskId") REFERENCES "PmTask"(id);
			ALTER TABLE "PmSaleInstallment" ADD CONSTRAINT "PmSaleInstallment_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "PmSaleReceipt" ADD CONSTRAINT "PmSaleReceipt_installmentId_fkey" FOREIGN KEY ("installmentId") REFERENCES "PmSaleInstallment"(id);
			ALTER TABLE "PmSaleReceipt" ADD CONSTRAINT "PmSaleReceipt_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmSaleReceipt" ADD CONSTRAINT "PmSaleReceipt_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "PmSaleUnit" ADD CONSTRAINT "PmSaleUnit_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmSaleUnit" ADD CONSTRAINT "PmSaleUnit_archivedById_fkey" FOREIGN KEY ("archivedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
		`,
		},
		{
			Version: "0565_command_site",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmSiteItem" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"kind" text NOT NULL,
	"seq" integer NOT NULL,
	"title" text NOT NULL,
	"description" text,
	"location" text,
	"taskId" text,
	"unitId" text,
	"subcontractId" text,
	"parentId" text,
	"responsible" text,
	"severity" text DEFAULT 'medium'::text NOT NULL,
	"dueDate" date,
	"status" text DEFAULT 'open'::text NOT NULL,
	"result" text,
	"rootCause" text,
	"action" text,
	"answer" text,
	"closedAt" timestamp with time zone,
	"closedById" text,
	"closeNote" text,
	"raisedById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "PmSiteItem" ADD CONSTRAINT "PmSiteItem_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "PmSiteItem_seq_uq" ON public."PmSiteItem" USING btree ("projectId", kind, seq);
			CREATE INDEX IF NOT EXISTS "PmSiteItem_open_idx" ON public."PmSiteItem" USING btree ("projectId", status);
			ALTER TABLE "PmSiteItem" ADD CONSTRAINT "PmSiteItem_title_check" CHECK (((char_length(title) >= 3) AND (char_length(title) <= 200)));
			ALTER TABLE "PmSiteItem" ADD CONSTRAINT "PmSiteItem_kind_check" CHECK ((kind = ANY (ARRAY['inspection'::text, 'ncr'::text, 'punch'::text, 'hse'::text, 'rfi'::text])));
			ALTER TABLE "PmSiteItem" ADD CONSTRAINT "PmSiteItem_severity_check" CHECK ((severity = ANY (ARRAY['low'::text, 'medium'::text, 'high'::text, 'critical'::text])));
			ALTER TABLE "PmSiteItem" ADD CONSTRAINT "PmSiteItem_status_check" CHECK ((status = ANY (ARRAY['open'::text, 'in_progress'::text, 'closed'::text, 'cancelled'::text])));
			ALTER TABLE "PmSiteItem" ADD CONSTRAINT "PmSiteItem_result_check" CHECK (((result IS NULL) OR ((kind = 'inspection'::text) AND (result = ANY (ARRAY['pass'::text, 'fail'::text])))));
			ALTER TABLE "PmSiteItem" ADD CONSTRAINT "PmSiteItem_closed_check" CHECK (((status = ANY (ARRAY['open'::text, 'in_progress'::text])) OR (("closedAt" IS NOT NULL) AND ("closedById" IS NOT NULL))));
			ALTER TABLE "PmSiteItem" ADD CONSTRAINT "PmSiteItem_close_rules_check" CHECK (((status <> 'closed'::text) OR (((kind <> 'inspection'::text) OR (result IS NOT NULL)) AND ((kind <> 'ncr'::text) OR (char_length(action) >= 3)) AND ((kind <> 'rfi'::text) OR (char_length(answer) >= 3)))));
			ALTER TABLE "PmSiteItem" ADD CONSTRAINT "PmSiteItem_cancel_check" CHECK (((status <> 'cancelled'::text) OR (char_length("closeNote") >= 3)));
			ALTER TABLE "PmSiteItem" ADD CONSTRAINT "PmSiteItem_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmSiteItem" ADD CONSTRAINT "PmSiteItem_taskId_fkey" FOREIGN KEY ("taskId") REFERENCES "PmTask"(id);
			ALTER TABLE "PmSiteItem" ADD CONSTRAINT "PmSiteItem_unitId_fkey" FOREIGN KEY ("unitId") REFERENCES "PmSaleUnit"(id);
			ALTER TABLE "PmSiteItem" ADD CONSTRAINT "PmSiteItem_subcontractId_fkey" FOREIGN KEY ("subcontractId") REFERENCES "PmSubcontract"(id);
			ALTER TABLE "PmSiteItem" ADD CONSTRAINT "PmSiteItem_parentId_fkey" FOREIGN KEY ("parentId") REFERENCES "PmSiteItem"(id);
			ALTER TABLE "PmSiteItem" ADD CONSTRAINT "PmSiteItem_closedById_fkey" FOREIGN KEY ("closedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "PmSiteItem" ADD CONSTRAINT "PmSiteItem_raisedById_fkey" FOREIGN KEY ("raisedById") REFERENCES "Employee"(id);
		`,
		},
		{
			Version: "0566_command_baseline",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmBaseline" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"seq" integer NOT NULL,
	"label" text NOT NULL,
	"note" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "PmBaselineTask" (
	"baselineId" text NOT NULL,
	"taskId" text NOT NULL,
	"plannedStart" date NOT NULL,
	"plannedEnd" date NOT NULL,
	"weight" numeric(8,2) NOT NULL
);
			ALTER TABLE "PmBaseline" ADD CONSTRAINT "PmBaseline_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "PmBaseline_seq_uq" ON public."PmBaseline" USING btree ("projectId", seq);
			ALTER TABLE "PmBaselineTask" ADD CONSTRAINT "PmBaselineTask_pkey" PRIMARY KEY ("baselineId", "taskId");
			ALTER TABLE "PmBaseline" ADD CONSTRAINT "PmBaseline_label_check" CHECK (((char_length(label) >= 2) AND (char_length(label) <= 120)));
			ALTER TABLE "PmBaseline" ADD CONSTRAINT "PmBaseline_seq_check" CHECK ((seq >= 1));
			ALTER TABLE "PmBaselineTask" ADD CONSTRAINT "PmBaselineTask_dates_check" CHECK (("plannedEnd" >= "plannedStart"));
			ALTER TABLE "PmBaseline" ADD CONSTRAINT "PmBaseline_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmBaseline" ADD CONSTRAINT "PmBaseline_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmBaselineTask" ADD CONSTRAINT "PmBaselineTask_baselineId_fkey" FOREIGN KEY ("baselineId") REFERENCES "PmBaseline"(id);
			ALTER TABLE "PmBaselineTask" ADD CONSTRAINT "PmBaselineTask_taskId_fkey" FOREIGN KEY ("taskId") REFERENCES "PmTask"(id);
		`,
		},
		{
			Version: "0567_command_sales_more",
			SQL: `
			ALTER TABLE "PmSale" ADD COLUMN IF NOT EXISTS "brokerDuePct" numeric(5,2) DEFAULT 30 NOT NULL;
			ALTER TABLE "PmSale" ADD COLUMN IF NOT EXISTS "brokerPaidAt" timestamp with time zone;
			ALTER TABLE "PmSale" ADD COLUMN IF NOT EXISTS "brokerPaidById" text;
			ALTER TABLE "PmSale" ADD COLUMN IF NOT EXISTS "brokerCostId" text;
			CREATE TABLE IF NOT EXISTS "PmSaleTransfer" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"saleId" text NOT NULL,
	"fromName" text NOT NULL,
	"fromPhone" text,
	"toName" text NOT NULL,
	"toPhone" text,
	"fee" numeric(14,0) DEFAULT 0 NOT NULL,
	"transferredOn" date NOT NULL,
	"note" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "PmSaleTransfer" ADD CONSTRAINT "PmSaleTransfer_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "PmSaleTransfer_sale_idx" ON public."PmSaleTransfer" USING btree ("saleId");
			ALTER TABLE "PmSale" ADD CONSTRAINT "PmSale_broker_due_check" CHECK ((("brokerDuePct" >= (0)::numeric) AND ("brokerDuePct" <= (100)::numeric)));
			ALTER TABLE "PmSale" ADD CONSTRAINT "PmSale_broker_paid_check" CHECK ((("brokerPaidAt" IS NULL) OR (("brokerPaidById" IS NOT NULL) AND ("brokerCostId" IS NOT NULL))));
			ALTER TABLE "PmSaleTransfer" ADD CONSTRAINT "PmSaleTransfer_toName_check" CHECK (((char_length("toName") >= 2) AND (char_length("toName") <= 200)));
			ALTER TABLE "PmSaleTransfer" ADD CONSTRAINT "PmSaleTransfer_fee_check" CHECK ((fee >= (0)::numeric));
			ALTER TABLE "PmSale" ADD CONSTRAINT "PmSale_brokerPaidById_fkey" FOREIGN KEY ("brokerPaidById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "PmSale" ADD CONSTRAINT "PmSale_brokerCostId_fkey" FOREIGN KEY ("brokerCostId") REFERENCES "PmCost"(id);
			ALTER TABLE "PmSaleTransfer" ADD CONSTRAINT "PmSaleTransfer_saleId_fkey" FOREIGN KEY ("saleId") REFERENCES "PmSale"(id);
			ALTER TABLE "PmSaleTransfer" ADD CONSTRAINT "PmSaleTransfer_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
		`,
		},
		{
			Version: "0568_command_re_tickets",
			SQL: `
			CREATE TABLE IF NOT EXISTS "ReTicket" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"propertyId" text NOT NULL,
	"unitId" text,
	"leaseId" text,
	"seq" integer NOT NULL,
	"title" text NOT NULL,
	"description" text,
	"reportedBy" text,
	"priority" text DEFAULT 'normal'::text NOT NULL,
	"status" text DEFAULT 'open'::text NOT NULL,
	"assignee" text,
	"chargeTo" text,
	"cost" numeric(14,0),
	"expenseId" text,
	"chargeId" text,
	"closedAt" timestamp with time zone,
	"closedById" text,
	"closeNote" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "ReTicket" ADD CONSTRAINT "ReTicket_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "ReTicket_seq_uq" ON public."ReTicket" USING btree ("propertyId", seq);
			CREATE INDEX IF NOT EXISTS "ReTicket_open_idx" ON public."ReTicket" USING btree ("propertyId", status);
			ALTER TABLE "ReTicket" ADD CONSTRAINT "ReTicket_title_check" CHECK (((char_length(title) >= 3) AND (char_length(title) <= 200)));
			ALTER TABLE "ReTicket" ADD CONSTRAINT "ReTicket_priority_check" CHECK ((priority = ANY (ARRAY['low'::text, 'normal'::text, 'urgent'::text])));
			ALTER TABLE "ReTicket" ADD CONSTRAINT "ReTicket_status_check" CHECK ((status = ANY (ARRAY['open'::text, 'in_progress'::text, 'done'::text, 'cancelled'::text])));
			ALTER TABLE "ReTicket" ADD CONSTRAINT "ReTicket_charge_to_check" CHECK ((("chargeTo" IS NULL) OR ("chargeTo" = ANY (ARRAY['owner'::text, 'company'::text, 'tenant'::text]))));
			ALTER TABLE "ReTicket" ADD CONSTRAINT "ReTicket_cost_check" CHECK (((cost IS NULL) OR (cost >= (0)::numeric)));
			ALTER TABLE "ReTicket" ADD CONSTRAINT "ReTicket_closed_check" CHECK (((status = ANY (ARRAY['open'::text, 'in_progress'::text])) OR (("closedAt" IS NOT NULL) AND ("closedById" IS NOT NULL) AND (char_length("closeNote") >= 3))));
			ALTER TABLE "ReTicket" ADD CONSTRAINT "ReTicket_tenant_check" CHECK ((("chargeTo" IS DISTINCT FROM 'tenant'::text) OR ("leaseId" IS NOT NULL)));
			ALTER TABLE "ReTicket" ADD CONSTRAINT "ReTicket_propertyId_fkey" FOREIGN KEY ("propertyId") REFERENCES "ReProperty"(id);
			ALTER TABLE "ReTicket" ADD CONSTRAINT "ReTicket_unitId_fkey" FOREIGN KEY ("unitId") REFERENCES "ReUnit"(id);
			ALTER TABLE "ReTicket" ADD CONSTRAINT "ReTicket_leaseId_fkey" FOREIGN KEY ("leaseId") REFERENCES "ReLease"(id);
			ALTER TABLE "ReTicket" ADD CONSTRAINT "ReTicket_expenseId_fkey" FOREIGN KEY ("expenseId") REFERENCES "ReExpense"(id);
			ALTER TABLE "ReTicket" ADD CONSTRAINT "ReTicket_chargeId_fkey" FOREIGN KEY ("chargeId") REFERENCES "ReCharge"(id);
			ALTER TABLE "ReTicket" ADD CONSTRAINT "ReTicket_closedById_fkey" FOREIGN KEY ("closedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "ReTicket" ADD CONSTRAINT "ReTicket_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
		`,
		},
		{
			Version: "0569_command_dlp",
			SQL: `
			ALTER TABLE "PmProject" ADD COLUMN IF NOT EXISTS "handoverDate" date;
			ALTER TABLE "PmProject" ADD COLUMN IF NOT EXISTS "handoverById" text;
			ALTER TABLE "PmProject" ADD COLUMN IF NOT EXISTS "handoverNote" text;
			ALTER TABLE "PmProject" ADD COLUMN IF NOT EXISTS "dlpMonths" integer DEFAULT 12 NOT NULL;
			ALTER TABLE "PmSiteItem" ADD COLUMN IF NOT EXISTS "dlp" boolean DEFAULT false NOT NULL;
			ALTER TABLE "PmProject" ADD CONSTRAINT "PmProject_dlp_check" CHECK ((("dlpMonths" >= 0) AND ("dlpMonths" <= 60)));
			ALTER TABLE "PmProject" ADD CONSTRAINT "PmProject_handover_check" CHECK ((("handoverDate" IS NULL) OR (("handoverById" IS NOT NULL) AND ("handoverDate" >= "startDate"))));
			ALTER TABLE "PmSiteItem" ADD CONSTRAINT "PmSiteItem_dlp_check" CHECK (((NOT dlp) OR (kind = 'punch'::text)));
			ALTER TABLE "PmProject" ADD CONSTRAINT "PmProject_handoverById_fkey" FOREIGN KEY ("handoverById") REFERENCES "Employee"(id) ON DELETE SET NULL;
		`,
		},
		{
			Version: "0570_command_boq_rates",
			SQL: `
			ALTER TABLE "PmBoqItem" ADD COLUMN IF NOT EXISTS "overheadPct" numeric(5,2) DEFAULT 0 NOT NULL;
			ALTER TABLE "PmBoqItem" ADD COLUMN IF NOT EXISTS "profitPct" numeric(5,2) DEFAULT 0 NOT NULL;
			CREATE TABLE IF NOT EXISTS "PmBoqRate" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"boqItemId" text NOT NULL,
	"kind" text NOT NULL,
	"description" text NOT NULL,
	"unit" text NOT NULL,
	"qtyPerUnit" numeric(14,4) NOT NULL,
	"rate" numeric(14,0) NOT NULL,
	"wastePct" numeric(5,2) DEFAULT 0 NOT NULL,
	"createdById" text NOT NULL,
	"archivedAt" timestamp with time zone,
	"archivedById" text,
	"archiveReason" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "PmBoqRate" ADD CONSTRAINT "PmBoqRate_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "PmBoqRate_boqItemId_idx" ON public."PmBoqRate" USING btree ("boqItemId");
			ALTER TABLE "PmBoqItem" ADD CONSTRAINT "PmBoqItem_markup_check" CHECK ((("overheadPct" >= (0)::numeric) AND ("overheadPct" <= (100)::numeric) AND ("profitPct" >= (0)::numeric) AND ("profitPct" <= (100)::numeric)));
			ALTER TABLE "PmBoqRate" ADD CONSTRAINT "PmBoqRate_kind_check" CHECK ((kind = ANY (ARRAY['material'::text, 'labor'::text, 'equipment'::text, 'subcontract'::text, 'other'::text])));
			ALTER TABLE "PmBoqRate" ADD CONSTRAINT "PmBoqRate_description_check" CHECK (((char_length(description) >= 2) AND (char_length(description) <= 200)));
			ALTER TABLE "PmBoqRate" ADD CONSTRAINT "PmBoqRate_unit_check" CHECK (((char_length(unit) >= 1) AND (char_length(unit) <= 20)));
			ALTER TABLE "PmBoqRate" ADD CONSTRAINT "PmBoqRate_num_check" CHECK ((("qtyPerUnit" > (0)::numeric) AND (rate >= (0)::numeric) AND ("wastePct" >= (0)::numeric) AND ("wastePct" <= (50)::numeric)));
			ALTER TABLE "PmBoqRate" ADD CONSTRAINT "PmBoqRate_archive_check" CHECK ((("archivedAt" IS NULL) OR (("archivedById" IS NOT NULL) AND (char_length("archiveReason") >= 3))));
			ALTER TABLE "PmBoqRate" ADD CONSTRAINT "PmBoqRate_boqItemId_fkey" FOREIGN KEY ("boqItemId") REFERENCES "PmBoqItem"(id);
			ALTER TABLE "PmBoqRate" ADD CONSTRAINT "PmBoqRate_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmBoqRate" ADD CONSTRAINT "PmBoqRate_archivedById_fkey" FOREIGN KEY ("archivedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
		`,
		},
		{
			Version: "0571_public_holidays",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PublicHoliday" (
	"id" text DEFAULT gen_random_uuid() NOT NULL,
	"day" date NOT NULL,
	"name" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"createdById" text,
	"stoppedAt" timestamp with time zone,
	"stoppedById" text,
	"stopReason" text
);
			SET check_function_bodies = off;
			CREATE OR REPLACE FUNCTION public.public_holiday_guard()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
	IF TG_OP = 'DELETE' THEN
		RAISE EXCEPTION 'العطلة الرسمية لا تُحذف — تُوقف بسبب وتبقى في السجل';
	END IF;
	IF OLD."stoppedAt" IS NOT NULL THEN
		RAISE EXCEPTION 'العطلة الموقوفة لا تُعدَّل';
	END IF;
	IF NEW.day IS DISTINCT FROM OLD.day OR NEW.name IS DISTINCT FROM OLD.name
		OR NEW."createdAt" IS DISTINCT FROM OLD."createdAt" OR NEW."createdById" IS DISTINCT FROM OLD."createdById" THEN
		RAISE EXCEPTION 'العطلة الرسمية لا تُعدَّل — تُوقف وتُضاف من جديد';
	END IF;
	IF NEW."stoppedAt" IS NOT NULL AND length(btrim(COALESCE(NEW."stopReason", ''))) < 3 THEN
		RAISE EXCEPTION 'إيقاف العطلة يحتاج سبباً';
	END IF;
	RETURN NEW;
END $function$
;
			RESET check_function_bodies;
			ALTER TABLE "PublicHoliday" ADD CONSTRAINT "PublicHoliday_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "PublicHoliday_day_live_uq" ON public."PublicHoliday" USING btree (day) WHERE ("stoppedAt" IS NULL);
			ALTER TABLE "PublicHoliday" ADD CONSTRAINT "PublicHoliday_name_check" CHECK ((length(btrim(name)) >= 2));
			CREATE TRIGGER audit_trail_row AFTER INSERT OR DELETE OR UPDATE ON public."PublicHoliday" FOR EACH ROW EXECUTE FUNCTION audit_trail_capture();
			CREATE TRIGGER public_holiday_guard_trg BEFORE DELETE OR UPDATE ON public."PublicHoliday" FOR EACH ROW EXECUTE FUNCTION public_holiday_guard();
		`,
		},
		{
			Version: "0572_command_disciplines",
			SQL: `
			ALTER TABLE "PmProject" ADD COLUMN IF NOT EXISTS "disciplines" text[] DEFAULT '{}'::text[] NOT NULL;
			ALTER TABLE "PmProject" ADD CONSTRAINT "PmProject_disciplines_check" CHECK ((cardinality(disciplines) <= 20));
		`,
		},
		{
			Version: "0573_command_measure",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmMeasure" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"boqItemId" text NOT NULL,
	"measDate" date NOT NULL,
	"location" text NOT NULL,
	"count" numeric(14,3) DEFAULT 1 NOT NULL,
	"length" numeric(14,3),
	"width" numeric(14,3),
	"height" numeric(14,3),
	"qty" numeric(14,3) NOT NULL,
	"note" text,
	"status" text DEFAULT 'draft'::text NOT NULL,
	"createdById" text NOT NULL,
	"decidedById" text,
	"decidedAt" timestamp with time zone,
	"decisionNote" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "PmMeasure" ADD CONSTRAINT "PmMeasure_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "PmMeasure_item_idx" ON public."PmMeasure" USING btree ("boqItemId", status);
			ALTER TABLE "PmMeasure" ADD CONSTRAINT "PmMeasure_location_check" CHECK (((char_length(location) >= 2) AND (char_length(location) <= 200)));
			ALTER TABLE "PmMeasure" ADD CONSTRAINT "PmMeasure_status_check" CHECK ((status = ANY (ARRAY['draft'::text, 'approved'::text, 'rejected'::text, 'voided'::text])));
			ALTER TABLE "PmMeasure" ADD CONSTRAINT "PmMeasure_dims_check" CHECK (((count > (0)::numeric) AND (qty > (0)::numeric) AND ((length IS NULL) OR (length > (0)::numeric)) AND ((width IS NULL) OR (width > (0)::numeric)) AND ((height IS NULL) OR (height > (0)::numeric))));
			ALTER TABLE "PmMeasure" ADD CONSTRAINT "PmMeasure_decided_check" CHECK (((status = 'draft'::text) OR (("decidedById" IS NOT NULL) AND ("decidedAt" IS NOT NULL))));
			ALTER TABLE "PmMeasure" ADD CONSTRAINT "PmMeasure_four_eyes_check" CHECK (((status <> 'approved'::text) OR ("decidedById" <> "createdById")));
			ALTER TABLE "PmMeasure" ADD CONSTRAINT "PmMeasure_reason_check" CHECK (((status <> ALL (ARRAY['rejected'::text, 'voided'::text])) OR (char_length("decisionNote") >= 3)));
			ALTER TABLE "PmMeasure" ADD CONSTRAINT "PmMeasure_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmMeasure" ADD CONSTRAINT "PmMeasure_boqItemId_fkey" FOREIGN KEY ("boqItemId") REFERENCES "PmBoqItem"(id);
			ALTER TABLE "PmMeasure" ADD CONSTRAINT "PmMeasure_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmMeasure" ADD CONSTRAINT "PmMeasure_decidedById_fkey" FOREIGN KEY ("decidedById") REFERENCES "Employee"(id);
		`,
		},
		{
			Version: "0574_command_submittals",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmSubmittal" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"seq" integer NOT NULL,
	"revision" integer DEFAULT 0 NOT NULL,
	"parentId" text,
	"kind" text NOT NULL,
	"discipline" text,
	"title" text NOT NULL,
	"reviewer" text,
	"submittedOn" date NOT NULL,
	"dueDate" date,
	"status" text DEFAULT 'submitted'::text NOT NULL,
	"reply" text,
	"repliedOn" date,
	"createdById" text NOT NULL,
	"decidedById" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "PmSubmittal" ADD CONSTRAINT "PmSubmittal_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "PmSubmittal_seq_rev_uq" ON public."PmSubmittal" USING btree ("projectId", seq, revision);
			CREATE INDEX IF NOT EXISTS "PmSubmittal_open_idx" ON public."PmSubmittal" USING btree ("projectId", status);
			ALTER TABLE "PmSubmittal" ADD CONSTRAINT "PmSubmittal_kind_check" CHECK ((kind = ANY (ARRAY['material'::text, 'shop_drawing'::text, 'method'::text, 'sample'::text, 'other'::text])));
			ALTER TABLE "PmSubmittal" ADD CONSTRAINT "PmSubmittal_status_check" CHECK ((status = ANY (ARRAY['submitted'::text, 'approved'::text, 'approved_noted'::text, 'rejected'::text, 'resubmit'::text, 'cancelled'::text])));
			ALTER TABLE "PmSubmittal" ADD CONSTRAINT "PmSubmittal_title_check" CHECK (((char_length(title) >= 3) AND (char_length(title) <= 200)));
			ALTER TABLE "PmSubmittal" ADD CONSTRAINT "PmSubmittal_rev_check" CHECK (((revision >= 0) AND ((revision = 0) = ("parentId" IS NULL))));
			ALTER TABLE "PmSubmittal" ADD CONSTRAINT "PmSubmittal_due_check" CHECK ((("dueDate" IS NULL) OR ("dueDate" >= "submittedOn")));
			ALTER TABLE "PmSubmittal" ADD CONSTRAINT "PmSubmittal_reply_check" CHECK (((status = 'submitted'::text) OR (("decidedById" IS NOT NULL) AND ("repliedOn" IS NOT NULL))));
			ALTER TABLE "PmSubmittal" ADD CONSTRAINT "PmSubmittal_reason_check" CHECK (((status <> ALL (ARRAY['approved_noted'::text, 'rejected'::text, 'resubmit'::text, 'cancelled'::text])) OR (char_length(reply) >= 3)));
			ALTER TABLE "PmSubmittal" ADD CONSTRAINT "PmSubmittal_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmSubmittal" ADD CONSTRAINT "PmSubmittal_parentId_fkey" FOREIGN KEY ("parentId") REFERENCES "PmSubmittal"(id);
			ALTER TABLE "PmSubmittal" ADD CONSTRAINT "PmSubmittal_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmSubmittal" ADD CONSTRAINT "PmSubmittal_decidedById_fkey" FOREIGN KEY ("decidedById") REFERENCES "Employee"(id);
		`,
		},
		{
			Version: "0575_command_daily_report",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmLogLine" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"logId" text NOT NULL,
	"kind" text NOT NULL,
	"category" text NOT NULL,
	"label" text NOT NULL,
	"partyId" text,
	"qty" integer,
	"hours" numeric(4,1) NOT NULL,
	"note" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text
);
			ALTER TABLE "PmLogLine" ADD CONSTRAINT "PmLogLine_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "PmLogLine_log_idx" ON public."PmLogLine" USING btree ("logId");
			CREATE INDEX IF NOT EXISTS "PmLogLine_project_idx" ON public."PmLogLine" USING btree ("projectId", kind);
			ALTER TABLE "PmLogLine" ADD CONSTRAINT "PmLogLine_kind_check" CHECK ((((kind = 'crew'::text) AND (category = ANY (ARRAY['own'::text, 'sub'::text])) AND (COALESCE(qty, 0) >= 1) AND (qty <= 2000)) OR ((kind = 'equipment'::text) AND (category = ANY (ARRAY['owned'::text, 'rented'::text])) AND (COALESCE(qty, 0) >= 1) AND (qty <= 500)) OR ((kind = 'stoppage'::text) AND (category = ANY (ARRAY['weather'::text, 'materials'::text, 'design'::text, 'client'::text, 'permits'::text, 'safety'::text, 'equipment'::text, 'labour'::text, 'power'::text, 'other'::text])) AND (qty IS NULL))));
			ALTER TABLE "PmLogLine" ADD CONSTRAINT "PmLogLine_hours_check" CHECK (((hours > (0)::numeric) AND (hours <= (24)::numeric)));
			ALTER TABLE "PmLogLine" ADD CONSTRAINT "PmLogLine_label_check" CHECK (((char_length(label) >= 2) AND (char_length(label) <= 120)));
			ALTER TABLE "PmLogLine" ADD CONSTRAINT "PmLogLine_party_check" CHECK ((("partyId" IS NULL) OR (category = ANY (ARRAY['sub'::text, 'rented'::text]))));
			ALTER TABLE "PmLogLine" ADD CONSTRAINT "PmLogLine_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (COALESCE(char_length("voidReason"), 0) >= 3))));
			ALTER TABLE "PmLogLine" ADD CONSTRAINT "PmLogLine_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmLogLine" ADD CONSTRAINT "PmLogLine_logId_fkey" FOREIGN KEY ("logId") REFERENCES "PmDailyLog"(id);
			ALTER TABLE "PmLogLine" ADD CONSTRAINT "PmLogLine_partyId_fkey" FOREIGN KEY ("partyId") REFERENCES "PmParty"(id);
			ALTER TABLE "PmLogLine" ADD CONSTRAINT "PmLogLine_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmLogLine" ADD CONSTRAINT "PmLogLine_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id);
		`,
		},
		{
			Version: "0576_command_equipment",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmEquipment" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"code" text NOT NULL,
	"name" text NOT NULL,
	"kind" text NOT NULL,
	"ownership" text NOT NULL,
	"partyId" text,
	"serial" text,
	"hourlyCost" numeric(14,0) DEFAULT 0 NOT NULL,
	"note" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL,
	"retiredAt" timestamp with time zone,
	"retiredById" text,
	"retireReason" text
);
			CREATE TABLE IF NOT EXISTS "PmEquipmentUse" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"equipmentId" text NOT NULL,
	"projectId" text NOT NULL,
	"useDate" date NOT NULL,
	"hours" numeric(4,1) NOT NULL,
	"rate" numeric(14,0) NOT NULL,
	"amount" numeric(14,0) NOT NULL,
	"costId" text,
	"note" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text
);
			ALTER TABLE "PmEquipment" ADD CONSTRAINT "PmEquipment_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmEquipment" ADD CONSTRAINT "PmEquipment_code_key" UNIQUE (code);
			ALTER TABLE "PmEquipmentUse" ADD CONSTRAINT "PmEquipmentUse_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmEquipmentUse" ADD CONSTRAINT "PmEquipmentUse_costId_key" UNIQUE ("costId");
			CREATE INDEX IF NOT EXISTS "PmEquipmentUse_equip_idx" ON public."PmEquipmentUse" USING btree ("equipmentId", "useDate");
			CREATE INDEX IF NOT EXISTS "PmEquipmentUse_project_idx" ON public."PmEquipmentUse" USING btree ("projectId", "useDate");
			ALTER TABLE "PmEquipment" ADD CONSTRAINT "PmEquipment_name_check" CHECK (((char_length(name) >= 2) AND (char_length(name) <= 120) AND (char_length(kind) >= 2) AND (char_length(kind) <= 60)));
			ALTER TABLE "PmEquipment" ADD CONSTRAINT "PmEquipment_ownership_check" CHECK (((ownership = ANY (ARRAY['owned'::text, 'rented'::text])) AND (("partyId" IS NULL) OR (ownership = 'rented'::text))));
			ALTER TABLE "PmEquipment" ADD CONSTRAINT "PmEquipment_cost_check" CHECK (("hourlyCost" >= (0)::numeric));
			ALTER TABLE "PmEquipment" ADD CONSTRAINT "PmEquipment_retire_check" CHECK ((("retiredAt" IS NULL) OR (("retiredById" IS NOT NULL) AND (COALESCE(char_length("retireReason"), 0) >= 3))));
			ALTER TABLE "PmEquipmentUse" ADD CONSTRAINT "PmEquipmentUse_hours_check" CHECK (((hours > (0)::numeric) AND (hours <= (24)::numeric)));
			ALTER TABLE "PmEquipmentUse" ADD CONSTRAINT "PmEquipmentUse_amount_check" CHECK (((rate >= (0)::numeric) AND (amount >= (0)::numeric) AND ((amount = (0)::numeric) = ("costId" IS NULL))));
			ALTER TABLE "PmEquipmentUse" ADD CONSTRAINT "PmEquipmentUse_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (COALESCE(char_length("voidReason"), 0) >= 3))));
			ALTER TABLE "PmEquipment" ADD CONSTRAINT "PmEquipment_partyId_fkey" FOREIGN KEY ("partyId") REFERENCES "PmParty"(id);
			ALTER TABLE "PmEquipment" ADD CONSTRAINT "PmEquipment_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmEquipment" ADD CONSTRAINT "PmEquipment_retiredById_fkey" FOREIGN KEY ("retiredById") REFERENCES "Employee"(id);
			ALTER TABLE "PmEquipmentUse" ADD CONSTRAINT "PmEquipmentUse_equipmentId_fkey" FOREIGN KEY ("equipmentId") REFERENCES "PmEquipment"(id);
			ALTER TABLE "PmEquipmentUse" ADD CONSTRAINT "PmEquipmentUse_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmEquipmentUse" ADD CONSTRAINT "PmEquipmentUse_costId_fkey" FOREIGN KEY ("costId") REFERENCES "PmCost"(id);
			ALTER TABLE "PmEquipmentUse" ADD CONSTRAINT "PmEquipmentUse_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmEquipmentUse" ADD CONSTRAINT "PmEquipmentUse_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id);
		`,
		},
		{
			Version: "0577_command_itp",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmChecklist" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"code" text NOT NULL,
	"trade" text NOT NULL,
	"title" text NOT NULL,
	"note" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL,
	"retiredAt" timestamp with time zone,
	"retiredById" text,
	"retireReason" text
);
			CREATE TABLE IF NOT EXISTS "PmChecklistItem" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"checklistId" text NOT NULL,
	"seq" integer NOT NULL,
	"text" text NOT NULL,
	"holdPoint" boolean DEFAULT false NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"retiredAt" timestamp with time zone,
	"retiredById" text,
	"retireReason" text
);
			CREATE TABLE IF NOT EXISTS "PmInspectionCheck" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"siteItemId" text NOT NULL,
	"checklistId" text NOT NULL,
	"checklistItemId" text NOT NULL,
	"seq" integer NOT NULL,
	"text" text NOT NULL,
	"holdPoint" boolean NOT NULL,
	"result" text,
	"note" text,
	"checkedById" text,
	"checkedAt" timestamp with time zone,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "PmChecklist" ADD CONSTRAINT "PmChecklist_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmChecklist" ADD CONSTRAINT "PmChecklist_code_key" UNIQUE (code);
			CREATE UNIQUE INDEX IF NOT EXISTS "PmChecklist_title_uq" ON public."PmChecklist" USING btree (trade, title) WHERE ("retiredAt" IS NULL);
			ALTER TABLE "PmChecklistItem" ADD CONSTRAINT "PmChecklistItem_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmChecklistItem" ADD CONSTRAINT "PmChecklistItem_seq_key" UNIQUE ("checklistId", seq);
			ALTER TABLE "PmInspectionCheck" ADD CONSTRAINT "PmInspectionCheck_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmInspectionCheck" ADD CONSTRAINT "PmInspectionCheck_seq_key" UNIQUE ("siteItemId", seq);
			ALTER TABLE "PmInspectionCheck" ADD CONSTRAINT "PmInspectionCheck_item_key" UNIQUE ("siteItemId", "checklistItemId");
			ALTER TABLE "PmChecklist" ADD CONSTRAINT "PmChecklist_trade_check" CHECK ((trade = ANY (ARRAY['general'::text, 'civil'::text, 'electrical'::text, 'solar'::text, 'mechanical'::text, 'plumbing'::text, 'finishing'::text, 'steel'::text, 'supplier'::text, 'other'::text])));
			ALTER TABLE "PmChecklist" ADD CONSTRAINT "PmChecklist_title_check" CHECK (((char_length(title) >= 3) AND (char_length(title) <= 160)));
			ALTER TABLE "PmChecklist" ADD CONSTRAINT "PmChecklist_retire_check" CHECK ((("retiredAt" IS NULL) OR (("retiredById" IS NOT NULL) AND (COALESCE(char_length("retireReason"), 0) >= 3))));
			ALTER TABLE "PmChecklistItem" ADD CONSTRAINT "PmChecklistItem_seq_check" CHECK ((seq >= 1));
			ALTER TABLE "PmChecklistItem" ADD CONSTRAINT "PmChecklistItem_text_check" CHECK (((char_length(text) >= 3) AND (char_length(text) <= 300)));
			ALTER TABLE "PmChecklistItem" ADD CONSTRAINT "PmChecklistItem_retire_check" CHECK ((("retiredAt" IS NULL) OR (("retiredById" IS NOT NULL) AND (COALESCE(char_length("retireReason"), 0) >= 3))));
			ALTER TABLE "PmInspectionCheck" ADD CONSTRAINT "PmInspectionCheck_seq_check" CHECK ((seq >= 1));
			ALTER TABLE "PmInspectionCheck" ADD CONSTRAINT "PmInspectionCheck_text_check" CHECK (((char_length(text) >= 3) AND (char_length(text) <= 300)));
			ALTER TABLE "PmInspectionCheck" ADD CONSTRAINT "PmInspectionCheck_result_check" CHECK (((result IS NULL) OR (result = ANY (ARRAY['pass'::text, 'fail'::text, 'na'::text]))));
			ALTER TABLE "PmInspectionCheck" ADD CONSTRAINT "PmInspectionCheck_checked_check" CHECK ((((result IS NULL) = ("checkedAt" IS NULL)) AND ((result IS NULL) = ("checkedById" IS NULL))));
			ALTER TABLE "PmInspectionCheck" ADD CONSTRAINT "PmInspectionCheck_hold_check" CHECK (((result IS NULL) OR (result <> 'na'::text) OR (NOT "holdPoint")));
			ALTER TABLE "PmInspectionCheck" ADD CONSTRAINT "PmInspectionCheck_fail_note_check" CHECK (((result IS NULL) OR (result <> 'fail'::text) OR (COALESCE(char_length(note), 0) >= 3)));
			ALTER TABLE "PmChecklist" ADD CONSTRAINT "PmChecklist_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmChecklist" ADD CONSTRAINT "PmChecklist_retiredById_fkey" FOREIGN KEY ("retiredById") REFERENCES "Employee"(id);
			ALTER TABLE "PmChecklistItem" ADD CONSTRAINT "PmChecklistItem_checklistId_fkey" FOREIGN KEY ("checklistId") REFERENCES "PmChecklist"(id);
			ALTER TABLE "PmChecklistItem" ADD CONSTRAINT "PmChecklistItem_retiredById_fkey" FOREIGN KEY ("retiredById") REFERENCES "Employee"(id);
			ALTER TABLE "PmInspectionCheck" ADD CONSTRAINT "PmInspectionCheck_siteItemId_fkey" FOREIGN KEY ("siteItemId") REFERENCES "PmSiteItem"(id);
			ALTER TABLE "PmInspectionCheck" ADD CONSTRAINT "PmInspectionCheck_checklistId_fkey" FOREIGN KEY ("checklistId") REFERENCES "PmChecklist"(id);
			ALTER TABLE "PmInspectionCheck" ADD CONSTRAINT "PmInspectionCheck_checklistItemId_fkey" FOREIGN KEY ("checklistItemId") REFERENCES "PmChecklistItem"(id);
			ALTER TABLE "PmInspectionCheck" ADD CONSTRAINT "PmInspectionCheck_checkedById_fkey" FOREIGN KEY ("checkedById") REFERENCES "Employee"(id);
		`,
		},
		{
			Version: "0578_command_tenders",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmTender" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"reference" text,
	"issuer" text NOT NULL,
	"method" text NOT NULL,
	"issuedDate" date,
	"questionsDeadline" date,
	"siteVisitDate" date,
	"submissionDeadline" date NOT NULL,
	"bidBond" numeric(14,0) DEFAULT 0 NOT NULL,
	"validityDays" integer,
	"note" text,
	"decision" text DEFAULT 'pending'::text NOT NULL,
	"decisionNote" text,
	"decidedById" text,
	"decidedAt" timestamp with time zone,
	"submittedAt" timestamp with time zone,
	"submittedById" text,
	"submittedPrice" numeric(14,0),
	"boqCost" numeric(14,0),
	"boqPrice" numeric(14,0),
	"outcome" text DEFAULT 'pending'::text NOT NULL,
	"outcomeDate" date,
	"outcomeNote" text,
	"outcomeById" text,
	"winnerName" text,
	"winnerPrice" numeric(14,0),
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "PmTenderBid" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"tenderId" text NOT NULL,
	"bidder" text NOT NULL,
	"price" numeric(14,0) NOT NULL,
	"note" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text
);
			ALTER TABLE "PmTender" ADD CONSTRAINT "PmTender_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmTender" ADD CONSTRAINT "PmTender_projectId_key" UNIQUE ("projectId");
			ALTER TABLE "PmTenderBid" ADD CONSTRAINT "PmTenderBid_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "PmTenderBid_bidder_uq" ON public."PmTenderBid" USING btree ("tenderId", bidder) WHERE ("voidedAt" IS NULL);
			ALTER TABLE "PmTender" ADD CONSTRAINT "PmTender_issuer_check" CHECK (((char_length(issuer) >= 2) AND (char_length(issuer) <= 160)));
			ALTER TABLE "PmTender" ADD CONSTRAINT "PmTender_method_check" CHECK ((method = ANY (ARRAY['public'::text, 'limited'::text, 'direct'::text, 'private'::text])));
			ALTER TABLE "PmTender" ADD CONSTRAINT "PmTender_money_check" CHECK ((("bidBond" >= (0)::numeric) AND (("validityDays" IS NULL) OR (("validityDays" >= 1) AND ("validityDays" <= 365)))));
			ALTER TABLE "PmTender" ADD CONSTRAINT "PmTender_dates_check" CHECK (((("issuedDate" IS NULL) OR ("issuedDate" <= "submissionDeadline")) AND (("questionsDeadline" IS NULL) OR ("questionsDeadline" <= "submissionDeadline"))));
			ALTER TABLE "PmTender" ADD CONSTRAINT "PmTender_decision_check" CHECK (((decision = ANY (ARRAY['pending'::text, 'go'::text, 'no_go'::text])) AND ((decision = 'pending'::text) = ("decidedAt" IS NULL)) AND (("decidedAt" IS NULL) = ("decidedById" IS NULL)) AND ((decision <> 'no_go'::text) OR (COALESCE(char_length("decisionNote"), 0) >= 3))));
			ALTER TABLE "PmTender" ADD CONSTRAINT "PmTender_submit_check" CHECK (((("submittedAt" IS NULL) = ("submittedById" IS NULL)) AND (("submittedAt" IS NULL) = ("submittedPrice" IS NULL)) AND (("submittedAt" IS NULL) = ("boqCost" IS NULL)) AND (("submittedAt" IS NULL) = ("boqPrice" IS NULL)) AND (("submittedAt" IS NULL) OR (decision = 'go'::text)) AND (COALESCE("submittedPrice", (1)::numeric) > (0)::numeric) AND (COALESCE("boqCost", (0)::numeric) >= (0)::numeric) AND (COALESCE("boqPrice", (0)::numeric) >= (0)::numeric)));
			ALTER TABLE "PmTender" ADD CONSTRAINT "PmTender_outcome_check" CHECK (((outcome = ANY (ARRAY['pending'::text, 'won'::text, 'lost'::text, 'cancelled'::text, 'withdrawn'::text])) AND ((outcome = 'pending'::text) = ("outcomeDate" IS NULL)) AND (("outcomeDate" IS NULL) = ("outcomeById" IS NULL)) AND ((outcome <> ALL (ARRAY['won'::text, 'lost'::text])) OR ("submittedAt" IS NOT NULL)) AND ((outcome <> ALL (ARRAY['cancelled'::text, 'withdrawn'::text])) OR (COALESCE(char_length("outcomeNote"), 0) >= 3)) AND ((outcome = 'pending'::text) OR (decision <> 'no_go'::text))));
			ALTER TABLE "PmTender" ADD CONSTRAINT "PmTender_winner_check" CHECK (((("winnerName" IS NULL) AND ("winnerPrice" IS NULL)) OR ((outcome = 'lost'::text) AND (COALESCE(char_length("winnerName"), 0) >= 2) AND (COALESCE("winnerPrice", (1)::numeric) > (0)::numeric))));
			ALTER TABLE "PmTenderBid" ADD CONSTRAINT "PmTenderBid_bidder_check" CHECK (((char_length(bidder) >= 2) AND (char_length(bidder) <= 120)));
			ALTER TABLE "PmTenderBid" ADD CONSTRAINT "PmTenderBid_price_check" CHECK ((price > (0)::numeric));
			ALTER TABLE "PmTenderBid" ADD CONSTRAINT "PmTenderBid_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (COALESCE(char_length("voidReason"), 0) >= 3))));
			ALTER TABLE "PmTender" ADD CONSTRAINT "PmTender_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmTender" ADD CONSTRAINT "PmTender_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmTender" ADD CONSTRAINT "PmTender_decidedById_fkey" FOREIGN KEY ("decidedById") REFERENCES "Employee"(id);
			ALTER TABLE "PmTender" ADD CONSTRAINT "PmTender_submittedById_fkey" FOREIGN KEY ("submittedById") REFERENCES "Employee"(id);
			ALTER TABLE "PmTender" ADD CONSTRAINT "PmTender_outcomeById_fkey" FOREIGN KEY ("outcomeById") REFERENCES "Employee"(id);
			ALTER TABLE "PmTenderBid" ADD CONSTRAINT "PmTenderBid_tenderId_fkey" FOREIGN KEY ("tenderId") REFERENCES "PmTender"(id);
			ALTER TABLE "PmTenderBid" ADD CONSTRAINT "PmTenderBid_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmTenderBid" ADD CONSTRAINT "PmTenderBid_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id);
		`,
		},
		{
			Version: "0579_command_letters",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmLetter" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"direction" text NOT NULL,
	"seq" integer NOT NULL,
	"letterDate" date NOT NULL,
	"party" text NOT NULL,
	"ourRef" text,
	"theirRef" text,
	"subject" text NOT NULL,
	"summary" text,
	"category" text DEFAULT 'general'::text NOT NULL,
	"needsReply" boolean DEFAULT false NOT NULL,
	"replyDue" date,
	"replyToId" text,
	"closedAt" timestamp with time zone,
	"closedById" text,
	"closeNote" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text
);
			ALTER TABLE "PmLetter" ADD CONSTRAINT "PmLetter_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmLetter" ADD CONSTRAINT "PmLetter_seq_key" UNIQUE ("projectId", direction, seq);
			CREATE INDEX IF NOT EXISTS "PmLetter_project_idx" ON public."PmLetter" USING btree ("projectId", "letterDate");
			CREATE INDEX IF NOT EXISTS "PmLetter_replyTo_idx" ON public."PmLetter" USING btree ("replyToId");
			ALTER TABLE "PmLetter" ADD CONSTRAINT "PmLetter_direction_check" CHECK ((direction = ANY (ARRAY['in'::text, 'out'::text])));
			ALTER TABLE "PmLetter" ADD CONSTRAINT "PmLetter_category_check" CHECK ((category = ANY (ARRAY['general'::text, 'instruction'::text, 'approval'::text, 'payment'::text, 'variation'::text, 'delay'::text, 'claim'::text, 'notice'::text, 'handover'::text, 'other'::text])));
			ALTER TABLE "PmLetter" ADD CONSTRAINT "PmLetter_text_check" CHECK (((seq >= 1) AND (char_length(party) >= 2) AND (char_length(party) <= 160) AND (char_length(subject) >= 3) AND (char_length(subject) <= 200)));
			ALTER TABLE "PmLetter" ADD CONSTRAINT "PmLetter_reply_check" CHECK (((("replyDue" IS NULL) OR "needsReply") AND (("replyToId" IS NULL) OR ("replyToId" <> id))));
			ALTER TABLE "PmLetter" ADD CONSTRAINT "PmLetter_closed_check" CHECK (((("closedAt" IS NULL) = ("closedById" IS NULL)) AND (("closedAt" IS NULL) OR "needsReply")));
			ALTER TABLE "PmLetter" ADD CONSTRAINT "PmLetter_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (COALESCE(char_length("voidReason"), 0) >= 3))));
			ALTER TABLE "PmLetter" ADD CONSTRAINT "PmLetter_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmLetter" ADD CONSTRAINT "PmLetter_replyToId_fkey" FOREIGN KEY ("replyToId") REFERENCES "PmLetter"(id);
			ALTER TABLE "PmLetter" ADD CONSTRAINT "PmLetter_closedById_fkey" FOREIGN KEY ("closedById") REFERENCES "Employee"(id);
			ALTER TABLE "PmLetter" ADD CONSTRAINT "PmLetter_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmLetter" ADD CONSTRAINT "PmLetter_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id);
		`,
		},
		{
			Version: "0580_command_meetings",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmMeeting" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"seq" integer NOT NULL,
	"kind" text NOT NULL,
	"meetingDate" date NOT NULL,
	"title" text NOT NULL,
	"location" text,
	"attendees" text,
	"summary" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text
);
			CREATE TABLE IF NOT EXISTS "PmMeetingAction" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"meetingId" text NOT NULL,
	"seq" integer NOT NULL,
	"text" text NOT NULL,
	"owner" text NOT NULL,
	"dueDate" date,
	"status" text DEFAULT 'open'::text NOT NULL,
	"closedAt" timestamp with time zone,
	"closedById" text,
	"closeNote" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "PmMeeting" ADD CONSTRAINT "PmMeeting_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmMeeting" ADD CONSTRAINT "PmMeeting_seq_key" UNIQUE ("projectId", seq);
			ALTER TABLE "PmMeetingAction" ADD CONSTRAINT "PmMeetingAction_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmMeetingAction" ADD CONSTRAINT "PmMeetingAction_seq_key" UNIQUE ("meetingId", seq);
			CREATE INDEX IF NOT EXISTS "PmMeetingAction_open_idx" ON public."PmMeetingAction" USING btree (status, "dueDate");
			ALTER TABLE "PmMeeting" ADD CONSTRAINT "PmMeeting_kind_check" CHECK ((kind = ANY (ARRAY['progress'::text, 'coordination'::text, 'site'::text, 'client'::text, 'safety'::text, 'handover'::text, 'other'::text])));
			ALTER TABLE "PmMeeting" ADD CONSTRAINT "PmMeeting_text_check" CHECK (((seq >= 1) AND (char_length(title) >= 3) AND (char_length(title) <= 200)));
			ALTER TABLE "PmMeeting" ADD CONSTRAINT "PmMeeting_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (COALESCE(char_length("voidReason"), 0) >= 3))));
			ALTER TABLE "PmMeetingAction" ADD CONSTRAINT "PmMeetingAction_text_check" CHECK (((seq >= 1) AND (char_length(text) >= 3) AND (char_length(text) <= 300) AND (char_length(owner) >= 2) AND (char_length(owner) <= 120)));
			ALTER TABLE "PmMeetingAction" ADD CONSTRAINT "PmMeetingAction_status_check" CHECK (((status = ANY (ARRAY['open'::text, 'done'::text, 'dropped'::text])) AND ((status = 'open'::text) = ("closedAt" IS NULL)) AND (("closedAt" IS NULL) = ("closedById" IS NULL)) AND ((status <> 'dropped'::text) OR (COALESCE(char_length("closeNote"), 0) >= 3))));
			ALTER TABLE "PmMeeting" ADD CONSTRAINT "PmMeeting_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmMeeting" ADD CONSTRAINT "PmMeeting_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmMeeting" ADD CONSTRAINT "PmMeeting_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id);
			ALTER TABLE "PmMeetingAction" ADD CONSTRAINT "PmMeetingAction_meetingId_fkey" FOREIGN KEY ("meetingId") REFERENCES "PmMeeting"(id);
			ALTER TABLE "PmMeetingAction" ADD CONSTRAINT "PmMeetingAction_closedById_fkey" FOREIGN KEY ("closedById") REFERENCES "Employee"(id);
		`,
		},
		{
			Version: "0581_command_party_ratings",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmPartyRating" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"partyId" text NOT NULL,
	"projectId" text,
	"subcontractId" text,
	"ratedOn" date NOT NULL,
	"quality" integer NOT NULL,
	"schedule" integer NOT NULL,
	"safety" integer,
	"cooperation" integer NOT NULL,
	"note" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text
);
			ALTER TABLE "PmPartyRating" ADD CONSTRAINT "PmPartyRating_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "PmPartyRating_party_idx" ON public."PmPartyRating" USING btree ("partyId", "ratedOn");
			ALTER TABLE "PmPartyRating" ADD CONSTRAINT "PmPartyRating_scores_check" CHECK (((quality >= 1) AND (quality <= 5) AND ((schedule >= 1) AND (schedule <= 5)) AND ((cooperation >= 1) AND (cooperation <= 5)) AND ((safety IS NULL) OR ((safety >= 1) AND (safety <= 5)))));
			ALTER TABLE "PmPartyRating" ADD CONSTRAINT "PmPartyRating_low_note_check" CHECK (((LEAST(quality, schedule, cooperation, COALESCE(safety, 5)) > 2) OR (COALESCE(char_length(note), 0) >= 3)));
			ALTER TABLE "PmPartyRating" ADD CONSTRAINT "PmPartyRating_sub_check" CHECK ((("subcontractId" IS NULL) OR ("projectId" IS NOT NULL)));
			ALTER TABLE "PmPartyRating" ADD CONSTRAINT "PmPartyRating_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (COALESCE(char_length("voidReason"), 0) >= 3))));
			ALTER TABLE "PmPartyRating" ADD CONSTRAINT "PmPartyRating_partyId_fkey" FOREIGN KEY ("partyId") REFERENCES "PmParty"(id);
			ALTER TABLE "PmPartyRating" ADD CONSTRAINT "PmPartyRating_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmPartyRating" ADD CONSTRAINT "PmPartyRating_subcontractId_fkey" FOREIGN KEY ("subcontractId") REFERENCES "PmSubcontract"(id);
			ALTER TABLE "PmPartyRating" ADD CONSTRAINT "PmPartyRating_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmPartyRating" ADD CONSTRAINT "PmPartyRating_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id);
		`,
		},
		{
			Version: "0582_command_permits",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmPermit" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"seq" integer NOT NULL,
	"kind" text NOT NULL,
	"authority" text NOT NULL,
	"title" text NOT NULL,
	"status" text DEFAULT 'preparing'::text NOT NULL,
	"refNo" text,
	"neededBy" date,
	"submittedOn" date,
	"decidedOn" date,
	"expiresOn" date,
	"fee" numeric(14,0),
	"note" text,
	"decisionNote" text,
	"renewsId" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text
);
			ALTER TABLE "PmPermit" ADD CONSTRAINT "PmPermit_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmPermit" ADD CONSTRAINT "PmPermit_seq_key" UNIQUE ("projectId", seq);
			CREATE INDEX IF NOT EXISTS "PmPermit_project_idx" ON public."PmPermit" USING btree ("projectId", status);
			CREATE INDEX IF NOT EXISTS "PmPermit_renews_idx" ON public."PmPermit" USING btree ("renewsId");
			ALTER TABLE "PmPermit" ADD CONSTRAINT "PmPermit_kind_check" CHECK ((kind = ANY (ARRAY['building'::text, 'excavation'::text, 'road'::text, 'power'::text, 'solar_grid'::text, 'water'::text, 'civil_defense'::text, 'environment'::text, 'municipality'::text, 'safety'::text, 'other'::text])));
			ALTER TABLE "PmPermit" ADD CONSTRAINT "PmPermit_status_check" CHECK ((status = ANY (ARRAY['preparing'::text, 'submitted'::text, 'approved'::text, 'rejected'::text])));
			ALTER TABLE "PmPermit" ADD CONSTRAINT "PmPermit_text_check" CHECK (((seq >= 1) AND (char_length(authority) >= 2) AND (char_length(authority) <= 160) AND (char_length(title) >= 3) AND (char_length(title) <= 200) AND ((fee IS NULL) OR (fee >= (0)::numeric))));
			ALTER TABLE "PmPermit" ADD CONSTRAINT "PmPermit_flow_check" CHECK ((((status = 'preparing'::text) = ("submittedOn" IS NULL)) AND ((status = ANY (ARRAY['approved'::text, 'rejected'::text])) = ("decidedOn" IS NOT NULL)) AND (("decidedOn" IS NULL) OR ("decidedOn" >= "submittedOn"))));
			ALTER TABLE "PmPermit" ADD CONSTRAINT "PmPermit_expiry_check" CHECK ((("expiresOn" IS NULL) OR ((status = 'approved'::text) AND ("expiresOn" > "decidedOn"))));
			ALTER TABLE "PmPermit" ADD CONSTRAINT "PmPermit_reject_check" CHECK (((status <> 'rejected'::text) OR (COALESCE(char_length("decisionNote"), 0) >= 3)));
			ALTER TABLE "PmPermit" ADD CONSTRAINT "PmPermit_renews_check" CHECK ((("renewsId" IS NULL) OR ("renewsId" <> id)));
			ALTER TABLE "PmPermit" ADD CONSTRAINT "PmPermit_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (COALESCE(char_length("voidReason"), 0) >= 3))));
			ALTER TABLE "PmPermit" ADD CONSTRAINT "PmPermit_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmPermit" ADD CONSTRAINT "PmPermit_renewsId_fkey" FOREIGN KEY ("renewsId") REFERENCES "PmPermit"(id);
			ALTER TABLE "PmPermit" ADD CONSTRAINT "PmPermit_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmPermit" ADD CONSTRAINT "PmPermit_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id);
		`,
		},
		{
			Version: "0583_command_handover_docs",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmHandoverDoc" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"seq" integer NOT NULL,
	"kind" text NOT NULL,
	"title" text NOT NULL,
	"required" boolean DEFAULT true NOT NULL,
	"source" text,
	"status" text DEFAULT 'pending'::text NOT NULL,
	"receivedOn" date,
	"deliveredOn" date,
	"deliveredTo" text,
	"waiveNote" text,
	"serials" text,
	"warrantyFrom" date,
	"warrantyUntil" date,
	"note" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text
);
			ALTER TABLE "PmHandoverDoc" ADD CONSTRAINT "PmHandoverDoc_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmHandoverDoc" ADD CONSTRAINT "PmHandoverDoc_seq_key" UNIQUE ("projectId", seq);
			CREATE INDEX IF NOT EXISTS "PmHandoverDoc_project_idx" ON public."PmHandoverDoc" USING btree ("projectId", status);
			CREATE INDEX IF NOT EXISTS "PmHandoverDoc_warranty_idx" ON public."PmHandoverDoc" USING btree ("warrantyUntil") WHERE (kind = 'warranty'::text);
			ALTER TABLE "PmHandoverDoc" ADD CONSTRAINT "PmHandoverDoc_kind_check" CHECK ((kind = ANY (ARRAY['as_built'::text, 'om_manual'::text, 'test_report'::text, 'warranty'::text, 'certificate'::text, 'training'::text, 'keys'::text, 'spares'::text, 'other'::text])));
			ALTER TABLE "PmHandoverDoc" ADD CONSTRAINT "PmHandoverDoc_status_check" CHECK ((status = ANY (ARRAY['pending'::text, 'received'::text, 'delivered'::text, 'waived'::text])));
			ALTER TABLE "PmHandoverDoc" ADD CONSTRAINT "PmHandoverDoc_text_check" CHECK (((seq >= 1) AND (char_length(title) >= 3) AND (char_length(title) <= 200) AND ((source IS NULL) OR (char_length(source) <= 160))));
			ALTER TABLE "PmHandoverDoc" ADD CONSTRAINT "PmHandoverDoc_flow_check" CHECK ((((status = 'received'::text) <= ("receivedOn" IS NOT NULL)) AND ((status = 'delivered'::text) = ("deliveredOn" IS NOT NULL)) AND ((status <> 'delivered'::text) OR (COALESCE(char_length("deliveredTo"), 0) >= 2)) AND ((status <> 'pending'::text) OR (("receivedOn" IS NULL) AND ("deliveredOn" IS NULL))) AND (("deliveredOn" IS NULL) OR ("receivedOn" IS NULL) OR ("deliveredOn" >= "receivedOn"))));
			ALTER TABLE "PmHandoverDoc" ADD CONSTRAINT "PmHandoverDoc_waive_check" CHECK (((status <> 'waived'::text) OR (COALESCE(char_length("waiveNote"), 0) >= 3)));
			ALTER TABLE "PmHandoverDoc" ADD CONSTRAINT "PmHandoverDoc_warranty_check" CHECK ((((kind = 'warranty'::text) OR (("warrantyFrom" IS NULL) AND ("warrantyUntil" IS NULL))) AND (("warrantyUntil" IS NULL) OR ("warrantyFrom" IS NULL) OR ("warrantyUntil" > "warrantyFrom"))));
			ALTER TABLE "PmHandoverDoc" ADD CONSTRAINT "PmHandoverDoc_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (COALESCE(char_length("voidReason"), 0) >= 3))));
			ALTER TABLE "PmHandoverDoc" ADD CONSTRAINT "PmHandoverDoc_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmHandoverDoc" ADD CONSTRAINT "PmHandoverDoc_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmHandoverDoc" ADD CONSTRAINT "PmHandoverDoc_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id);
		`,
		},
		{
			Version: "0584_command_equipment_maintenance",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmEquipmentPlan" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"equipmentId" text NOT NULL,
	"title" text NOT NULL,
	"everyHours" integer,
	"everyDays" integer,
	"baseOn" date NOT NULL,
	"baseHours" numeric(9,1) DEFAULT 0 NOT NULL,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"retiredAt" timestamp with time zone,
	"retiredById" text,
	"retireReason" text
);
			CREATE TABLE IF NOT EXISTS "PmEquipmentService" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"equipmentId" text NOT NULL,
	"planId" text,
	"kind" text NOT NULL,
	"servicedOn" date NOT NULL,
	"hoursAt" numeric(9,1) NOT NULL,
	"description" text NOT NULL,
	"vendor" text,
	"cost" numeric(14,0),
	"projectId" text,
	"costId" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text
);
			ALTER TABLE "PmEquipmentPlan" ADD CONSTRAINT "PmEquipmentPlan_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmEquipmentService" ADD CONSTRAINT "PmEquipmentService_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "PmEquipmentPlan_equipment_idx" ON public."PmEquipmentPlan" USING btree ("equipmentId");
			CREATE INDEX IF NOT EXISTS "PmEquipmentService_equipment_idx" ON public."PmEquipmentService" USING btree ("equipmentId", "servicedOn");
			CREATE INDEX IF NOT EXISTS "PmEquipmentService_plan_idx" ON public."PmEquipmentService" USING btree ("planId");
			ALTER TABLE "PmEquipmentPlan" ADD CONSTRAINT "PmEquipmentPlan_check" CHECK (((char_length(title) >= 3) AND (char_length(title) <= 120) AND (("everyHours" IS NOT NULL) OR ("everyDays" IS NOT NULL)) AND (("everyHours" IS NULL) OR (("everyHours" >= 1) AND ("everyHours" <= 20000))) AND (("everyDays" IS NULL) OR (("everyDays" >= 1) AND ("everyDays" <= 3650))) AND ("baseHours" >= (0)::numeric)));
			ALTER TABLE "PmEquipmentPlan" ADD CONSTRAINT "PmEquipmentPlan_retire_check" CHECK ((("retiredAt" IS NULL) OR (("retiredById" IS NOT NULL) AND (COALESCE(char_length("retireReason"), 0) >= 3))));
			ALTER TABLE "PmEquipmentService" ADD CONSTRAINT "PmEquipmentService_kind_check" CHECK ((kind = ANY (ARRAY['preventive'::text, 'repair'::text, 'inspection'::text])));
			ALTER TABLE "PmEquipmentService" ADD CONSTRAINT "PmEquipmentService_check" CHECK (((char_length(description) >= 3) AND (char_length(description) <= 300) AND ("hoursAt" >= (0)::numeric) AND ((cost IS NULL) OR (cost >= (0)::numeric)) AND ((vendor IS NULL) OR (char_length(vendor) <= 160)) AND (("costId" IS NULL) OR ("projectId" IS NOT NULL))));
			ALTER TABLE "PmEquipmentService" ADD CONSTRAINT "PmEquipmentService_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (COALESCE(char_length("voidReason"), 0) >= 3))));
			ALTER TABLE "PmEquipmentPlan" ADD CONSTRAINT "PmEquipmentPlan_equipmentId_fkey" FOREIGN KEY ("equipmentId") REFERENCES "PmEquipment"(id);
			ALTER TABLE "PmEquipmentPlan" ADD CONSTRAINT "PmEquipmentPlan_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmEquipmentPlan" ADD CONSTRAINT "PmEquipmentPlan_retiredById_fkey" FOREIGN KEY ("retiredById") REFERENCES "Employee"(id);
			ALTER TABLE "PmEquipmentService" ADD CONSTRAINT "PmEquipmentService_equipmentId_fkey" FOREIGN KEY ("equipmentId") REFERENCES "PmEquipment"(id);
			ALTER TABLE "PmEquipmentService" ADD CONSTRAINT "PmEquipmentService_planId_fkey" FOREIGN KEY ("planId") REFERENCES "PmEquipmentPlan"(id);
			ALTER TABLE "PmEquipmentService" ADD CONSTRAINT "PmEquipmentService_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmEquipmentService" ADD CONSTRAINT "PmEquipmentService_costId_fkey" FOREIGN KEY ("costId") REFERENCES "PmCost"(id);
			ALTER TABLE "PmEquipmentService" ADD CONSTRAINT "PmEquipmentService_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmEquipmentService" ADD CONSTRAINT "PmEquipmentService_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id);
		`,
		},
		{
			Version: "0585_command_drawings",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmDrawing" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"number" text NOT NULL,
	"discipline" text NOT NULL,
	"title" text NOT NULL,
	"scale" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"retiredAt" timestamp with time zone,
	"retiredById" text,
	"retireReason" text
);
			CREATE TABLE IF NOT EXISTS "PmDrawingRev" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"drawingId" text NOT NULL,
	"rev" text NOT NULL,
	"ord" integer NOT NULL,
	"purpose" text NOT NULL,
	"issuedOn" date NOT NULL,
	"note" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text
);
			CREATE TABLE IF NOT EXISTS "PmTransmittal" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"seq" integer NOT NULL,
	"recipient" text NOT NULL,
	"purpose" text NOT NULL,
	"sentOn" date NOT NULL,
	"note" text,
	"ackOn" date,
	"ackBy" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text
);
			CREATE TABLE IF NOT EXISTS "PmTransmittalItem" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"transmittalId" text NOT NULL,
	"revisionId" text NOT NULL,
	"copies" integer DEFAULT 1 NOT NULL
);
			ALTER TABLE "PmDrawing" ADD CONSTRAINT "PmDrawing_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmDrawing" ADD CONSTRAINT "PmDrawing_number_key" UNIQUE ("projectId", number);
			ALTER TABLE "PmDrawingRev" ADD CONSTRAINT "PmDrawingRev_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmDrawingRev" ADD CONSTRAINT "PmDrawingRev_ord_key" UNIQUE ("drawingId", ord);
			CREATE UNIQUE INDEX IF NOT EXISTS "PmDrawingRev_rev_uq" ON public."PmDrawingRev" USING btree ("drawingId", rev) WHERE ("voidedAt" IS NULL);
			ALTER TABLE "PmTransmittal" ADD CONSTRAINT "PmTransmittal_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmTransmittal" ADD CONSTRAINT "PmTransmittal_seq_key" UNIQUE ("projectId", seq);
			ALTER TABLE "PmTransmittalItem" ADD CONSTRAINT "PmTransmittalItem_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmTransmittalItem" ADD CONSTRAINT "PmTransmittalItem_rev_key" UNIQUE ("transmittalId", "revisionId");
			CREATE INDEX IF NOT EXISTS "PmTransmittal_project_idx" ON public."PmTransmittal" USING btree ("projectId", "sentOn");
			CREATE INDEX IF NOT EXISTS "PmTransmittalItem_rev_idx" ON public."PmTransmittalItem" USING btree ("revisionId");
			ALTER TABLE "PmDrawing" ADD CONSTRAINT "PmDrawing_discipline_check" CHECK ((discipline = ANY (ARRAY['architectural'::text, 'structural'::text, 'electrical'::text, 'mechanical'::text, 'plumbing'::text, 'fire'::text, 'low_current'::text, 'solar'::text, 'civil'::text, 'landscape'::text, 'shop'::text, 'other'::text])));
			ALTER TABLE "PmDrawing" ADD CONSTRAINT "PmDrawing_text_check" CHECK (((char_length(number) >= 1) AND (char_length(number) <= 40) AND (char_length(title) >= 3) AND (char_length(title) <= 200) AND ((scale IS NULL) OR (char_length(scale) <= 20))));
			ALTER TABLE "PmDrawing" ADD CONSTRAINT "PmDrawing_retire_check" CHECK ((("retiredAt" IS NULL) OR (("retiredById" IS NOT NULL) AND (COALESCE(char_length("retireReason"), 0) >= 3))));
			ALTER TABLE "PmDrawingRev" ADD CONSTRAINT "PmDrawingRev_purpose_check" CHECK ((purpose = ANY (ARRAY['review'::text, 'construction'::text, 'as_built'::text, 'info'::text, 'tender'::text])));
			ALTER TABLE "PmDrawingRev" ADD CONSTRAINT "PmDrawingRev_text_check" CHECK (((ord >= 1) AND (char_length(rev) >= 1) AND (char_length(rev) <= 6) AND ((note IS NULL) OR (char_length(note) <= 500))));
			ALTER TABLE "PmDrawingRev" ADD CONSTRAINT "PmDrawingRev_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (COALESCE(char_length("voidReason"), 0) >= 3))));
			ALTER TABLE "PmTransmittal" ADD CONSTRAINT "PmTransmittal_purpose_check" CHECK ((purpose = ANY (ARRAY['review'::text, 'construction'::text, 'as_built'::text, 'info'::text, 'tender'::text])));
			ALTER TABLE "PmTransmittal" ADD CONSTRAINT "PmTransmittal_text_check" CHECK (((seq >= 1) AND (char_length(recipient) >= 2) AND (char_length(recipient) <= 160) AND ((note IS NULL) OR (char_length(note) <= 500)) AND (("ackBy" IS NULL) OR (char_length("ackBy") <= 120))));
			ALTER TABLE "PmTransmittal" ADD CONSTRAINT "PmTransmittal_ack_check" CHECK (((("ackOn" IS NULL) OR ("ackOn" >= "sentOn")) AND (("ackBy" IS NULL) OR ("ackOn" IS NOT NULL))));
			ALTER TABLE "PmTransmittal" ADD CONSTRAINT "PmTransmittal_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (COALESCE(char_length("voidReason"), 0) >= 3))));
			ALTER TABLE "PmTransmittalItem" ADD CONSTRAINT "PmTransmittalItem_copies_check" CHECK (((copies >= 1) AND (copies <= 100)));
			ALTER TABLE "PmDrawing" ADD CONSTRAINT "PmDrawing_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmDrawing" ADD CONSTRAINT "PmDrawing_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmDrawing" ADD CONSTRAINT "PmDrawing_retiredById_fkey" FOREIGN KEY ("retiredById") REFERENCES "Employee"(id);
			ALTER TABLE "PmDrawingRev" ADD CONSTRAINT "PmDrawingRev_drawingId_fkey" FOREIGN KEY ("drawingId") REFERENCES "PmDrawing"(id);
			ALTER TABLE "PmDrawingRev" ADD CONSTRAINT "PmDrawingRev_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmDrawingRev" ADD CONSTRAINT "PmDrawingRev_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id);
			ALTER TABLE "PmTransmittal" ADD CONSTRAINT "PmTransmittal_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmTransmittal" ADD CONSTRAINT "PmTransmittal_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmTransmittal" ADD CONSTRAINT "PmTransmittal_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id);
			ALTER TABLE "PmTransmittalItem" ADD CONSTRAINT "PmTransmittalItem_transmittalId_fkey" FOREIGN KEY ("transmittalId") REFERENCES "PmTransmittal"(id);
			ALTER TABLE "PmTransmittalItem" ADD CONSTRAINT "PmTransmittalItem_revisionId_fkey" FOREIGN KEY ("revisionId") REFERENCES "PmDrawingRev"(id);
		`,
		},
		{
			// 🦺 (12-12) مركز القيادة ← سجل السلامة: حوادث وملاحظات، وإجراءاتها التصحيحية، وأحاديث التوعية (بلا غرامات).
			Version: "0586_command_safety",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmSafetyAction" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"eventId" text NOT NULL,
	"action" text NOT NULL,
	"owner" text NOT NULL,
	"dueOn" date NOT NULL,
	"doneOn" date,
	"doneById" text,
	"doneNote" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text
);
			CREATE TABLE IF NOT EXISTS "PmSafetyEvent" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"seq" integer NOT NULL,
	"kind" text NOT NULL,
	"severity" text DEFAULT 'low'::text NOT NULL,
	"occurredOn" date NOT NULL,
	"place" text,
	"description" text NOT NULL,
	"immediateAction" text,
	"personName" text,
	"lostDays" integer,
	"status" text DEFAULT 'open'::text NOT NULL,
	"rootCause" text,
	"closedOn" date,
	"closedById" text,
	"closeNote" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text
);
			CREATE TABLE IF NOT EXISTS "PmSafetyTalk" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"heldOn" date NOT NULL,
	"topic" text NOT NULL,
	"attendees" integer NOT NULL,
	"leader" text NOT NULL,
	"note" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text
);
			ALTER TABLE "PmSafetyAction" ADD CONSTRAINT "PmSafetyAction_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmSafetyEvent" ADD CONSTRAINT "PmSafetyEvent_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmSafetyEvent" ADD CONSTRAINT "PmSafetyEvent_seq_key" UNIQUE ("projectId", seq);
			ALTER TABLE "PmSafetyTalk" ADD CONSTRAINT "PmSafetyTalk_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "PmSafetyAction_event_idx" ON public."PmSafetyAction" USING btree ("eventId");
			CREATE INDEX IF NOT EXISTS "PmSafetyEvent_project_idx" ON public."PmSafetyEvent" USING btree ("projectId", status);
			CREATE INDEX IF NOT EXISTS "PmSafetyTalk_project_idx" ON public."PmSafetyTalk" USING btree ("projectId", "heldOn");
			ALTER TABLE "PmSafetyAction" ADD CONSTRAINT "PmSafetyAction_text_check" CHECK (((char_length(action) >= 3) AND (char_length(action) <= 300) AND (char_length(owner) >= 2) AND (char_length(owner) <= 120)));
			ALTER TABLE "PmSafetyAction" ADD CONSTRAINT "PmSafetyAction_done_check" CHECK (((("doneOn" IS NULL) = ("doneById" IS NULL)) AND (("doneOn" IS NULL) OR ("voidedAt" IS NULL))));
			ALTER TABLE "PmSafetyAction" ADD CONSTRAINT "PmSafetyAction_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (COALESCE(char_length("voidReason"), 0) >= 3))));
			ALTER TABLE "PmSafetyEvent" ADD CONSTRAINT "PmSafetyEvent_kind_check" CHECK ((kind = ANY (ARRAY['near_miss'::text, 'unsafe_act'::text, 'unsafe_condition'::text, 'first_aid'::text, 'medical'::text, 'lost_time'::text, 'property_damage'::text, 'fire'::text, 'electrical'::text, 'environment'::text])));
			ALTER TABLE "PmSafetyEvent" ADD CONSTRAINT "PmSafetyEvent_severity_check" CHECK ((severity = ANY (ARRAY['low'::text, 'medium'::text, 'high'::text])));
			ALTER TABLE "PmSafetyEvent" ADD CONSTRAINT "PmSafetyEvent_status_check" CHECK ((status = ANY (ARRAY['open'::text, 'closed'::text])));
			ALTER TABLE "PmSafetyEvent" ADD CONSTRAINT "PmSafetyEvent_text_check" CHECK (((seq >= 1) AND (char_length(description) >= 5) AND (char_length(description) <= 2000) AND ((place IS NULL) OR (char_length(place) <= 160)) AND (("personName" IS NULL) OR (char_length("personName") <= 120))));
			ALTER TABLE "PmSafetyEvent" ADD CONSTRAINT "PmSafetyEvent_lost_check" CHECK ((("lostDays" IS NULL) OR ((kind = 'lost_time'::text) AND ("lostDays" >= 0) AND ("lostDays" <= 365))));
			ALTER TABLE "PmSafetyEvent" ADD CONSTRAINT "PmSafetyEvent_close_check" CHECK ((((status = 'open'::text) = ("closedOn" IS NULL)) AND (("closedOn" IS NULL) = ("closedById" IS NULL)) AND (("closedOn" IS NULL) OR ("closedOn" >= "occurredOn"))));
			ALTER TABLE "PmSafetyEvent" ADD CONSTRAINT "PmSafetyEvent_root_check" CHECK (((status = 'open'::text) OR (kind = ANY (ARRAY['near_miss'::text, 'unsafe_act'::text, 'unsafe_condition'::text])) OR (COALESCE(char_length("rootCause"), 0) >= 3)));
			ALTER TABLE "PmSafetyEvent" ADD CONSTRAINT "PmSafetyEvent_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (COALESCE(char_length("voidReason"), 0) >= 3))));
			ALTER TABLE "PmSafetyTalk" ADD CONSTRAINT "PmSafetyTalk_text_check" CHECK (((char_length(topic) >= 3) AND (char_length(topic) <= 200) AND (char_length(leader) >= 2) AND (char_length(leader) <= 120) AND (attendees >= 1) AND (attendees <= 500)));
			ALTER TABLE "PmSafetyTalk" ADD CONSTRAINT "PmSafetyTalk_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (COALESCE(char_length("voidReason"), 0) >= 3))));
			ALTER TABLE "PmSafetyAction" ADD CONSTRAINT "PmSafetyAction_eventId_fkey" FOREIGN KEY ("eventId") REFERENCES "PmSafetyEvent"(id);
			ALTER TABLE "PmSafetyAction" ADD CONSTRAINT "PmSafetyAction_doneById_fkey" FOREIGN KEY ("doneById") REFERENCES "Employee"(id);
			ALTER TABLE "PmSafetyAction" ADD CONSTRAINT "PmSafetyAction_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmSafetyAction" ADD CONSTRAINT "PmSafetyAction_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id);
			ALTER TABLE "PmSafetyEvent" ADD CONSTRAINT "PmSafetyEvent_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmSafetyEvent" ADD CONSTRAINT "PmSafetyEvent_closedById_fkey" FOREIGN KEY ("closedById") REFERENCES "Employee"(id);
			ALTER TABLE "PmSafetyEvent" ADD CONSTRAINT "PmSafetyEvent_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmSafetyEvent" ADD CONSTRAINT "PmSafetyEvent_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id);
			ALTER TABLE "PmSafetyTalk" ADD CONSTRAINT "PmSafetyTalk_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmSafetyTalk" ADD CONSTRAINT "PmSafetyTalk_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmSafetyTalk" ADD CONSTRAINT "PmSafetyTalk_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id);
		`,
		},
		{
			// 🔬 (12-12) مركز القيادة ← سجل الاختبارات والقياسات: القراءة مقابل الحدود، ومعايرة الجهاز، وإعادة الفاشل.
			Version: "0587_command_tests",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmTest" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"seq" integer NOT NULL,
	"kind" text NOT NULL,
	"subject" text NOT NULL,
	"unit" text,
	"minValue" numeric(14,3),
	"maxValue" numeric(14,3),
	"measured" numeric(14,3),
	"passed" boolean NOT NULL,
	"testedOn" date NOT NULL,
	"testedBy" text NOT NULL,
	"witness" text,
	"instrument" text,
	"calibratedUntil" date,
	"retestOf" text,
	"note" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text
);
			ALTER TABLE "PmTest" ADD CONSTRAINT "PmTest_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmTest" ADD CONSTRAINT "PmTest_seq_key" UNIQUE ("projectId", seq);
			CREATE INDEX IF NOT EXISTS "PmTest_project_idx" ON public."PmTest" USING btree ("projectId", "testedOn");
			CREATE INDEX IF NOT EXISTS "PmTest_retest_idx" ON public."PmTest" USING btree ("retestOf");
			ALTER TABLE "PmTest" ADD CONSTRAINT "PmTest_kind_check" CHECK ((kind = ANY (ARRAY['insulation'::text, 'earth'::text, 'voc'::text, 'isc'::text, 'rcd'::text, 'continuity'::text, 'polarity'::text, 'concrete'::text, 'pressure'::text, 'other'::text])));
			ALTER TABLE "PmTest" ADD CONSTRAINT "PmTest_text_check" CHECK (((seq >= 1) AND (char_length(subject) >= 2) AND (char_length(subject) <= 160) AND (char_length("testedBy") >= 2) AND (char_length("testedBy") <= 120) AND ((unit IS NULL) OR (char_length(unit) <= 16))));
			ALTER TABLE "PmTest" ADD CONSTRAINT "PmTest_limits_check" CHECK (((("minValue" IS NULL) OR ("maxValue" IS NULL) OR ("minValue" <= "maxValue")) AND ((measured IS NULL) = (("minValue" IS NULL) AND ("maxValue" IS NULL)))));
			ALTER TABLE "PmTest" ADD CONSTRAINT "PmTest_result_check" CHECK (((measured IS NULL) OR (passed = ((("minValue" IS NULL) OR (measured >= "minValue")) AND (("maxValue" IS NULL) OR (measured <= "maxValue"))))));
			ALTER TABLE "PmTest" ADD CONSTRAINT "PmTest_calibration_check" CHECK ((("calibratedUntil" IS NULL) OR ("calibratedUntil" >= "testedOn")));
			ALTER TABLE "PmTest" ADD CONSTRAINT "PmTest_retest_check" CHECK ((("retestOf" IS NULL) OR ("retestOf" <> id)));
			ALTER TABLE "PmTest" ADD CONSTRAINT "PmTest_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (COALESCE(char_length("voidReason"), 0) >= 3))));
			ALTER TABLE "PmTest" ADD CONSTRAINT "PmTest_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmTest" ADD CONSTRAINT "PmTest_retestOf_fkey" FOREIGN KEY ("retestOf") REFERENCES "PmTest"(id);
			ALTER TABLE "PmTest" ADD CONSTRAINT "PmTest_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmTest" ADD CONSTRAINT "PmTest_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id);
		`,
		},
		{
			// 👷 (12-12) مركز القيادة ← الفرق وتوزيعها اليومي على المواقع؛ الفرقة ما تنحجز بموقعين بنفس اليوم.
			Version: "0588_command_crews",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmCrew" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"name" text NOT NULL,
	"kind" text NOT NULL,
	"partyId" text,
	"discipline" text,
	"leader" text,
	"size" integer NOT NULL,
	"note" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"retiredAt" timestamp with time zone,
	"retiredById" text,
	"retireReason" text
);
			CREATE TABLE IF NOT EXISTS "PmCrewAssignment" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"crewId" text NOT NULL,
	"projectId" text NOT NULL,
	"workDate" date NOT NULL,
	"headcount" integer NOT NULL,
	"taskId" text,
	"note" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"cancelledAt" timestamp with time zone,
	"cancelledById" text,
	"cancelReason" text
);
			ALTER TABLE "PmCrew" ADD CONSTRAINT "PmCrew_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "PmCrew_name_active_key" ON public."PmCrew" USING btree (name) WHERE ("retiredAt" IS NULL);
			ALTER TABLE "PmCrewAssignment" ADD CONSTRAINT "PmCrewAssignment_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "PmCrewAssignment_crew_day_key" ON public."PmCrewAssignment" USING btree ("crewId", "workDate") WHERE ("cancelledAt" IS NULL);
			CREATE INDEX IF NOT EXISTS "PmCrewAssignment_project_idx" ON public."PmCrewAssignment" USING btree ("projectId", "workDate");
			ALTER TABLE "PmCrew" ADD CONSTRAINT "PmCrew_kind_check" CHECK ((kind = ANY (ARRAY['internal'::text, 'subcontractor'::text])));
			ALTER TABLE "PmCrew" ADD CONSTRAINT "PmCrew_party_check" CHECK (((kind = 'subcontractor'::text) = ("partyId" IS NOT NULL)));
			ALTER TABLE "PmCrew" ADD CONSTRAINT "PmCrew_text_check" CHECK (((char_length(name) >= 2) AND (char_length(name) <= 80) AND (size >= 1) AND (size <= 200) AND ((leader IS NULL) OR (char_length(leader) <= 120))));
			ALTER TABLE "PmCrew" ADD CONSTRAINT "PmCrew_retire_check" CHECK ((("retiredAt" IS NULL) OR (("retiredById" IS NOT NULL) AND (COALESCE(char_length("retireReason"), 0) >= 3))));
			ALTER TABLE "PmCrewAssignment" ADD CONSTRAINT "PmCrewAssignment_text_check" CHECK ((((headcount >= 1) AND (headcount <= 200)) AND ((note IS NULL) OR (char_length(note) <= 300))));
			ALTER TABLE "PmCrewAssignment" ADD CONSTRAINT "PmCrewAssignment_cancel_check" CHECK ((("cancelledAt" IS NULL) OR (("cancelledById" IS NOT NULL) AND (COALESCE(char_length("cancelReason"), 0) >= 3))));
			ALTER TABLE "PmCrew" ADD CONSTRAINT "PmCrew_partyId_fkey" FOREIGN KEY ("partyId") REFERENCES "PmParty"(id);
			ALTER TABLE "PmCrew" ADD CONSTRAINT "PmCrew_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmCrew" ADD CONSTRAINT "PmCrew_retiredById_fkey" FOREIGN KEY ("retiredById") REFERENCES "Employee"(id);
			ALTER TABLE "PmCrewAssignment" ADD CONSTRAINT "PmCrewAssignment_crewId_fkey" FOREIGN KEY ("crewId") REFERENCES "PmCrew"(id);
			ALTER TABLE "PmCrewAssignment" ADD CONSTRAINT "PmCrewAssignment_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmCrewAssignment" ADD CONSTRAINT "PmCrewAssignment_taskId_fkey" FOREIGN KEY ("taskId") REFERENCES "PmTask"(id);
			ALTER TABLE "PmCrewAssignment" ADD CONSTRAINT "PmCrewAssignment_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmCrewAssignment" ADD CONSTRAINT "PmCrewAssignment_cancelledById_fkey" FOREIGN KEY ("cancelledById") REFERENCES "Employee"(id);
		`,
		},
		{
			// 🗓️ (12-12) مركز القيادة ← التقرير الأسبوعي للزبون: صورة أرقام محفوظة عند الإصدار، تقرير واحد لكل أسبوع.
			Version: "0589_command_weekly_reports",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmWeeklyReport" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"seq" integer NOT NULL,
	"weekStart" date NOT NULL,
	"actualPct" numeric(5,2) NOT NULL,
	"plannedPct" numeric(5,2) NOT NULL,
	"snapshot" jsonb NOT NULL,
	"summary" text NOT NULL,
	"issues" text,
	"nextWeek" text,
	"sentTo" text,
	"issuedOn" date NOT NULL,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text
);
			ALTER TABLE "PmWeeklyReport" ADD CONSTRAINT "PmWeeklyReport_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmWeeklyReport" ADD CONSTRAINT "PmWeeklyReport_seq_key" UNIQUE ("projectId", seq);
			CREATE UNIQUE INDEX IF NOT EXISTS "PmWeeklyReport_week_key" ON public."PmWeeklyReport" USING btree ("projectId", "weekStart") WHERE ("voidedAt" IS NULL);
			ALTER TABLE "PmWeeklyReport" ADD CONSTRAINT "PmWeeklyReport_text_check" CHECK (((seq >= 1) AND (char_length(summary) >= 10) AND (char_length(summary) <= 3000) AND ((issues IS NULL) OR (char_length(issues) <= 3000)) AND (("nextWeek" IS NULL) OR (char_length("nextWeek") <= 3000)) AND (("sentTo" IS NULL) OR (char_length("sentTo") <= 160))));
			ALTER TABLE "PmWeeklyReport" ADD CONSTRAINT "PmWeeklyReport_pct_check" CHECK (((("actualPct" >= (0)::numeric) AND ("actualPct" <= (100)::numeric)) AND (("plannedPct" >= (0)::numeric) AND ("plannedPct" <= (100)::numeric))));
			ALTER TABLE "PmWeeklyReport" ADD CONSTRAINT "PmWeeklyReport_week_check" CHECK (((EXTRACT(dow FROM "weekStart") = (6)::numeric) AND ("issuedOn" >= "weekStart")));
			ALTER TABLE "PmWeeklyReport" ADD CONSTRAINT "PmWeeklyReport_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (COALESCE(char_length("voidReason"), 0) >= 3))));
			ALTER TABLE "PmWeeklyReport" ADD CONSTRAINT "PmWeeklyReport_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmWeeklyReport" ADD CONSTRAINT "PmWeeklyReport_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmWeeklyReport" ADD CONSTRAINT "PmWeeklyReport_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id);
		`,
		},
		{
			// (دازاي 12-11) بنود «أنا» بالصلاحية: كل موظف موجود (غير المالك) ياخذ ما يظهر له اليوم بالضبط —
			// البند يظهر إذا انمنح وكانت شاشته مسموحة لدوره. والموظف الجديد ياخذ نفس الافتراضي (model.MeMenuDefaults).
			Version: "0600_data_me_menu_permissions",
			SQL: `
			INSERT INTO "Permission" (id, name, label) VALUES
				(gen_random_uuid()::text, 'me_field_tasks', 'أنا: مهام الميدان'),
				(gen_random_uuid()::text, 'me_handovers', 'أنا: حجوزاتي المسلَّمة'),
				(gen_random_uuid()::text, 'me_handover_invoices', 'أنا: فواتير حجوزاتي المرحَّلة'),
				(gen_random_uuid()::text, 'me_paperwork', 'أنا: أوراق حجوزاتي السابقة'),
				(gen_random_uuid()::text, 'me_service_invoice', 'أنا: فاتورة خدمة'),
				(gen_random_uuid()::text, 'me_my_work', 'أنا: مهامي وإنجازاتي'),
				(gen_random_uuid()::text, 'me_service_report', 'أنا: تقرير خدمة'),
				(gen_random_uuid()::text, 'me_tool_custody', 'أنا: عهدة الأدوات'),
				(gen_random_uuid()::text, 'me_my_inventory', 'أنا: جرد عهدتي'),
				(gen_random_uuid()::text, 'me_attendance', 'أنا: دوامي'),
				(gen_random_uuid()::text, 'me_leaves', 'أنا: الإجازات'),
				(gen_random_uuid()::text, 'me_remote_hours', 'أنا: ساعات العمل من المنزل'),
				(gen_random_uuid()::text, 'me_assigned_projects', 'أنا: المشاريع الموجَّهة إليّ'),
				(gen_random_uuid()::text, 'me_tech_projects', 'أنا: مشاريعي'),
				(gen_random_uuid()::text, 'me_expenses', 'أنا: مصاريفي'),
				(gen_random_uuid()::text, 'me_my_position', 'أنا: منصبي'),
				(gen_random_uuid()::text, 'me_my_rating', 'أنا: تقييمي'),
				(gen_random_uuid()::text, 'me_manager_requests', 'أنا: طلب إلى المدير'),
				(gen_random_uuid()::text, 'me_gps_board', 'أنا: لوحة الـGPS الخاصة بي'),
				(gen_random_uuid()::text, 'me_car_wash', 'أنا: غسل السيارات')
			ON CONFLICT (name) DO NOTHING;
			INSERT INTO "EmployeePermission" (id, "employeeId", "permissionId")
			SELECT gen_random_uuid()::text, e.id, p.id
			FROM "Employee" e CROSS JOIN "Permission" p
			WHERE e.role::text <> 'OWNER' AND p.name IN ('me_field_tasks', 'me_handovers', 'me_handover_invoices', 'me_paperwork', 'me_service_invoice', 'me_my_work', 'me_service_report', 'me_tool_custody', 'me_my_inventory', 'me_attendance', 'me_leaves', 'me_remote_hours', 'me_assigned_projects', 'me_tech_projects', 'me_expenses', 'me_my_position', 'me_my_rating', 'me_manager_requests', 'me_gps_board', 'me_car_wash')
			  -- «دوامي» و«تقييمي» بالقائمة للمدير والمراقب فقط (للباقين بالملف الشخصي منذ 11-28) — model.MeMenuDefaults
			  AND (p.name NOT IN ('me_attendance', 'me_my_rating') OR e.role::text IN ('ADMIN', 'MONITOR'))
			  AND NOT EXISTS (SELECT 1 FROM "EmployeePermission" x WHERE x."employeeId" = e.id AND x."permissionId" = p.id);
		`,
		},
		{
			Version: "0601_stock_balance",
			SQL: `
			CREATE TABLE IF NOT EXISTS "StockLocation" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"name" text NOT NULL,
	"active" boolean DEFAULT true NOT NULL,
	"reason" text,
	"createdById" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "StockMinimum" (
	"productId" text NOT NULL,
	"minQty" numeric(14,2) DEFAULT 0 NOT NULL,
	"notifiedOn" date,
	"setById" text,
	"setAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "StockMove" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"productId" text NOT NULL,
	"locationId" text NOT NULL,
	"qty" numeric(14,2) NOT NULL,
	"kind" text NOT NULL,
	"target" text,
	"bookingId" text,
	"employeeId" text,
	"ref" text,
	"transferId" text,
	"unitCost" bigint,
	"reason" text,
	"byId" text NOT NULL,
	"at" timestamp with time zone DEFAULT now() NOT NULL
);
			SET check_function_bodies = off;
			CREATE OR REPLACE FUNCTION public.stock_location_guard()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
	IF TG_OP = 'DELETE' THEN
		RAISE EXCEPTION 'الموقع لا يُحذف — أوقفه بسبب';
	END IF;
	IF OLD.active AND NOT NEW.active AND EXISTS (
		SELECT 1 FROM "StockMove" WHERE "locationId" = NEW.id GROUP BY "productId" HAVING sum(qty) <> 0) THEN
		RAISE EXCEPTION 'في هذا الموقع رصيد — انقله أولاً ثم أوقفه';
	END IF;
	RETURN NEW;
END $function$
;
			CREATE OR REPLACE FUNCTION public.stock_move_guard()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
DECLARE bal numeric;
BEGIN
	IF TG_OP <> 'INSERT' THEN
		RAISE EXCEPTION 'حركة المخزن لا تُعدَّل ولا تُحذف — سجّل تسوية بسبب';
	END IF;
	PERFORM 1 FROM "Product" WHERE id = NEW."productId" FOR UPDATE;
	SELECT COALESCE(sum(qty), 0) + NEW.qty INTO bal FROM "StockMove"
		WHERE "productId" = NEW."productId" AND "locationId" = NEW."locationId";
	IF bal < 0 THEN
		RAISE EXCEPTION 'الرصيد في هذا الموقع لا يكفي';
	END IF;
	RETURN NEW;
END $function$
;
			RESET check_function_bodies;
			ALTER TABLE "StockLocation" ADD CONSTRAINT "StockLocation_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "StockLocation_name_active" ON public."StockLocation" USING btree (name) WHERE active;
			ALTER TABLE "StockMinimum" ADD CONSTRAINT "StockMinimum_pkey" PRIMARY KEY ("productId");
			ALTER TABLE "StockMove" ADD CONSTRAINT "StockMove_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "StockMove_balance_idx" ON public."StockMove" USING btree ("productId", "locationId");
			CREATE INDEX IF NOT EXISTS "StockMove_at_idx" ON public."StockMove" USING btree (at DESC);
			ALTER TABLE "StockLocation" ADD CONSTRAINT "StockLocation_name_check" CHECK (((length(btrim(name)) >= 2) AND (length(btrim(name)) <= 80)));
			ALTER TABLE "StockLocation" ADD CONSTRAINT "StockLocation_reason_check" CHECK ((active OR (length(btrim(COALESCE(reason, ''::text))) >= 3)));
			ALTER TABLE "StockMinimum" ADD CONSTRAINT "StockMinimum_minQty_check" CHECK (("minQty" >= (0)::numeric));
			ALTER TABLE "StockMove" ADD CONSTRAINT "StockMove_qty_check" CHECK ((qty <> (0)::numeric));
			ALTER TABLE "StockMove" ADD CONSTRAINT "StockMove_kind_check" CHECK ((kind = ANY (ARRAY['receive'::text, 'issue'::text, 'return'::text, 'transfer_out'::text, 'transfer_in'::text, 'adjust'::text])));
			ALTER TABLE "StockMove" ADD CONSTRAINT "StockMove_target_check" CHECK ((target = ANY (ARRAY['booking'::text, 'project'::text, 'employee'::text, 'other'::text])));
			ALTER TABLE "StockMove" ADD CONSTRAINT "StockMove_sign_check" CHECK ((((kind = ANY (ARRAY['receive'::text, 'return'::text, 'transfer_in'::text])) AND (qty > (0)::numeric)) OR ((kind = ANY (ARRAY['issue'::text, 'transfer_out'::text])) AND (qty < (0)::numeric)) OR (kind = 'adjust'::text)));
			ALTER TABLE "StockMove" ADD CONSTRAINT "StockMove_adjust_reason_check" CHECK (((kind <> 'adjust'::text) OR (length(btrim(COALESCE(reason, ''::text))) >= 3)));
			ALTER TABLE "StockMove" ADD CONSTRAINT "StockMove_transfer_check" CHECK (((kind = ANY (ARRAY['transfer_out'::text, 'transfer_in'::text])) = ("transferId" IS NOT NULL)));
			ALTER TABLE "StockMove" ADD CONSTRAINT "StockMove_issue_target_check" CHECK (((kind = 'issue'::text) = (target IS NOT NULL)));
			ALTER TABLE "StockMove" ADD CONSTRAINT "StockMove_booking_check" CHECK (((target IS DISTINCT FROM 'booking'::text) OR ("bookingId" IS NOT NULL)));
			ALTER TABLE "StockMove" ADD CONSTRAINT "StockMove_employee_check" CHECK (((target IS DISTINCT FROM 'employee'::text) OR ("employeeId" IS NOT NULL)));
			ALTER TABLE "StockMove" ADD CONSTRAINT "StockMove_ref_check" CHECK (((target IS NULL) OR (target = ANY (ARRAY['booking'::text, 'employee'::text])) OR (length(btrim(COALESCE(ref, ''::text))) >= 2)));
			ALTER TABLE "StockMove" ADD CONSTRAINT "StockMove_unitCost_check" CHECK ((("unitCost" IS NULL) OR ("unitCost" >= 0)));
			ALTER TABLE "StockLocation" ADD CONSTRAINT "StockLocation_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "StockMinimum" ADD CONSTRAINT "StockMinimum_productId_fkey" FOREIGN KEY ("productId") REFERENCES "Product"(id) ON DELETE CASCADE;
			ALTER TABLE "StockMinimum" ADD CONSTRAINT "StockMinimum_setById_fkey" FOREIGN KEY ("setById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "StockMove" ADD CONSTRAINT "StockMove_productId_fkey" FOREIGN KEY ("productId") REFERENCES "Product"(id);
			ALTER TABLE "StockMove" ADD CONSTRAINT "StockMove_locationId_fkey" FOREIGN KEY ("locationId") REFERENCES "StockLocation"(id);
			ALTER TABLE "StockMove" ADD CONSTRAINT "StockMove_bookingId_fkey" FOREIGN KEY ("bookingId") REFERENCES "Booking"(id);
			ALTER TABLE "StockMove" ADD CONSTRAINT "StockMove_employeeId_fkey" FOREIGN KEY ("employeeId") REFERENCES "Employee"(id);
			ALTER TABLE "StockMove" ADD CONSTRAINT "StockMove_byId_fkey" FOREIGN KEY ("byId") REFERENCES "Employee"(id);
			CREATE TRIGGER stock_location_guard BEFORE DELETE OR UPDATE ON public."StockLocation" FOR EACH ROW EXECUTE FUNCTION stock_location_guard();
			CREATE TRIGGER stock_move_guard BEFORE INSERT OR DELETE OR UPDATE ON public."StockMove" FOR EACH ROW EXECUTE FUNCTION stock_move_guard();
		`,
		},
		{
			// (المرحلة ٧ — 12-11) المخزن بالرصيد: الموقع الرئيسي يبدأ موجوداً (INVENTORY ٢.٣ بـv2).
			Version: "0602_data_stock_main_location",
			SQL: `
			INSERT INTO "StockLocation" (name)
			SELECT 'المخزن الرئيسي' WHERE NOT EXISTS (SELECT 1 FROM "StockLocation");
		`,
		},
		{
			Version: "0603_command_material_requests",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmMaterialIssue" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"requestId" text NOT NULL,
	"seq" integer NOT NULL,
	"locationId" text NOT NULL,
	"issuedOn" date NOT NULL,
	"costId" text,
	"receivedOn" date,
	"receivedBy" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text
);
			CREATE TABLE IF NOT EXISTS "PmMaterialIssueLine" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"issueId" text NOT NULL,
	"lineId" text NOT NULL,
	"qty" numeric(14,2) NOT NULL,
	"unitCost" numeric(14,0),
	"moveId" text NOT NULL,
	"returnMoveId" text
);
			CREATE TABLE IF NOT EXISTS "PmMaterialRequest" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"projectId" text NOT NULL,
	"seq" integer NOT NULL,
	"neededBy" date NOT NULL,
	"note" text,
	"status" text DEFAULT 'submitted'::text NOT NULL,
	"decidedById" text,
	"decidedOn" date,
	"decisionNote" text,
	"closedAt" timestamp with time zone,
	"closedById" text,
	"closeNote" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "PmMaterialRequestLine" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"requestId" text NOT NULL,
	"productId" text NOT NULL,
	"qty" numeric(14,2) NOT NULL,
	"approvedQty" numeric(14,2),
	"note" text
);
			ALTER TABLE "PmMaterialIssue" ADD CONSTRAINT "PmMaterialIssue_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmMaterialIssue" ADD CONSTRAINT "PmMaterialIssue_seq_key" UNIQUE ("requestId", seq);
			ALTER TABLE "PmMaterialIssueLine" ADD CONSTRAINT "PmMaterialIssueLine_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmMaterialIssueLine" ADD CONSTRAINT "PmMaterialIssueLine_line_key" UNIQUE ("issueId", "lineId");
			ALTER TABLE "PmMaterialRequest" ADD CONSTRAINT "PmMaterialRequest_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmMaterialRequest" ADD CONSTRAINT "PmMaterialRequest_seq_key" UNIQUE ("projectId", seq);
			ALTER TABLE "PmMaterialRequestLine" ADD CONSTRAINT "PmMaterialRequestLine_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmMaterialRequestLine" ADD CONSTRAINT "PmMaterialRequestLine_product_key" UNIQUE ("requestId", "productId");
			CREATE INDEX IF NOT EXISTS "PmMaterialRequest_open_idx" ON public."PmMaterialRequest" USING btree (status, "neededBy");
			ALTER TABLE "PmMaterialIssue" ADD CONSTRAINT "PmMaterialIssue_receive_check" CHECK (((("receivedOn" IS NULL) OR ("receivedOn" >= "issuedOn")) AND (("receivedBy" IS NULL) OR (("receivedOn" IS NOT NULL) AND (char_length("receivedBy") <= 120)))));
			ALTER TABLE "PmMaterialIssue" ADD CONSTRAINT "PmMaterialIssue_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND ("receivedOn" IS NULL) AND (COALESCE(char_length("voidReason"), 0) >= 3))));
			ALTER TABLE "PmMaterialIssueLine" ADD CONSTRAINT "PmMaterialIssueLine_qty_check" CHECK (((qty > (0)::numeric) AND (("unitCost" IS NULL) OR ("unitCost" >= (0)::numeric))));
			ALTER TABLE "PmMaterialRequest" ADD CONSTRAINT "PmMaterialRequest_status_check" CHECK ((status = ANY (ARRAY['submitted'::text, 'approved'::text, 'rejected'::text, 'cancelled'::text, 'closed'::text])));
			ALTER TABLE "PmMaterialRequest" ADD CONSTRAINT "PmMaterialRequest_text_check" CHECK (((seq >= 1) AND ((note IS NULL) OR (char_length(note) <= 500)) AND (("decisionNote" IS NULL) OR (char_length("decisionNote") <= 500)) AND (("closeNote" IS NULL) OR (char_length("closeNote") <= 500))));
			ALTER TABLE "PmMaterialRequest" ADD CONSTRAINT "PmMaterialRequest_decide_check" CHECK ((((status = 'cancelled'::text) OR ((status = 'submitted'::text) = ("decidedOn" IS NULL))) AND (("decidedOn" IS NULL) = ("decidedById" IS NULL))));
			ALTER TABLE "PmMaterialRequest" ADD CONSTRAINT "PmMaterialRequest_reject_check" CHECK (((status <> 'rejected'::text) OR (COALESCE(char_length("decisionNote"), 0) >= 3)));
			ALTER TABLE "PmMaterialRequest" ADD CONSTRAINT "PmMaterialRequest_close_check" CHECK ((((status = ANY (ARRAY['cancelled'::text, 'closed'::text])) = ("closedAt" IS NOT NULL)) AND (("closedAt" IS NULL) = ("closedById" IS NULL)) AND ((status <> 'cancelled'::text) OR (COALESCE(char_length("closeNote"), 0) >= 3))));
			ALTER TABLE "PmMaterialRequestLine" ADD CONSTRAINT "PmMaterialRequestLine_qty_check" CHECK (((qty > (0)::numeric) AND (("approvedQty" IS NULL) OR ("approvedQty" >= (0)::numeric)) AND ((note IS NULL) OR (char_length(note) <= 200))));
			ALTER TABLE "PmMaterialIssue" ADD CONSTRAINT "PmMaterialIssue_requestId_fkey" FOREIGN KEY ("requestId") REFERENCES "PmMaterialRequest"(id);
			ALTER TABLE "PmMaterialIssue" ADD CONSTRAINT "PmMaterialIssue_locationId_fkey" FOREIGN KEY ("locationId") REFERENCES "StockLocation"(id);
			ALTER TABLE "PmMaterialIssue" ADD CONSTRAINT "PmMaterialIssue_costId_fkey" FOREIGN KEY ("costId") REFERENCES "PmCost"(id);
			ALTER TABLE "PmMaterialIssue" ADD CONSTRAINT "PmMaterialIssue_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmMaterialIssue" ADD CONSTRAINT "PmMaterialIssue_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id);
			ALTER TABLE "PmMaterialIssueLine" ADD CONSTRAINT "PmMaterialIssueLine_issueId_fkey" FOREIGN KEY ("issueId") REFERENCES "PmMaterialIssue"(id);
			ALTER TABLE "PmMaterialIssueLine" ADD CONSTRAINT "PmMaterialIssueLine_lineId_fkey" FOREIGN KEY ("lineId") REFERENCES "PmMaterialRequestLine"(id);
			ALTER TABLE "PmMaterialIssueLine" ADD CONSTRAINT "PmMaterialIssueLine_moveId_fkey" FOREIGN KEY ("moveId") REFERENCES "StockMove"(id);
			ALTER TABLE "PmMaterialIssueLine" ADD CONSTRAINT "PmMaterialIssueLine_returnMoveId_fkey" FOREIGN KEY ("returnMoveId") REFERENCES "StockMove"(id);
			ALTER TABLE "PmMaterialRequest" ADD CONSTRAINT "PmMaterialRequest_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmMaterialRequest" ADD CONSTRAINT "PmMaterialRequest_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmMaterialRequest" ADD CONSTRAINT "PmMaterialRequest_decidedById_fkey" FOREIGN KEY ("decidedById") REFERENCES "Employee"(id);
			ALTER TABLE "PmMaterialRequest" ADD CONSTRAINT "PmMaterialRequest_closedById_fkey" FOREIGN KEY ("closedById") REFERENCES "Employee"(id);
			ALTER TABLE "PmMaterialRequestLine" ADD CONSTRAINT "PmMaterialRequestLine_requestId_fkey" FOREIGN KEY ("requestId") REFERENCES "PmMaterialRequest"(id);
			ALTER TABLE "PmMaterialRequestLine" ADD CONSTRAINT "PmMaterialRequestLine_productId_fkey" FOREIGN KEY ("productId") REFERENCES "Product"(id);
		`,
		},
		{
			Version: "0604_command_purchase_orders",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmPurchaseOrder" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"seq" integer NOT NULL,
	"partyId" text NOT NULL,
	"projectId" text,
	"requestId" text,
	"locationId" text NOT NULL,
	"orderedOn" date NOT NULL,
	"expectedOn" date,
	"note" text,
	"status" text DEFAULT 'ordered'::text NOT NULL,
	"closedAt" timestamp with time zone,
	"closedById" text,
	"closeNote" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "PmPurchaseOrderLine" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"orderId" text NOT NULL,
	"productId" text NOT NULL,
	"qty" numeric(14,2) NOT NULL,
	"unitPrice" numeric(14,0) NOT NULL
);
			CREATE TABLE IF NOT EXISTS "PmPurchaseReceipt" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"orderId" text NOT NULL,
	"seq" integer NOT NULL,
	"locationId" text NOT NULL,
	"receivedOn" date NOT NULL,
	"note" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text
);
			CREATE TABLE IF NOT EXISTS "PmPurchaseReceiptLine" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"receiptId" text NOT NULL,
	"lineId" text NOT NULL,
	"qty" numeric(14,2) NOT NULL,
	"moveId" text NOT NULL,
	"reverseMoveId" text
);
			ALTER TABLE "PmPurchaseOrder" ADD CONSTRAINT "PmPurchaseOrder_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmPurchaseOrder" ADD CONSTRAINT "PmPurchaseOrder_seq_key" UNIQUE (seq);
			ALTER TABLE "PmPurchaseOrderLine" ADD CONSTRAINT "PmPurchaseOrderLine_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmPurchaseOrderLine" ADD CONSTRAINT "PmPurchaseOrderLine_product_key" UNIQUE ("orderId", "productId");
			ALTER TABLE "PmPurchaseReceipt" ADD CONSTRAINT "PmPurchaseReceipt_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmPurchaseReceipt" ADD CONSTRAINT "PmPurchaseReceipt_seq_key" UNIQUE ("orderId", seq);
			ALTER TABLE "PmPurchaseReceiptLine" ADD CONSTRAINT "PmPurchaseReceiptLine_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmPurchaseReceiptLine" ADD CONSTRAINT "PmPurchaseReceiptLine_line_key" UNIQUE ("receiptId", "lineId");
			CREATE INDEX IF NOT EXISTS "PmPurchaseOrder_open_idx" ON public."PmPurchaseOrder" USING btree (status, "expectedOn");
			CREATE INDEX IF NOT EXISTS "PmPurchaseOrder_project_idx" ON public."PmPurchaseOrder" USING btree ("projectId");
			ALTER TABLE "PmPurchaseOrder" ADD CONSTRAINT "PmPurchaseOrder_status_check" CHECK ((status = ANY (ARRAY['ordered'::text, 'closed'::text, 'cancelled'::text])));
			ALTER TABLE "PmPurchaseOrder" ADD CONSTRAINT "PmPurchaseOrder_text_check" CHECK (((seq >= 1) AND ((note IS NULL) OR (char_length(note) <= 500)) AND (("closeNote" IS NULL) OR (char_length("closeNote") <= 500)) AND (("expectedOn" IS NULL) OR ("expectedOn" >= "orderedOn")) AND (("requestId" IS NULL) OR ("projectId" IS NOT NULL))));
			ALTER TABLE "PmPurchaseOrder" ADD CONSTRAINT "PmPurchaseOrder_close_check" CHECK ((((status = 'ordered'::text) = ("closedAt" IS NULL)) AND (("closedAt" IS NULL) = ("closedById" IS NULL)) AND ((status <> 'cancelled'::text) OR (COALESCE(char_length("closeNote"), 0) >= 3))));
			ALTER TABLE "PmPurchaseOrderLine" ADD CONSTRAINT "PmPurchaseOrderLine_qty_check" CHECK (((qty > (0)::numeric) AND ("unitPrice" >= (0)::numeric)));
			ALTER TABLE "PmPurchaseReceipt" ADD CONSTRAINT "PmPurchaseReceipt_text_check" CHECK (((seq >= 1) AND ((note IS NULL) OR (char_length(note) <= 500))));
			ALTER TABLE "PmPurchaseReceipt" ADD CONSTRAINT "PmPurchaseReceipt_void_check" CHECK ((("voidedAt" IS NULL) OR (("voidedById" IS NOT NULL) AND (COALESCE(char_length("voidReason"), 0) >= 3))));
			ALTER TABLE "PmPurchaseReceiptLine" ADD CONSTRAINT "PmPurchaseReceiptLine_qty_check" CHECK ((qty > (0)::numeric));
			ALTER TABLE "PmPurchaseOrder" ADD CONSTRAINT "PmPurchaseOrder_partyId_fkey" FOREIGN KEY ("partyId") REFERENCES "PmParty"(id);
			ALTER TABLE "PmPurchaseOrder" ADD CONSTRAINT "PmPurchaseOrder_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmPurchaseOrder" ADD CONSTRAINT "PmPurchaseOrder_requestId_fkey" FOREIGN KEY ("requestId") REFERENCES "PmMaterialRequest"(id);
			ALTER TABLE "PmPurchaseOrder" ADD CONSTRAINT "PmPurchaseOrder_locationId_fkey" FOREIGN KEY ("locationId") REFERENCES "StockLocation"(id);
			ALTER TABLE "PmPurchaseOrder" ADD CONSTRAINT "PmPurchaseOrder_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmPurchaseOrder" ADD CONSTRAINT "PmPurchaseOrder_closedById_fkey" FOREIGN KEY ("closedById") REFERENCES "Employee"(id);
			ALTER TABLE "PmPurchaseOrderLine" ADD CONSTRAINT "PmPurchaseOrderLine_orderId_fkey" FOREIGN KEY ("orderId") REFERENCES "PmPurchaseOrder"(id);
			ALTER TABLE "PmPurchaseOrderLine" ADD CONSTRAINT "PmPurchaseOrderLine_productId_fkey" FOREIGN KEY ("productId") REFERENCES "Product"(id);
			ALTER TABLE "PmPurchaseReceipt" ADD CONSTRAINT "PmPurchaseReceipt_orderId_fkey" FOREIGN KEY ("orderId") REFERENCES "PmPurchaseOrder"(id);
			ALTER TABLE "PmPurchaseReceipt" ADD CONSTRAINT "PmPurchaseReceipt_locationId_fkey" FOREIGN KEY ("locationId") REFERENCES "StockLocation"(id);
			ALTER TABLE "PmPurchaseReceipt" ADD CONSTRAINT "PmPurchaseReceipt_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmPurchaseReceipt" ADD CONSTRAINT "PmPurchaseReceipt_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id);
			ALTER TABLE "PmPurchaseReceiptLine" ADD CONSTRAINT "PmPurchaseReceiptLine_receiptId_fkey" FOREIGN KEY ("receiptId") REFERENCES "PmPurchaseReceipt"(id);
			ALTER TABLE "PmPurchaseReceiptLine" ADD CONSTRAINT "PmPurchaseReceiptLine_lineId_fkey" FOREIGN KEY ("lineId") REFERENCES "PmPurchaseOrderLine"(id);
			ALTER TABLE "PmPurchaseReceiptLine" ADD CONSTRAINT "PmPurchaseReceiptLine_moveId_fkey" FOREIGN KEY ("moveId") REFERENCES "StockMove"(id);
			ALTER TABLE "PmPurchaseReceiptLine" ADD CONSTRAINT "PmPurchaseReceiptLine_reverseMoveId_fkey" FOREIGN KEY ("reverseMoveId") REFERENCES "StockMove"(id);
		`,
		},
		{
			Version: "0605_approvals",
			SQL: `
			CREATE TABLE IF NOT EXISTS "ApprovalRequest" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"flow" text NOT NULL,
	"subjectType" text NOT NULL,
	"subjectId" text NOT NULL,
	"title" text NOT NULL,
	"link" text,
	"amount" bigint,
	"requestedById" text NOT NULL,
	"status" text DEFAULT 'pending'::text NOT NULL,
	"stepNo" integer DEFAULT 1 NOT NULL,
	"stepDivisionId" text,
	"stepUnitId" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"decidedAt" timestamp with time zone,
	"decidedById" text
);
			CREATE TABLE IF NOT EXISTS "ApprovalStep" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"requestId" text NOT NULL,
	"stepNo" integer NOT NULL,
	"divisionId" text,
	"unitId" text,
	"event" text NOT NULL,
	"actorId" text,
	"note" text,
	"at" timestamp with time zone DEFAULT clock_timestamp() NOT NULL
);
			SET check_function_bodies = off;
			CREATE OR REPLACE FUNCTION public.approval_request_guard()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
	IF TG_OP = 'DELETE' THEN
		RAISE EXCEPTION 'طلب الموافقة لا يُحذف — اسحبه أو ارفضه';
	END IF;
	IF OLD.status <> 'pending' THEN
		RAISE EXCEPTION 'طلب الموافقة مُغلق ولا يتغيّر';
	END IF;
	IF (NEW.flow, NEW."subjectType", NEW."subjectId", NEW.title, NEW.link, NEW.amount, NEW."requestedById", NEW."createdAt")
		IS DISTINCT FROM (OLD.flow, OLD."subjectType", OLD."subjectId", OLD.title, OLD.link, OLD.amount, OLD."requestedById", OLD."createdAt") THEN
		RAISE EXCEPTION 'تفاصيل طلب الموافقة لا تُعدَّل — اسحبه وافتح غيره';
	END IF;
	RETURN NEW;
END $function$
;
			CREATE OR REPLACE FUNCTION public.approval_step_append_only()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
	RAISE EXCEPTION 'خطوات طلب الموافقة تُضاف فقط';
END $function$
;
			RESET check_function_bodies;
			ALTER TABLE "ApprovalRequest" ADD CONSTRAINT "ApprovalRequest_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "ApprovalRequest_one_open" ON public."ApprovalRequest" USING btree (flow, "subjectType", "subjectId") WHERE (status = 'pending'::text);
			ALTER TABLE "ApprovalStep" ADD CONSTRAINT "ApprovalStep_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "ApprovalRequest_pending_step" ON public."ApprovalRequest" USING btree ("stepDivisionId", "stepUnitId") WHERE (status = 'pending'::text);
			CREATE INDEX IF NOT EXISTS "ApprovalRequest_by_requester" ON public."ApprovalRequest" USING btree ("requestedById", "createdAt" DESC);
			CREATE INDEX IF NOT EXISTS "ApprovalStep_request" ON public."ApprovalStep" USING btree ("requestId", at);
			ALTER TABLE "ApprovalRequest" ADD CONSTRAINT "ApprovalRequest_flow_check" CHECK ((flow ~ '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$'::text));
			ALTER TABLE "ApprovalRequest" ADD CONSTRAINT "ApprovalRequest_title_check" CHECK (((length(btrim(title)) >= 2) AND (length(btrim(title)) <= 160)));
			ALTER TABLE "ApprovalRequest" ADD CONSTRAINT "ApprovalRequest_amount_check" CHECK (((amount IS NULL) OR (amount >= 0)));
			ALTER TABLE "ApprovalRequest" ADD CONSTRAINT "ApprovalRequest_status_check" CHECK ((status = ANY (ARRAY['pending'::text, 'approved'::text, 'rejected'::text, 'withdrawn'::text])));
			ALTER TABLE "ApprovalRequest" ADD CONSTRAINT "ApprovalRequest_decided_check" CHECK (((status = 'pending'::text) = ("decidedAt" IS NULL)));
			ALTER TABLE "ApprovalStep" ADD CONSTRAINT "ApprovalStep_event_check" CHECK ((event = ANY (ARRAY['opened'::text, 'assigned'::text, 'skipped'::text, 'raised'::text, 'approved'::text, 'rejected'::text, 'withdrawn'::text])));
			ALTER TABLE "ApprovalStep" ADD CONSTRAINT "ApprovalStep_note_check" CHECK (((note IS NULL) OR (length(note) <= 1000)));
			ALTER TABLE "ApprovalRequest" ADD CONSTRAINT "ApprovalRequest_requestedById_fkey" FOREIGN KEY ("requestedById") REFERENCES "Employee"(id);
			ALTER TABLE "ApprovalRequest" ADD CONSTRAINT "ApprovalRequest_decidedById_fkey" FOREIGN KEY ("decidedById") REFERENCES "Employee"(id);
			ALTER TABLE "ApprovalStep" ADD CONSTRAINT "ApprovalStep_requestId_fkey" FOREIGN KEY ("requestId") REFERENCES "ApprovalRequest"(id);
			ALTER TABLE "ApprovalStep" ADD CONSTRAINT "ApprovalStep_actorId_fkey" FOREIGN KEY ("actorId") REFERENCES "Employee"(id);
			CREATE TRIGGER approval_request_guard BEFORE DELETE OR UPDATE ON public."ApprovalRequest" FOR EACH ROW EXECUTE FUNCTION approval_request_guard();
			CREATE TRIGGER approval_step_append_only BEFORE DELETE OR UPDATE ON public."ApprovalStep" FOR EACH ROW EXECUTE FUNCTION approval_step_append_only();
		`,
		},
		{
			Version: "0606_deduction_rules",
			SQL: `
			CREATE TABLE IF NOT EXISTS "Deduction" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"ruleId" text NOT NULL,
	"employeeId" text NOT NULL,
	"month" date NOT NULL,
	"amount" bigint NOT NULL,
	"reason" text NOT NULL,
	"evidence" jsonb DEFAULT '[]'::jsonb NOT NULL,
	"evidenceKey" text NOT NULL,
	"status" text DEFAULT 'pending'::text NOT NULL,
	"approver" text NOT NULL,
	"decidedById" text,
	"decidedAt" timestamp with time zone,
	"decisionNote" text,
	"objectionUntil" timestamp with time zone,
	"objectionText" text,
	"objectedAt" timestamp with time zone,
	"objectionDecidedById" text,
	"objectionDecidedAt" timestamp with time zone,
	"objectionNote" text,
	"finalAt" timestamp with time zone,
	"createdById" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "DeductionRule" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"title" text NOT NULL,
	"trigger" text NOT NULL,
	"threshold" integer,
	"amountKind" text DEFAULT 'fixed'::text NOT NULL,
	"amount" numeric(14,2) NOT NULL,
	"approver" text DEFAULT 'monitor'::text NOT NULL,
	"active" boolean DEFAULT false NOT NULL,
	"activatedAt" timestamp with time zone,
	"note" text,
	"createdById" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			CREATE TABLE IF NOT EXISTS "DeductionSettings" (
	"id" integer DEFAULT 1 NOT NULL,
	"monthlyCapPct" numeric(5,2) DEFAULT 10 NOT NULL,
	"monthlyCapIQD" bigint DEFAULT 100000 NOT NULL,
	"objectionDays" integer DEFAULT 7 NOT NULL,
	"updatedById" text,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			SET check_function_bodies = off;
			CREATE OR REPLACE FUNCTION public.deduction_guard()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
	IF TG_OP = 'DELETE' THEN
		RAISE EXCEPTION 'الخصم لا يُحذف — يُلغى بسبب';
	END IF;
	IF OLD.status IN ('final', 'rejected', 'cancelled') THEN
		RAISE EXCEPTION 'الخصم مُغلق ولا يتغيّر';
	END IF;
	IF (NEW."ruleId", NEW."employeeId", NEW.month, NEW.amount, NEW.reason, NEW.evidence, NEW."evidenceKey", NEW.approver, NEW."createdById", NEW."createdAt")
		IS DISTINCT FROM (OLD."ruleId", OLD."employeeId", OLD.month, OLD.amount, OLD.reason, OLD.evidence, OLD."evidenceKey", OLD.approver, OLD."createdById", OLD."createdAt") THEN
		RAISE EXCEPTION 'تفاصيل الخصم (المبلغ والسبب والدليل) لا تُعدَّل';
	END IF;
	IF NEW.status <> OLD.status AND NOT (
		(OLD.status = 'pending' AND NEW.status IN ('notified', 'rejected', 'cancelled'))
		OR (OLD.status = 'notified' AND NEW.status IN ('objected', 'final', 'cancelled'))
		OR (OLD.status = 'objected' AND NEW.status IN ('final', 'cancelled'))) THEN
		RAISE EXCEPTION 'انتقال غير مسموح لحالة الخصم: % ← %', OLD.status, NEW.status;
	END IF;
	RETURN NEW;
END $function$
;
			CREATE OR REPLACE FUNCTION public.deduction_rule_guard()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
	RAISE EXCEPTION 'قاعدة الخصم لا تُحذف — أطفئها';
END $function$
;
			RESET check_function_bodies;
			ALTER TABLE "Deduction" ADD CONSTRAINT "Deduction_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "Deduction_once" ON public."Deduction" USING btree ("ruleId", "employeeId", "evidenceKey");
			ALTER TABLE "DeductionRule" ADD CONSTRAINT "DeductionRule_pkey" PRIMARY KEY (id);
			ALTER TABLE "DeductionSettings" ADD CONSTRAINT "DeductionSettings_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "Deduction_emp_month" ON public."Deduction" USING btree ("employeeId", month);
			CREATE INDEX IF NOT EXISTS "Deduction_open" ON public."Deduction" USING btree (status) WHERE (status = ANY (ARRAY['pending'::text, 'notified'::text, 'objected'::text]));
			ALTER TABLE "Deduction" ADD CONSTRAINT "Deduction_amount_check" CHECK ((amount > 0));
			ALTER TABLE "Deduction" ADD CONSTRAINT "Deduction_reason_check" CHECK (((length(btrim(reason)) >= 3) AND (length(reason) <= 1000)));
			ALTER TABLE "Deduction" ADD CONSTRAINT "Deduction_evidence_check" CHECK ((jsonb_typeof(evidence) = 'array'::text));
			ALTER TABLE "Deduction" ADD CONSTRAINT "Deduction_month_check" CHECK ((month = (date_trunc('month'::text, (month)::timestamp with time zone))::date));
			ALTER TABLE "Deduction" ADD CONSTRAINT "Deduction_status_check" CHECK ((status = ANY (ARRAY['pending'::text, 'notified'::text, 'objected'::text, 'final'::text, 'rejected'::text, 'cancelled'::text])));
			ALTER TABLE "Deduction" ADD CONSTRAINT "Deduction_approver_check" CHECK ((approver = ANY (ARRAY['monitor'::text, 'chain'::text, 'owner'::text])));
			ALTER TABLE "Deduction" ADD CONSTRAINT "Deduction_note_check" CHECK (((status <> ALL (ARRAY['rejected'::text, 'cancelled'::text])) OR (length(btrim(COALESCE("decisionNote", ''::text))) >= 3) OR (length(btrim(COALESCE("objectionNote", ''::text))) >= 3)));
			ALTER TABLE "Deduction" ADD CONSTRAINT "Deduction_objection_check" CHECK (((status <> 'notified'::text) OR ("objectionUntil" IS NOT NULL)));
			ALTER TABLE "DeductionRule" ADD CONSTRAINT "DeductionRule_title_check" CHECK (((length(btrim(title)) >= 3) AND (length(btrim(title)) <= 120)));
			ALTER TABLE "DeductionRule" ADD CONSTRAINT "DeductionRule_trigger_check" CHECK ((trigger = ANY (ARRAY['kpi_points'::text, 'late_unexcused'::text, 'absent_unexcused'::text, 'complaint_proven'::text, 'discipline_below'::text, 'manual'::text])));
			ALTER TABLE "DeductionRule" ADD CONSTRAINT "DeductionRule_threshold_check" CHECK (((threshold IS NULL) OR (threshold >= 0)));
			ALTER TABLE "DeductionRule" ADD CONSTRAINT "DeductionRule_amountKind_check" CHECK (("amountKind" = ANY (ARRAY['fixed'::text, 'salary_pct'::text])));
			ALTER TABLE "DeductionRule" ADD CONSTRAINT "DeductionRule_amount_check" CHECK (((amount > (0)::numeric) AND (("amountKind" <> 'salary_pct'::text) OR (amount <= (100)::numeric))));
			ALTER TABLE "DeductionRule" ADD CONSTRAINT "DeductionRule_approver_check" CHECK ((approver = ANY (ARRAY['monitor'::text, 'chain'::text, 'owner'::text])));
			ALTER TABLE "DeductionRule" ADD CONSTRAINT "DeductionRule_active_check" CHECK (((NOT active) OR ("activatedAt" IS NOT NULL)));
			ALTER TABLE "DeductionSettings" ADD CONSTRAINT "DeductionSettings_single_row" CHECK ((id = 1));
			ALTER TABLE "DeductionSettings" ADD CONSTRAINT "DeductionSettings_cap_check" CHECK ((("monthlyCapPct" >= (0)::numeric) AND ("monthlyCapPct" <= (50)::numeric) AND ("monthlyCapIQD" >= 0)));
			ALTER TABLE "DeductionSettings" ADD CONSTRAINT "DeductionSettings_days_check" CHECK ((("objectionDays" >= 1) AND ("objectionDays" <= 30)));
			ALTER TABLE "Deduction" ADD CONSTRAINT "Deduction_ruleId_fkey" FOREIGN KEY ("ruleId") REFERENCES "DeductionRule"(id);
			ALTER TABLE "Deduction" ADD CONSTRAINT "Deduction_employeeId_fkey" FOREIGN KEY ("employeeId") REFERENCES "Employee"(id);
			ALTER TABLE "Deduction" ADD CONSTRAINT "Deduction_decidedById_fkey" FOREIGN KEY ("decidedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "Deduction" ADD CONSTRAINT "Deduction_objectionDecidedById_fkey" FOREIGN KEY ("objectionDecidedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "Deduction" ADD CONSTRAINT "Deduction_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "DeductionRule" ADD CONSTRAINT "DeductionRule_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "DeductionSettings" ADD CONSTRAINT "DeductionSettings_updatedById_fkey" FOREIGN KEY ("updatedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			CREATE TRIGGER deduction_guard BEFORE DELETE OR UPDATE ON public."Deduction" FOR EACH ROW EXECUTE FUNCTION deduction_guard();
			CREATE TRIGGER deduction_rule_guard BEFORE DELETE ON public."DeductionRule" FOR EACH ROW EXECUTE FUNCTION deduction_rule_guard();
		`,
		},
		{
			Version: "0607_command_supplier_invoices",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PmSupplierInvoice" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"seq" integer NOT NULL,
	"partyId" text NOT NULL,
	"invoiceNo" text NOT NULL,
	"invoiceDate" date NOT NULL,
	"dueDate" date NOT NULL,
	"projectId" text,
	"purchaseOrderId" text,
	"category" text,
	"description" text NOT NULL,
	"amount" numeric(14,0) NOT NULL,
	"note" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text
);
			CREATE TABLE IF NOT EXISTS "PmSupplierPayment" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"seq" integer NOT NULL,
	"invoiceId" text NOT NULL,
	"paidOn" date NOT NULL,
	"amount" numeric(14,0) NOT NULL,
	"method" text NOT NULL,
	"reference" text,
	"note" text,
	"costId" text,
	"createdById" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"voidedAt" timestamp with time zone,
	"voidedById" text,
	"voidReason" text
);
			ALTER TABLE "PmSupplierInvoice" ADD CONSTRAINT "PmSupplierInvoice_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmSupplierInvoice" ADD CONSTRAINT "PmSupplierInvoice_seq_key" UNIQUE (seq);
			CREATE UNIQUE INDEX IF NOT EXISTS "PmSupplierInvoice_party_no_key" ON public."PmSupplierInvoice" USING btree ("partyId", lower("invoiceNo")) WHERE ("voidedAt" IS NULL);
			ALTER TABLE "PmSupplierPayment" ADD CONSTRAINT "PmSupplierPayment_pkey" PRIMARY KEY (id);
			ALTER TABLE "PmSupplierPayment" ADD CONSTRAINT "PmSupplierPayment_seq_key" UNIQUE (seq);
			CREATE INDEX IF NOT EXISTS "PmSupplierInvoice_project_idx" ON public."PmSupplierInvoice" USING btree ("projectId") WHERE ("voidedAt" IS NULL);
			CREATE INDEX IF NOT EXISTS "PmSupplierInvoice_po_idx" ON public."PmSupplierInvoice" USING btree ("purchaseOrderId") WHERE ("voidedAt" IS NULL);
			CREATE INDEX IF NOT EXISTS "PmSupplierPayment_invoice_idx" ON public."PmSupplierPayment" USING btree ("invoiceId") WHERE ("voidedAt" IS NULL);
			ALTER TABLE "PmSupplierInvoice" ADD CONSTRAINT "PmSupplierInvoice_amount_check" CHECK ((amount > (0)::numeric));
			ALTER TABLE "PmSupplierInvoice" ADD CONSTRAINT "PmSupplierInvoice_category_check" CHECK (((category IS NULL) OR (category = ANY (ARRAY['material'::text, 'labor'::text, 'equipment'::text, 'subcontract'::text, 'transport'::text, 'overhead'::text, 'other'::text]))));
			ALTER TABLE "PmSupplierInvoice" ADD CONSTRAINT "PmSupplierInvoice_link_check" CHECK (((("purchaseOrderId" IS NULL) OR (category IS NULL)) AND (("projectId" IS NULL) OR ("purchaseOrderId" IS NOT NULL) OR (category IS NOT NULL))));
			ALTER TABLE "PmSupplierInvoice" ADD CONSTRAINT "PmSupplierInvoice_text_check" CHECK (((seq >= 1) AND (char_length("invoiceNo") >= 1) AND (char_length("invoiceNo") <= 60) AND (char_length(description) >= 3) AND (char_length(description) <= 300) AND ((note IS NULL) OR (char_length(note) <= 500)) AND ("dueDate" >= "invoiceDate")));
			ALTER TABLE "PmSupplierInvoice" ADD CONSTRAINT "PmSupplierInvoice_void_check" CHECK (((("voidedAt" IS NULL) = ("voidedById" IS NULL)) AND (("voidedAt" IS NULL) OR (COALESCE(char_length("voidReason"), 0) >= 3))));
			ALTER TABLE "PmSupplierPayment" ADD CONSTRAINT "PmSupplierPayment_amount_check" CHECK ((amount > (0)::numeric));
			ALTER TABLE "PmSupplierPayment" ADD CONSTRAINT "PmSupplierPayment_method_check" CHECK (((method = ANY (ARRAY['cash'::text, 'transfer'::text, 'cheque'::text])) AND ((method <> 'cheque'::text) OR (COALESCE(char_length(reference), 0) >= 1))));
			ALTER TABLE "PmSupplierPayment" ADD CONSTRAINT "PmSupplierPayment_text_check" CHECK (((seq >= 1) AND ((reference IS NULL) OR (char_length(reference) <= 80)) AND ((note IS NULL) OR (char_length(note) <= 500))));
			ALTER TABLE "PmSupplierPayment" ADD CONSTRAINT "PmSupplierPayment_void_check" CHECK (((("voidedAt" IS NULL) = ("voidedById" IS NULL)) AND (("voidedAt" IS NULL) OR (COALESCE(char_length("voidReason"), 0) >= 3))));
			ALTER TABLE "PmSupplierInvoice" ADD CONSTRAINT "PmSupplierInvoice_partyId_fkey" FOREIGN KEY ("partyId") REFERENCES "PmParty"(id);
			ALTER TABLE "PmSupplierInvoice" ADD CONSTRAINT "PmSupplierInvoice_projectId_fkey" FOREIGN KEY ("projectId") REFERENCES "PmProject"(id);
			ALTER TABLE "PmSupplierInvoice" ADD CONSTRAINT "PmSupplierInvoice_purchaseOrderId_fkey" FOREIGN KEY ("purchaseOrderId") REFERENCES "PmPurchaseOrder"(id);
			ALTER TABLE "PmSupplierInvoice" ADD CONSTRAINT "PmSupplierInvoice_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmSupplierInvoice" ADD CONSTRAINT "PmSupplierInvoice_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id);
			ALTER TABLE "PmSupplierPayment" ADD CONSTRAINT "PmSupplierPayment_invoiceId_fkey" FOREIGN KEY ("invoiceId") REFERENCES "PmSupplierInvoice"(id);
			ALTER TABLE "PmSupplierPayment" ADD CONSTRAINT "PmSupplierPayment_costId_fkey" FOREIGN KEY ("costId") REFERENCES "PmCost"(id);
			ALTER TABLE "PmSupplierPayment" ADD CONSTRAINT "PmSupplierPayment_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id);
			ALTER TABLE "PmSupplierPayment" ADD CONSTRAINT "PmSupplierPayment_voidedById_fkey" FOREIGN KEY ("voidedById") REFERENCES "Employee"(id);
		`,
		},
		{
			Version: "0608_formulas",
			SQL: `
			CREATE TABLE IF NOT EXISTS "Formula" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"module" text NOT NULL,
	"name" text NOT NULL,
	"description" text,
	"expression" text NOT NULL,
	"resultType" text DEFAULT 'number'::text NOT NULL,
	"enabled" boolean DEFAULT true NOT NULL,
	"notify" boolean DEFAULT false NOT NULL,
	"version" integer DEFAULT 1 NOT NULL,
	"sortOrder" integer DEFAULT 0 NOT NULL,
	"createdById" text,
	"updatedById" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL,
	"archivedAt" timestamp with time zone,
	"archivedById" text
);
			CREATE TABLE IF NOT EXISTS "FormulaAlert" (
	"formulaId" text NOT NULL,
	"recordId" text NOT NULL,
	"active" boolean DEFAULT true NOT NULL,
	"since" timestamp with time zone DEFAULT now() NOT NULL,
	"clearedAt" timestamp with time zone,
	"notifiedAt" timestamp with time zone
);
			CREATE TABLE IF NOT EXISTS "FormulaDraft" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"module" text NOT NULL,
	"request" text NOT NULL,
	"formulaId" text,
	"name" text,
	"description" text,
	"expression" text,
	"resultType" text,
	"reply" text,
	"status" text DEFAULT 'proposed'::text NOT NULL,
	"appliedFormulaId" text,
	"createdById" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"decidedAt" timestamp with time zone
);
			CREATE TABLE IF NOT EXISTS "FormulaVersion" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"formulaId" text NOT NULL,
	"version" integer NOT NULL,
	"name" text NOT NULL,
	"expression" text NOT NULL,
	"resultType" text NOT NULL,
	"note" text,
	"source" text DEFAULT 'manual'::text NOT NULL,
	"byId" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "Formula" ADD CONSTRAINT "Formula_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "Formula_module_name_key" ON public."Formula" USING btree (module, lower(name)) WHERE ("archivedAt" IS NULL);
			ALTER TABLE "FormulaAlert" ADD CONSTRAINT "FormulaAlert_pkey" PRIMARY KEY ("formulaId", "recordId");
			ALTER TABLE "FormulaDraft" ADD CONSTRAINT "FormulaDraft_pkey" PRIMARY KEY (id);
			ALTER TABLE "FormulaVersion" ADD CONSTRAINT "FormulaVersion_pkey" PRIMARY KEY (id);
			ALTER TABLE "FormulaVersion" ADD CONSTRAINT "FormulaVersion_formula_version_key" UNIQUE ("formulaId", version);
			CREATE INDEX IF NOT EXISTS "FormulaAlert_active_idx" ON public."FormulaAlert" USING btree ("formulaId") WHERE active;
			CREATE INDEX IF NOT EXISTS "FormulaDraft_actor_idx" ON public."FormulaDraft" USING btree ("createdById", "createdAt" DESC);
			ALTER TABLE "Formula" ADD CONSTRAINT "Formula_text_check" CHECK (((char_length(btrim(name)) >= 2) AND (char_length(name) <= 80) AND (char_length(module) >= 2) AND (char_length(module) <= 60) AND (char_length(btrim(expression)) >= 1) AND (char_length(expression) <= 5000) AND ((description IS NULL) OR (char_length(description) <= 500))));
			ALTER TABLE "Formula" ADD CONSTRAINT "Formula_resultType_check" CHECK (("resultType" = ANY (ARRAY['number'::text, 'money'::text, 'percent'::text, 'text'::text, 'yesno'::text, 'date'::text, 'color'::text])));
			ALTER TABLE "Formula" ADD CONSTRAINT "Formula_version_check" CHECK ((version >= 1));
			ALTER TABLE "Formula" ADD CONSTRAINT "Formula_notify_check" CHECK (((NOT notify) OR ("resultType" = 'yesno'::text)));
			ALTER TABLE "FormulaDraft" ADD CONSTRAINT "FormulaDraft_status_check" CHECK ((status = ANY (ARRAY['proposed'::text, 'failed'::text, 'applied'::text, 'rejected'::text])));
			ALTER TABLE "FormulaDraft" ADD CONSTRAINT "FormulaDraft_request_check" CHECK (((char_length(btrim(request)) >= 3) AND (char_length(request) <= 1500)));
			ALTER TABLE "FormulaVersion" ADD CONSTRAINT "FormulaVersion_source_check" CHECK ((source = ANY (ARRAY['manual'::text, 'matrix'::text, 'restore'::text])));
			ALTER TABLE "Formula" ADD CONSTRAINT "Formula_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "Formula" ADD CONSTRAINT "Formula_updatedById_fkey" FOREIGN KEY ("updatedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "Formula" ADD CONSTRAINT "Formula_archivedById_fkey" FOREIGN KEY ("archivedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "FormulaAlert" ADD CONSTRAINT "FormulaAlert_formulaId_fkey" FOREIGN KEY ("formulaId") REFERENCES "Formula"(id);
			ALTER TABLE "FormulaDraft" ADD CONSTRAINT "FormulaDraft_formulaId_fkey" FOREIGN KEY ("formulaId") REFERENCES "Formula"(id);
			ALTER TABLE "FormulaDraft" ADD CONSTRAINT "FormulaDraft_appliedFormulaId_fkey" FOREIGN KEY ("appliedFormulaId") REFERENCES "Formula"(id);
			ALTER TABLE "FormulaDraft" ADD CONSTRAINT "FormulaDraft_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "FormulaVersion" ADD CONSTRAINT "FormulaVersion_formulaId_fkey" FOREIGN KEY ("formulaId") REFERENCES "Formula"(id);
			ALTER TABLE "FormulaVersion" ADD CONSTRAINT "FormulaVersion_byId_fkey" FOREIGN KEY ("byId") REFERENCES "Employee"(id) ON DELETE SET NULL;
		`,
		},
		{
			Version: "0609_formula_direction",
			SQL: `
			ALTER TABLE "Formula" ADD COLUMN IF NOT EXISTS "direction" text;
			ALTER TABLE "FormulaDraft" ADD COLUMN IF NOT EXISTS "direction" text;
			ALTER TABLE "Formula" ADD CONSTRAINT "Formula_direction_check" CHECK (((direction IS NULL) OR (direction = ANY (ARRAY['up'::text, 'down'::text]))));
			ALTER TABLE "FormulaDraft" ADD CONSTRAINT "FormulaDraft_direction_check" CHECK (((direction IS NULL) OR (direction = ANY (ARRAY['up'::text, 'down'::text]))));
		`,
		},
		{
			Version: "0610_permission_target",
			SQL: `
			CREATE TABLE IF NOT EXISTS "PermissionTarget" (
	"id" text DEFAULT gen_random_uuid() NOT NULL,
	"employeeId" text NOT NULL,
	"permission" text NOT NULL,
	"kind" text NOT NULL,
	"targetId" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"createdById" text
);
			ALTER TABLE "PermissionTarget" ADD CONSTRAINT "PermissionTarget_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "PermissionTarget_uq" ON public."PermissionTarget" USING btree ("employeeId", permission, kind, "targetId");
			ALTER TABLE "PermissionTarget" ADD CONSTRAINT "PermissionTarget_kind_check" CHECK ((kind = ANY (ARRAY['DIVISION'::text, 'UNIT'::text, 'ROLE'::text, 'EMPLOYEE'::text])));
			ALTER TABLE "PermissionTarget" ADD CONSTRAINT "PermissionTarget_employeeId_fkey" FOREIGN KEY ("employeeId") REFERENCES "Employee"(id) ON DELETE CASCADE;
			ALTER TABLE "PermissionTarget" ADD CONSTRAINT "PermissionTarget_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id) ON DELETE SET NULL;
		`,
		},
		{
			// (دازاي 12-16) 🧮 صلاحيتا المعادلات: «كتابة» و«اعتماد» — مفتاحا مالك ينمنحن للشخص (model.PermFormulasWrite/Approve).
			// أفعال المعادلات چانت «للمالك، وينطيها لمدير النظام فعل فعل» (👑 OwnerGrant)؛ هسه صارت بالصلاحيتين.
			// فالي نطاه المالك فعل منها قبل ياخذ الصلاحية المقابلة — ما أحد يخسر شي انمنح.
			Version: "0611_data_formula_permissions",
			SQL: `
			INSERT INTO "Permission" (id, name, label) VALUES
				(gen_random_uuid()::text, 'formulas_write', 'المعادلات: كتابة (يدوياً أو مع ماتركس) — تُحفظ مسودة تنتظر الاعتماد'),
				(gen_random_uuid()::text, 'formulas_approve', 'المعادلات: اعتماد (يعتمد المسودات أو يرفضها، ويشغّل ويطفئ ويؤرشف ويرجّع نسخة)')
			ON CONFLICT (name) DO NOTHING;
			INSERT INTO "EmployeePermission" (id, "employeeId", "permissionId")
			SELECT gen_random_uuid()::text, g."employeeId", p.id
			FROM (SELECT DISTINCT "employeeId",
					CASE WHEN action IN ('formulas.post_formulas', 'formulas.put_formulas_by_id', 'formulas.post_formulas_drafts')
						THEN 'formulas_write' ELSE 'formulas_approve' END AS perm
				FROM "OwnerGrant" WHERE action LIKE 'formulas.%') g
			JOIN "Permission" p ON p.name = g.perm
			WHERE NOT EXISTS (SELECT 1 FROM "EmployeePermission" x WHERE x."employeeId" = g."employeeId" AND x."permissionId" = p.id);
		`,
		},
		{
			Version: "0612_site_alerts",
			SQL: `
			CREATE TABLE IF NOT EXISTS "BigClientKeyword" (
	"word" text NOT NULL,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"createdById" text
);
			CREATE TABLE IF NOT EXISTS "SiteAlert" (
	"id" text DEFAULT (gen_random_uuid())::text NOT NULL,
	"bookingId" text NOT NULL,
	"kind" text NOT NULL,
	"day" date NOT NULL,
	"signalAt" timestamp without time zone,
	"crew" text,
	"leaderId" text,
	"keyword" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"handledAt" timestamp with time zone,
	"handledById" text,
	"handledNote" text
);
			ALTER TABLE "BigClientKeyword" ADD CONSTRAINT "BigClientKeyword_pkey" PRIMARY KEY (word);
			ALTER TABLE "SiteAlert" ADD CONSTRAINT "SiteAlert_pkey" PRIMARY KEY (id);
			CREATE UNIQUE INDEX IF NOT EXISTS "SiteAlert_uq" ON public."SiteAlert" USING btree ("bookingId", kind, day);
			CREATE INDEX IF NOT EXISTS "SiteAlert_day" ON public."SiteAlert" USING btree (day, kind);
			ALTER TABLE "SiteAlert" ADD CONSTRAINT "SiteAlert_kind_check" CHECK ((kind = ANY (ARRAY['ON_SITE'::text, 'BIG_CLIENT'::text])));
			ALTER TABLE "BigClientKeyword" ADD CONSTRAINT "BigClientKeyword_createdById_fkey" FOREIGN KEY ("createdById") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "SiteAlert" ADD CONSTRAINT "SiteAlert_bookingId_fkey" FOREIGN KEY ("bookingId") REFERENCES "Booking"(id) ON DELETE CASCADE;
			ALTER TABLE "SiteAlert" ADD CONSTRAINT "SiteAlert_leaderId_fkey" FOREIGN KEY ("leaderId") REFERENCES "Employee"(id) ON DELETE SET NULL;
			ALTER TABLE "SiteAlert" ADD CONSTRAINT "SiteAlert_handledById_fkey" FOREIGN KEY ("handledById") REFERENCES "Employee"(id) ON DELETE SET NULL;
		`,
		},
		{
			// (ع 12-16) 📸 صلاحية «تنبيهات الميدان» (model.PermSitePhotoAlerts) بالكتالوج، وكلمات فرز
			// الحجوزات الكبيرة الأولى من طلبه نصاً: «كلية او جامعه او مؤسسه او شركة او سوق».
			// القائمة تتعدّل بعدين من الشاشة — هنا بس البداية (مرة وحدة).
			Version: "0613_data_site_alerts",
			SQL: `
			INSERT INTO "Permission" (id, name, label) VALUES
				(gen_random_uuid()::text, 'site_photo_alerts', 'تنبيهات ماتركس للميدان: الكادر وصل للموقع (اطلب صور الشغل) + الحجوزات الكبيرة')
			ON CONFLICT (name) DO NOTHING;
			INSERT INTO "BigClientKeyword" (word) VALUES ('كلية'), ('جامعة'), ('مؤسسة'), ('شركة'), ('سوق')
			ON CONFLICT (word) DO NOTHING;
		`,
		},
		{
			// (ع 12-17) 📐 رسومات ماتركس: المواصفة + الأوراق (SVG) + DXF، والصور التصورية بمفتاح التخزين.
			Version: "0614_matrix_drawings",
			SQL: `
			CREATE TABLE IF NOT EXISTS "MatrixDrawing" (
	"id" text NOT NULL,
	"employeeId" text NOT NULL,
	"kind" text NOT NULL,
	"title" text NOT NULL,
	"spec" text DEFAULT '{}'::text NOT NULL,
	"svgs" text DEFAULT '[]'::text NOT NULL,
	"dxf" text,
	"fileKey" text,
	"summary" text DEFAULT ''::text NOT NULL,
	"warnings" text DEFAULT '[]'::text NOT NULL,
	"createdAt" timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);
			ALTER TABLE "MatrixDrawing" ADD CONSTRAINT "MatrixDrawing_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "MatrixDrawing_employee" ON public."MatrixDrawing" USING btree ("employeeId", "createdAt");
			ALTER TABLE "MatrixDrawing" ADD CONSTRAINT "MatrixDrawing_kind_check" CHECK ((kind = ANY (ARRAY['electrical'::text, 'floorplan'::text, 'network'::text, 'render'::text])));
			ALTER TABLE "MatrixDrawing" ADD CONSTRAINT "MatrixDrawing_employeeId_fkey" FOREIGN KEY ("employeeId") REFERENCES "Employee"(id) ON DELETE CASCADE;
		`,
		},
		{
			Version: "0615_add_secretary_briefing",
			SQL: `
			CREATE TABLE IF NOT EXISTS "SecretaryBriefing" (
	"id" text NOT NULL,
	"ownerId" text NOT NULL,
	"topic" text NOT NULL,
	"title" text DEFAULT ''::text NOT NULL,
	"minutes" integer NOT NULL,
	"style" text DEFAULT 'FUSHA'::text NOT NULL,
	"status" text DEFAULT 'QUEUED'::text NOT NULL,
	"dossier" text DEFAULT ''::text NOT NULL,
	"outline" jsonb DEFAULT '[]'::jsonb NOT NULL,
	"sections" jsonb DEFAULT '[]'::jsonb NOT NULL,
	"words" integer DEFAULT 0 NOT NULL,
	"error" text,
	"createdAt" timestamp with time zone DEFAULT now() NOT NULL,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "SecretaryBriefing" ADD CONSTRAINT "SecretaryBriefing_pkey" PRIMARY KEY (id);
			CREATE INDEX IF NOT EXISTS "SecretaryBriefing_owner_idx" ON public."SecretaryBriefing" USING btree ("ownerId", "createdAt" DESC);
			ALTER TABLE "SecretaryBriefing" ADD CONSTRAINT "SecretaryBriefing_status_check" CHECK ((status = ANY (ARRAY['QUEUED'::text, 'RESEARCH'::text, 'PLAN'::text, 'WRITING'::text, 'READY'::text, 'PAUSED'::text, 'FAILED'::text])));
			ALTER TABLE "SecretaryBriefing" ADD CONSTRAINT "SecretaryBriefing_style_check" CHECK ((style = ANY (ARRAY['FUSHA'::text, 'IRAQI'::text])));
			ALTER TABLE "SecretaryBriefing" ADD CONSTRAINT "SecretaryBriefing_minutes_check" CHECK (((minutes >= 1) AND (minutes <= 60)));
			ALTER TABLE "SecretaryBriefing" ADD CONSTRAINT "SecretaryBriefing_ownerId_fkey" FOREIGN KEY ("ownerId") REFERENCES "Employee"(id) ON DELETE CASCADE;
		`,
		},
		{
			Version: "0616_add_ai_voice_setting",
			SQL: `
			CREATE TABLE IF NOT EXISTS "AiVoiceSetting" (
	"key" text NOT NULL,
	"ear" text DEFAULT ''::text NOT NULL,
	"voiceId" text DEFAULT ''::text NOT NULL,
	"voiceName" text DEFAULT ''::text NOT NULL,
	"updatedById" text,
	"updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);
			ALTER TABLE "AiVoiceSetting" ADD CONSTRAINT "AiVoiceSetting_pkey" PRIMARY KEY (key);
			ALTER TABLE "AiVoiceSetting" ADD CONSTRAINT "AiVoiceSetting_key_check" CHECK ((key = 'main'::text));
			ALTER TABLE "AiVoiceSetting" ADD CONSTRAINT "AiVoiceSetting_updatedById_fkey" FOREIGN KEY ("updatedById") REFERENCES "Employee"(id) ON DELETE SET NULL;
		`,
		},
		// ‹makemigration› — التحديثات الجديدة تنضاف فوگ هالسطر
	}
}
