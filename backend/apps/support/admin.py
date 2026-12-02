from django.contrib import admin

from .models import SupportReply, SupportTicket


class ReplyInline(admin.TabularInline):
    model = SupportReply
    extra = 0
    readonly_fields = ("author", "body", "status_to", "created_at")


@admin.register(SupportTicket)
class SupportTicketAdmin(admin.ModelAdmin):
    list_display = ("pk", "title", "requester", "kind", "section", "priority", "status", "created_at")
    list_filter = ("status", "kind", "section", "priority")
    search_fields = ("title", "body")
    inlines = [ReplyInline]
