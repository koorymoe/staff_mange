"""موصل WIA 2.0 (Windows Image Acquisition) عبر comtypes و«WIA.DeviceManager».

تنبيه: كُتب وفق توثيق WIA ولم يُختبر بجهاز حقيقي بعد. القيم والسلوك (الدقات، المغذي، الوجهان، رموز الأخطاء) تختلف
بين التعريفات؛ لذلك يُقرأ ما يدعمه الجهاز من خصائصه، ويُرفض ما لا يُعلَن، ويُحوَّل كل خطأ COM إلى رمز موحّد.
"""

import threading

from .base import BUSY, NO_DEVICE, NO_PAPER, OFFLINE, PAPER_JAM, SCAN_FAILED, UNSUPPORTED, Capabilities, Connector, Device, ScanError

WIA_FORMAT_JPEG = "{B96B3CAE-0728-11D3-9D7B-0000F81EF32E}"
SCANNER_TYPE = 1
# خصائص WIA
DEVICE_ID, DEVICE_NAME, DEVICE_MANUFACTURER = 2, 7, 3
HANDLING_CAPABILITIES, HANDLING_SELECT = 3086, 3088
FEEDER, FLATBED, DUPLEX = 0x001, 0x002, 0x004
HORIZONTAL_RES, VERTICAL_RES, CURRENT_INTENT = 6147, 6148, 6146
INTENT = {"color": 1, "gray": 2, "bw": 4}
# أخطاء WIA (HRESULT)
ERRORS = {
    0x80210002: PAPER_JAM, 0x80210003: NO_PAPER, 0x80210006: BUSY, 0x80210005: OFFLINE,
    0x80210015: NO_DEVICE, 0x8021000C: UNSUPPORTED,
}


def _code(error) -> str:
    value = getattr(error, "hresult", None)
    if value is None and getattr(error, "args", None):
        value = error.args[0] if isinstance(error.args[0], int) else None
    return ERRORS.get((value or 0) & 0xFFFFFFFF, SCAN_FAILED)


class WiaConnector(Connector):
    name = "wia"

    def __init__(self):
        self._lock = threading.Lock()

    def _manager(self):
        import comtypes
        import comtypes.client

        comtypes.CoInitialize()
        return comtypes.client.CreateObject("WIA.DeviceManager")

    def available(self):
        try:
            import comtypes.client  # noqa: F401
        except ImportError:
            return False
        try:
            self._manager()
            return True
        except Exception:  # noqa: BLE001 — WIA غير متاح على هذا الجهاز
            return False

    def _infos(self):
        manager = self._manager()
        for index in range(1, manager.DeviceInfos.Count + 1):
            info = manager.DeviceInfos.Item(index)
            if info.Type == SCANNER_TYPE:
                yield info

    @staticmethod
    def _prop(holder, prop_id, default=None):
        for index in range(1, holder.Properties.Count + 1):
            prop = holder.Properties.Item(index)
            if prop.PropertyID == prop_id:
                return prop
        return default

    def devices(self):
        found = []
        for info in self._infos():
            name = self._prop(info, DEVICE_NAME)
            maker = self._prop(info, DEVICE_MANUFACTURER)
            found.append(Device(f"wia:{info.DeviceID}", str(name.Value) if name else "WIA scanner", self.name,
                                str(maker.Value) if maker else ""))
        return found

    def _connect(self, device_id):
        raw = device_id.split(":", 1)[1] if device_id.startswith("wia:") else ""
        for info in self._infos():
            if info.DeviceID == raw:
                try:
                    return info.Connect()
                except Exception as error:  # noqa: BLE001
                    raise ScanError(_code(error)) from error
        raise ScanError(NO_DEVICE)

    def capabilities(self, device_id):
        device = self._connect(device_id)
        handling = self._prop(device, HANDLING_CAPABILITIES)
        flags = int(handling.Value) if handling is not None else FLATBED
        item = device.Items.Item(1)
        resolutions = [150, 200, 300]
        res = self._prop(item, HORIZONTAL_RES)
        if res is not None:
            try:
                values = list(res.SubTypeValues) if res.SubType == 2 else range(int(res.SubTypeMin), int(res.SubTypeMax) + 1, max(1, int(res.SubTypeStep)))
                resolutions = sorted({value for value in values if value in (100, 150, 200, 240, 300, 400, 600)}) or resolutions
            except Exception:  # noqa: BLE001 — بعض التعريفات لا تُعلن المدى
                pass
        return Capabilities(resolutions=resolutions, colors=["color", "gray", "bw"], papers=["A4", "Letter", "auto"],
                            flatbed=bool(flags & FLATBED) or not flags & FEEDER, adf=bool(flags & FEEDER), duplex=bool(flags & DUPLEX))

    def scan(self, device_id, settings):
        if not self._lock.acquire(blocking=False):
            raise ScanError(BUSY)
        try:
            device = self._connect(device_id)
            select = self._prop(device, HANDLING_SELECT)
            if select is not None:
                select.Value = (FEEDER | (DUPLEX if settings.duplex else 0)) if settings.source == "adf" else FLATBED
            item = device.Items.Item(1)
            for prop_id, value in ((HORIZONTAL_RES, settings.dpi), (VERTICAL_RES, settings.dpi), (CURRENT_INTENT, INTENT[settings.color])):
                prop = self._prop(item, prop_id)
                if prop is not None:
                    prop.Value = value
            pages = []
            while True:
                try:
                    image = item.Transfer(WIA_FORMAT_JPEG)
                except Exception as error:  # noqa: BLE001
                    code = _code(error)
                    if code == NO_PAPER and pages:
                        break  # المغذي فرغ بعد صفحات: نهاية طبيعية
                    raise ScanError(code, pages=pages) from error
                pages.append(bytes(image.FileData.BinaryData))
                if settings.source != "adf":
                    break
            return pages
        finally:
            self._lock.release()
