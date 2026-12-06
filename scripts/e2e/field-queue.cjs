// فحص طابور الميدان بلا نت (قواعد الحجوزات ٤.٣ — مراجعة الهجوم C6 وC13 وC31).
// بلا سيرفر: كل طلب /api/v1 ينرد من هنا (route)، فيشتغل على `npm run dev` بـweb/ بس.
//   BASE=http://localhost:5300 node scripts/e2e/field-queue.cjs
// يحتاج playwright. يطلع «FAIL …» لكل خطأ، ويخلص بـexit 1 إذا أكو.
const { chromium } = require('playwright')

const BASE = process.env.BASE || 'http://localhost:5300'
let fails = 0
const check = (ok, name, extra) => {
  if (!ok) fails++
  console.log((ok ? 'ok   ' : 'FAIL ') + name + (ok || extra === undefined ? '' : ' — ' + JSON.stringify(extra)))
}

// ── سيرفر وهمي ──
const S = { me: 'A', offline: false, status: {}, sent: [] }
const acct = (id) => ({ id, kind: 'staff', username: 'leader' + id, displayName: 'ليدر ' + id, phone: null, email: null, isOwner: false, active: true, deactivatedAt: null, deactivationReason: null, lastLoginAt: null, createdAt: '2026-01-01T00:00:00Z' })
const field = { round: 1, next: 'arrived', minPhotos: 1, photos: [], report: null, timeline: null,
  stages: ['received', 'materials', 'departed'].map((st, i) => ({ round: 1, stage: st, at: '2026-12-06T0' + (7 + i) + ':00:00Z', distance: null, origin: st === 'departed' ? 'company' : null, by: 'ليدر A' })) }
const booking = { id: 'B1', code: 'BK-000001', customer: 'زبون التجربة', phone: '07700000000', address: 'بغداد', status: 'confirmed', appointment: '2026-12-06', shift: 'morning', start: '09:00', duration: 60,
  notes: null, deviceCount: null, vehicleType: null, crew: [{ accountId: 'A', name: 'ليدر A', role: 'leader' }], lines: [], field }

async function api(route) {
  const req = route.request()
  const url = new URL(req.url())
  const p = url.pathname.replace('/api/v1', '')
  if (S.offline) return route.abort('internetdisconnected')
  const json = (status, body) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })
  if (req.method() === 'POST' && /^\/me\/bookings\/[^/]+\/(stages|photos|report)$/.test(p)) {
    const kind = p.split('/').pop()
    const body = kind === 'photos' ? null : JSON.parse(req.postData() || '{}')
    S.sent.push({ as: S.me, kind, stage: body && body.stage })
    if (S.delay) await new Promise((ok) => setTimeout(ok, S.delay))
    const st = S.status[kind] || (kind === 'photos' ? 201 : 200)
    return json(st, st < 300 ? { id: 'x' } : { error: 'رد تجربة ' + st })
  }
  if (p === '/me') return S.me ? json(200, acct(S.me)) : json(401, { error: 'سجّل دخول' })
  if (p === '/me/capabilities') return json(200, [{ action: 'bookings.my', label: 'حجوزاتي', scopes: ['self'] }])
  if (p === '/me/menu') return json(200, [])
  if (p === '/me/bookings') return json(200, [booking])
  if (p === '/me/bookings/B1') return json(200, booking)
  if (p === '/auth/logout') return json(200, {})
  return json(200, req.method() === 'GET' ? [] : {})
}

