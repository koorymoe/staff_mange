// فحص «الواجهة ما تنادي مسار ما يحمله صاحبها» (PLAN ٣.٤):
// لكل فعل بـweb/src/lib/pages.ts: موظف تجربة يحمل هذا الفعل بس (منحة عامة) يفتح الرئيسية وصفحة الفعل،
// ويضغط كل تبويب ([role=tab] أو أزرار [role=tablist]) — أي طلب API ≥400، أو خطأ بالصفحة، أو «الصفحة مو موجودة» = مشكلة.
// مراجعة الهجوم L23: «مو موجودة» تنلگى بـdata-testid="not-found" (NotFound.tsx)، مو بنص h1 (الصفحة ما بيها h1).
// للقراءة بس: كل طلب مو GET ينرد محلياً (ما يوصل السيرفر) — فالضغط ما يغيّر بيانات.
//
// للبيئة التجريبية بس (يسوي أدوار وحسابات sw*). التشغيل (السيرفر والواجهة شغالين):
//   BASE=http://localhost:5300 OWNER_USER=owner OWNER_PASSWORD=… SWEEP_PASSWORD=… node scripts/e2e/role-sweep.cjs [بادئة الفعل]
// يحتاج playwright. حد الدخول 10 بالدقيقة لكل عنوان: بـTRUSTED_PROXIES=127.0.0.1 بالـAPI (الطلبات توصله من proxy مال vite)
// X-Real-IP لكل حساب ينصدّق والفحص يمشي بلا وقفة. بلاه (تشغيل محلي عادي) الهيدر ينهمل، فالسكربت ينطر دقيقة ويعيد عند 429 — أبطأ بس يكمل.
// منو ياخذ الفعل من docs/MAP.md (مراجعة الهجوم L23): «المالك بس» ما ينمنح لأحد فما ينفحص بموظف (المالك يشوفه)،
// و«سجلاته هو / أي داخل / عام» كل موظف يحمله بلا منحة. غير هذا، رفض «ما تنمنح بدور» = مشكلة، مو «سجلاته هو» بالسكوت.
const { chromium } = require('playwright')
const fs = require('fs')
const path = require('path')

const BASE = process.env.BASE || 'http://localhost:5300'
const OWNER = process.env.OWNER_USER || 'owner'
const OWNER_PW = process.env.OWNER_PASSWORD
const PW = process.env.SWEEP_PASSWORD
if (!OWNER_PW || !PW) { console.error('OWNER_PASSWORD و SWEEP_PASSWORD لازم'); process.exit(2) }
const H = { 'X-Requested-With': 'alamani-web' }

