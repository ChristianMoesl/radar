// Shared structural guard only; callers still validate their exact envelopes,
// evidence, scope and output bounds and supply their own sanitized errors.
const failure = () => new Error("Invalid Radar diagnostic JSON");

// JSON.parse alone loses duplicate/escaped/folded keys. Check the entire bounded
// frame before parsing or projecting anything, including unavailable replies.
export function parseDiagnosticJSON(raw: string, maxBytes: number): any {
  if (Buffer.byteLength(raw, "utf8") > maxBytes) throw failure();
  let i = 0;
  const whitespace = () => { while (/[\x20\t\r\n]/.test(raw[i] ?? "x")) i++; };
  const string = (): string => {
    const start = i++;
    for (; i < raw.length; i++) {
      if (raw[i] === "\\") { i++; continue; }
      if (raw[i] === '"') return JSON.parse(raw.slice(start, ++i));
    }
    throw failure();
  };
  const value = (depth: number): void => {
    if (depth > 16) throw failure();
    whitespace();
    if (raw[i] === "{") {
      i++; whitespace(); const seen = new Set<string>();
      if (raw[i] === "}") { i++; return; }
      while (i < raw.length) {
        if (raw[i] !== '"') throw failure();
        const key = string();
        if (key !== key.toLowerCase() || seen.has(key)) throw failure();
        seen.add(key); whitespace(); if (raw[i++] !== ":") throw failure(); value(depth + 1); whitespace();
        const end = raw[i++]; if (end === "}") return; if (end !== ",") throw failure(); whitespace();
      }
    } else if (raw[i] === "[") {
      i++; whitespace(); if (raw[i] === "]") { i++; return; }
      while (i < raw.length) { value(depth + 1); whitespace(); const end = raw[i++]; if (end === "]") return; if (end !== ",") throw failure(); }
    } else if (raw[i] === '"') { string(); return; }
    else {
      const token = /^(?:true|false|null|-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?)/.exec(raw.slice(i));
      if (token) { i += token[0].length; return; }
    }
    throw failure();
  };
  try { value(0); whitespace(); if (i !== raw.length) throw failure(); return JSON.parse(raw); } catch { throw failure(); }
}
