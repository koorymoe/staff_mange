import logging

from django.conf import settings
from django.utils.module_loading import import_string

logger = logging.getLogger(__name__)


class ConsoleSMSBackend:
    def send(self, to, message):
        logger.warning("SMS to %s…%s:\n%s", to[:4], to[-2:], message)


def send_sms(to, message):
    import_string(settings.SMS_BACKEND)().send(to, message)