;(async () => {
  const src = fs.readFileSync(path.join(__dirname, '../../web/src/lib/pages.ts'), 'utf8')
  const byAction = {}
  for (const m of src.matchAll(/path: '([^']+)'[^}]*?action: '([^']+)'/g)) {
    if (!m[1].includes(':')) (byAction[m[2]] = byAction[m[2]] || []).push(m[1])
  }
  // منو ياخذ كل فعل — عمود «منو» بـdocs/MAP.md (يتولد من الكتالوج)
  const who = {}
  for (const m of fs.readFileSync(path.join(__dirname, '../../docs/MAP.md'), 'utf8').matchAll(/^\| `([a-z_.]+)` \| [^|\n]+ \| ([^|\n]+?) \|/gm)) who[m[1]] = m[2].trim()
  const NO_GRANT = ['سجلاته هو', 'أي داخل', 'عام (بلا دخول)']
  const skipped = []
  const browser = await chromium.launch()
  const op = await (await browser.newContext()).newPage()
  const ol = await op.request.post(BASE + '/api/v1/auth/login', { data: { username: OWNER, password: OWNER_PW }, headers: H })
  if (ol.status() !== 200) { console.error('دخول المالك', ol.status()); process.exit(2) }
  const call = async (m, p, d) => { const r = await op.request.fetch(BASE + '/api/v1' + p, Object.assign({ method: m, headers: H }, d ? { data: d } : {})); return [r.status(), await r.json().catch(() => ({}))] }
  const day = new Date(Date.now() + 3 * 3600e3).toISOString().slice(0, 10) // بغداد
  const problems = []
  let i = 0
  for (const [action, paths] of Object.entries(byAction)) {
    if (process.argv[2] && !action.startsWith(process.argv[2])) continue
    if (!who[action]) { problems.push([action, 'not-in-map']); continue }
    if (who[action] === 'المالك بس') { skipped.push(action); continue }
    i++
    const tag = 'sw' + action.replace(/[^a-z]/g, '').slice(0, 24)
    const selfOnly = NO_GRANT.includes(who[action]) // كل موظف يحمله: بلا دور ولا منحة
    let role = null
    if (!selfOnly) {
      let c
      ;[c, role] = await call('POST', '/authz/roles', { code: tag, nameAr: 'فحص ' + action, actions: [action] })
      if (c !== 201) {
        if (JSON.stringify(role).includes('ما تنمنح بدور')) { problems.push([action, 'role', who[action], JSON.stringify(role).slice(0, 160)]); continue }
        const list = (await call('GET', '/authz/roles'))[1]
        role = Array.isArray(list) ? list.find((r) => r.code === tag) : null
        if (!role) { problems.push([action, 'role', c]); continue }
      }
    }
    const phone = '0782' + String(10000000 + [...tag].reduce((h, ch) => (h * 31 + ch.charCodeAt(0)) % 9999991, 7)).slice(1)
    let [c2, acc] = await call('POST', '/accounts', { username: tag, displayName: 'فحص ' + action, phone, password: PW })
    if (c2 !== 201) {
      const l = (await call('GET', '/accounts?q=' + tag))[1]
      const found = Array.isArray(l) ? l.find((a) => a.username === tag) : null
      if (!found) { problems.push([action, 'account', c2, JSON.stringify(acc)]); continue }
      acc = found
    }
    if (!selfOnly) {
      const [c3, g] = await call('POST', '/authz/grants', { accountId: acc.id, roleId: role.id, scope: 'global', startDate: day, reason: 'فحص الواجهة' })
      if (c3 !== 201 && !/موجود|تداخل|overlap/.test(JSON.stringify(g))) problems.push([action, 'grant', c3, JSON.stringify(g).slice(0, 160)])
    }
    const ctx = await browser.newContext({ viewport: { width: 1280, height: 900 } })
    const page = await ctx.newPage()
    let lr
    for (let tries = 0; ; tries++) {
      lr = await page.request.post(BASE + '/api/v1/auth/login', { data: { username: tag, password: PW }, headers: Object.assign({ 'X-Real-IP': '10.77.' + Math.floor(i / 200) + '.' + (i % 200 + 1) }, H) })
      if (lr.status() !== 429 || tries >= 3) break
      if (!tries) console.error('حد الدخول (429) — أنطر دقيقة وأعيد (أسرع: TRUSTED_PROXIES=127.0.0.1 بالـAPI)')
      await page.waitForTimeout(61000)
    }
    if (lr.status() !== 200) { problems.push([action, 'login', lr.status()]); await ctx.close(); continue }
    let cur = ''
    await page.route('**/api/**', (route) => (route.request().method() === 'GET' ? route.continue() : route.fulfill({ status: 200, body: '{}', contentType: 'application/json' })))
    page.on('response', (res) => { if (res.url().includes('/api/') && res.status() >= 400) problems.push([action, cur, res.status(), res.request().method() + ' ' + res.url().replace(BASE, '')]) })
    page.on('pageerror', (e) => problems.push([action, cur, 'pageerror', String(e).slice(0, 160)]))
    for (const p of ['/', ...paths]) {
      cur = p
      await page.goto(BASE + p, { waitUntil: 'networkidle' }).catch((e) => problems.push([action, p, 'goto', String(e).slice(0, 100)]))
      await page.waitForTimeout(250)
      if (p !== '/' && await page.locator('[data-testid=not-found]').count()) problems.push([action, p, 'page-not-shown'])
      // التبويبات: كل وحدة تنضغط (هنا طلعت «طلبات البروشور» لحامل الشوف بس — C8)
      const tabs = page.locator('main [role=tablist] button, main [role=tab]')
      const n = await tabs.count()
      for (let k = 0; k < n; k++) {
        const b = tabs.nth(k)
        cur = p + ' #tab ' + ((await b.textContent().catch(() => '')) || '').trim()
        await b.click({ timeout: 3000 }).catch(() => {})
        await page.waitForLoadState('networkidle').catch(() => {})
        await page.waitForTimeout(150)
        if (await page.locator('[data-testid=not-found]').count()) problems.push([action, cur, 'page-not-shown'])
      }
    }
    await ctx.close()
  }
  console.log(JSON.stringify(problems, null, 1))
  if (skipped.length) console.log('للمالك بس (ما ينفحص بموظف):', skipped.join(' '))
  console.log('actions', i, 'problems', problems.length)
  await browser.close()
  process.exit(problems.length ? 1 : 0)
})()
