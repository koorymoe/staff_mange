// --- حدود العراق (OCHA COD-AB 2019 مبسّطة) والإسقاط إلى SVG؛ مشتركة بين كل خرائط النظام ---

export type Shape = { code: string; parent?: string; rings: [number, number][][] };
type Shapes = { regions: Shape[] };

export const MAP_WIDTH = 520;
export const MAP_HEIGHT = 560;

const shapeCache = new Map<string, Promise<Shapes | null>>();

export function loadShapes(level: "governorate" | "district") {
  const path = level === "governorate" ? "/geo/iraq-adm1.json" : "/geo/iraq-adm2.json";
  if (!shapeCache.has(path)) {
    shapeCache.set(path, fetch(path).then((response) => (response.ok ? (response.json() as Promise<Shapes>) : null)).catch(() => null));
  }
  return shapeCache.get(path)!;
}

export function project(shapes: Shape[]) {
  let minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity;
  for (const shape of shapes) for (const ring of shape.rings) for (const [lon, lat] of ring) {
    minX = Math.min(minX, lon); maxX = Math.max(maxX, lon); minY = Math.min(minY, lat); maxY = Math.max(maxY, lat);
  }
  const k = Math.cos((((minY + maxY) / 2) * Math.PI) / 180);
  const scale = Math.min((MAP_WIDTH - 20) / ((maxX - minX) * k || 1), (MAP_HEIGHT - 20) / ((maxY - minY) || 1));
  const offX = (MAP_WIDTH - (maxX - minX) * k * scale) / 2;
  const offY = (MAP_HEIGHT - (maxY - minY) * scale) / 2;
  return shapes.map((shape) => ({
    code: shape.code,
    d: shape.rings.map((ring) => ring.map(([lon, lat], index) =>
      `${index ? "L" : "M"}${(offX + (lon - minX) * k * scale).toFixed(1)},${(offY + (maxY - lat) * scale).toFixed(1)}`).join("") + "Z").join(""),
  }));
}
