"""سجل الموصلات. لإضافة موصل (مثل TWAIN): أنشئ صنفاً يرث Connector، ثم أضفه إلى make_registry().

الموصل يُختار حسب نظام الجهاز تلقائياً: WIA على ويندوز، وSANE على لينكس. الواجهة والخادم لا يتغيران.
"""

import sys

from .base import NO_DEVICE, Connector, ScanError
from .mock import MockConnector


def make_registry(mock: bool) -> dict:
    if sys.platform == "win32":
        from .wia import WiaConnector

        connectors = [WiaConnector()]
    else:
        from .sane import SaneConnector

        connectors = [SaneConnector()]
    if mock:
        connectors.insert(0, MockConnector())
    return {connector.name: connector for connector in connectors}


def connector_for(registry: dict, device_id: str) -> Connector:
    name = (device_id or "").split(":", 1)[0]
    connector = registry.get(name)
    if connector is None:
        raise ScanError(NO_DEVICE)
    return connector
