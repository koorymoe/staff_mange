"""طلب الإجازة موضوعاً في محرك سير العمل: التوجيه والموافقة والإرجاع والرفض من المحرك نفسه، ونتيجته على الرصيد هنا."""

from django.utils.translation import gettext_lazy as _

from apps.workflow.subjects import ONE_ACTIVE_RUN, Subject, register_subject


class LeaveSubject(Subject):
    def describe(self, row):
        # يراه معالج المعاملة. لا سبب ولا مرفقات هنا: التفاصيل الحساسة تُعرض من تطبيق الإجازات بصلاحيتها.
        # ولا اسم للنوع الحساس: الوصف لا يعرف المشاهد، فيُذكر النوع الحساس باسم عام دائماً؛ اسمه الفعلي من صفحة الطلب بصلاحيته.
        from .privacy import type_label, type_label_en

        kind = row.leave_type
        name = type_label(kind)
        return {
            "title": f"{name}: {row.start_date} → {row.end_date}",
            "leave_type": {"code": None if kind.sensitive else kind.code, "name_ar": name, "name_en": type_label_en(kind)},
            "start_date": str(row.start_date), "end_date": str(row.end_date), "amount": str(row.amount), "unit": kind.unit,
            "requester": row.requester.name, "organisation_unit": row.organisation_unit_id,
            "leave_request": row.pk,
        }

    def on_finished(self, run, actor):
        from .services import apply_outcome

        apply_outcome(run, actor)


LEAVE = LeaveSubject(
    key="leaves.leaverequest", label=_("Leave request"), model="leaves.LeaveRequest",
    owner_profile_field="requester", unit_field="organisation_unit", live_field="is_active",
    duplicate_policy=ONE_ACTIVE_RUN, separate_requester=True, notifies_finish=True,
    describe_related=("leave_type", "requester__user"),
)


def register():
    register_subject(LEAVE)
