"""المستند المخزني موضوعٌ لمحرك مسارات العمل: يُرسم مساره (المعاون الإداري أو العلمي ثم العميد مثلًا) من صفحة
مسارات العمل، دون أي رمز هنا. آخر موافقة تعتمد المستند وترحّله إلى الأرصدة."""

from django.utils.translation import gettext_lazy as _

from apps.workflow.subjects import ONE_ACTIVE_RUN, Subject, register_subject


class StockDocumentSubject(Subject):
    # منشئ المستند حساب (User)، والمحرك يريد ملفه الشخصي؛ ووحدة المستند وحدة مخزنه.
    def owner_profile_id(self, document):
        from apps.profile.models import Profile

        return Profile.objects.filter(user_id=document.created_by_id).values_list("pk", flat=True).first()

    def has_unit(self):
        return True

    def unit_id(self, document):
        return document.warehouse.organisation_unit_id

    def start_problem(self, document):
        from .models.choices import DocumentState

        if document.state != DocumentState.SUBMITTED:
            return _("The document is not waiting for approval.")
        return None

    def describe(self, document):
        return {
            "title": f"{document.get_doc_type_display()} — {document.warehouse.name_ar}",
            "doc_type": document.doc_type,
            "warehouse": document.warehouse.name_ar,
            "date": str(document.date),
        }

    def on_finished(self, run, actor):
        from .services.approval import apply_outcome

        apply_outcome(run, actor)


STOCK_DOCUMENT = StockDocumentSubject(
    key="inventory.stockdocument", label=_("Stock document"), model="inventory.StockDocument",
    duplicate_policy=ONE_ACTIVE_RUN, notifies_finish=True, describe_related=("warehouse",),
)


def register():
    register_subject(STOCK_DOCUMENT)
