// A small inline icon set (stroke icons, 24×24), so the interface needs no icon library.

const PATHS = {
  dashboard: "M3 3h8v8H3zM13 3h8v5h-8zM13 12h8v9h-8zM3 14h8v7H3z",
  box: "M3.5 7.5 12 3l8.5 4.5L12 12zM3.5 7.5V16l8.5 4.5 8.5-4.5V7.5M12 12v8.5",
  grid: "M4 4h7v7H4zM13 4h7v7h-7zM4 13h7v7H4zM13 13h7v7h-7z",
  in: "M12 3v12M7 10l5 5 5-5M4 21h16",
  out: "M12 15V3M7 8l5-5 5 5M4 21h16",
  swap: "M3 8h13M12 4l4 4-4 4M21 16H8M12 20l-4-4 4-4",
  undo: "M3 12a9 9 0 1 0 3-6.7M3 4v5h5",
  truck: "M3 6h11v10H3zM14 9h4l3 3v4h-7M7 19a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM17 19a2 2 0 1 0 0-4 2 2 0 0 0 0 4z",
  trash: "M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v6M14 11v6",
  file: "M6 3h8l4 4v14H6zM14 3v4h4M9 12h6M9 16h6",
  cart: "M3 4h2l2.5 11h10L20 7H6.5M9 20a1 1 0 1 0 0-2 1 1 0 0 0 0 2zM17 20a1 1 0 1 0 0-2 1 1 0 0 0 0 2z",
  building: "M4 21V5l8-2v18M12 7l8 2v12M8 8h1M8 12h1M8 16h1M16 12h1M16 16h1M3 21h18",
  clipboard: "M9 4h6v3H9zM7 5H5v16h14V5h-2M9 12l2 2 4-4",
  lock: "M6 11h12v10H6zM8 11V7a4 4 0 0 1 8 0v4",
  home: "M3 21h18M5 21V9l7-5 7 5v12M9.5 21v-5h5v5",
  users: "M9 10a3.2 3.2 0 1 0 0-6.4A3.2 3.2 0 0 0 9 10zM2.5 20c0-3.5 3-6 6.5-6s6.5 2.5 6.5 6M17.5 10.4a2.4 2.4 0 1 0 0-4.8M15 14.2c2.7.3 4.8 2.4 4.8 5.3",
  calendar: "M3 5h18v16H3zM3 10h18M8 3v4M16 3v4",
  bell: "M18 8a6 6 0 1 0-12 0c0 7-3 9-3 9h18s-3-2-3-9M13.7 21a2 2 0 0 1-3.4 0",
  clock: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 7v5l3 2",
  barcode: "M4 6v12M7 6v12M10 6v12M14 6v12M17 6v12M20 6v12",
  warehouse: "M3 21V9l9-6 9 6v12M7 21v-8h10v8M7 17h10",
  list: "M9 6h11M9 12h11M9 18h11M4 6h.01M4 12h.01M4 18h.01",
  ruler: "M3 17 17 3l4 4L7 21zM7 13l2 2M10 10l2 2M13 7l2 2",
  printer: "M6 9V3h12v6M6 17H4v-6h16v6h-2M7 14h10v7H7z",
  menu: "M4 6h16M4 12h16M4 18h16",
  close: "M6 6l12 12M18 6 6 18",
  search: "M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14zM20 20l-4-4",
  chevron: "M15 6l-6 6 6 6",
  plus: "M12 5v14M5 12h14",
  alert: "M12 4 2.5 20h19zM12 10v4M12 17h.01",
  check: "M5 12l4 4 10-10",
  logout: "M15 4h4v16h-4M10 8l-4 4 4 4M6 12h10",
} as const;

export type IconName = keyof typeof PATHS;

export function Icon({ name, size = 18 }: { name: IconName; size?: number }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.8}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d={PATHS[name]} />
    </svg>
  );
}
