// The help on the arguments of a function while a formula is typed (Insert Function, ADR-0080): which
// call the caret is in and which argument it is on, and the signature of that function with the
// argument shown in bold. The signatures come from the engine (SheetAPI.Functions); the list separator
// is the language's (";" in Italian, "," in English).
import type { calc } from '../../wailsjs/go/models';

export type FuncInfo = Omit<calc.FuncInfo, 'convertValues'>;

export interface CallAt {
  /** Upper case, as the catalog names it. */
  name: string;
  /** 0-based index of the argument the caret is on. */
  arg: number;
}

const NAME_CHAR = /[A-Za-z0-9._]/;

/**
 * The innermost function call that the caret is inside of, in a formula (text that starts with "=");
 * null elsewhere. A string literal, an array constant ({...}) and a parenthesis that is not a call
 * (grouping) are skipped over.
 */
export function callAt(text: string, caret: number, sep: string): CallAt | null {
  if (!text.startsWith('=')) return null;
  const end = Math.min(caret, text.length);
  const stack: { name: string; arg: number }[] = [];
  let braces = 0;
  for (let i = 1; i < end; i++) {
    const ch = text.charAt(i);
    if (ch === '"') {
      // a string literal; a doubled quote is a quote inside it
      let j = i + 1;
      while (j < text.length) {
        if (text.charAt(j) === '"') {
          if (text.charAt(j + 1) === '"') j += 2;
          else break;
        } else j++;
      }
      if (j >= end) return null; // the caret is inside the string
      i = j;
      continue;
    }
    if (ch === '{') braces++;
    else if (ch === '}') braces = Math.max(0, braces - 1);
    else if (braces > 0) continue;
    else if (ch === '(') {
      let s = i;
      while (s > 0 && NAME_CHAR.test(text.charAt(s - 1))) s--;
      stack.push({ name: text.slice(s, i).toUpperCase(), arg: 0 });
    } else if (ch === ')') stack.pop();
    else if (ch === sep) {
      const top = stack[stack.length - 1];
      if (top) top.arg++;
    }
  }
  for (let k = stack.length - 1; k >= 0; k--) {
    const c = stack[k];
    if (c && c.name !== '') return { name: c.name, arg: c.arg };
  }
  return null;
}

export interface SignaturePart {
  text: string;
  optional: boolean;
  active: boolean;
}

export interface SignatureHelp {
  name: string;
  parts: SignaturePart[];
  /** The list ends with "..." (the last argument repeats). */
  variadic: boolean;
}

/** The arguments of a signature such as "SUMIFS(a, b, [c, d], ...)": a bracketed group is one entry. */
export function paramsOf(signature: string): { params: string[]; variadic: boolean } {
  const open = signature.indexOf('(');
  const close = signature.lastIndexOf(')');
  const inner = open >= 0 && close > open ? signature.slice(open + 1, close) : '';
  const params: string[] = [];
  let depth = 0;
  let cur = '';
  for (const ch of inner) {
    if (ch === '[') depth++;
    if (ch === ']') depth = Math.max(0, depth - 1);
    if (ch === ',' && depth === 0) {
      params.push(cur.trim());
      cur = '';
    } else cur += ch;
  }
  if (cur.trim() !== '') params.push(cur.trim());
  const variadic = params[params.length - 1] === '...';
  if (variadic) params.pop();
  return { params, variadic };
}

/** The signature of a function with the argument at `arg` marked (the last one repeats in a list). */
export function helpFor(info: FuncInfo, arg: number): SignatureHelp {
  const { params, variadic } = paramsOf(info.signature);
  const active = params.length === 0 ? -1 : variadic ? Math.min(arg, params.length - 1) : arg;
  return {
    name: info.name,
    variadic,
    parts: params.map((p, i) => ({
      text: p.startsWith('[') && p.endsWith(']') ? p.slice(1, -1) : p,
      optional: p.startsWith('['),
      active: i === active,
    })),
  };
}

/** The name being typed right after "=" or an operator, for the list of functions it could be. */
export function namePrefixAt(text: string, caret: number): string {
  if (!text.startsWith('=')) return '';
  let s = Math.min(caret, text.length);
  const end = s;
  while (s > 1 && NAME_CHAR.test(text.charAt(s - 1))) s--;
  const word = text.slice(s, end);
  return /^[A-Za-z][A-Za-z0-9._]*$/.test(word) ? word.toUpperCase() : '';
}
