// (دازاي 11-30) «بروشور عرض السعر الأولي» — ملف مرافق لعرض السعر بنفس ترتيب نموذج دازاي (9 صفحات):
// الغلاف ← الخدمات المختارة ← ماذا ستقدم لك ← التجهيزات والماركات ← ملخص السعر ←
// الضمان وما بعد البيع ← منهجية التنفيذ ← أعمال مماثلة ← تواصل معنا.
// الخدمات تنأخذ من بنود العرض (أو يختارها المستخدم ويرتبها)، وكل قسم يجمع الخدمات بلا تكرار.
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { api, put, errMsg } from '../lib/api'
import { toast } from '../ui/toast'
import {
  BROCHURES, BROCHURE_BY_KEY, BROCHURE_PAGES, OPTIONAL_PAGES, pageImg, brochureAsset, brandOfItem, detectServices, PRICE_INCLUDES, PRELIMINARY_NOTE, type BrochureProfile, type BrochureService,
  type QuotationItem,
} from '../lib/brochures'

const CONTACT = [
  ['خدمة الزبائن', '6007'],
  ['القسم الهندسي', '0782 666 9994'],
  ['قسم الحلول الأمنية', '0782 666 7773'],
  ['الموقع الإلكتروني', 'ALAMANI.IQ'],
]

const chunk = <T,>(xs: T[], n: number): T[][] => {
  const out: T[][] = []
  for (let i = 0; i < xs.length; i += n) out.push(xs.slice(i, i + n))
  return out.length ? out : [[]]
}

