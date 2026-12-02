from django.test import SimpleTestCase

from apps.archive.services.rich_text import clean, fill, is_rich


class RichTextTests(SimpleTestCase):
    def test_plain_text_untouched(self):
        text = "السيد العميد المحترم\n<لا وسوم>"
        self.assertFalse(is_rich(text))
        self.assertEqual(clean(text), text)
        self.assertEqual(fill("رقم {{number}}", {"number": "<b>1</b>"}), "رقم <b>1</b>")

    def test_keeps_formatting(self):
        text = ('<p style="text-align: center; font-family: Amiri; font-size: 16pt; line-height: 1.8">'
                '<strong>م/</strong> <u>تأييد</u> <span style="color: #c00000">مهم</span></p>'
                '<table><tbody><tr><td colspan="2">خلية</td></tr></tbody></table><hr><div class="page-break"></div>')
        out = clean(text)
        for part in ('text-align: center', 'font-family: Amiri', 'font-size: 16pt', '<strong>م/</strong>', '<u>تأييد</u>',
                     'color: #c00000', 'colspan="2"', '<hr>', 'class="page-break"'):
            self.assertIn(part, out)

    def test_strips_dangerous(self):
        text = ('<p onclick="x()">نص<script>alert(1)</script><img src=x onerror=alert(1)>'
                '<a href="javascript:x">رابط</a><span style="background: url(http://evil); color: red">ح</span>'
                '<iframe src="x">داخل</iframe><span class="evil page-break">ص</span></p>')
        out = clean(text)
        for bad in ("onclick", "script", "alert", "<img", "<a", "href", "url(", "iframe", "داخل", "evil"):
            self.assertNotIn(bad, out)
        self.assertIn("نص", out)
        self.assertIn("رابط", out)
        self.assertIn("color: red", out)

    def test_fill_escapes_values_in_rich_text(self):
        out = fill("<p>إلى {{party}}</p>", {"party": "<script>x</script>"})
        self.assertNotIn("<script>", out)
        self.assertIn("&lt;script&gt;", out)

    def test_unclosed_tags_closed(self):
        self.assertEqual(clean("<p><strong>غامق"), "<p><strong>غامق</strong></p>")
