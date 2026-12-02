// تنسيق بسيط لنص التبليغ: يُخزَّن نصاً عادياً بعلامات خفيفة، ويُعرض قطعاً آمنة (بلا HTML).
// **عريض**  _مائل_  __تحته خط__  [نص](رابط)  وقوائم «• » و«1. ».

export type Format = "bold" | "italic" | "underline" | "bullets" | "numbers" | "link" | "center" | "start";
const CENTER = "^^ ";
export type Piece =
  | { kind: "text" | "bold" | "italic" | "underline"; text: string }
  | { kind: "link"; text: string; href: string };

const MARKS: Record<"bold" | "italic" | "underline", string> = { bold: "**", italic: "_", underline: "__" };

/** يطبّق التنسيق على المقطع المحدد ويعيد النص الجديد وموضع التحديد بعده. */
export function applyFormat(text: string, start: number, end: number, format: Format, href = "") {
  const before = text.slice(0, start);
  const picked = text.slice(start, end);
  const after = text.slice(end);
  if (format === "bold" || format === "italic" || format === "underline") {
    const mark = MARKS[format];
    return { text: `${before}${mark}${picked}${mark}${after}`, start: start + mark.length, end: end + mark.length };
  }
  if (format === "link") {
    const label = picked || href;
    const made = `[${label}](${href})`;
    return { text: `${before}${made}${after}`, start, end: start + made.length };
  }
  if (format === "center" || format === "start") {
    const made = picked.split("\n").map((line) => {
      const bare = line.startsWith(CENTER) ? line.slice(CENTER.length) : line;
      return format === "center" ? CENTER + bare : bare;
    }).join("\n");
    return { text: `${before}${made}${after}`, start, end: start + made.length };
  }
  const lines = (picked || "").split("\n");
  const made = lines.map((line, index) => `${format === "bullets" ? "•" : `${index + 1}.`} ${line}`).join("\n");
  return { text: `${before}${made}${after}`, start, end: start + made.length };
}

/** سطر موسّط يبدأ بعلامة «^^ ». */
export function splitAlign(line: string) {
  return line.startsWith(CENTER) ? { center: true, text: line.slice(CENTER.length) } : { center: false, text: line };
}

function safeHref(href: string) {
  return /^(https?:\/\/|mailto:|\/(?![/\\]))/i.test(href) ? href : null;
}

const TOKEN = /\*\*(.+?)\*\*|__(.+?)__|_(.+?)_|\[([^\]]+)\]\(([^)\s]+)\)/g;

/** يقرأ النص أسطراً، وكل سطر قطعاً. الروابط غير الآمنة تبقى نصاً. */
export function parseRich(text: string): Piece[][] {
  return text.split("\n").map((raw) => {
    const line = splitAlign(raw).text;
    const pieces: Piece[] = [];
    let last = 0;
    const push = (piece: Piece) => {
      const previous = pieces[pieces.length - 1];
      if (piece.kind === "text" && previous?.kind === "text") previous.text += piece.text;
      else pieces.push(piece);
    };
    for (const match of line.matchAll(TOKEN)) {
      const index = match.index ?? 0;
      if (index > last) push({ kind: "text", text: line.slice(last, index) });
      if (match[1] !== undefined) push({ kind: "bold", text: match[1] });
      else if (match[2] !== undefined) push({ kind: "underline", text: match[2] });
      else if (match[3] !== undefined) push({ kind: "italic", text: match[3] });
      else {
        const href = safeHref(match[5]);
        push(href ? { kind: "link", text: match[4], href } : { kind: "text", text: match[0] });
      }
      last = index + match[0].length;
    }
    if (last < line.length) push({ kind: "text", text: line.slice(last) });
    return pieces;
  });
}
