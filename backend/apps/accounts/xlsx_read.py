"""قارئ xlsx صغير بالمكتبة القياسية (المشروع بلا openpyxl): يعيد صفوف الورقة الأولى نصوصاً.
يكفي لملفات Excel وLibreOffice وGoogle Sheets العادية: نصوص وأرقام، بلا معادلات محسوبة."""

import re
import zipfile
from xml.etree import ElementTree

NS = {"m": "http://schemas.openxmlformats.org/spreadsheetml/2006/main"}
REL = "{http://schemas.openxmlformats.org/officeDocument/2006/relationships}id"


def _column(ref):
    letters = re.match(r"[A-Z]+", ref).group(0)
    index = 0
    for letter in letters:
        index = index * 26 + (ord(letter) - 64)
    return index - 1


def _text(node):
    return "".join(part.text or "" for part in node.iter(f"{{{NS['m']}}}t"))


def read_rows(path):
    with zipfile.ZipFile(path) as book:
        shared = []
        if "xl/sharedStrings.xml" in book.namelist():
            root = ElementTree.fromstring(book.read("xl/sharedStrings.xml"))
            shared = [_text(item) for item in root.findall("m:si", NS)]
        workbook = ElementTree.fromstring(book.read("xl/workbook.xml"))
        first = workbook.find("m:sheets/m:sheet", NS).get(REL)
        rels = ElementTree.fromstring(book.read("xl/_rels/workbook.xml.rels"))
        target = next(rel.get("Target") for rel in rels if rel.get("Id") == first)
        sheet = ElementTree.fromstring(book.read("xl/" + target.lstrip("/").removeprefix("xl/")))
    rows = []
    for row in sheet.findall("m:sheetData/m:row", NS):
        values = {}
        for cell in row.findall("m:c", NS):
            kind, raw = cell.get("t"), cell.find("m:v", NS)
            if kind == "inlineStr":
                value = _text(cell)
            elif raw is None:
                continue
            elif kind == "s":
                value = shared[int(raw.text)]
            else:
                value = raw.text or ""
                if re.fullmatch(r"-?\d+\.0", value):  # 1234.0 → 1234 (أرقام وظيفية وهواتف)
                    value = value[:-2]
            values[_column(cell.get("r"))] = value.strip()
        if values:
            rows.append([values.get(i, "") for i in range(max(values) + 1)])
    return rows
