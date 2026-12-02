// AH-246 (UX-TP-01): chữ hiển thị trên web không có từ tiếng Anh hay viết tắt bị cấm. Danh sách từ cấm và danh sách
// viết tắt được giữ đọc từ bảng thuật ngữ (docs/conventions/thuat-ngu-hien-thi.md, mục "Quy tắc chữ hiển thị") để web
// và app (apps/htx-app/test/ui_language_test.dart) dùng chung một nguồn.
//
// Chỉ quét chỗ chắc chắn là chữ hiển thị, đọc bằng trình phân tích của TypeScript (không dùng biểu thức chính quy trên
// mã nguồn, nên tên biến, lớp CSS, khóa API không bị bắt nhầm):
//   - chữ giữa thẻ JSX (`<p>…</p>`), trừ trong <code>, <kbd>, <pre> (mã, lệnh kỹ thuật);
//   - chuỗi trong `{…}` là con của thẻ JSX;
//   - chuỗi gán cho thuộc tính JSX hay thuộc tính đối tượng có tên chữ hiển thị (label, title, placeholder, aria-label,
//     alt, subtitle, …Label, …Title, …Text).
// Với biểu thức, chỉ lấy chuỗi ở nhánh của `?:`, hai vế của `+`, `??`, `||` và vế phải của `&&`; không lấy chuỗi
// dùng để so sánh (`role === "coop_manager"`) hay đối số của hàm.
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import ts from "typescript";
import { describe, expect, it } from "vitest";

const SRC = path.resolve(process.cwd(), "src");
const GLOSSARY = path.resolve(process.cwd(), "../../docs/conventions/thuat-ngu-hien-thi.md");

