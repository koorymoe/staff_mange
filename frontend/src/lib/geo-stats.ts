import { api } from "./api.ts";

export type GeoSource = "users" | "institutions" | "archive" | "notifications" | "activity";
type Area = { id: number; code: string; name_ar: string; name_en: string };
type Counts = Record<string, number>;

export type GeoStats = {
  source: GeoSource;
  level: "governorate" | "district";
  scope: Area | null;
  district: number | null;
  metrics: string[];
  totals: Counts;
  area: Counts;
  unplaced: Counts;
  unplaced_all: Counts;
  regions: (Area & Counts)[];
};

export const geoStatsApi = {
  get: (source: GeoSource, governorate: number | null, district: number | null) =>
    api.get<GeoStats>(`/api/geo/stats/${source}/`, { governorate: governorate ?? undefined, district: district ?? undefined }),
};
