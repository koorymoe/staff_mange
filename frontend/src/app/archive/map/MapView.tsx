"use client";

import { MapPinned } from "lucide-react";
import GeoStatsMap from "@/components/GeoStatsMap";
import { ARCHIVE, holds } from "@/lib/archive";
import forms from "../../contact-methods/contact-methods.module.css";
import { ArchiveFrame, type PageProps } from "../shared";

/** خريطة توزيع الكتب في صفحة مستقلة (تبويب «الخريطة»)، مع زر للعودة إلى «نظرة عامة». */
export default function MapView(props: PageProps) {
  const content = props.dictionary.archive;
  const geoMap = props.dictionary.geoMap;
  return (
    <ArchiveFrame {...props} title={geoMap?.sources.archive.title ?? content.sections.map} description={geoMap?.sources.archive.basis ?? content.overview.mapDescription} icon={MapPinned}
      trail={[{ href: "/archive", label: content.title }]}>
      {(options) => (
        !holds(options.codes, ARCHIVE.view) ? <p className={forms.empty}>{content.noAccess}</p>
          : geoMap ? <GeoStatsMap source="archive" content={geoMap} locale={props.locale} hideBanner /> : null
      )}
    </ArchiveFrame>
  );
}
