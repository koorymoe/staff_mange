// أنواع الصور المستوردة (jpg وwebp وpng…). next-env.d.ts يولّده Next.js وقت البناء وما ينرفع،
// فبدون هذا الملف يفشل فحص الأنواع في CI لأنه يشتغل قبل البناء.
/// <reference types="next/image-types/global" />
