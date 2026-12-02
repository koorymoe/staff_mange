from django.apps import AppConfig


class ArchiveConfig(AppConfig):
    default_auto_field = "django.db.models.BigAutoField"
    name = "apps.archive"
    label = "archive"
    verbose_name = "الأرشفة الإلكترونية"

    def ready(self):
        from . import resources

        resources.register()

    def letter_counts(self, actor):
        """ما يراه الحساب من الكتب، صفاً لكل كتاب: منشئه واتجاهه وحالته.
        يستدعيه غيره عبر سجل التطبيقات (apps.get_app_config) دون أن يستورد الأرشفة."""
        from .services.letters import visible_letters

        return list(visible_letters(actor).values("created_by_id", "direction", "state"))

    def visible_letters(self, actor):
        """الكتب التي يراها الحساب (بالصلاحيات والسرية ومحدودية الاطلاع)، لمن يربط بها من تطبيق آخر عبر سجل التطبيقات."""
        from .services.letters import visible_letters

        return visible_letters(actor).exclude(state="DRAFT")

    def search_letters(self, rows, text):
        """تصفية كتب بعبارة بحث كما يبحث الأرشيف: الرقم ورقم الجهة، أو كلمات العبارة في نص البحث الموحَّد."""
        from django.db.models import Q

        from .services.search import matches_q

        return rows.filter(Q(registry_number__icontains=text) | Q(external_reference__icontains=text) | matches_q(text))
