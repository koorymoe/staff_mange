// تسخين صفحات وضع التطوير: يطلب كل صفحة مرة بعد تشغيل الخادم، فتُترجَم مسبقاً بدل أن ينتظر المستخدم «Compiling» عند أول فتح.
// يكتشف الصفحات من مجلد src/app (فتُشمل الصفحات الجديدة تلقائياً)، ويعوّض المقاطع المتغيرة ([id]) برقم تجريبي.
// لا يغيّر شيئاً: طلبات GET فقط، والصفحات المحمية تُترجَم حتى لو أعادت توجيهاً لتسجيل الدخول.
import { readdirSync, statSync } from "node:fs";
import { join, relative, sep } from "node:path";

const root = new URL("../src/app/", import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, "$1");
const base = process.env.WARM_URL ?? "http://localhost:3000";

function pages(dir) {
  const found = [];
  for (const name of readdirSync(dir)) {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) found.push(...pages(path));
    else if (name === "page.tsx" || name === "page.ts") found.push(dir);
  }
  return found;
}

const routes = pages(root)
  .map((dir) => `/${relative(root, dir).split(sep).join("/")}`.replace(/\/$/, "") || "/")
  .filter((route) => !route.includes("(") && !route.includes("[..."))
  .map((route) => route.replace(/\[[^\]]+\]/g, "1"))
  .sort((a, b) => a.split("/").length - b.split("/").length);

async function waitForServer() {
  for (let attempt = 0; attempt < 120; attempt += 1) {
    try {
      await fetch(`${base}/login`, { redirect: "manual" });
      return true;
    } catch {
      await new Promise((resolve) => setTimeout(resolve, 2000));
    }
  }
  return false;
}

if (await waitForServer()) {
  const started = Date.now();
  for (const route of routes) {
    try {
      await fetch(`${base}${route}`, { redirect: "manual" });
    } catch {
      // صفحة فشلت ترجمتها: تُترجَم عند أول فتح كالمعتاد.
    }
  }
  console.log(`[warm-routes] ${routes.length} pages compiled in ${Math.round((Date.now() - started) / 1000)}s`);
}