const CSS = `
/* (دازاي 12-02) «الدزاين كله يصير نفس دزاين البروشور»: خلفية فاتحة، عناوين كحلي ثگيلة وكلمة بمربع أزرق ملكي،
   النجمة الزرقاء، بطاقات زرقاء فاتحة مدوّرة، ومربعات كحلي للأرقام — مثل سلايدات بروشور الكاميرات. صفحات 4:3. */
.qb{direction:rtl;font-family:'Noto Kufi Arabic','Cairo',sans-serif;color:#1d2a4d}
.qb *{box-sizing:border-box;margin:0;padding:0}
.qb .pg{width:338.67mm;height:254mm;position:relative;overflow:hidden;background:linear-gradient(160deg,#f7faff 0%,#e9f0fb 100%);margin:0 auto 10mm;page-break-after:always;display:flex;flex-direction:column;padding:0 17mm}
.qb .pg:last-child{page-break-after:auto}
.qb .bar{position:absolute;top:0;left:0;right:0;height:2.4mm;background:#1238d8}
.qb .hd{display:flex;justify-content:space-between;align-items:center;padding:8mm 0 4mm;border-bottom:.5mm solid #0b1a4a;font-size:14pt;font-weight:700;color:#0b1a4a}
.qb .hd .en{font-family:'Noto Sans',sans-serif;font-size:12pt;color:#1238d8;letter-spacing:.3px}
.qb .sec{display:flex;align-items:center;gap:3mm;color:#1238d8;font-size:14pt;font-weight:700;margin-top:6mm}
.qb .sec svg{width:11mm;height:11mm;flex:none}
.qb h2{font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-size:34pt;font-weight:900;margin:2mm 0 2mm;line-height:1.45;color:#0b1a4a}
.qb h2 em{font-style:normal;background:#1238d8;color:#fff;border-radius:4mm;padding:0 5mm 1.5mm;margin-right:2mm;display:inline-block;line-height:1.35}
.qb .sub{font-size:15pt;color:#3c4b72;margin-bottom:6mm}
.qb .ft{margin-top:auto;display:flex;justify-content:space-between;align-items:center;border-top:.5mm solid #0b1a4a;padding:4mm 0 7mm;font-size:12.5pt;color:#0b1a4a;font-weight:700;font-family:'Noto Sans','Noto Kufi Arabic',sans-serif}
.qb .ft .mid{color:#3c4b72;font-weight:400;font-size:12pt}
.qb .info{display:grid;grid-template-columns:repeat(4,1fr);gap:4mm;margin:1mm 0 5mm}
.qb .info div{background:#dbe7fb;border-radius:4mm;padding:3mm 5mm}
.qb .info small{display:block;color:#1238d8;font-size:11.5pt;font-weight:700}
.qb .info b{display:block;font-size:14.5pt;color:#0b1a4a}
.qb table{width:100%;border-collapse:separate;border-spacing:0 3mm;font-size:15pt;margin-top:-3mm}
.qb th{background:#0b1a4a;color:#fff;padding:3.5mm 4mm;font-weight:700;font-size:16pt}
.qb th:first-child{border-radius:0 4mm 4mm 0}
.qb th:last-child{border-radius:4mm 0 0 4mm}
.qb td{background:#fff;color:#1d2a4d;padding:3.5mm 6mm;vertical-align:middle;box-shadow:0 .6mm 2mm rgba(11,26,74,.08)}
.qb td:first-child{border-radius:0 4mm 4mm 0}
.qb td:last-child{border-radius:4mm 0 0 4mm}
.qb td.s{text-align:center;font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-weight:800;color:#0b1a4a;font-size:17pt;line-height:1.6}
.qb td.b{text-align:center;font-family:'Noto Sans','Noto Kufi Arabic',sans-serif;font-weight:700;color:#1238d8;font-size:18pt}
.qb .tot{background:#0b1a4a;border-radius:5mm;padding:5mm 10mm;margin-top:2mm;display:flex;justify-content:space-between;align-items:center;position:relative}
.qb .tot:after{content:'';position:absolute;bottom:2.4mm;right:10mm;width:22mm;height:1.2mm;border-radius:1mm;background:#3d8bfd}
.qb .tot span{font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-size:22pt;font-weight:800;color:#fff}
.qb .tot b{font-size:32pt;font-weight:800;color:#fff;font-family:'Noto Sans','Noto Kufi Arabic',sans-serif}
.qb .feats{display:grid;grid-template-columns:1fr 1fr;gap:6mm}
.qb .feat{background:#dbe7fb;border-radius:5mm;padding:8mm 8mm;min-height:52mm}
.qb .feat h3{font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-size:20pt;font-weight:800;margin-bottom:3mm;color:#0b1a4a}
.qb .feat p{font-size:14.5pt;color:#1d2a4d;line-height:1.9}
.qb .inc{display:block;font-size:12pt;font-weight:600;line-height:1.5;opacity:.92;margin-top:2.5mm}
.qb .tot:has(.inc){padding-bottom:7mm}
.qb .tot:has(.inc):after{bottom:2mm}
.qb .pn{font-size:11.5pt;line-height:1.85;color:#3c4b72;margin:3mm 0 0;text-align:justify}
.qb.nv .pn{color:#c9d6f2}
.qb.nv .tot .inc{margin-top:2.5mm}
.qb.nv p.pn{margin-top:3mm}
.qb.sd .pn{font-size:11pt;line-height:1.75;margin:0}
.qb.sd .dk .pn{color:#dfe6ff}
.qb .wh{display:flex;align-items:center;gap:3mm;font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-size:20pt;font-weight:900;color:#0b1a4a;margin:5mm 0 3mm}
.qb .wh svg{width:9mm;height:9mm}
.qb .feats.row{grid-template-columns:repeat(4,1fr);gap:4mm}
.qb .feats.row .feat{padding:5mm 6mm;min-height:0}
.qb .feats.row .feat h3{font-size:16pt;margin-bottom:1.5mm;color:#1238d8}
.qb .feats.row .feat p{font-size:12.3pt;line-height:1.75}
.qb .val{background:#fff;border-radius:5mm;padding:6mm 8mm;margin-bottom:6mm;box-shadow:0 .6mm 2mm rgba(11,26,74,.08);border-right:2mm solid #1238d8}
.qb .val h3{font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-size:21pt;font-weight:900;margin-bottom:1mm;color:#0b1a4a}
.qb .val .pitch{display:inline-block;background:#1238d8;color:#fff;border-radius:3mm;font-size:14.5pt;font-weight:700;padding:1mm 4mm 1.6mm;margin:1mm 0 3mm}
.qb .val ul{list-style:none}
.qb .val li b{color:#1238d8}
.qb .val li{font-size:14pt;color:#1d2a4d;line-height:1.85;padding-right:6mm;position:relative;break-inside:avoid;margin-bottom:1.2mm}
.qb .val li:before{content:'';position:absolute;right:0;top:4.2mm;width:2.6mm;height:2.6mm;background:#1238d8;border-radius:.6mm;transform:rotate(45deg)}
.qb .dur{background:#0b1a4a;border-radius:5mm;padding:6mm 10mm;display:flex;justify-content:space-between;align-items:center}
.qb .dur span{font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-size:19pt;color:#fff;font-weight:800}
.qb .dur b{font-size:30pt;color:#fff}
.qb .contact .box{background:#fff;border-radius:5mm;padding:7mm 9mm;box-shadow:0 .6mm 2mm rgba(11,26,74,.08)}
.qb .contact h3{font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-size:25pt;font-weight:900;margin-bottom:4mm;color:#0b1a4a}
.qb .contact .ln{display:flex;justify-content:space-between;align-items:center;border-top:.4mm solid #c9d8f2;padding:5.5mm 0;font-size:19pt;color:#0b1a4a;font-weight:700}
.qb .contact .ln b{font-family:'Noto Sans',sans-serif;font-size:20pt;color:#fff;background:#1238d8;border-radius:3mm;padding:1mm 5mm}
.qb .muted{color:#3c4b72}
.qb .card{background:#fff;border-radius:5mm;display:flex;flex-direction:column;overflow:hidden;box-shadow:0 .6mm 2mm rgba(11,26,74,.08)}
.qb .card img{width:100%;height:70mm;object-fit:cover;display:block}
.qb .card .b{padding:6mm 7mm}
.qb .card h3{font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-size:20pt;font-weight:900;color:#0b1a4a;margin-bottom:2mm}
.qb .card p,.qb .card li{font-size:14pt;color:#1d2a4d;line-height:1.9}
/* سلايدات البروشور: المصممة بقياس الصفحة (full)، والقديمة العريضة ثنين ثنين (pair) */
.qb .pg.full,.qb .pg.pair{padding:0;background:#eef3fb;justify-content:center}
.qb .pg.full img{width:100%;height:100%;object-fit:cover;display:block}
.qb .pg.pair img{width:100%;height:50%;object-fit:contain;display:block}
/* (دازاي 12-02) «نتيجتين خل اقارن»: التصميم الكحلي (الأول) — نفس الصفحات، ألوانه بس */
.qb.nv *{box-sizing:border-box;margin:0;padding:0}
.qb.nv .pg{width:338.67mm;height:254mm;position:relative;overflow:hidden;background:#0b1730;margin:0 auto 10mm;page-break-after:always;display:flex;flex-direction:column;padding:0 17mm}
.qb.nv .pg:last-child{page-break-after:auto}
.qb.nv .bar{position:absolute;top:0;left:0;right:0;height:2.8mm;background:#3d8bfd}
.qb.nv .hd{display:flex;justify-content:space-between;align-items:center;padding:9mm 0 4mm;border-bottom:1px solid #2a4a78;font-size:15pt;font-weight:700}
.qb.nv .hd .en{font-family:'Noto Sans',sans-serif;font-size:13pt;color:#9fc3e8;letter-spacing:.3px}
.qb.nv .sec{color:#9fc3e8;font-size:15pt;font-weight:700;margin-top:9mm}
.qb.nv h2{font-size:39pt;font-weight:800;margin:4mm 0 2mm;line-height:1.35;color:#f3fbf6}
.qb.nv .sub{font-size:15.6pt;color:#c9e3d6;margin-bottom:9mm}
.qb.nv .ft{margin-top:auto;display:flex;justify-content:space-between;align-items:center;border-top:1px solid #2a4a78;padding:4mm 0 7mm;font-size:13pt;color:#9fc3e8;font-weight:700;font-family:'Noto Sans','Noto Kufi Arabic',sans-serif}
.qb.nv .ft .mid{color:#9fc3e8;font-weight:400;font-size:12.3pt}
.qb.nv .info{display:grid;grid-template-columns:repeat(4,1fr);background:#10294f;margin:2mm 0 8mm}
.qb.nv .info div{padding:2.5mm 5mm;border-left:1px solid #2a4a78}
.qb.nv .info div:last-child{border-left:none}
.qb.nv .info small{display:block;color:#9fc3e8;font-size:11.7pt}
.qb.nv .info b{display:block;font-size:14.3pt;color:#d6f3e3}
.qb.nv table{width:100%;border-collapse:collapse;font-size:15pt}
.qb.nv th{background:#3d8bfd;color:#f3fbf6;padding:5mm 4mm;font-weight:700;font-size:16.2pt;border:1px solid #2a4a78}
.qb.nv td{background:#10294f;color:#c9f0da;padding:4mm 6mm;border:1px solid #2a4a78;vertical-align:middle}
.qb.nv td.s{text-align:center;font-weight:800;color:#e3f6ec;font-size:18.2pt;line-height:1.9}
.qb.nv td.b{text-align:center;font-family:'Noto Sans','Noto Kufi Arabic',sans-serif;font-weight:700;color:#9fc3e8;font-size:18.2pt}
.qb.nv td .it{padding:3.4mm 0;border-bottom:1px solid #2a4a78}
.qb.nv td .it:last-child{border-bottom:none}
.qb.nv .tot{background:#3d8bfd;padding:7mm 9mm;margin-top:7mm;display:flex;justify-content:space-between;align-items:center}
.qb.nv .tot span{font-size:22.1pt;font-weight:800;color:#f3fbf6}
.qb.nv .tot b{font-size:32.5pt;font-weight:800;color:#f3fbf6;font-family:'Noto Sans','Noto Kufi Arabic',sans-serif}
.qb.nv .feats{display:grid;grid-template-columns:1fr 1fr;gap:8mm 9mm}
.qb.nv .feat{background:#10294f;padding:9mm 8mm;border-right:1.6mm solid #3d8bfd;min-height:58mm}
.qb.nv .feat h3{font-size:20.8pt;margin-bottom:4mm;color:#f3fbf6}
.qb.nv .feat p{font-size:15pt;color:#c9e3d6;line-height:2}
.qb.nv .val{background:#10294f;padding:7mm 8mm;border-right:1.6mm solid #3d8bfd;margin-bottom:7mm}
.qb.nv .val h3{font-size:20.8pt;margin-bottom:3mm;color:#f3fbf6}
.qb.nv .val ul{list-style:none}
.qb.nv .val li{font-size:14.3pt;color:#c9e3d6;line-height:1.9;padding-right:5mm;position:relative;break-inside:avoid;margin-bottom:1.5mm}
.qb.nv .val li:before{content:'';position:absolute;right:0;top:4.4mm;width:2.4mm;height:2.4mm;background:#3d8bfd;border-radius:50%}
.qb.nv .dur{background:#10294f;padding:6mm 9mm;border-right:1.6mm solid #3d8bfd;display:flex;justify-content:space-between;align-items:center}
.qb.nv .dur span{font-size:19.5pt;color:#9fc3e8;font-weight:700}
.qb.nv .dur b{font-size:31.2pt;color:#f3fbf6}
.qb.nv .contact .box{background:#10294f;padding:8mm 9mm;border-right:1.6mm solid #3d8bfd}
.qb.nv .contact h3{font-size:26pt;margin-bottom:5mm;color:#f3fbf6}
.qb.nv .contact .ln{display:flex;justify-content:space-between;border-top:1px solid #2a4a78;padding:6mm 0;font-size:19.5pt;color:#e3f6ec}
.qb.nv .contact .ln b{font-family:'Noto Sans',sans-serif;font-size:20.8pt;color:#9fc3e8}
.qb.nv .muted{color:#9fc3e8}
.qb.nv .card{background:#10294f;border-right:1.6mm solid #3d8bfd;display:flex;flex-direction:column;overflow:hidden}
.qb.nv .card img{width:100%;height:70mm;object-fit:cover;display:block}
.qb.nv .card .b{padding:6mm 7mm}
.qb.nv .card h3{font-size:20.8pt;color:#f3fbf6;margin-bottom:2mm}
.qb.nv .card p,.qb.nv .card li{font-size:14.3pt;color:#c9e3d6;line-height:1.9}
.qb.nv .pg.full,.qb.nv .pg.pair{padding:0;background:#0b1730;justify-content:center}
.qb.nv .pg.full img{width:100%;height:100%;object-fit:cover;display:block}
.qb.nv .pg.pair img{width:100%;height:50%;object-fit:contain;display:block}
.qb.nv .wh{font-size:20pt;font-weight:800;color:#f3fbf6;margin:5mm 0 3mm}
.qb.nv .feats.row{grid-template-columns:repeat(4,1fr);gap:4mm}
.qb.nv .feats.row .feat{padding:5mm 6mm;min-height:0}
.qb.nv .feats.row .feat h3{font-size:16pt;margin-bottom:1.5mm}
.qb.nv .feats.row .feat p{font-size:12.3pt;line-height:1.75}
.qb.nv .val .pitch{display:inline-block;background:#3d8bfd;color:#fff;border-radius:2mm;font-size:14.5pt;font-weight:700;padding:1mm 4mm 1.6mm;margin:1mm 0 3mm}
.qb.nv .val li b{color:#f3fbf6}
.qb.nv h2 em{background:#3d8bfd}
.qb.nv .sec svg line:nth-child(n+5),.qb.nv .wh svg line:nth-child(n+5){stroke:#0b1730}
.qb.nv .sec svg line:nth-child(-n+4),.qb.nv .wh svg line:nth-child(-n+4){stroke:#3d8bfd}
.qb.nv .sec{display:flex;align-items:center;gap:3mm;margin-top:6mm}
.qb.nv .wh{display:flex;align-items:center;gap:3mm}
.qb.nv h2{font-size:34pt;margin:2mm 0 2mm}
.qb.nv .info{margin:1mm 0 5mm}
.qb.nv th{padding:3.5mm 4mm}
.qb.nv td{padding:3.5mm 6mm}
.qb.nv .tot{padding:5mm 10mm;margin-top:2mm}
.qb.nv .info{gap:0}
.qb.nv .info div{background:transparent;border-radius:0}
.qb.nv .feats.row .feat h3{color:#f3fbf6}
.qb.nv .feat{border-radius:0}
.qb.nv .tot:after{display:none}
.qb.nv .hd{color:#f3fbf6;border-bottom:1px solid #2a4a78}
.qb.nv .ft{border-top:1px solid #2a4a78}
.qb.nv .contact .ln{border-top:1px solid #2a4a78}
/* (دازاي 12-02) النموذج الثالث «مطابق للبروشور»: كل صفحة = سلايدين بقياس البروشور (2000×707) فوگ بعض،
   الرمادي بنقشة الكاميرات وتابها، أو الكحلي الغامق بشريطه الأبيض — والنجمة والعناوين بلون الخدمة */
.qb.sd .pg.pair,.qb.sd .pg.sl{padding:0;background:#fff;justify-content:center;align-items:center;gap:4mm}
.qb.sd .pg.pair img{width:100%;height:auto}
.qb.sd .s{position:relative;width:338.67mm;height:119.7mm;overflow:hidden;flex:none;background-size:100% 100%}
.qb.sd .dk .s{background:#0b1124}
.qb.sd .dk .s:before{content:'';position:absolute;left:0;top:0;bottom:0;width:11.2mm;background:#fff}
.qb.sd .tab{position:absolute;left:0;top:0;width:11.2mm;height:44mm;display:flex;flex-direction:column;align-items:center;justify-content:space-between;padding:4mm 0 3mm;z-index:1}
.qb.sd .dk .tab{background:#0b1124;border-radius:0 0 0 4mm;height:35mm}
.qb.sd .tab span{writing-mode:vertical-rl;font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-weight:700;font-size:10pt;line-height:1.15;color:#142a8c;max-height:28mm;overflow:hidden;text-align:center}
.qb.sd .dk .tab span{color:#fff}
.qb.sd .tab i{width:7.5mm;height:7.5mm;border-radius:50%;background:#142a8c;display:flex;align-items:center;justify-content:center}
.qb.sd .dk .tab i{background:#fff}
.qb.sd .tab i svg{width:4.6mm;height:4.6mm;fill:none;stroke:#fff;stroke-width:2;stroke-linecap:round;stroke-linejoin:round}
.qb.sd .dk .tab i svg{stroke:#0b1124}
/* (دازاي 12-02) «نفس نوع خط البروشور»: Alexandria لكل شي بالسلايدات — العناوين والنص والأرقام */
.qb.sd .pg.sl,.qb.sd .pg.sl *{font-family:'Alexandria',sans-serif !important}
.qb.sd .hd2{position:absolute;right:10mm;top:10mm;width:88mm;display:flex;gap:3mm;align-items:flex-start}
.qb.sd .hd2>svg{width:18mm;height:18mm;flex:none}
.qb.sd .hd2 b{display:block;font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-weight:600;font-size:22pt;line-height:1.3;color:#1a44c9}
.qb.sd .dk .hd2 b{color:#fff}
.qb.sd .hd2>svg line:nth-child(-n+4){stroke:#1a44c9}
.qb.sd .or .hd2>svg line:nth-child(-n+4){stroke:#f5a623}
.qb.sd .dk.bl .hd2>svg line:nth-child(-n+4){stroke:#4c6bff}
.qb.sd .gy .hd2>svg line:nth-child(n+5){stroke:#d0d0d2}
.qb.sd .dk .hd2>svg line:nth-child(n+5){stroke:#0b1124}
.qb.sd .bd{position:absolute;right:104mm;left:18mm;top:9mm;bottom:8mm;display:flex;flex-direction:column;justify-content:center;gap:4mm;color:#3d3d48}
.qb.sd .dk .bd{color:#d5dbec}
.qb.sd .inf{display:grid;grid-template-columns:repeat(4,1fr);gap:3mm}
.qb.sd .inf div,.qb.sd .svs div,.qb.sd .lns div{background:#fff;border-radius:3.5mm;padding:3mm 4.5mm}
.qb.sd .dk .inf div,.qb.sd .dk .svs div,.qb.sd .dk .lns div{background:#16204a}
.qb.sd .inf small{display:block;font-size:11.2pt;font-weight:700;color:#1a44c9}
.qb.sd .or .inf small{color:#f5a623}
.qb.sd .inf b{display:block;font-size:13.9pt;color:#1b1f3b}
.qb.sd .dk .inf b{color:#fff}
.qb.sd .svs{display:flex;flex-wrap:wrap;gap:3mm}
.qb.sd .svs b{font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-size:14.5pt;color:#1b1f3b}
.qb.sd .dk .svs b{color:#fff}
.qb.sd .svs span{font-family:'Noto Sans',sans-serif;font-size:13.2pt;font-weight:700;color:#1a44c9;margin-right:3mm}
.qb.sd .or .svs span{color:#f5a623}
.qb.sd .tt{background:#1a44c9;border-radius:5mm;padding:5mm 9mm;display:flex;justify-content:space-between;align-items:center;color:#fff}
.qb.sd .or .tt{background:#f5a623;color:#0b1124}
.qb.sd .tt span{font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-size:18.5pt;font-weight:800}
.qb.sd .tt b{font-family:'Noto Sans','Noto Kufi Arabic',sans-serif;font-size:29pt;font-weight:800}
.qb.sd .steps{display:grid;grid-template-columns:repeat(4,1fr);gap:4mm}
.qb.sd .bx{background:#1a44c9;border-radius:4mm;height:30mm;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:1.5mm;color:#fff;text-align:center;padding:0 2mm}
.qb.sd .dk.bl .bx{background:#2f4be0}
.qb.sd .or .bx{background:#f5a623;color:#0b1124}
.qb.sd .bx em{font-style:normal;width:8.5mm;height:8.5mm;border-radius:50%;background:#fff;color:#1a44c9;font-weight:800;font-size:13.2pt;display:flex;align-items:center;justify-content:center}
.qb.sd .or .bx em{color:#0b1124}
.qb.sd .bx b{font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-size:14.5pt;line-height:1.3}
.qb.sd .steps p{font-size:12.5pt;line-height:1.7;margin-top:2mm;text-align:center}
.qb.sd .pt{align-self:flex-start;background:#1a44c9;color:#fff;border-radius:2.5mm;padding:1mm 4mm 1.5mm;font-size:14.5pt;font-weight:700}
.qb.sd .or .pt{background:#f5a623;color:#0b1124}
.qb.sd .lead{font-size:15.2pt;line-height:1.8}
.qb.sd .dots{list-style:none}
.qb.sd .dots.c2{columns:1}
.qb.sd .dots li{padding-right:5.5mm;font-size:13.6pt;line-height:1.75;padding-right:4.5mm;position:relative;break-inside:avoid;margin-bottom:1.6mm}
.qb.sd .dots li:before{content:'';position:absolute;right:0;top:3.4mm;width:2.4mm;height:2.4mm;background:#1a44c9;transform:rotate(45deg)}
.qb.sd .or .dots li:before{background:#f5a623}
.qb.sd .dk.bl .dots li:before{background:#4c6bff}
.qb.sd .dots strong{color:#1a44c9}
.qb.sd .or .dots strong{color:#f5a623}
.qb.sd .dk.bl .dots strong{color:#8ea2ff}
.qb.sd .two{display:grid;grid-template-columns:1fr 1fr;gap:8mm}
.qb.sd .two h4{font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-size:17.2pt;color:#1b1f3b;margin-bottom:1.5mm}
.qb.sd .dk .two h4{color:#fff}
.qb.sd .bk{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:4mm;align-items:center}
.qb.sd .lns{display:grid;grid-template-columns:1fr 1fr;gap:3mm}
.qb.sd .lns div{display:flex;justify-content:space-between;align-items:center;padding:4mm 5mm}
.qb.sd .lns span{font-size:13.9pt;font-weight:700}
.qb.sd .lns b{font-family:'Noto Sans',sans-serif;font-size:15.8pt;color:#1a44c9}
.qb.sd .or .lns b{color:#f5a623}
.qb.sd .side{display:flex;gap:3mm;align-items:stretch}
.qb.sd .du{background:#1a44c9;color:#fff;border-radius:3mm;padding:3mm 5mm;display:flex;flex-direction:column;justify-content:center;text-align:center}
.qb.sd .or .du{background:#f5a623;color:#0b1124}
.qb.sd .du span{font-size:13.2pt;font-weight:700}
.qb.sd .du b{font-size:21.1pt}
.qb.sd .qr{background:#fff;border-radius:3mm;padding:2mm;text-align:center}
.qb.sd .qr img{width:25mm;height:25mm;display:block;margin:0 auto}
.qb.sd .qr small{font-size:9.9pt;color:#0b1a4a;font-weight:700}
.qb.sd .hd2 b{white-space:nowrap}
.qb.sd .lns span,.qb.sd .lns b{white-space:nowrap}
.qb.sd .lns span{font-size:10pt}
.qb.sd .lns b{font-size:11pt;margin-right:2mm}
.qb.sd .du{min-width:24mm}
.qb.sd .lns div{padding:3mm 3.5mm}
.qb.sd .ftn{font-size:11.9pt;opacity:.85}
@media print{.qb .pg{margin:0}}
`