;(async () => {
  const browser = await chromium.launch()
  const ctx = await browser.newContext({ viewport: { width: 390, height: 844 } })
  const page = await ctx.newPage()
  await page.route('**/api/v1/**', api)
  // نفس نسخة الوحدة اللي تستعملها الواجهة (vite يضيف ?t= لملف تعدّل)
  await page.addInitScript(() => {
    window.__fq = () => (performance.getEntriesByType('resource').map((e) => e.name).find((n) => n.includes('/src/ui/fieldQueue.ts')) || '/src/ui/fieldQueue.ts')
  })
  await page.goto(BASE + '/me/bookings')
  await page.getByText('BK-000001').waitFor()
  const Q = (fn, arg) => page.evaluate(async ([src, a]) => {
    const m = await import(window.__fq())
    return new Function('m', 'a', 'return (async () => {' + src + '})()')(m, a)
  }, [fn, arg])
  const reset = async () => {
    S.sent = []
    S.status = {}
    await page.evaluate(() => localStorage.removeItem('alamani-field-queue'))
  }

  // ── C6: خطأ مو نهائي (401، 5xx، 429، 408) = الحركة تبقى؛ الرفض النهائي (400) بس يشيلها ──
  for (const st of [503, 502, 401, 429, 408]) {
    await reset()
    S.status.stages = st
    const left = await Q(`m.queueStage('A', 'B1', { stage: 'arrived', at: '2026-12-06T10:00:00Z' }); const r = await m.flush('A'); return [m.queued('A').length, r.errors.length]`)
    check(left[0] === 1 && left[1] === 0 && S.sent.length === 1, 'C6 stage ' + st + ' keeps the item', left)
  }
  await reset()
  S.status.photos = 503
  let r = await Q(`const f = new File([new Uint8Array([255,216,255,224,1,2,3])], 'a.jpg', { type: 'image/jpeg' }); await m.queuePhoto('A', 'B1', f, '2026-12-06T10:00:00Z'); await m.flush('A'); return m.queued('A').length`)
  check(r === 1, 'C6 photo 503 keeps the item (and its file)', r)
  S.status.photos = 201
  r = await Q(`await m.flush('A'); return m.queued('A').length`)
  check(r === 0 && S.sent.filter((x) => x.kind === 'photos').length === 2, 'C6 photo uploads on retry', { r, sent: S.sent })
  await reset()
  S.status.stages = 400
  r = await Q(`m.queueStage('A', 'B1', { stage: 'arrived', at: '2026-12-06T10:00:00Z' }); const x = await m.flush('A'); return [m.queued('A').length, x.errors]`)
  check(r[0] === 0 && r[1].length === 1 && r[1][0].includes('«وصول»'), 'C6 final refusal (400) drops with a message', r)

  // ── C31: الحركة باسم صاحبها — ما ترتفع بجلسة غيره، والخروج يوقف الرفع ──
  await reset()
  r = await Q(`m.queueStage('A', 'B1', { stage: 'arrived', at: '2026-12-06T10:00:00Z' }); await m.flush('B'); return [m.queued('A').length, m.queued('B').length]`)
  check(r[0] === 1 && r[1] === 0 && S.sent.length === 0, 'C31 another account does not replay A\'s items', { r, sent: S.sent })
  await reset()
  r = await Q(`m.queueStage('A', 'B1', { stage: 'arrived', at: '2026-12-06T10:00:00Z' }); m.queueStage('A', 'B1', { stage: 'started', at: '2026-12-06T10:05:00Z' });
    const p = m.flush('A'); m.stopFieldQueue(); await p; return m.queued('A').length`)
  check(r === 2 && S.sent.length === 0, 'C31 sign-out stops the running flush', { r, sent: S.sent })

  // ── C13: بترتيب الضغط (الصور والتقرير قبل «إنجاز»)، ومرة وحدة حتى لو انطلبت سوة ──
  await reset()
  await Q(`m.queueStage('A', 'B1', { stage: 'started', at: '2026-12-06T10:05:00Z' })
    await m.queuePhoto('A', 'B1', new File([new Uint8Array([255,216,255,224,9])], 'b.jpg', { type: 'image/jpeg' }), '2026-12-06T10:10:00Z')
    m.queueReport('A', 'B1', { outcome: 'complete' })
    m.queueStage('A', 'B1', { stage: 'finished', at: '2026-12-06T10:20:00Z' })
    await Promise.all([m.flush('A'), m.flush('A'), m.flush('A')])`)
  const order = S.sent.map((x) => x.stage || x.kind).join(',')
  check(order === 'started,photos,report,finished', 'C13 flush keeps press order, once', order)

  // ── C13 بالشاشة: بلا نت الكارت يبقى، المراحل تمشي، الصور والتقرير ينحفظون، ولما يرجع النت يرتفعن بالترتيب ──
  await reset()
  await page.goto(BASE + '/me/bookings')
  await page.getByText('BK-000001').click()
  await page.getByRole('button', { name: /سجّل «وصول»/ }).waitFor()
  S.offline = true
  await page.getByRole('button', { name: /سجّل «وصول»/ }).click()
  await page.getByRole('button', { name: /سجّل «بدء»/ }).waitFor({ timeout: 15000 }).catch(() => undefined)
  check(await page.getByText('BK-000001').count() === 1, 'C13 card stays after an offline press')
  check(await page.getByText('Failed to fetch').count() === 0, 'C13 no raw "Failed to fetch"')
  check(await page.getByRole('button', { name: /سجّل «بدء»/ }).count() === 1, 'C13 next stage computed on the device')
  if (await page.getByRole('button', { name: /سجّل «بدء»/ }).count()) {
    await page.getByRole('button', { name: /سجّل «بدء»/ }).click()
    await page.getByRole('button', { name: /سجّل «إنجاز»/ }).waitFor({ timeout: 15000 }).catch(() => undefined)
  }
  const fileInput = page.locator('input[type=file]')
  check(await fileInput.count() === 1, 'C13 photo input shows after an offline «بدء»')
  if (await fileInput.count()) {
    await fileInput.setInputFiles({ name: 'c.jpg', mimeType: 'image/jpeg', buffer: Buffer.from([255, 216, 255, 224, 7]) })
    await page.getByText('انحفظت الصور بالجهاز').first().waitFor({ timeout: 5000 }).catch(() => undefined)
    await page.getByRole('button', { name: 'حفظ التقرير' }).click()
    await page.getByText('انحفظ التقرير بالجهاز').first().waitFor({ timeout: 5000 }).catch(() => undefined)
    await page.getByRole('button', { name: /سجّل «إنجاز»/ }).click()
    await page.waitForTimeout(1500)
  }
  // تنقّل داخل الواجهة بلا نت (يطلع ويرجع لحجوزاتي): آخر نسخة تبقى ويا تنبيه عربي
  const go = (path) => page.evaluate((u) => { history.pushState({}, '', u); window.dispatchEvent(new PopStateEvent('popstate')) }, path)
  await go('/')
  await page.waitForTimeout(300)
  await go('/me/bookings')
  await page.getByText('آخر نسخة انحملت').first().waitFor({ timeout: 5000 }).catch(() => undefined)
  check(await page.getByText('BK-000001').count() === 1, 'C13 offline re-open shows the last loaded list')
  check(await page.getByText('آخر نسخة انحملت').count() >= 1 && await page.getByText('Failed to fetch').count() === 0, 'C13 offline banner is Arabic')
  await page.getByText('BK-000001').click()
  await page.waitForTimeout(500)
  if (process.env.SHOT) await page.screenshot({ path: process.env.SHOT, fullPage: true }) // صورة الشاشة بلا نت (اختياري)
  const pending = await page.evaluate(() => JSON.parse(localStorage.getItem('alamani-field-queue') || '[]').length)
  check(pending === 5 && S.sent.length === 0, 'C13 five offline actions saved on the device', { pending, sent: S.sent })
  S.offline = false
  await page.evaluate(() => window.dispatchEvent(new Event('online')))
  await page.waitForTimeout(1500)
  const order2 = S.sent.map((x) => x.stage || x.kind).join(',')
  check(order2 === 'arrived,started,photos,report,finished', 'C13 back online: uploaded in press order', order2)

  // ── C31 بالشاشة: الخروج ثم دخول حساب ثاني — حركات A ما ترتفع باسمه ──
  await reset()
  await Q(`m.queueStage('A', 'B1', { stage: 'arrived', at: '2026-12-06T11:00:00Z' })`)
  await Q(`m.stopFieldQueue()`)
  S.me = 'B'
  await page.goto(BASE + '/me/bookings')
  await page.getByText('BK-000001').waitFor()
  await page.waitForTimeout(800)
  check(S.sent.filter((x) => x.as === 'B').length === 0, 'C31 next user on the device does not replay A\'s queue', S.sent)
  check(await page.evaluate(() => JSON.parse(localStorage.getItem('alamani-field-queue') || '[]').filter((x) => x.account === 'A').length) >= 1, 'C31 A\'s items wait for A')

  // App: انتهاء الجلسة (ونفس الشي الخروج) يوقف الرفع الشغال — الحركة الثانية ما تنطلب
  await reset()
  S.delay = 600
  r = await page.evaluate(async () => {
    const m = await import(window.__fq())
    m.queueStage('B', 'B1', { stage: 'arrived', at: '2026-12-06T12:00:00Z' })
    m.queueStage('B', 'B1', { stage: 'started', at: '2026-12-06T12:05:00Z' })
    const p = m.flush('B')
    await new Promise((ok) => setTimeout(ok, 200))
    window.dispatchEvent(new Event('alamani:session-expired'))
    await p
    return m.queued('B').length
  })
  S.delay = 0
  check(r === 1 && S.sent.length === 1, 'C31 App sign-out hook stops the queue (session expired)', { r, sent: S.sent })

  await browser.close()
  console.log(fails ? fails + ' FAIL' : 'ALL OK')
  process.exit(fails ? 1 : 0)
})().catch((e) => { console.error(e); process.exit(2) })
