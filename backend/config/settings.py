from datetime import timedelta
from pathlib import Path

import environ
from django.core.exceptions import ImproperlyConfigured

BASE_DIR = Path(__file__).resolve().parent.parent

env = environ.Env(
    DJANGO_DEBUG=(bool, False),
    DJANGO_ALLOWED_HOSTS=(list, ["localhost", "127.0.0.1"]),
    TRUSTED_PROXIES=(list, []),
    MEDIA_ROOT=(str, ""),
    POSTGRES_HOST=(str, "localhost"),
    POSTGRES_PORT=(str, "5432"),
    JWT_ACCESS_MINUTES=(int, 15),
    JWT_REFRESH_DAYS=(int, 7),
    DJANGO_TIME_ZONE=(str, "Asia/Baghdad"),
    EMAIL_BACKEND=(str, "django.core.mail.backends.dummy.EmailBackend"),
    EMAIL_HOST=(str, ""),
    EMAIL_PORT=(int, 587),
    EMAIL_HOST_USER=(str, ""),
    EMAIL_HOST_PASSWORD=(str, ""),
    EMAIL_USE_TLS=(bool, True),
    EMAIL_USE_SSL=(bool, False),
    EMAIL_TIMEOUT=(int, 10),
    DEFAULT_FROM_EMAIL=(str, "webmaster@localhost"),
    EMAIL_LOGIN_ENABLED=(bool, False),
    EMAIL_CODE_THROTTLE_RATE=(str, "10/min"),
    PHONE_LOGIN_ENABLED=(bool, False),
    SMS_BACKEND=(str, "apps.accounts.sms.ConsoleSMSBackend"),
    PHONE_CODE_THROTTLE_RATE=(str, "10/min"),
    LOGIN_THROTTLE_RATE=(str, "10/min"),
    DJANGO_HTTPS=(bool, False),
    DJANGO_ALLOW_INSECURE_HTTP=(bool, False),
    DJANGO_HSTS_SECONDS=(int, 31536000),
    DJANGO_HSTS_INCLUDE_SUBDOMAINS=(bool, False),
    DJANGO_HSTS_PRELOAD=(bool, False),
    DJANGO_SSL_REDIRECT=(bool, False),
    DJANGO_SECURE_PROXY_HEADER=(bool, False),
    DJANGO_CSRF_TRUSTED_ORIGINS=(list, []),
)
environ.Env.read_env(BASE_DIR.parent / ".env")

SECRET_KEY = env("DJANGO_SECRET_KEY")
DEBUG = env("DJANGO_DEBUG")
ALLOWED_HOSTS = env("DJANGO_ALLOWED_HOSTS")
TRUSTED_PROXIES = env("TRUSTED_PROXIES")

# --- HTTPS ---
# تسجيل الدخول للـAPI برمز JWT في المتصفح (لا كوكيز)؛ الكوكيز للوحة الإدارة /admin فقط (الجلسة وCSRF).
# الإنتاج (DEBUG=false) لا يعمل إلا بـ DJANGO_HTTPS=true، أو بتصريح صريح DJANGO_ALLOW_INSECURE_HTTP=true (غير مستحسن).
# تحويل http→https يتم في الوكيل العكسي أمام النظام: الواجهة تمرّر /api إلى الخادم داخلياً عبر http، فتفعيل
# DJANGO_SSL_REDIRECT هنا يكسر تلك الطلبات ما لم يُمرّر الوكيل X-Forwarded-Proto ويُفعَّل DJANGO_SECURE_PROXY_HEADER.
HTTPS = env("DJANGO_HTTPS")
if not DEBUG and not HTTPS and not env("DJANGO_ALLOW_INSECURE_HTTP"):
    raise ImproperlyConfigured(
        "Production (DJANGO_DEBUG=false) needs DJANGO_HTTPS=true behind TLS, "
        "or an explicit DJANGO_ALLOW_INSECURE_HTTP=true (not recommended)."
    )
if HTTPS:
    SESSION_COOKIE_SECURE = True
    CSRF_COOKIE_SECURE = True
    SECURE_HSTS_SECONDS = env("DJANGO_HSTS_SECONDS")
    SECURE_HSTS_INCLUDE_SUBDOMAINS = env("DJANGO_HSTS_INCLUDE_SUBDOMAINS")
    SECURE_HSTS_PRELOAD = env("DJANGO_HSTS_PRELOAD")
    SECURE_SSL_REDIRECT = env("DJANGO_SSL_REDIRECT")
if env("DJANGO_SECURE_PROXY_HEADER"):
    # فقط خلف وكيل يضبط X-Forwarded-Proto بنفسه ويحذف قيمة العميل، ولا يصل أحد إلى الخادم مباشرة.
    SECURE_PROXY_SSL_HEADER = ("HTTP_X_FORWARDED_PROTO", "https")