/** Lấy các mục trong dấu ` của dòng danh sách bắt đầu bằng `- **<tiêu đề>**`. */
function glossaryList(markdown: string, heading: string): string[] {
  const line = markdown.split("\n").find((l) => l.startsWith(`- **${heading}`));
  if (!line) throw new Error(`thiếu dòng "${heading}" trong bảng thuật ngữ`);
  return [...line.matchAll(/`([^`]+)`/g)].map((m) => m[1] ?? "");
}

const glossary = readFileSync(GLOSSARY, "utf8");
const BANNED = glossaryList(glossary, "Từ cấm trong chữ hiển thị");
const ALLOWED = glossaryList(glossary, "Viết tắt và tên riêng được giữ");
const bannedSet = new Set(BANNED.map((w) => w.toLowerCase()));
const allowedSet = new Set(ALLOWED.map((w) => w.toLowerCase()));

const VISIBLE_PROP = /^(aria-label|alt|placeholder|title|subtitle|label|hint|caption|description|[a-z][A-Za-z]*(Label|Title|Text))$/;
const CODE_TAGS = new Set(["code", "kbd", "pre"]);

/** Chuỗi chữ có thể hiện ra từ một biểu thức (xem chú thích đầu tệp). */
function literalTexts(e: ts.Expression | undefined, out: string[]): void {
  if (!e) return;
  if (ts.isStringLiteral(e) || ts.isNoSubstitutionTemplateLiteral(e)) out.push(e.text);
  else if (ts.isTemplateExpression(e)) {
    out.push(e.head.text);
    for (const span of e.templateSpans) {
      out.push(span.literal.text);
      literalTexts(span.expression, out);
    }
  } else if (ts.isConditionalExpression(e)) {
    literalTexts(e.whenTrue, out);
    literalTexts(e.whenFalse, out);
  } else if (ts.isBinaryExpression(e)) {
    const op = e.operatorToken.kind;
    if (op === ts.SyntaxKind.PlusToken || op === ts.SyntaxKind.QuestionQuestionToken || op === ts.SyntaxKind.BarBarToken) {
      literalTexts(e.left, out);
      literalTexts(e.right, out);
    } else if (op === ts.SyntaxKind.AmpersandAmpersandToken) literalTexts(e.right, out);
  } else if (ts.isParenthesizedExpression(e) || ts.isAsExpression(e) || ts.isSatisfiesExpression(e)) literalTexts(e.expression, out);
}

function insideCodeTag(n: ts.Node): boolean {
  for (let p = n.parent; p; p = p.parent) {
    if (ts.isJsxElement(p) && CODE_TAGS.has(p.openingElement.tagName.getText())) return true;
  }
  return false;
}

function propName(n: ts.PropertyName | ts.JsxAttributeName): string {
  return ts.isStringLiteral(n) || ts.isIdentifier(n) ? n.text : n.getText();
}

/**
 * Từ cấm trong một đoạn chữ (so cả từ, không phân biệt hoa thường; bỏ qua viết tắt được giữ). Cụm có dấu gạch dưới
 * (`NEXT_PUBLIC_API_MOCK`, `sync_now`) là tên kỹ thuật, không phải từ, nên không tách ra để so.
 */
function bannedWordsIn(text: string): string[] {
  return [...text.matchAll(/[\p{L}\p{N}_]+/gu)]
    .map((m) => m[0])
    .filter((w) => !w.includes("_") && !allowedSet.has(w.toLowerCase()) && bannedSet.has(w.toLowerCase()));
}

type Hit = { file: string; line: number; word: string; text: string };

let scanned = 0;

/** Quét một tệp nguồn, trả các chỗ có từ cấm. */
function scanSource(file: string, source: string): Hit[] {
  const sf = ts.createSourceFile(file, source, ts.ScriptTarget.Latest, true, file.endsWith(".tsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS);
  const hits: Hit[] = [];
  const check = (n: ts.Node, texts: string[]) => {
    for (const text of texts) {
      if (text.trim()) scanned++;
      for (const word of bannedWordsIn(text)) {
        hits.push({ file, line: sf.getLineAndCharacterOfPosition(n.getStart(sf)).line + 1, word, text: text.trim().replace(/\s+/g, " ") });
      }
    }
  };
  const visit = (n: ts.Node) => {
    if (ts.isJsxText(n)) {
      if (!insideCodeTag(n)) check(n, [n.text]);
    } else if (ts.isJsxAttribute(n) && VISIBLE_PROP.test(propName(n.name))) {
      const init = n.initializer;
      const texts: string[] = [];
      if (init && ts.isStringLiteral(init)) texts.push(init.text);
      else if (init && ts.isJsxExpression(init)) literalTexts(init.expression, texts);
      check(n, texts);
    } else if (ts.isPropertyAssignment(n) && VISIBLE_PROP.test(propName(n.name))) {
      const texts: string[] = [];
      literalTexts(n.initializer, texts);
      check(n, texts);
    } else if (ts.isJsxExpression(n) && n.parent && (ts.isJsxElement(n.parent) || ts.isJsxFragment(n.parent)) && !insideCodeTag(n)) {
      const texts: string[] = [];
      literalTexts(n.expression, texts);
      check(n, texts);
    }
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return hits;
}

/** Tệp giao diện: *.tsx và *.ts của src, trừ test, mã sinh (api/generated) và giả lập (api/mock). */
function uiFiles(dir: string, out: string[] = []): string[] {
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, e.name);
    if (e.isDirectory()) {
      if (e.name !== "generated" && e.name !== "mock") uiFiles(p, out);
    } else if (/\.tsx?$/.test(e.name) && !/\.test\.tsx?$/.test(e.name) && !e.name.endsWith(".d.ts")) out.push(p);
  }
  return out;
}

describe("AH-246: chữ hiển thị trên web không có từ cấm (UX-TP-01)", () => {
  it("bảng thuật ngữ có danh sách từ cấm và viết tắt được giữ, hai danh sách không giao nhau", () => {
    expect(BANNED.length).toBeGreaterThanOrEqual(10);
    expect(BANNED).toEqual(expect.arrayContaining(["Pending", "Draft", "Approve", "Submit", "QC"]));
    expect(ALLOWED).toEqual(expect.arrayContaining(["HTX", "SOP", "GPS"]));
    expect(BANNED.filter((w) => allowedSet.has(w.toLowerCase()))).toEqual([]);
  });

  it("bộ quét bắt chữ hiển thị, bỏ qua tên biến, lớp CSS, phép so sánh và mã", () => {
    const sample = [
      'const columns = [{ key: "status", label: "Status" }];',
      "export function X({ s }: { s: string }) {",
      "  return (",
      '    <div className="pending draft" data-state="Pending" onClick={() => save()}>',
      "      <h2>Đơn chờ duyệt</h2>",
      '      <button title="Edit">OK</button>',
      '      <input placeholder="Search" aria-label="Lọc" />',
      '      <p>{s === "Pending" ? "Chờ duyệt" : "Draft"}</p>',
      '      {s === "Submit" && <span>Gửi duyệt</span>}',
      "      <code>level=Error</code>",
      "      <p>Bản thử (NEXT_PUBLIC_API_MOCK=1)</p>",
      "      <p>Tải tệp PDF, Excel; mã QR cho HTX, SOP theo GPS</p>",
      "    </div>",
      "  );",
      "}",
    ].join("\n");
    const words = scanSource("sample.tsx", sample).map((h) => `${h.line}:${h.word}`);
    expect(words).toEqual(["1:Status", "6:Edit", "6:OK", "7:Search", "8:Draft"]);
  });

  it("không tệp giao diện nào có từ cấm", () => {
    const hits = uiFiles(SRC).flatMap((f) => scanSource(path.relative(SRC, f), readFileSync(f, "utf8")));
    expect(hits.map((h) => `${h.file}:${h.line} "${h.word}" trong "${h.text}"`)).toEqual([]);
    // Bộ quét hỏng thì số đoạn chữ quét được tụt mạnh: chặn đạt giả.
    expect(scanned).toBeGreaterThan(3000);
  });
});
