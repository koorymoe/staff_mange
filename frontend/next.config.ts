import type { NextConfig } from "next";

const backendUrl = process.env.BACKEND_URL ?? "http://localhost:8000";

const nextConfig: NextConfig = {
  // وضع التطوير يُخرج الصفحة المترجَمة من الذاكرة بعد دقيقة بلا زيارة افتراضياً، فيعيد «Compiling» عند كل عودة إليها.
  // نبقيها مترجَمة طوال اليوم: تُترجَم كل صفحة مرة واحدة فقط (وتسخّنها scripts/warm-routes.mjs عند التشغيل).
  onDemandEntries: { maxInactiveAge: 24 * 60 * 60 * 1000, pagesBufferLength: 200 },
  async rewrites() {
    return [{ source: "/api/:path*", destination: `${backendUrl}/api/:path*/` }];
  },
};

export default nextConfig;
