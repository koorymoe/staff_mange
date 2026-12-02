import { code128Widths, encodable } from "@/inventory/lib/code128";

/** A Code 128 barcode as SVG: crisp at any print size, black on white whatever the screen theme. */
export function Barcode({ value, height = 40 }: { value: string; height?: number }) {
  if (!encodable(value)) return <span className="muted">لا يمكن ترميز «{value}»</span>;
  const widths = code128Widths(value);
  const quiet = 10;
  const total = widths.reduce((sum, width) => sum + width, 0) + quiet * 2;
  const bars: React.ReactNode[] = [];
  let x = quiet;
  widths.forEach((width, index) => {
    if (index % 2 === 0) bars.push(<rect key={index} x={x} y={0} width={width} height={height} />);
    x += width;
  });
  return (
    <svg className="barcode" viewBox={`0 0 ${total} ${height}`} preserveAspectRatio="none" role="img" aria-label={value}>
      <rect width={total} height={height} fill="#fff" />
      <g fill="#000">{bars}</g>
    </svg>
  );
}
