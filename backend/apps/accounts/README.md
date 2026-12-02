# تطبيق Accounts

## المسؤولية
الحسابات وتسجيل الدخول: `User` وأنواع المستخدمين (`UserType`، `UserTypeAssignment`)، والامتدادات (`Extension`)، وأرقام الهاتف وشركاتها (`PhoneNumber`، `PhoneCountry`، `PhoneOperator`، `PhonePrefix`)، ورموز الدخول (`EmailLoginCode`، `PhoneLoginCode`)، والسياسات (`Policy`، `PolicyAcceptance`).

الملف الشخصي (`Profile`: الاسم والجنس والحالة والجنسية، والعنوان والطوارئ) في تطبيق `profile`، وكل التطبيقات تأخذ الشخص منه (`user.profile`). جدوله بقي `accounts_profile` حين انتقل.

## الخدمات (`services/`)
- `account`: `create_account`، `deactivate_account`. الحساب لا يُحذف؛ محاولة الحذف ترفع `AccountDeletionError`.
- `email_login` و`phone_login`: `request_code`، `verify_code`.
- `phone`: إضافة الأرقام، وتحديد الرقم الأساسي، والتعطيل.
- `policy`: المسودات والنشر والقبول (`accept_policies`، `has_pending_policies`).
- `privileges`: تغيير الأعلام وبيانات الدخول والأنواع، بقرار من محرك Authorization.
- `verification`: تأكيد الرقم (`mark_phone_verified`).

## API (`config/urls.py`)
| المسار | المصادقة |
| --- | --- |
| `POST /api/auth/token/` | عامة؛ محدودة بنطاق `login` (`LOGIN_THROTTLE_RATE`، افتراضياً 10/min لكل عنوان، عبر `throttling.LoginRateThrottle`) |
| `POST /api/auth/token/refresh/` | عامة (SimpleJWT) |
| `POST /api/auth/logout/` | عامة؛ تُبطل رمز `refresh` |
| `GET /api/auth/me/` | JWT؛ تعيد الحساب وأنواعه و`permissions` |
| `POST /api/auth/email-code/`، `.../verify/` | عامة؛ 404 ما لم يكن `EMAIL_LOGIN_ENABLED`؛ نطاق `email_code` |
| `POST /api/auth/phone-code/`، `.../verify/` | عامة؛ 404 ما لم يكن `PHONE_LOGIN_ENABLED`؛ نطاق `phone_code` |
| `GET /api/auth/policies/`، `POST /api/auth/policies/accept/` | JWT |

## أوامر الإدارة
`python manage.py create_account --username ... [--user-type student] [--password-stdin]`

## الاعتماديات
`audit` (سجل الأحداث)، `authorization` (المحرك)، `core`.

## غير منفّذ بعد
لا API لإدارة الحسابات أو تغيير كلمة المرور؛ يتم ذلك من لوحة Django Admin.

## الاختبارات
`docker compose exec backend python manage.py test apps.accounts`