// نجمة البروشور الزرقاء (٨ أذرع مفرّغة) — رسم بدل صورة حتى تبقى حادة بالطباعة
const Star = () => <svg viewBox="0 0 100 100" aria-hidden="true">
  {[0, 45, 90, 135].map((r) => <line key={r} x1="50" y1="8" x2="50" y2="92" transform={`rotate(${r} 50 50)`} stroke="#1238d8" strokeWidth="17" strokeLinecap="round" />)}
  {[0, 45, 90, 135].map((r) => <line key={`w${r}`} x1="50" y1="8" x2="50" y2="92" transform={`rotate(${r} 50 50)`} stroke="#f4f7fd" strokeWidth="7" strokeLinecap="round" />)}
</svg>

// (دازاي 12-02) أيقونة التاب تدل على السلايد (مثل كاميرا البروشور): السعر، الضمان، التواصل، أو الخدمة نفسها
const TAB_ICONS: Record<string, ReactNode> = {
  price: <><path d="M20.6 13.4l-7.2 7.2a2 2 0 0 1-2.8 0L3 13V3h10l7.6 7.6a2 2 0 0 1 0 2.8z" /><circle cx="7.5" cy="7.5" r="1.5" /></>,
  warranty: <><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" /><path d="M8.5 12l2.5 2.5 4.5-5" /></>,
  contact: <path d="M22 16.9v3a2 2 0 0 1-2.2 2 19.8 19.8 0 0 1-8.6-3.1 19.5 19.5 0 0 1-6-6A19.8 19.8 0 0 1 2.1 4.2 2 2 0 0 1 4.1 2h3a2 2 0 0 1 2 1.7c.1.9.4 1.8.7 2.7a2 2 0 0 1-.5 2.1L8 9.8a16 16 0 0 0 6 6l1.3-1.3a2 2 0 0 1 2.1-.5c.9.3 1.8.6 2.7.7a2 2 0 0 1 1.7 2z" />,
  value: <><circle cx="12" cy="8.5" r="6" /><path d="M8.5 13.5L7 22l5-3 5 3-1.5-8.5" /></>,
  cctv: <><path d="M3 6.5l13 3.5-2 5.5L3 12z" /><path d="M16 10l4 1-1 3.5-4.2-.9" /><path d="M6 12.8V19H3" /></>,
  solar: <><circle cx="12" cy="12" r="4" /><path d="M12 2v2.5M12 19.5V22M2 12h2.5M19.5 12H22M4.9 4.9l1.8 1.8M17.3 17.3l1.8 1.8M4.9 19.1l1.8-1.8M17.3 6.7l1.8-1.8" /></>,
  network: <><path d="M2 8.8a15 15 0 0 1 20 0" /><path d="M5 12.6a10.5 10.5 0 0 1 14 0" /><path d="M8.5 16.3a5.5 5.5 0 0 1 7 0" /><circle cx="12" cy="20" r="1" /></>,
  fire: <path d="M12 2c.8 3.6 5 5.8 5 11a5 5 0 0 1-10 0c0-2.8 1.6-4 2-6.5 1.2 1 2 2.3 2.2 3.6C12.6 8 12.4 4.8 12 2z" />,
  intrusion: <><path d="M6 16v-5a6 6 0 0 1 12 0v5l2 2H4z" /><path d="M10 21a2 2 0 0 0 4 0" /></>,
  smarthome: <><path d="M3 11l9-8 9 8v10H3z" /><path d="M10 21v-6h4v6" /></>,
  access: <><rect x="5" y="11" width="14" height="10" rx="2" /><path d="M8 11V8a4 4 0 0 1 8 0v3" /><path d="M12 15v2" /></>,
  computers: <><rect x="3" y="4" width="18" height="12" rx="1.5" /><path d="M8 20h8M12 16v4" /></>,
  backup: <><rect x="2.5" y="7" width="16" height="10" rx="1.5" /><path d="M21 10.5v3M6.5 10v4M10.5 10v4" /></>,
  maintenance: <path d="M14.7 6.3a4 4 0 0 0-5.4 5.4L3 18l3 3 6.3-6.3a4 4 0 0 0 5.4-5.4l-2.6 2.6-2.6-.6-.6-2.6z" />,
}
const TabIcon = ({ k }: { k: string }) => <svg viewBox="0 0 24 24" aria-hidden="true">{TAB_ICONS[k] ?? TAB_ICONS.value}</svg>

