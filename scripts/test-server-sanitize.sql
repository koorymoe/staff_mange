-- (دازاي 11-29) سيرفر التجربة: شغّله **بعد** ما ترجّع الباكاب وقبل ما تشغّل النظام.
-- يشيل كل شي يوصل لناس حقيقيين من نسخة البيانات. ⚠️ لا تشغّله ع برود أبداً.
BEGIN;
-- إشعارات الموبايل: المفاتيح واشتراكات أجهزة الموظفين بالقاعدة نفسها — بدون هذا التجربة تدز إشعارات لموبايلاتهم
DELETE FROM "PushSubscription";
DELETE FROM "PushVapid";
-- ربط التلغرام المعلّق
DELETE FROM "TelegramLinkToken";
COMMIT;
SELECT 'push_subscriptions' AS check, count(*) FROM "PushSubscription"
UNION ALL SELECT 'push_vapid', count(*) FROM "PushVapid";
