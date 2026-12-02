import Link from "next/link";
import { parseRich, splitAlign } from "@/lib/rich-text";

/** يعرض نص التبليغ المنسّق قطعاً آمنة: لا HTML من المستخدم. */
export default function RichText({ text, className }: { text: string; className?: string }) {
  const lines = text.split("\n");
  return (
    <div className={className}>
      {parseRich(text).map((line, row) => (
        <p key={row} style={{ margin: 0, minBlockSize: "1.4em", textAlign: splitAlign(lines[row] ?? "").center ? "center" : undefined }}>
          {line.map((piece, index) => {
            if (piece.kind === "bold") return <strong key={index}>{piece.text}</strong>;
            if (piece.kind === "italic") return <em key={index}>{piece.text}</em>;
            if (piece.kind === "underline") return <u key={index}>{piece.text}</u>;
            if (piece.kind === "link") {
              return piece.href.startsWith("/")
                ? <Link key={index} href={piece.href}>{piece.text}</Link>
                : <a key={index} href={piece.href} target="_blank" rel="noopener noreferrer">{piece.text}</a>;
            }
            return <span key={index}>{piece.text}</span>;
          })}
        </p>
      ))}
    </div>
  );
}