// سلايد بقياس البروشور (النموذج الثالث): التاب الجانبي باسم القسم، والعنوان بالنجمة يمين، والمحتوى يسار
const Slide = ({ tone, icon, tab, t1, t2, children }: { tone: string; icon: string; tab: string; t1: string; t2?: string; children: ReactNode }) => <div className={tone}><div className="s" style={tone.startsWith('gy') ? { backgroundImage: `url(${brochureAsset('v2/bg-grey.jpg')})` } : undefined}>
  <div className="tab"><span>{tab}</span><i><TabIcon k={icon} /></i></div>
  <div className="hd2"><Star /><div><b>{t1}</b>{t2 && <b>{t2}</b>}</div></div>
  <div className="bd">{children}</div>
</div></div>

// (12-09) خطوط Google ما تنحمّل بـv2 (سياسة الأمان CSP: الخطوط من نفس الموقع بس) — الخط من خطوط الجهاز لحد ما نستضيفها

// (12-09) نقل من القديم: نفس الصفحة والتصميم، والبيانات من عرض v2 (آخر نسخة) — البند يتعرّف على خدمته
// من وصفه ومن فئة خدمة الكتالوج. v2 ما بيه «اسم المشروع» ولا «مدة التنفيذ» بالعرض، فتطلع «—» / ما تطلع.
const fmt = (n: number) => n.toLocaleString('en-US')
type Quotation = {
  id: string; quotationNumber: string; customerName: string; projectName: string; validUntil: string | null
  netTotal: number; taxPercent: number; duration?: string; items: QuotationItem[]
}
type V2Line = { kind: string; serviceId: string | null; description: string; total: number }
type V2Detail = {
  id: string; code: string; customer: string; validUntil: string | null; profile: BrochureProfile | null
  versions: { validUntil: string | null; sums: { taxPct: number; total: number }; lines: V2Line[] }[]
}
type V2Svc = { id: string; nameAr: string; category: string }

