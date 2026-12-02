import ipaddress
import re

from django.conf import settings


def get_client_ip(request):
    if request is None:
        return None
    peer = _parse_ip(request.META.get("REMOTE_ADDR"))
    forwarded_for = request.META.get("HTTP_X_FORWARDED_FOR")
    if forwarded_for and peer is not None and _is_trusted_proxy(peer):
        client = _parse_ip(forwarded_for.split(",")[-1])
        if client is not None:
            return str(client)
    return str(peer) if peer is not None else None


def _parse_ip(value):
    try:
        address = ipaddress.ip_address(str(value or "").strip().split("%")[0])
    except ValueError:
        return None
    return getattr(address, "ipv4_mapped", None) or address


def _is_trusted_proxy(address):
    for entry in getattr(settings, "TRUSTED_PROXIES", ()):
        try:
            if address in ipaddress.ip_network(entry, strict=False):
                return True
        except ValueError:
            continue
    return False


_OS_PATTERNS = [
    ("iOS", re.compile(r"iPhone|iPad|iPod", re.I)),
    ("Android", re.compile(r"Android", re.I)),
    ("Windows", re.compile(r"Windows", re.I)),
    ("macOS", re.compile(r"Mac OS X|Macintosh", re.I)),
    ("Linux", re.compile(r"Linux", re.I)),
]
_BROWSER_PATTERNS = [
    ("Edge", re.compile(r"Edg/", re.I)),
    ("Chrome", re.compile(r"Chrome/", re.I)),
    ("Firefox", re.compile(r"Firefox/", re.I)),
    ("Safari", re.compile(r"Safari/", re.I)),
]


def parse_user_agent(user_agent):
    if not user_agent:
        return "", "", ""

    device_name = next((name for name, pattern in _OS_PATTERNS if pattern.search(user_agent)), "")
    browser = next((name for name, pattern in _BROWSER_PATTERNS if pattern.search(user_agent)), "")
    if re.search(r"iPad|Tablet", user_agent, re.I):
        device_type = "tablet"
    elif re.search(r"Mobile", user_agent, re.I) or device_name in {"iOS", "Android"}:
        device_type = "mobile"
    else:
        device_type = "desktop"
    return device_type, device_name, browser
