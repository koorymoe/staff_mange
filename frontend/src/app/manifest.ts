import type { MetadataRoute } from "next";

// يجعل النظام قابلاً للتثبيت على الموبايل والحاسوب كتطبيق بأيقونة الكلية.
export default function manifest(): MetadataRoute.Manifest {
  return {
    name: "نظام كلية الأسباط الجامعة",
    short_name: "الأسباط",
    description: "بوابة النظام الجامعي لكلية الأسباط الجامعة",
    lang: "ar",
    dir: "rtl",
    start_url: "/",
    scope: "/",
    display: "standalone",
    orientation: "portrait",
    background_color: "#f6f3ec",
    theme_color: "#0f4d34",
    icons: [
      { src: "/icon.png", sizes: "512x512", type: "image/png", purpose: "any" },
      { src: "/icon.png", sizes: "512x512", type: "image/png", purpose: "maskable" },
    ],
  };
}