export default function QuotationProfilePage({ id, onBack }: { id: string; onBack: () => void }) {
  const [q, setQ] = useState<Quotation | null>(null)
  const [profile, setProfile] = useState<BrochureProfile>({})
  const [saving, setSaving] = useState(false)
  const [printing, setPrinting] = useState(false)
  const ref = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!id) return
    Promise.all([api<V2Detail>('/quotations/' + id), api<V2Svc[]>('/services').catch(() => [] as V2Svc[])]).then(([x, svcs]) => {
      const v = x.versions[0]
      const cat = new Map(svcs.map((s) => [s.id, `${s.category} ${s.nameAr}`]))
      setQ({
        id: x.id, quotationNumber: x.code, customerName: x.customer, projectName: '', validUntil: x.validUntil ?? v?.validUntil ?? null,
        netTotal: v?.sums.total ?? 0, taxPercent: v?.sums.taxPct ?? 0,
        items: (v?.lines ?? []).map((l) => ({ productName: l.description, category: l.serviceId ? cat.get(l.serviceId) ?? null : null, totalPrice: l.total })),
      })
      if (x.profile) setProfile(x.profile)
    }).catch((e) => toast(errMsg(e), true))
  }, [id])

  const detected = useMemo(() => detectServices(q?.items ?? []), [q])
  const services: BrochureService[] = useMemo(() => {
    const keys = profile.manual && profile.services?.length ? profile.services : detected.order
    return keys.map((k) => BROCHURE_BY_KEY[k]).filter(Boolean)
  }, [profile.manual, profile.services, detected.order])

  if (!q) return <div style={{ padding: 24 }}>جاري التحميل…</div>

  const keys = services.map((s) => s.key)
  const setKeys = (k: string[]) => setProfile({ ...profile, services: k, manual: true })
  const toggle = (k: string) => setKeys(keys.includes(k) ? keys.filter((x) => x !== k) : [...keys, k])
  const move = (i: number, d: number) => {
    const k = [...keys]; const j = i + d
    if (j < 0 || j >= k.length) return
    ;[k[i], k[j]] = [k[j], k[i]]; setKeys(k)
  }
  const warranty = (k: string) => profile.warranty?.[k] ?? ''
  // (دازاي 12-05) السعر «الأولي» وجنبه شنو يشمل فعلاً (من مربعات الإعدادات — الافتراضي الكل)
  const incl = PRICE_INCLUDES.filter((x) => (profile.includes ?? PRICE_INCLUDES).includes(x))
  const toggleIncl = (x: string) => setProfile({ ...profile, includes: incl.includes(x as typeof incl[number]) ? incl.filter((y) => y !== x) : PRICE_INCLUDES.filter((y) => y === x || incl.includes(y)) })
  const priceLabel = <span>السعر الإجمالي الأولي{q.taxPercent ? ' (شامل الضريبة)' : ''}{incl.length > 0 && <small className="inc">يشمل {incl.join(' و')}</small>}</span>
  const work = (k: string) => profile.works?.[k] ?? ''

  // البنود حسب الخدمة — البند الي ما تعرّف على خدمة يروح لـ«بنود أخرى»
  const groups: { key: string; title: string; items: Quotation['items'] }[] = []
  q.items.forEach((it, i) => {
    const k = detected.byItem[i] && keys.includes(detected.byItem[i]!) ? detected.byItem[i]! : 'other'
    let g = groups.find((x) => x.key === k)
    if (!g) { g = { key: k, title: k === 'other' ? 'بنود أخرى' : BROCHURE_BY_KEY[k].title, items: [] }; groups.push(g) }
    g.items.push(it)
  })
  groups.sort((a, b) => (a.key === 'other' ? 1 : b.key === 'other' ? -1 : keys.indexOf(a.key) - keys.indexOf(b.key)))

  const total = services.length
  // (دازاي 12-02) «الدزاينات مال البروشورات نفسهن اعتمدهن»: نموذج ثالث — كلشي سلايدات بقياس البروشور ونفس خلفيته وألوانه
  // (دازاي 12-02) الافتراضي «مطابق للبروشور» — نزل ع برود حتى يشوفونه بالنظام وبعده ينتظر موافقة الإطلاق
  const slidesTheme = (profile.theme ?? 'slides') === 'slides'
  const validity = q.validUntil ? q.validUntil.slice(0, 10).split('-').reverse().join('/') : '—'
  let pageNo = 0
  const pages: ReactNode[] = []
  const Head = () => <div className="hd"><span>شركة الأماني &nbsp;|&nbsp; بروشور عرض السعر الأولي</span><span className="en">AL AMANI / PROJECT PROPOSAL</span></div>
  const Foot = ({ n }: { n: number }) => <div className="ft"><span>ALAMANI.IQ</span><span className="mid">عرض رقم {q.quotationNumber}</span><span style={{ direction: 'ltr' }}>{String(n).padStart(2, '0')} / {String(pageNo).padStart(2, '0')}</span></div>
  const push = (_dark: boolean, body: ReactNode) => {
    flushImgs()
    pageNo += 1
    const n = pageNo
    pages.push(<div key={n} className="pg"><div className="bar" /><Head />{body}<Foot n={n} /></div>)
  }
  // (دازاي 12-01) «الصور ماريدهن يتكررن ولا صور خدمة مو مشمولة»: كل صورة تطلع مرة وحدة بالبروفايل،
  // والثانية ترجع null فالبطاقة تطلع بلا صورة. وماكو صور عامة (الضمان والتواصل) من خدمة ثانية.
  const usedImgs = new Set<string>()
  const once = (src?: string | null) => {
    if (!src || usedImgs.has(src)) return null
    usedImgs.add(src)
    return src
  }
  // صفحة من ملف البروشورات المعتمد كما هي
  const shownPages = new Set<number>()
  // (دازاي 12-01) «كل ثنين من هذن الزغار يصيرن سلايد واحد»: صفحات البروشور تنجمع ثنين ثنين بصفحة وحدة
  let pending: number[] = []
  const flushImgs = () => {
    if (pending.length % 2 === 1) {
      // «ميصير يضل فراغ»: العدد فردي ← تنشال أقل صفحة أهمية (أو الوحيدة إذا بس وحدة ما تنشال)
      const drop = OPTIONAL_PAGES.find((n) => pending.includes(n))
      if (drop !== undefined) pending = pending.filter((n) => n !== drop)
    }
    for (let i = 0; i < pending.length; i += 2) {
      const pair = pending.slice(i, i + 2)
      pageNo += 1
      pages.push(<div key={`p${pair.join('-')}`} className="pg pair">{pair.map((n) => <img key={n} src={pageImg(n)} alt="" />)}</div>)
    }
    pending = []
  }
  const pushImg = (nums: number[] | undefined) => (nums ?? []).forEach((num) => {
    if (shownPages.has(num)) return
    shownPages.add(num)
    pending.push(num)
  })
  const withPages = services.filter((s) => BROCHURE_PAGES[s.key])

  // (دازاي 12-01) الترتيب النهائي: غلاف الملف نفسه (ص١ بتصميمه) ← جزء بروشور الخدمة الي يشرح شغلها
  // (بلا تعريف الشركة ولا «قيمنا») ← البراندات ← السعر ← الضمان وما بعد الخدمة ← شنو تقدملك ← تواصل/احجز الآن.
  // ١. الغلاف (دازاي 12-02): تصميم الشركة نفسه (الشعار، «قسم المشاريع الهندسية»، 6007 والـQR) — بلا
  // «قسم الحلول الأمنية». الصورة مرتّبة بـ٤:٣ بقياس صفحات البروفايل: public/brochures/v3/cover.jpg.
  // بيانات العرض (العميل، المشروع، الرقم، الصلاحية) بصفحة السعر.
  pageNo += 1
  // (دازاي 12-02) «ألوانها لا تغير، فقط زيد دقتها»: نفس صورة الغلاف بألوانها الأصلية — مأخوذة من ص١ بملف
  // البروشورات المعتمد بدقته الأصلية (1524×1078)، ومكبّرة بعناية لـ2400×1800 (٤:٣)، بلا «قسم الحلول الأمنية».
  pages.push(<div key="cover" className="pg full"><img src={brochureAsset('v3/cover.jpg')} alt="شركة الأماني — قسم المشاريع الهندسية" /></div>)

  // ٢. جزء البروشور الي يشرح شغل كل خدمة (التعريف بالخدمة والأنظمة والأعمال)
  // الخدمة الي إلها سلايدات مصممة بقياس البروفايل تنعرض هي (كل وحدة صفحة)، وغيرها من الملف القديم ثنين ثنين
  withPages.forEach((sv) => {
    const bp = BROCHURE_PAGES[sv.key]
    if (bp.designed?.length && !slidesTheme) {
      flushImgs()
      bp.designed.forEach((src) => { pageNo += 1; pages.push(<div key={src} className="pg full"><img src={brochureAsset(src)} alt="" /></div>) })
      return
    }
    pushImg(bp.intro)
    pushImg(bp.works)
    pushImg(bp.brands)
  })
  // ٣. البراندات: صفحات ماركات البروشور + الأجهزة والماركات من بنود العرض
  const svcGroups = groups.map((g) => {
    const brands = Array.from(new Set(g.items.map((it) => brandOfItem(it)).filter(Boolean))) as string[]
    return { ...g, brands: brands.length ? brands : (g.key !== 'other' ? BROCHURE_BY_KEY[g.key].brands.slice(0, 3) : []) }
  })
  if (slidesTheme) {
    flushImgs()
    const amountBy = new Map<string, number>()
    q.items.forEach((it, i) => { const k = detected.byItem[i]; if (k && keys.includes(k)) amountBy.set(k, (amountBy.get(k) ?? 0) + (it.totalPrice || 0)) })
    const mainKey = [...services].sort((a, b) => (amountBy.get(b.key) ?? 0) - (amountBy.get(a.key) ?? 0))[0]?.key
    // لون البروشور حسب الخدمة الرئيسية: الكاميرات رمادي بنقشته، والطاقة/الذكي/الإنذار كحلي غامق
    // (دازاي 12-02) «كل التفاصيل تترتب حسب نوع الخدمة»: كل خدمة بلون بروشورها — الكاميرات رمادي بنقشته،
    // الطاقة كحلي وبرتقالي، والذكي والسرقة والحريق كحلي وأزرق. السعر والضمان والحجز بلون الخدمة الرئيسية.
    const toneOf = (k?: string) => `${k && ['solar', 'smarthome', 'intrusion', 'fire'].includes(k) ? 'dk' : 'gy'} ${k === 'solar' ? 'or' : 'bl'}`
    const tone = toneOf(mainKey)
    const wLines = services.filter((s) => warranty(s.key)).map((s) => `${s.title}: ${warranty(s.key)}`)
    const list: ReactNode[] = []
    // خدمة ماإلها صفحات بالملف (مثل الشبكات): سلايد تعريف بشغلها
    // «ميصير يضل فراغ»: إذا عدد السلايدات طلع فردي، أول شي تنشال سلايد تعريف وحدة من الخدمات الي ما إلها صفحات
    // (ماذا ستقدم لك يغطيها)، وإذا ماكو، آخر خدمتين يندمجن بسلايد «ماذا ستقدم لك» وحدة
    const noPageSv = services.filter((sv) => !BROCHURE_PAGES[sv.key])
    const oddBase = (noPageSv.length + 3 + services.length) % 2 === 1
    const intros = oddBase && noPageSv.length ? noPageSv.slice(0, -1) : noPageSv
    intros.forEach((sv) => list.push(<Slide tone={toneOf(sv.key)} icon={sv.key} key={`i${sv.key}`} tab={sv.title} t1="خدماتنا" t2={sv.title}>
      <p className="lead">{sv.short}</p>
      <ul className="dots c2">{sv.products.map((x) => <li key={x}>{x}</li>)}</ul>
    </Slide>))
    list.push(<Slide tone={tone} icon="price" key="price" tab="عرض السعر" t1="عرض السعر" t2="الأولي">
      <div className="inf">
        <div><small>العميل</small><b>{q.customerName}</b></div>
        <div><small>المشروع</small><b>{q.projectName || '—'}</b></div>
        <div><small>رقم العرض</small><b><bdi dir="ltr">{q.quotationNumber}</bdi></b></div>
        <div><small>صالح لغاية</small><b><bdi dir="ltr">{validity}</bdi></b></div>
      </div>
      <div className="svs">{svcGroups.map((g) => <div key={g.key}><b>{g.title}</b><span dir="ltr">{g.brands.join(' • ') || '—'}</span></div>)}</div>
      <div className="tt">{priceLabel}<b dir="ltr">{fmt(q.netTotal)} د.ع</b></div>
      <p className="pn">{PRELIMINARY_NOTE}</p>
    </Slide>)
    list.push(<Slide tone={tone} icon="warranty" key="war" tab="الضمان" t1="الضمان وخدمات" t2="ما بعد البيع">
      <div className="steps">{[
        ['الضمان', wLines.length ? wLines.join(' • ') : 'مدة الضمان لكل جهاز حسب شروط الشركة المصنعة.'],
        ['الدعم الفني', 'استقبال طلبات الدعم عبر خدمة الزبائن 6007 وفق المدد المتفق عليها.'],
        ['الصيانة الدورية', 'زيارات وفحوص حسب الخطة أو الاشتراك المختار.'],
        ['قطع الغيار والاستبدال', 'حسب شروط الضمان وتوفر القطع ونطاق العقد.'],
      ].map(([h, t], i) => <div key={h}><div className="bx"><em>{i + 1}</em><b>{h}</b></div><p>{t}</p></div>)}</div>
    </Slide>)
    // «ماذا ستقدم لك»: سلايد لكل خدمة — وإذا المجموع فردي، آخر خدمتين يندمجن بسلايد حتى ما تبقى صفحة نص فاضية
    const vals = services.map((sv) => ({ sv, b: sv.benefits ?? [sv.value] }))
    const merge = (list.length + 1 + vals.length) % 2 === 1 && vals.length >= 2
    const single = merge ? vals.slice(0, -2) : vals
    single.forEach(({ sv, b }) => list.push(<Slide tone={toneOf(sv.key)} icon={sv.key} key={`v${sv.key}`} tab={sv.title} t1="ماذا ستقدم لك" t2={sv.title}>
      {sv.pitch && <div className="pt">{sv.pitch}</div>}
      <ul className="dots c2">{b.map((x) => { const [l, ...r] = x.split(' — '); return <li key={x}>{r.length ? <><strong>{l}</strong> — {r.join(' — ')}</> : x}</li> })}</ul>
    </Slide>))
    if (merge) {
      const two = vals.slice(-2)
      list.push(<Slide tone={tone} icon="value" key="v2" tab="القيمة المقدمة" t1="ماذا ستقدم لك" t2="هذه المنظومات">
        <div className="two">{two.map(({ sv, b }) => <div key={sv.key}><h4>{sv.title}</h4>
          <ul className="dots">{b.slice(0, 3).map((x) => { const [l, ...r] = x.split(' — '); return <li key={x}>{r.length ? <><strong>{l}</strong> — {r.join(' — ')}</> : x}</li> })}</ul></div>)}</div>
      </Slide>)
    }
    list.push(<Slide tone={tone} icon="contact" key="book" tab="تواصل معنا" t1="احجز الآن" t2="لنبدأ مشروعك معاً">
      <div className="bk">
        <div className="lns">
          <div><span>خدمة الزبائن</span><b>6007</b></div>
          <div><span>القسم الهندسي</span><b dir="ltr">0782 666 9994</b></div>
          <div><span>قسم الحلول الأمنية</span><b dir="ltr">0782 666 7773</b></div>
          <div><span>الموقع الإلكتروني</span><b dir="ltr">ALAMANI.IQ</b></div>
        </div>
        <div className="side">
          {q.duration && <div className="du"><span>مدة التنفيذ</span><b>{q.duration}</b></div>}
          <div className="qr"><img src={brochureAsset('v3/qr-alamani.svg')} alt="" /><small>امسح وتصفّح متجرنا</small></div>
        </div>
      </div>
      <p className="ftn">شركة الأماني للتجارة العامة | كربلاء المقدسة — هذا العرض صالح لغاية <bdi dir="ltr">{validity}</bdi></p>
    </Slide>)
    chunk(list, 2).forEach((pair, i) => { pageNo += 1; pages.push(<div key={`s${i}`} className="pg sl">{pair}</div>) })
  } else {
  // خدمة ماإلها صفحات بالملف (مثل الشبكات): بطاقة تعريف بشغلها بس
  const noPages = services.filter((sv) => !BROCHURE_PAGES[sv.key])
  if (noPages.length) chunk(noPages, 2).forEach((part) => push(true, <>
    <div className="sec"><Star />01 / الخدمة</div>
    <h2>{part.length === 1 ? <em>{part[0].title}</em> : <>الخدمات <em>المشمولة بالعرض</em></>}</h2>
    <div className="sub">تصميم وتجهيز وتنفيذ ودعم فني حسب نطاق المشروع.</div>
    <div style={{ display: 'grid', gridTemplateColumns: `repeat(${part.length}, 1fr)`, gap: '8mm' }}>
      {part.map((s) => <div key={s.key} className="card">
        {(() => { const src = once(s.work); return src ? <img src={src} alt="" /> : null })()}
        <div className="b"><h3>{s.title}</h3><p>{s.short}</p>
          <ul style={{ listStyle: 'none', marginTop: '2mm', columns: 2 }}>{s.products.map((x) => <li key={x}>• {x}</li>)}</ul></div>
      </div>)}
    </div>
  </>))

  const info = <div className="info">
    <div><small>العميل</small><b>{q.customerName}</b></div>
    <div><small>المشروع</small><b>{q.projectName || '—'}</b></div>
    <div><small>رقم العرض</small><b><bdi dir="ltr">{q.quotationNumber}</bdi></b></div>
    <div><small>صالح لغاية</small><b><bdi dir="ltr">{validity}</bdi></b></div>
  </div>

  // ٤. السعر والضمان (دازاي 12-02): «المكونات كلها احذفها، خليلي فقط السعر الإجمالي» — الخدمة وماركاتها
  // والإجمالي — و«سلايد الضمان يصعد ويا سلايد السعر، يصيرن سلايد واحد»: الضمان وما بعد البيع تحت الإجمالي.
  const wLines = services.filter((s) => warranty(s.key)).map((s) => `${s.title}: ${warranty(s.key)}`)
  const sumPages = chunk(svcGroups, 3)
  sumPages.forEach((part, pi) => push(true, <>
    <div className="sec"><Star />02 / السعر والضمان</div>
    <h2>عرض السعر <em>الأولي</em></h2>
    {info}
    <table>
      <thead><tr><th style={{ width: '45%' }}>الخدمة</th><th>العلامات التجارية</th></tr></thead>
      <tbody>{part.map((g) => <tr key={g.key}>
        <td className="s">{g.title}</td>
        <td className="b">{g.brands.join(' • ') || '—'}</td>
      </tr>)}</tbody>
    </table>
    {pi === sumPages.length - 1 && <>
      <div className="tot">{priceLabel}<b dir="ltr">{fmt(q.netTotal)} د.ع</b></div>
      <p className="pn">{PRELIMINARY_NOTE}</p>
      <div className="wh"><Star />الضمان وخدمات ما بعد البيع</div>
      <div className="feats row">
        <div className="feat"><h3>الضمان</h3><p>{wLines.length ? wLines.join(' • ') : 'مدة الضمان لكل جهاز حسب شروط الشركة المصنعة.'}</p></div>
        <div className="feat"><h3>الدعم الفني</h3><p>استقبال طلبات الدعم عبر خدمة الزبائن 6007 وفق المدد المتفق عليها.</p></div>
        <div className="feat"><h3>الصيانة الدورية</h3><p>زيارات وفحوص حسب الخطة أو الاشتراك المختار.</p></div>
        <div className="feat"><h3>قطع الغيار والاستبدال</h3><p>حسب شروط الضمان وتوفر القطع ونطاق العقد.</p></div>
      </div>
    </>}
  </>))
  withPages.forEach((sv) => { if (!BROCHURE_PAGES[sv.key].designed) pushImg(BROCHURE_PAGES[sv.key].after) })

  // ٦. شنو راح تقدملك هاي الخدمة
  const valPages = chunk(services, 2)
  valPages.forEach((part, pi) => push(true, <>
    <div className="sec"><Star />03 / القيمة المقدمة</div>
    <h2>ماذا ستقدم لك <em>{total === 1 ? 'هذه المنظومة؟' : 'هذه المنظومات؟'}</em></h2>
    <div className="sub">حلول مصممة لتمنحك الأمان والراحة والقيمة لسنوات.</div>
    {/* (دازاي 12-02) «عبارات تسويقية حسب كل خدمة»: جملة للخدمة، وكل نقطة تبدي بعبارة بارزة */}
    {part.map((s) => <div key={s.key} className="val"><h3>{s.title}</h3>
      {s.pitch && <div className="pitch">{s.pitch}</div>}
      <ul>{(s.benefits ?? [s.value]).map((b) => { const [lead, ...rest] = b.split(' — '); return <li key={b}>{rest.length ? <><b>{lead}</b> — {rest.join(' — ')}</> : b}</li> })}</ul></div>)}
    {pi === valPages.length - 1 && q.duration && <div className="dur"><span>مدة التنفيذ</span><b>{q.duration}</b></div>}
  </>))

  // ٧. تواصل معنا / احجز الآن
  push(true, <>
    <div className="sec"><Star />04 / تواصل معنا</div>
    <h2>احجز الآن — <em>لنبدأ مشروعك معاً</em></h2>
    <div className="sub">شركة الأماني للتجارة العامة | كربلاء المقدسة — هذا العرض صالح لغاية <bdi dir="ltr">{validity}</bdi></div>
    <div className="contact">
      <div className="box"><h3>للحجز والاستفسار</h3>
        {CONTACT.map(([l, v]) => <div key={l} className="ln"><span>{l}</span><b dir="ltr">{v}</b></div>)}
      </div>
    </div>
  </>)

  }

  const save = async () => {
    setSaving(true)
    try { await put('/quotations/' + q.id + '/profile', profile); toast('انحفظ البروشور ✅') }
    catch (e) { toast(errMsg(e), true) }
    finally { setSaving(false) }
  }
  // (دازاي 12-02) تصميمين للمقارنة: البروشور (الافتراضي) والكحلي — ينحفظ ويا البروفايل
  const navyTheme = profile.theme === 'classic'
  const qbClass = navyTheme ? 'qb nv' : slidesTheme ? 'qb sd' : 'qb'
  // الطباعة بإطار مخفي — النافذة الجديدة چانت تعتمد على سكربت داخلي يمنعه أمان الموقع (CSP) فما تطبع
  const print = () => {
    const html = ref.current?.innerHTML ?? ''
    document.getElementById('qb-print')?.remove()
    const f = document.createElement('iframe')
    f.id = 'qb-print'
    f.style.cssText = 'position:fixed;width:0;height:0;border:0;right:0;bottom:0'
    document.body.appendChild(f)
    const d = f.contentDocument!
    d.open()
    d.write(`<!DOCTYPE html><html dir="rtl" lang="ar"><head><meta charset="UTF-8"><title>بروشور عرض السعر ${q.quotationNumber}</title><base href="${window.location.origin}/">
<style>@page{size:338.67mm 254mm;margin:0}body{margin:0;-webkit-print-color-adjust:exact;print-color-adjust:exact}${CSS}</style></head>
<body><div class="${qbClass}">${html}</div></body></html>`)
    d.close()
    setPrinting(true)
    const imgs = Array.from(d.images)
    void Promise.race([
      Promise.all([d.fonts?.ready, ...imgs.map((i) => i.complete ? 0 : new Promise((r) => { i.onload = i.onerror = r }))]),
      new Promise((r) => setTimeout(r, 6000)),
    ]).then(() => { setPrinting(false); f.contentWindow?.focus(); f.contentWindow?.print() })
  }

  return (
    <div style={{ padding: '16px' }}>
      <style>{CSS}</style>
      <div className="no-print" style={{ maxWidth: '297mm', margin: '0 auto 16px', background: 'var(--surface, #fff)', borderRadius: 12, padding: 16, border: '1px solid #d6dfec' }}>
        <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap', marginBottom: 12 }}>
          <button type="button" onClick={onBack} style={{ padding: '8px 14px', borderRadius: 10, border: '1px solid #cfdcec', background: 'transparent', cursor: 'pointer' }}>→ رجوع</button>
          <b style={{ fontSize: 17 }}>بروشور عرض السعر الأولي — {q.quotationNumber}</b>
          <span style={{ flex: 1 }} />
          <span style={{ display: 'inline-flex', border: '1px solid #cfdcec', borderRadius: 10, overflow: 'hidden' }}>
            {([['slides', 'مطابق للبروشور'], ['brochure', 'تصميم البروشور'], ['classic', 'التصميم الكحلي']] as const).map(([k, t]) => <button key={k} type="button" onClick={() => setProfile({ ...profile, theme: k })}
              style={{ padding: '8px 14px', border: 'none', cursor: 'pointer', fontWeight: 700, background: (profile.theme ?? 'slides') === k ? '#1238d8' : 'transparent', color: (profile.theme ?? 'slides') === k ? '#fff' : 'inherit' }}>{t}</button>)}
          </span>
          <button type="button" disabled={saving} onClick={save} style={{ padding: '10px 22px', borderRadius: 10, fontWeight: 800, fontSize: 15, cursor: 'pointer', border: 'none', background: '#16a34a', color: '#fff', opacity: saving ? 0.6 : 1 }}>{saving ? 'جاري الحفظ…' : '💾 حفظ'}</button>
          <button type="button" disabled={printing} onClick={print} style={{ padding: '10px 22px', borderRadius: 10, fontWeight: 800, fontSize: 15, cursor: 'pointer', border: 'none', background: 'linear-gradient(135deg,#1d4ed8,#3d8bfd)', color: '#fff', boxShadow: '0 4px 14px rgba(29,78,216,.35)', opacity: printing ? 0.7 : 1 }}>{printing ? 'جاري التجهيز…' : '🖨️ طباعة / حفظ PDF'}</button>
        </div>
        <div style={{ fontSize: 13, marginBottom: 6 }}>الخدمات {profile.manual ? '(اخترتها بإيدك)' : '(تلقائي من مواد العرض)'} — اضغط لإضافة أو شيل، والأسهم للترتيب
          {profile.manual && <button type="button" onClick={() => setProfile({ ...profile, services: [], manual: false })} style={{ marginInlineStart: 8, padding: '2px 10px', borderRadius: 999, border: '1px solid #3d8bfd', background: 'transparent', cursor: 'pointer' }}>↺ رجّع تلقائي</button>}
        </div>
        <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap', marginBottom: 10 }}>
          {BROCHURES.map((b) => <button key={b.key} type="button" onClick={() => toggle(b.key)}
            style={{ padding: '4px 10px', borderRadius: 999, border: '1px solid #3d8bfd', background: keys.includes(b.key) ? '#3d8bfd' : 'transparent', color: keys.includes(b.key) ? '#fff' : 'inherit', cursor: 'pointer' }}>{b.title}</button>)}
        </div>
        {services.map((s, i) => <div key={s.key} style={{ display: 'flex', gap: 6, alignItems: 'center', marginBottom: 6, flexWrap: 'wrap' }}>
          <button type="button" onClick={() => move(i, -1)} disabled={i === 0} aria-label="قبل">▲</button>
          <button type="button" onClick={() => move(i, 1)} disabled={i === services.length - 1} aria-label="بعد">▼</button>
          <b style={{ minWidth: 150 }}>{i + 1}. {s.title}</b>
          <input placeholder="الضمان (مثلاً: سنتان)" value={warranty(s.key)} style={{ flex: 1, minWidth: 160 }}
            onChange={(e) => setProfile({ ...profile, warranty: { ...profile.warranty, [s.key]: e.target.value } })} />
          <input placeholder="عمل مماثل (اسم المشروع / الموقع)" value={work(s.key)} style={{ flex: 1, minWidth: 200 }}
            onChange={(e) => setProfile({ ...profile, works: { ...profile.works, [s.key]: e.target.value } })} />
        </div>)}
        {!services.length && <div style={{ color: '#c0392b' }}>ما تعرّفت على خدمة من البنود — اختار الخدمات من فوق.</div>}
        <div style={{ fontSize: 13, marginTop: 8, display: 'flex', gap: 10, flexWrap: 'wrap', alignItems: 'center' }}>
          <b>السعر يشمل فعلاً:</b>
          {PRICE_INCLUDES.map((x) => <label key={x} style={{ display: 'inline-flex', gap: 4, alignItems: 'center', cursor: 'pointer' }}>
            <input type="checkbox" checked={incl.includes(x)} onChange={() => toggleIncl(x)} />{x}</label>)}
          <span style={{ color: '#64748b' }}>— شيل الصح عن اللي مو داخل بالسعر</span>
        </div>
      </div>
      <div style={{ overflowX: 'auto' }}>
        <div className={qbClass} ref={ref}>{services.length ? pages : null}</div>
      </div>
    </div>
  )
}
