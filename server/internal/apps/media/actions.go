package media

import "alamani/internal/core"

// MEDIA.md ٣ — الرفض = 404. التحويل نفسه يصير من صفحة المشروع بصلاحية المشروع (projects).
var ActManage = core.Define(core.ActionDef{Code: "media.manage", LabelAr: "الإعلام: يشوف المشاريع المحوّلة للتصوير، يحدد الموعد، ويأشّر صوّرنا ونشرنا ويا الرابط", Unscoped: "الإعلام للشركة كلها"})