CSRF_TRUSTED_ORIGINS = env("DJANGO_CSRF_TRUSTED_ORIGINS")
SESSION_COOKIE_HTTPONLY = True

INSTALLED_APPS = [
    "django.contrib.admin",
    "django.contrib.auth",
    "django.contrib.contenttypes",
    "django.contrib.sessions",
    "django.contrib.messages",
    "django.contrib.staticfiles",
    "rest_framework",
    "rest_framework_simplejwt.token_blacklist",
    "drf_spectacular",
    "apps.accounts",
    "apps.geo",
    "apps.institution",
    "apps.organisation",
    "apps.authorization",
    "apps.document",
    "apps.contact_types",
    "apps.workflow",
    "apps.correspondence",
    "apps.audit",
    "apps.notifications",
    "apps.archive",
    "apps.hr",
    "apps.profile",
    "apps.requests",
    "apps.halls",
    "apps.support",
    "apps.commendations",
    "apps.activities",
    "apps.assignments",
    "apps.finder",
    "apps.leaves",
    "apps.inventory",
    "apps.procurement",
]

MIDDLEWARE = [
    "django.middleware.security.SecurityMiddleware",
    # ملفات لوحة الإدارة الثابتة (CSS/JS) في الإنتاج تحت gunicorn؛ runserver في التطوير يقدمها بنفسه
    "whitenoise.middleware.WhiteNoiseMiddleware",
    "django.contrib.sessions.middleware.SessionMiddleware",
    "django.middleware.locale.LocaleMiddleware",
    "django.middleware.common.CommonMiddleware",
    "django.middleware.csrf.CsrfViewMiddleware",
    "django.contrib.auth.middleware.AuthenticationMiddleware",
    "django.contrib.messages.middleware.MessageMiddleware",
    "django.middleware.clickjacking.XFrameOptionsMiddleware",
]

ROOT_URLCONF = "config.urls"
WSGI_APPLICATION = "config.wsgi.application"

TEMPLATES = [
    {
        "BACKEND": "django.template.backends.django.DjangoTemplates",
        "DIRS": [],
        "APP_DIRS": True,
        "OPTIONS": {
            "context_processors": [
                "django.template.context_processors.request",
                "django.contrib.auth.context_processors.auth",
                "django.contrib.messages.context_processors.messages",
            ],
        },
    },
]

DATABASES = {
    "default": {
        "ENGINE": "django.db.backends.postgresql",
        "NAME": env("POSTGRES_DB"),
        "USER": env("POSTGRES_USER"),
        "PASSWORD": env("POSTGRES_PASSWORD"),
        "HOST": env("POSTGRES_HOST"),
        "PORT": env("POSTGRES_PORT"),
    }
}

DEFAULT_AUTO_FIELD = "django.db.models.BigAutoField"

AUTH_USER_MODEL = "accounts.User"

AUTHENTICATION_BACKENDS = [
    "django.contrib.auth.backends.ModelBackend",
    "apps.accounts.backends.IdentifierBackend",
]

AUTH_PASSWORD_VALIDATORS = [
    {"NAME": "django.contrib.auth.password_validation.UserAttributeSimilarityValidator"},
    {"NAME": "django.contrib.auth.password_validation.MinimumLengthValidator"},
    {"NAME": "django.contrib.auth.password_validation.CommonPasswordValidator"},
    {"NAME": "django.contrib.auth.password_validation.NumericPasswordValidator"},
]

SIMPLE_JWT = {
    "ACCESS_TOKEN_LIFETIME": timedelta(minutes=env("JWT_ACCESS_MINUTES")),
    "REFRESH_TOKEN_LIFETIME": timedelta(days=env("JWT_REFRESH_DAYS")),
    "UPDATE_LAST_LOGIN": True,
    # كل تجديد يعطي refresh جديداً ويُدرج القديم في القائمة السوداء: رمز مسروق يتوقف عند أول استعمال من صاحبه
    "ROTATE_REFRESH_TOKENS": True,
    "BLACKLIST_AFTER_ROTATION": True,
    "TOKEN_OBTAIN_SERIALIZER": "apps.accounts.serializers.LoginSerializer",
    # التجديد يفحص بصمة كلمة المرور أيضاً، فرمز قديم لا يجدّد نفسه بعد تغييرها
    "TOKEN_REFRESH_SERIALIZER": "apps.accounts.serializers.PasswordBoundTokenRefreshSerializer",
}

