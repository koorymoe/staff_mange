"""رموز صلاحيات الدعم التقني (في الكتالوج apps/authorization/codes.py). تقديم البلاغ لا يحتاج صلاحية: لكل موظف."""

VIEW_TICKET = "support.view_ticket"      # يرى بلاغات الآخرين (بنطاق «الكلية» يرى الكل)
MANAGE_TICKET = "support.manage_ticket"  # يرد على البلاغ ويغيّر حالته، ويُشعَر بالبلاغات الجديدة

SUPPORT_CODES = (VIEW_TICKET, MANAGE_TICKET)
