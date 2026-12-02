from apps.authorization.targets import register_resource

from .models import SupportTicket


def register():
    # البلاغ يخص صاحبه: نطاق «ذاتي» يغطي بلاغاته، و«الكلية» يغطي كل البلاغات.
    register_resource(SupportTicket, owner_profile="requester")
