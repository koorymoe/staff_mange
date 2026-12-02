"""بناء PDF متعدد الصفحات من صور JPEG مباشرة (DCTDecode)، بلا مكتبات خارجية وبلا إعادة ضغط.

- كل صفحة بحجمها الحقيقي: البكسل ÷ الدقة × 72 نقطة.
- التدوير يُحفظ في /Rotate للصفحة، فلا تُعدَّل الصورة نفسها.
- validate() يتحقق من البنية قبل إعادة الملف للمتصفح؛ والخادم يفحصه مرة أخرى عند الرفع (pypdf) كما يفحص أي مرفق.
"""

import re


class InvalidImage(ValueError):
    pass


SOF = {0xC0, 0xC1, 0xC2, 0xC3, 0xC5, 0xC6, 0xC7, 0xC9, 0xCA, 0xCB, 0xCD, 0xCE, 0xCF}


def jpeg_info(data: bytes):
    """(العرض، الارتفاع، عدد القنوات) من ترويسة JPEG؛ يرفض ما ليس JPEG صالحاً."""
    if len(data) < 4 or data[:2] != b"\xff\xd8":
        raise InvalidImage("not a JPEG")
    index = 2
    while index + 4 <= len(data):
        if data[index] != 0xFF:
            index += 1
            continue
        marker = data[index + 1]
        if marker in (0xD8, 0x01) or 0xD0 <= marker <= 0xD7:
            index += 2
            continue
        length = int.from_bytes(data[index + 2:index + 4], "big")
        if marker in SOF:
            if index + 9 >= len(data):
                break
            height = int.from_bytes(data[index + 5:index + 7], "big")
            width = int.from_bytes(data[index + 7:index + 9], "big")
            components = data[index + 9]
            if width < 1 or height < 1 or components not in (1, 3, 4):
                break
            return width, height, components
        index += 2 + length
    raise InvalidImage("JPEG without a frame header")


def build(pages, *, dpi: int = 200) -> bytes:
    """pages: [(jpeg_bytes, rotation)] بالترتيب النهائي. rotation ∈ {0, 90, 180, 270}."""
    if not pages:
        raise ValueError("no pages")
    objects = []

    def add(body: bytes) -> int:
        objects.append(body)
        return len(objects)

    catalog = add(b"")
    tree = add(b"")
    kids = []
    for data, rotation in pages:
        width, height, components = jpeg_info(data)
        if rotation not in (0, 90, 180, 270):
            raise ValueError("bad rotation")
        space = {1: b"/DeviceGray", 3: b"/DeviceRGB", 4: b"/DeviceCMYK"}[components]
        image = add(b"<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace %s /BitsPerComponent 8 "
                    b"/Filter /DCTDecode /Length %d >>\nstream\n" % (width, height, space, len(data)) + data + b"\nendstream")
        w_pt, h_pt = width * 72 / dpi, height * 72 / dpi
        stream = b"q %.3f 0 0 %.3f 0 0 cm /Im0 Do Q" % (w_pt, h_pt)
        content = add(b"<< /Length %d >>\nstream\n" % len(stream) + stream + b"\nendstream")
        page = add(b"<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %.3f %.3f] /Rotate %d "
                   b"/Resources << /XObject << /Im0 %d 0 R >> >> /Contents %d 0 R >>" % (tree, w_pt, h_pt, rotation, image, content))
        kids.append(page)
    objects[catalog - 1] = b"<< /Type /Catalog /Pages %d 0 R >>" % tree
    objects[tree - 1] = b"<< /Type /Pages /Kids [%s] /Count %d >>" % (b" ".join(b"%d 0 R" % kid for kid in kids), len(kids))

    out = bytearray(b"%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
    offsets = []
    for number, body in enumerate(objects, start=1):
        offsets.append(len(out))
        out += b"%d 0 obj\n" % number + body + b"\nendobj\n"
    xref = len(out)
    out += b"xref\n0 %d\n0000000000 65535 f \n" % (len(objects) + 1)
    for offset in offsets:
        out += b"%010d 00000 n \n" % offset
    out += b"trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n" % (len(objects) + 1, catalog, xref)
    return bytes(out)


def validate(data: bytes, expected_pages: int) -> None:
    """فحص بنيوي: الترويسة، والنهاية، وجدول المراجع، وعدد الصفحات."""
    if not data.startswith(b"%PDF-") or not data.rstrip().endswith(b"%%EOF"):
        raise ValueError("not a complete PDF")
    if b"startxref" not in data[-64:]:
        raise ValueError("missing cross-reference")
    count = re.search(rb"/Type /Pages /Kids \[[^\]]*\] /Count (\d+)", data)
    if not count or int(count.group(1)) != expected_pages:
        raise ValueError("page count mismatch")
