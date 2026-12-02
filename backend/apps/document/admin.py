from django.contrib import admin
from django.contrib.admin.options import csrf_protect_m

from . import services
from .models import Document, DocumentType

_DOCUMENT_WRITABLE_FIELDS = services.EDITABLE_FIELDS


def _actor(request):
    return request.user if request.user.is_authenticated else None


@admin.register(DocumentType)
class DocumentTypeAdmin(admin.ModelAdmin):
    list_display = ("code", "name_en", "name_ar", "is_active")
    list_editable = ("is_active",)
    list_filter = ("is_active",)
    search_fields = ("code", "name_en", "name_ar")

    def save_model(self, request, obj, form, change):
        is_create = not change
        super().save_model(request, obj, form, change)
        services.record_lookup_save(instance=obj, is_create=is_create, actor=_actor(request), request=request)


@admin.register(Document)
class DocumentAdmin(admin.ModelAdmin):

    list_display = ("profile", "document_type", "verification_status", "is_active", "issue_date", "expiry_date")
    list_filter = ("document_type", "verification_status", "is_active")
    search_fields = ("profile__user__username", "document_number", "issuing_authority")
    autocomplete_fields = ("profile", "document_type", "verified_by")
    readonly_fields = ("verified_by", "verified_at", "verification_note", "created_at", "updated_at")

    def get_readonly_fields(self, request, obj=None):
        fields = super().get_readonly_fields(request, obj)
        stored_status = (
            Document.objects.filter(pk=obj.pk).values_list("verification_status", flat=True).first() if obj else None
        )
        if stored_status not in (None, Document.VerificationStatus.PENDING):
            fields = (*fields, *_DOCUMENT_WRITABLE_FIELDS)
        return fields

    @csrf_protect_m
    def changeform_view(self, request, object_id=None, form_url="", extra_context=None):
        if request.method in ("GET", "HEAD", "OPTIONS", "TRACE"):
            return self._changeform_view(request, object_id, form_url, extra_context)
        with services.deciding_block(_actor(request), request):
            return self._changeform_view(request, object_id, form_url, extra_context)

    def save_model(self, request, obj, form, change):
        actor = _actor(request)
        if not change:
            document = services.create_document(
                profile=obj.profile, document_type=obj.document_type, file=obj.file,
                document_number=obj.document_number, issue_date=obj.issue_date,
                expiry_date=obj.expiry_date, issuing_authority=obj.issuing_authority,
                actor=actor, request=request,
            )
            obj.pk = document.pk
            return
        previous = Document.objects.get(pk=obj.pk)
        changed_fields = {
            field: getattr(obj, field) for field in form.changed_data if field in _DOCUMENT_WRITABLE_FIELDS
        }
        if changed_fields:
            services.update_document(document=previous, actor=actor, request=request, **changed_fields)

    def has_delete_permission(self, request, obj=None):
        return False

    def delete_model(self, request, obj):
        services.delete_document(document=obj, actor=_actor(request), request=request)

    def delete_queryset(self, request, queryset):
        for document in queryset:
            services.delete_document(document=document, actor=_actor(request), request=request)
