# API حجوزات البروشور (للشريك)

الزبون يحجز من البروشور، والحجز يوصل لنظامنا مباشرة بقائمة **«بانتظار التثبيت»**، وفريقنا يتواصل وياه.

- **الرابط الأساسي:** `https://<دومين-النظام>/api/public/partner`
- **المفتاح:** نعطيك مفتاح يبدي بـ`bp_`. يترسل بكل طلب برأس `X-Partner-Key`.
- المفتاح يسوي شغلتين بس: يقرا أسماء الخدمات، ويسجّل حجز. ما يكدر يقرا أي بيانات ثانية.
- CORS مفتوح، فتكدر تستدعيه من المتصفح مباشرة (`fetch`) أو من سيرفرك.

## 1) قائمة الخدمات

```
GET /api/public/partner/services
X-Partner-Key: bp_xxxxxxxx
```

الرد:

```json
[{ "id": "1c1e21b9-...", "name": "كاميرات IP", "category": null }]
```

خذ قيمة `id` لكل خدمة وحطها بالبروشور. القائمة ممكن تتغير، فالأفضل تجيبها وقت فتح الصفحة.

## 2) تسجيل حجز

```
POST /api/public/partner/bookings
X-Partner-Key: bp_xxxxxxxx
Content-Type: application/json
```

```json
{
  "name": "علي حسين",
  "phone": "07701234567",
  "serviceIds": ["1c1e21b9-..."],
  "city": "بغداد",
  "address": "المنصور — قرب ...",
  "locationUrl": "https://maps.app.goo.gl/...",
  "preferredTime": "بعد العصر",
  "notes": "أريد 4 كاميرات",
  "website": ""
}
```

| الحقل | إجباري | ملاحظة |
|---|---|---|
| `name` | ✅ | اسم الزبون، أقصى 80 حرف |
| `phone` | ✅ | رقم عراقي 11 رقم يبدي بـ`07`. الأرقام العربية والمسافات و`+964` تنقبل |
| `serviceIds` | ✅ | من 1 إلى 5 خدمات، من القائمة أعلاه |
| `city` | ✅ | المحافظة |
| `address` | ✅ | العنوان، أقصى 300 حرف |
| `locationUrl` | ❌ | رابط كوكل ماب، لازم يبدي بـ`https://` |
| `preferredTime` | ❌ | الوقت المناسب للزبون (نص حر) |
| `notes` | ❌ | ملاحظات، أقصى 1000 حرف |
| `website` | — | **حقل فخ للبوتات.** حطه بالفورم مخفي (`display:none`) وخليه فارغ دائماً |

الرد عند النجاح (`200`):

```json
{ "code": "B1234", "duplicate": false }
```

- `code` هو رقم الحجز. اعرضه للزبون: «تم استلام طلبك، رقم الطلب B1234».
- `duplicate: true` يعني نفس الرقم عنده طلب مفتوح من بروشورك خلال آخر 24 ساعة. ما ينضاف حجز ثاني، ونرجعلك نفس الرقم.

الأخطاء:

| الكود | المعنى |
|---|---|
| `400` | بيانات ناقصة أو غلط. الرسالة بـ`error` بالعربي وتكدر تعرضها للزبون |
| `401` | المفتاح غلط أو موقوف |
| `429` | طلبات كثيرة. الحد 10 حجوزات بالدقيقة من نفس الـIP |

## مثال (المتصفح)

```html
<form id="book">
  <input name="name" required> <input name="phone" required>
  <select name="service" id="svc"></select>
  <input name="city" required> <input name="address" required>
  <input name="website" style="display:none" tabindex="-1" autocomplete="off">
  <button>احجز</button>
</form>
<script>
const API = 'https://<دومين-النظام>/api/public/partner', KEY = 'bp_xxxxxxxx'
fetch(API + '/services', { headers: { 'X-Partner-Key': KEY } }).then(r => r.json())
  .then(list => list.forEach(s => svc.add(new Option(s.name, s.id))))
book.onsubmit = async (e) => {
  e.preventDefault()
  const f = Object.fromEntries(new FormData(book))
  const r = await fetch(API + '/bookings', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Partner-Key': KEY },
    body: JSON.stringify({ ...f, serviceIds: [f.service] }),
  })
  const d = await r.json()
  alert(r.ok ? 'تم استلام طلبك — رقم الطلب ' + d.code : d.error)
}
</script>
```

## مثال (curl)

```bash
curl -X POST https://<دومين-النظام>/api/public/partner/bookings \
  -H "X-Partner-Key: bp_xxxxxxxx" -H "Content-Type: application/json" \
  -d '{"name":"علي","phone":"07701234567","serviceIds":["..."],"city":"بغداد","address":"المنصور"}'
```

> المفتاح إذا انكشف أو انسرق، نوقفه من عدنا بضغطة ونعطيك واحد جديد. الحجوزات القديمة تبقى.
