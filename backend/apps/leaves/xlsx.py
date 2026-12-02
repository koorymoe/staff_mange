"""كاتب ملفات Excel (xlsx) صغير بالمكتبة القياسية فقط: أوراق متعددة، اتجاه من اليمين لليسار، ترويسة غامقة مثبّتة،
عرض أعمدة، وعنوان أعلى كل ورقة. لا اعتماد خارجي (المشروع بلا openpyxl)."""

import io
import zipfile
from xml.sax.saxutils import escape

HEADER_STYLE, TITLE_STYLE, NUMBER_STYLE, TEXT_STYLE = 1, 2, 3, 0


def _col(index):
    name = ""
    index += 1
    while index:
        index, rem = divmod(index - 1, 26)
        name = chr(65 + rem) + name
    return name


def _cell(ref, value, style):
    if value is None or value == "":
        return f'<c r="{ref}" s="{style}"/>'
    if isinstance(value, bool):
        value = "نعم" if value else "لا"
    if isinstance(value, (int, float)):
        return f'<c r="{ref}" s="{NUMBER_STYLE if style == TEXT_STYLE else style}"><v>{value}</v></c>'
    text = escape(str(value)).replace("\n", "&#10;")
    return f'<c r="{ref}" t="inlineStr" s="{style}"><is><t xml:space="preserve">{text}</t></is></c>'


def _sheet(title, headers, rows, widths):
    lines = []
    lines.append(f'<row r="1" ht="24" customHeight="1">{_cell("A1", title, TITLE_STYLE)}</row>')
    lines.append('<row r="3">' + "".join(_cell(f"{_col(i)}3", head, HEADER_STYLE) for i, head in enumerate(headers)) + "</row>")
    for r, row in enumerate(rows, start=4):
        lines.append(f'<row r="{r}">' + "".join(_cell(f"{_col(i)}{r}", value, TEXT_STYLE) for i, value in enumerate(row)) + "</row>")
    cols = "".join(f'<col min="{i + 1}" max="{i + 1}" width="{w}" customWidth="1"/>' for i, w in enumerate(widths))
    last = _col(max(len(headers) - 1, 0))
    # ترتيب العناصر يفرضه مخطط OOXML: sheetViews ثم cols ثم sheetData ثم autoFilter ثم mergeCells.
    auto_filter = f'<autoFilter ref="A3:{last}{len(rows) + 3}"/>' if rows else ""
    return (
        '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
        '<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
        '<sheetViews><sheetView workbookViewId="0" rightToLeft="1">'
        '<pane ySplit="3" topLeftCell="A4" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>'
        f"<cols>{cols}</cols><sheetData>{''.join(lines)}</sheetData>{auto_filter}"
        f'<mergeCells count="1"><mergeCell ref="A1:{last}1"/></mergeCells>'
        "</worksheet>"
    )


STYLES = (
    '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
    '<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
    '<fonts count="3"><font><sz val="11"/><name val="Arial"/></font>'
    '<font><b/><sz val="11"/><color rgb="FFFFFFFF"/><name val="Arial"/></font>'
    '<font><b/><sz val="14"/><color rgb="FF0F3D2E"/><name val="Arial"/></font></fonts>'
    '<fills count="3"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill>'
    '<fill><patternFill patternType="solid"><fgColor rgb="FF0F3D2E"/><bgColor indexed="64"/></patternFill></fill></fills>'
    '<borders count="2"><border/><border><left style="thin"><color rgb="FFD9D4C7"/></left><right style="thin"><color rgb="FFD9D4C7"/></right>'
    '<top style="thin"><color rgb="FFD9D4C7"/></top><bottom style="thin"><color rgb="FFD9D4C7"/></bottom></border></borders>'
    '<cellStyleXfs count="1"><xf/></cellStyleXfs>'
    '<cellXfs count="4">'
    '<xf fontId="0" fillId="0" borderId="1" applyBorder="1"><alignment horizontal="right" vertical="center" readingOrder="2" wrapText="1"/></xf>'
    '<xf fontId="1" fillId="2" borderId="1" applyFont="1" applyFill="1" applyBorder="1"><alignment horizontal="center" vertical="center" readingOrder="2"/></xf>'
    '<xf fontId="2" fillId="0" borderId="0" applyFont="1"><alignment horizontal="right" vertical="center" readingOrder="2"/></xf>'
    '<xf fontId="0" fillId="0" borderId="1" applyBorder="1"><alignment horizontal="center" vertical="center"/></xf>'
    "</cellXfs></styleSheet>"
)


def workbook(sheets):
    """sheets: [(name, title, headers, rows, widths)] → bytes لملف xlsx."""
    buffer = io.BytesIO()
    with zipfile.ZipFile(buffer, "w", zipfile.ZIP_DEFLATED) as book:
        overrides = "".join(
            f'<Override PartName="/xl/worksheets/sheet{i}.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>'
            for i in range(1, len(sheets) + 1))
        book.writestr("[Content_Types].xml",
                      '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
                      '<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">'
                      '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>'
                      '<Default Extension="xml" ContentType="application/xml"/>'
                      '<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>'
                      '<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>'
                      f"{overrides}</Types>")
        book.writestr("_rels/.rels",
                      '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
                      '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
                      '<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>'
                      "</Relationships>")
        names = "".join(f'<sheet name="{escape(name[:31])}" sheetId="{i}" r:id="rId{i}"/>' for i, (name, *_rest) in enumerate(sheets, 1))
        book.writestr("xl/workbook.xml",
                      '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
                      '<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" '
                      'xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">'
                      f'<workbookPr/><bookViews><workbookView rightToLeft="1"/></bookViews><sheets>{names}</sheets></workbook>')
        rels = "".join(
            f'<Relationship Id="rId{i}" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet{i}.xml"/>'
            for i in range(1, len(sheets) + 1))
        rels += (f'<Relationship Id="rId{len(sheets) + 1}" '
                 'Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>')
        book.writestr("xl/_rels/workbook.xml.rels",
                      '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
                      f'<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">{rels}</Relationships>')
        book.writestr("xl/styles.xml", STYLES)
        for i, (_name, title, headers, rows, widths) in enumerate(sheets, 1):
            book.writestr(f"xl/worksheets/sheet{i}.xml", _sheet(title, headers, rows, widths))
    return buffer.getvalue()