EMAIL_BACKEND = env("EMAIL_BACKEND")
EMAIL_HOST = env("EMAIL_HOST")
EMAIL_PORT = env("EMAIL_PORT")
EMAIL_HOST_USER = env("EMAIL_HOST_USER")
EMAIL_HOST_PASSWORD = env("EMAIL_HOST_PASSWORD")
EMAIL_USE_TLS = env("EMAIL_USE_TLS")
EMAIL_USE_SSL = env("EMAIL_USE_SSL")
EMAIL_TIMEOUT = env("EMAIL_TIMEOUT")
DEFAULT_FROM_EMAIL = env("DEFAULT_FROM_EMAIL")

EMAIL_LOGIN_ENABLED = env("EMAIL_LOGIN_ENABLED")
if EMAIL_LOGIN_ENABLED:
    smtp_problems = [
        message
        for problem, message in [
            (EMAIL_BACKEND != "django.core.mail.backends.smtp.EmailBackend", "EMAIL_BACKEND must be the SMTP backend"),
            (not EMAIL_HOST, "EMAIL_HOST is empty"),
            (DEFAULT_FROM_EMAIL == "webmaster@localhost", "DEFAULT_FROM_EMAIL is not set"),
            (bool(EMAIL_HOST_USER) != bool(EMAIL_HOST_PASSWORD), "EMAIL_HOST_USER and EMAIL_HOST_PASSWORD must be set together"),
            (EMAIL_USE_TLS and EMAIL_USE_SSL, "EMAIL_USE_TLS and EMAIL_USE_SSL cannot both be true"),
        ]
        if problem
    ]
    if smtp_problems:
        raise ImproperlyConfigured("EMAIL_LOGIN_ENABLED=true needs working SMTP: " + "; ".join(smtp_problems) + ".")

PHONE_LOGIN_ENABLED = env("PHONE_LOGIN_ENABLED")
SMS_BACKEND = env("SMS_BACKEND")
if PHONE_LOGIN_ENABLED and SMS_BACKEND == "apps.accounts.sms.ConsoleSMSBackend" and not DEBUG:
    raise ImproperlyConfigured("PHONE_LOGIN_ENABLED=true needs a real SMS_BACKEND outside DEBUG.")

REST_FRAMEWORK = {
    "DEFAULT_AUTHENTICATION_CLASSES": [
        "apps.accounts.authentication.PolicyGateJWTAuthentication",
    ],
    "DEFAULT_PERMISSION_CLASSES": [
        "rest_framework.permissions.IsAuthenticated",
    ],
    "DEFAULT_SCHEMA_CLASS": "drf_spectacular.openapi.AutoSchema",
    "DEFAULT_THROTTLE_RATES": {
        "email_code": env("EMAIL_CODE_THROTTLE_RATE"),
        "phone_code": env("PHONE_CODE_THROTTLE_RATE"),
        "login": env("LOGIN_THROTTLE_RATE"),
    },
}

SPECTACULAR_SETTINGS = {
    "TITLE": "Alasbat University College API",
    "VERSION": "0.1.0",
    "SERVE_INCLUDE_SCHEMA": False,
    "COMPONENT_SPLIT_REQUEST": True,
    "ENUM_NAME_OVERRIDES": {
        "WorkflowTaskStatusEnum": "apps.workflow.models.choices.TaskStatus",
        "WorkflowRunStatusEnum": "apps.workflow.models.choices.InstanceStatus",
        "WorkflowActionEnum": "apps.workflow.models.choices.TransitionAction",
        "CorrespondenceRouteActionEnum": "apps.correspondence.models.CorrespondenceRouteStep.Action",
    },
}

LANGUAGE_CODE = "ar"
LANGUAGES = [("ar", "العربية"), ("en", "English")]
TIME_ZONE = env("DJANGO_TIME_ZONE")
USE_I18N = True
USE_TZ = True

STATIC_URL = "static/"
STATIC_ROOT = BASE_DIR / "staticfiles"

MEDIA_URL = "media/"
MEDIA_ROOT = env("MEDIA_ROOT") or BASE_DIR / "media"


# بوابة السياسات بالخادم (apps/accounts/authentication.py): مفعّلة دائماً، وتُطفأ في الاختبارات العامة فقط
# لأن السياسات مزروعة بالترحيلات؛ لها اختباراتها الخاصة التي تفعّلها.
import sys as _sys

ENFORCE_POLICY_ACCEPTANCE = not (len(_sys.argv) > 1 and _sys.argv[1] == "test")

# تقارير القاعات: ساعات الدوام المتاحة للحجز (لحساب نسبة الإشغال). الأيام بترقيم Python: الاثنين=0 … الأحد=6.
HALL_WORKDAY_HOURS = env.float("HALL_WORKDAY_HOURS", default=8.0)
HALL_WORKDAYS = tuple(int(day) for day in env.list("HALL_WORKDAYS", default=["6", "0", "1", "2", "3"]))  # الأحد–الخميس
