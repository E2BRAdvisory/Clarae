// Pure model of the filter builder of a base (ADR-0072, M34): the filters of a view or of the whole
// file as a tree of rows (a condition on a property, a group, or an expression the builder does not
// know), and the conversion between those rows and the expressions of the engine
// (apps/desktop/internal/bases, expr_parse.go and expr_eval.go). No React, no backend.
//
// Two rules keep the file stable: an expression that is not recognised stays a "code" row, kept
// byte for byte, and a row that was read from the file and not edited is written back as it was read.
import type { FilterSpec } from '../types';

export type Conj = 'and' | 'or' | 'not';

/** What a property holds: the operators on offer depend on it. 'file' is the file itself. */
export type PropType = 'file' | 'text' | 'number' | 'date' | 'list' | 'checkbox';

export type Operator =
  | 'links'
  | 'notLinks'
  | 'inFolder'
  | 'notInFolder'
  | 'hasTag'
  | 'notHasTag'
  | 'hasProperty'
  | 'notHasProperty'
  | 'is'
  | 'isNot'
  | 'gt'
  | 'gte'
  | 'lt'
  | 'lte'
  | 'startsWith'
  | 'notStartsWith'
  | 'endsWith'
  | 'notEndsWith'
  | 'contains'
  | 'notContains'
  | 'containsAny'
  | 'notContainsAny'
  | 'containsAll'
  | 'notContainsAll'
  | 'isEmpty'
  | 'notEmpty';

export interface Cond {
  kind: 'cond';
  id: number;
  /** The property id (`status`, `file.mtime`, `formula.x`), or 'file' for the file entity. */
  prop: string;
  ptype: PropType;
  op: Operator;
  /** What the user typed; the list operators take several values separated by commas. */
  value: string;
  /** The expression this row was read from: written back as it is until the row is edited. */
  src?: string;
}

export interface Code {
  kind: 'code';
  id: number;
  src: string;
}

export interface Group {
  kind: 'group';
  id: number;
  op: Conj;
  children: FilterNode[];
}

export type FilterNode = Cond | Code | Group;

let counter = 0;
const nextId = (): number => ++counter;

export const FILE_OPS: readonly Operator[] = [
  'links',
  'notLinks',
  'inFolder',
  'notInFolder',
  'hasTag',
  'notHasTag',
  'hasProperty',
  'notHasProperty',
];
const MANY: readonly Operator[] = [
  'containsAny',
  'notContainsAny',
  'containsAll',
  'notContainsAll',
];
const COMPARE: readonly Operator[] = [
  'is',
  'isNot',
  'gt',
  'gte',
  'lt',
  'lte',
  'isEmpty',
  'notEmpty',
];
const OPS: Record<PropType, readonly Operator[]> = {
  file: FILE_OPS,
  text: [
    'is',
    'isNot',
    'contains',
    'notContains',
    ...MANY,
    'startsWith',
    'notStartsWith',
    'endsWith',
    'notEndsWith',
    'isEmpty',
    'notEmpty',
  ],
  number: COMPARE,
  date: COMPARE,
  list: ['contains', 'notContains', ...MANY, 'isEmpty', 'notEmpty'],
  checkbox: ['is', 'isNot'],
};

/** The operators of a property type, in the order the list shows them. */
export function operatorsFor(type: PropType): readonly Operator[] {
  return OPS[type];
}

/** Whether the operator needs a value (is empty / is not empty do not). */
export const takesValue = (op: Operator): boolean => op !== 'isEmpty' && op !== 'notEmpty';

/** Whether the operator takes several values (contains any of / all of). */
export const takesMany = (op: Operator): boolean => MANY.includes(op);

/** The same test the other way round: "links to" <-> "does not link to". */
const NEGATED: Partial<Record<Operator, Operator>> = {
  links: 'notLinks',
  inFolder: 'notInFolder',
  hasTag: 'notHasTag',
  hasProperty: 'notHasProperty',
  startsWith: 'notStartsWith',
  endsWith: 'notEndsWith',
  contains: 'notContains',
  containsAny: 'notContainsAny',
  containsAll: 'notContainsAll',
  isEmpty: 'notEmpty',
};
const POSITIVE = new Map<Operator, Operator>(
  (Object.entries(NEGATED) as [Operator, Operator][]).map(([a, b]) => [b, a]),
);

const FILE_FN: Record<string, string> = {
  links: 'hasLink',
  inFolder: 'inFolder',
  hasTag: 'hasTag',
  hasProperty: 'hasProperty',
};
const BINARY: Record<string, string> = {
  is: '==',
  isNot: '!=',
  gt: '>',
  gte: '>=',
  lt: '<',
  lte: '<=',
};

// --- Expressions -----------------------------------------------------------------------------

/** The expression of a string value: double quoted, with the escapes the engine reads. */
export function quote(s: string): string {
  return (
    '"' +
    s
      .replace(/\\/g, '\\\\')
      .replace(/"/g, '\\"')
      .replace(/\n/g, '\\n')
      .replace(/\t/g, '\\t')
      // eslint-disable-next-line no-control-regex
      .replace(/[\x00-\x1f]/g, '') +
    '"'
  );
}

const IDENT = /^[\p{L}_][\p{L}\p{N}_]*$/u;
const RESERVED = new Set(['file', 'note', 'formula', 'this', 'true', 'false', 'null']);
const NUMBER = /^-?\d+(\.\d+)?$/;
const DATE = /^\d{4}-\d{2}-\d{2}([T ]\d{2}:\d{2}(:\d{2})?)?$/;

/** How an expression names a property: bare, with its file. / note. / formula. prefix, or note["…"]. */
export function propRef(prop: string): string {
  const m = /^(file|note|formula)\.(.+)$/.exec(prop);
  if (m && IDENT.test(m[2] ?? '')) return prop;
  if (IDENT.test(prop) && !RESERVED.has(prop)) return prop;
  return 'note[' + quote(m && m[1] === 'note' ? (m[2] ?? '') : prop) + ']';
}

const values = (c: Cond): string[] =>
  c.value
    .split(',')
    .map((v) => v.trim())
    .filter(Boolean);

/** The literal a comparison uses for the value of the row, or null when it is not complete or valid. */
function literal(c: Cond): string | null {
  const v = c.value.trim();
  if (!v) return null;
  switch (c.ptype) {
    case 'number':
      return NUMBER.test(v) ? v : null;
    case 'date':
      return DATE.test(v) ? 'date(' + quote(v) + ')' : null;
    case 'checkbox':
      return v === 'true' || v === 'false' ? v : null;
    default:
      return quote(c.value);
  }
}

/** The expression of a condition, or null while the row is not complete (no value, a bad number). */
export function condToExpr(c: Cond): string | null {
  const neg = POSITIVE.has(c.op);
  const base: Operator = POSITIVE.get(c.op) ?? c.op;
  const p = propRef(c.prop);
  let body: string;
  let compound = false;
  if (FILE_OPS.includes(c.op)) {
    if (!c.value.trim()) return null;
    body = 'file.' + FILE_FN[base] + '(' + quote(c.value.trim()) + ')';
  } else if (base === 'isEmpty') {
    body = p + '.isEmpty()';
  } else if (takesMany(c.op)) {
    const vs = values(c);
    if (vs.length === 0) return null;
    const any = base === 'containsAny';
    if (c.ptype === 'list') body = p + '.' + base + '(' + vs.map(quote).join(', ') + ')';
    else {
      body = vs.map((v) => p + '.contains(' + quote(v) + ')').join(any ? ' || ' : ' && ');
      compound = vs.length > 1;
    }
  } else {
    const text = base === 'contains' || base === 'startsWith' || base === 'endsWith';
    const lit = text ? (c.value === '' ? null : quote(c.value)) : literal(c);
    if (lit === null) return null;
    const bin = BINARY[base];
    if (bin) return p + ' ' + bin + ' ' + lit;
    body = p + '.' + base + '(' + lit + ')';
  }
  if (!neg) return body;
  return '!' + (compound ? '(' + body + ')' : body);
}

// A small parser of the part of the language the builder writes, so that what it wrote (and what
// people write the same way by hand) is recognised again. Anything else is not parsed: it is code.
type Ast =
  | { t: 'num'; v: number }
  | { t: 'str'; v: string }
  | { t: 'lit'; v: 'true' | 'false' | 'null' }
  | { t: 'id'; v: string }
  | { t: 'mem'; o: Ast; v: string }
  | { t: 'idx'; o: Ast; i: Ast }
  | { t: 'call'; f: Ast; args: Ast[] }
  | { t: 'not'; x: Ast }
  | { t: 'neg'; x: Ast }
  | { t: 'bin'; op: string; l: Ast; r: Ast };

interface Tok {
  k: 'num' | 'str' | 'id' | 'op' | 'end';
  s: string;
}

function lex(src: string): Tok[] | null {
  const out: Tok[] = [];
  for (let i = 0; i < src.length;) {
    const c = src.charAt(i);
    if (/\s/.test(c)) i++;
    else if (/[0-9]/.test(c) || (c === '.' && /[0-9]/.test(src.charAt(i + 1)))) {
      let j = i;
      while (j < src.length && /[0-9.]/.test(src.charAt(j))) j++;
      out.push({ k: 'num', s: src.slice(i, j) });
      i = j;
    } else if (c === '"' || c === "'") {
      let s = '';
      let j = i + 1;
      let closed = false;
      while (j < src.length) {
        const d = src.charAt(j);
        if (d === '\\' && j + 1 < src.length) {
          const e = src.charAt(j + 1);
          s += e === 'n' ? '\n' : e === 't' ? '\t' : e;
          j += 2;
        } else if (d === c) {
          closed = true;
          j++;
          break;
        } else {
          s += d;
          j++;
        }
      }
      if (!closed) return null;
      out.push({ k: 'str', s });
      i = j;
    } else if (/[\p{L}_]/u.test(c)) {
      let j = i;
      while (j < src.length && /[\p{L}\p{N}_]/u.test(src.charAt(j))) j++;
      out.push({ k: 'id', s: src.slice(i, j) });
      i = j;
    } else {
      const two = src.slice(i, i + 2);
      if (['==', '!=', '>=', '<=', '&&', '||'].includes(two)) {
        out.push({ k: 'op', s: two });
        i += 2;
      } else if ('+-*/%<>!()[],.'.includes(c)) {
        out.push({ k: 'op', s: c });
        i++;
      } else return null;
    }
  }
  out.push({ k: 'end', s: '' });
  return out;
}

class Unsupported extends Error {}

function parseAst(src: string): Ast | null {
  const toks = lex(src);
  if (!toks || toks.length > 400) return null;
  let at = 0;
  const peek = (): Tok => toks[at] as Tok;
  const isOp = (s: string): boolean => peek().k === 'op' && peek().s === s;
  const expect = (s: string): void => {
    if (!isOp(s)) throw new Unsupported();
    at++;
  };
  const level = (sub: () => Ast, ops: string[]): Ast => {
    let l = sub();
    while (peek().k === 'op' && ops.includes(peek().s)) {
      const op = (toks[at++] as Tok).s;
      l = { t: 'bin', op, l, r: sub() };
    }
    return l;
  };
  const args = (closer: string): Ast[] => {
    const out: Ast[] = [];
    if (isOp(closer)) {
      at++;
      return out;
    }
    for (;;) {
      out.push(or());
      if (isOp(',')) {
        at++;
        continue;
      }
      expect(closer);
      return out;
    }
  };
  const primary = (): Ast => {
    const t = toks[at++] as Tok;
    if (t.k === 'num') {
      const v = Number(t.s);
      if (!Number.isFinite(v)) throw new Unsupported();
      return { t: 'num', v };
    }
    if (t.k === 'str') return { t: 'str', v: t.s };
    if (t.k === 'id')
      return t.s === 'true' || t.s === 'false' || t.s === 'null'
        ? { t: 'lit', v: t.s }
        : { t: 'id', v: t.s };
    if (t.k === 'op' && t.s === '(') {
      const e = or();
      expect(')');
      return e;
    }
    throw new Unsupported(); // lists, and anything else
  };
  const postfix = (): Ast => {
    let e = primary();
    for (;;) {
      if (isOp('.')) {
        at++;
        const n = toks[at++] as Tok;
        if (n.k !== 'id') throw new Unsupported();
        e = { t: 'mem', o: e, v: n.s };
      } else if (isOp('[')) {
        at++;
        const i = or();
        expect(']');
        e = { t: 'idx', o: e, i };
      } else if (isOp('(')) {
        at++;
        e = { t: 'call', f: e, args: args(')') };
      } else return e;
    }
  };
  const unary = (): Ast => {
    if (isOp('!')) {
      at++;
      return { t: 'not', x: unary() };
    }
    if (isOp('-')) {
      at++;
      return { t: 'neg', x: unary() };
    }
    return postfix();
  };
  const arith = (): Ast => level(() => level(unary, ['*', '/', '%']), ['+', '-']);
  const cmp = (): Ast => level(arith, ['<', '>', '<=', '>=']);
  const eq = (): Ast => level(cmp, ['==', '!=']);
  const and = (): Ast => level(eq, ['&&']);
  const or = (): Ast => level(and, ['||']);
  try {
    const e = or();
    return peek().k === 'end' ? e : null;
  } catch (e) {
    if (e instanceof Unsupported) return null;
    throw e;
  }
}

/** The property an expression names (status, file.size, note["a b"]), or null. */
function propOf(a: Ast): string | null {
  if (a.t === 'id') return RESERVED.has(a.v) ? null : a.v;
  if (a.t === 'mem' && a.o.t === 'id') {
    if (a.o.v === 'note') return a.v;
    if (a.o.v === 'file' || a.o.v === 'formula') return a.o.v + '.' + a.v;
    return null;
  }
  if (a.t === 'idx' && a.o.t === 'id' && a.o.v === 'note' && a.i.t === 'str') return a.i.v;
  return null;
}

export type Typer = (prop: string) => PropType;

const FILE_FNS: Record<string, Operator> = {
  hasLink: 'links',
  inFolder: 'inFolder',
  hasTag: 'hasTag',
  hasProperty: 'hasProperty',
};

function make(prop: string, ptype: PropType, op: Operator, value: string, src: string): Cond {
  return { kind: 'cond', id: nextId(), prop, ptype, op, value, src };
}

/** A chain of contains() of one property joined by || or &&. */
function containsChain(a: Ast, join: '||' | '&&'): { prop: string; vs: string[] } | null {
  const parts: Ast[] = [];
  const walk = (x: Ast): void => {
    if (x.t === 'bin' && x.op === join) {
      walk(x.l);
      walk(x.r);
    } else parts.push(x);
  };
  walk(a);
  let prop: string | null = null;
  const vs: string[] = [];
  for (const p of parts) {
    if (p.t !== 'call' || p.f.t !== 'mem' || p.f.v !== 'contains' || p.args.length !== 1)
      return null;
    const arg = p.args[0];
    const name = propOf(p.f.o);
    if (!name || arg?.t !== 'str') return null;
    if (prop !== null && prop !== name) return null;
    prop = name;
    vs.push(arg.v);
  }
  return prop && vs.length > 1 ? { prop, vs } : null;
}

/** A value the comma-separated list of the row can hold and give back unchanged. */
const listable = (v: string): boolean => !!v.trim() && !v.includes(',') && v === v.trim();

function recognise(src: string, typeOf: Typer): Cond | null {
  const ast = parseAst(src);
  if (!ast) return null;
  let neg = false;
  let a = ast;
  if (a.t === 'not') {
    neg = true;
    a = a.x;
  }
  const pick = (op: Operator): Operator => (neg ? (NEGATED[op] ?? op) : op);
  if (a.t === 'call' && a.f.t === 'mem') {
    const fn = a.f.v;
    const arg = a.args[0];
    if (a.f.o.t === 'id' && a.f.o.v === 'file' && fn in FILE_FNS) {
      if (a.args.length !== 1 || arg?.t !== 'str' || !arg.v.trim() || arg.v !== arg.v.trim())
        return null;
      return make('file', 'file', pick(FILE_FNS[fn] as Operator), arg.v, src);
    }
    const prop = propOf(a.f.o);
    if (!prop) return null;
    if (fn === 'isEmpty' && a.args.length === 0)
      return make(prop, typeOf(prop), neg ? 'notEmpty' : 'isEmpty', '', src);
    if ((fn === 'contains' || fn === 'startsWith' || fn === 'endsWith') && a.args.length === 1) {
      if (arg?.t !== 'str' || !arg.v) return null;
      return make(prop, typeOf(prop), pick(fn), arg.v, src);
    }
    if ((fn === 'containsAny' || fn === 'containsAll') && a.args.length >= 1) {
      const vs: string[] = [];
      for (const x of a.args) {
        if (x.t !== 'str' || !listable(x.v)) return null;
        vs.push(x.v);
      }
      return make(prop, typeOf(prop), pick(fn), vs.join(', '), src);
    }
    return null;
  }
  if (a.t === 'bin' && (a.op === '||' || a.op === '&&')) {
    const chain = containsChain(a, a.op);
    if (!chain || !chain.vs.every(listable)) return null;
    const op = a.op === '||' ? 'containsAny' : 'containsAll';
    return make(chain.prop, typeOf(chain.prop), pick(op), chain.vs.join(', '), src);
  }
  if (neg) return null;
  if (a.t === 'bin') {
    const OP: Record<string, Operator> = {
      '==': 'is',
      '!=': 'isNot',
      '>': 'gt',
      '>=': 'gte',
      '<': 'lt',
      '<=': 'lte',
    };
    const op = OP[a.op];
    const prop = propOf(a.l);
    if (!op || !prop) return null;
    const r = a.r;
    const ordered = op !== 'is' && op !== 'isNot';
    if (r.t === 'str') return ordered ? null : make(prop, typeOf(prop), op, r.v, src);
    if (r.t === 'num') return make(prop, 'number', op, String(r.v), src);
    if (r.t === 'neg' && r.x.t === 'num') return make(prop, 'number', op, String(-r.x.v), src);
    if (r.t === 'lit' && r.v !== 'null' && !ordered) return make(prop, 'checkbox', op, r.v, src);
    const d = r.t === 'call' && r.f.t === 'id' && r.f.v === 'date' ? r.args : null;
    if (d && d.length === 1 && d[0]?.t === 'str') return make(prop, 'date', op, d[0].v, src);
  }
  return null;
}

// --- The tree --------------------------------------------------------------------------------

const GROUP_OPS: readonly string[] = ['and', 'or', 'not'];

/** A filter as the YAML of a file holds it, as the core takes it; null when it has another shape. */
export function specFromYaml(v: unknown): FilterSpec | null | undefined {
  if (v === undefined || v === null) return undefined;
  if (typeof v === 'string') return v;
  if (typeof v === 'number' || typeof v === 'boolean') return String(v);
  if (typeof v !== 'object' || Array.isArray(v)) return null;
  const keys = Object.keys(v);
  const op = keys[0];
  if (keys.length !== 1 || !op || !GROUP_OPS.includes(op)) return null;
  const raw = (v as Record<string, unknown>)[op];
  const list = Array.isArray(raw) ? raw : raw === undefined || raw === null ? [] : [raw];
  const children: FilterSpec[] = [];
  for (const c of list) {
    const s = specFromYaml(c);
    if (s === null) return null;
    if (s !== undefined) children.push(s);
  }
  return { op: op as Conj, children };
}

function nodeOf(spec: FilterSpec, typeOf: Typer): FilterNode {
  if (typeof spec === 'string') {
    const c = recognise(spec, typeOf);
    return c ?? { kind: 'code', id: nextId(), src: spec };
  }
  return {
    kind: 'group',
    id: nextId(),
    op: spec.op,
    children: spec.children.map((c) => nodeOf(c, typeOf)),
  };
}

/** The rows of a filter: always a group at the root (one expression becomes "all of" that row). */
export function parseFilter(spec: FilterSpec | undefined, typeOf: Typer): Group {
  if (spec === undefined || (typeof spec === 'string' && !spec.trim()))
    return { kind: 'group', id: nextId(), op: 'and', children: [] };
  const n = nodeOf(spec, typeOf);
  return n.kind === 'group' ? n : { kind: 'group', id: nextId(), op: 'and', children: [n] };
}

/** The filter of the user in a managed file: what follows its leading system filters. */
export function userPart(spec: FilterSpec | undefined, skip: number): FilterSpec | undefined {
  if (skip === 0 || spec === undefined || typeof spec === 'string' || spec.op !== 'and')
    return spec;
  const rest = spec.children.slice(skip);
  const only = rest.length === 1 ? rest[0] : undefined;
  // One group alone is the filter of the user: "any of" chosen at the root is written that way.
  if (only !== undefined && typeof only !== 'string') return only;
  return { op: 'and', children: rest };
}

/** The filter to send to the core; null when nothing is left. */
export function toSpec(node: FilterNode): FilterSpec | null {
  if (node.kind === 'code') return node.src.trim() ? node.src : null;
  if (node.kind === 'cond') return node.src ?? condToExpr(node);
  const children = node.children.map(toSpec).filter((c): c is FilterSpec => c !== null);
  return children.length ? { op: node.op, children } : null;
}

/** An empty group when nothing is left: the core then removes the filters. */
export function rootSpec(root: Group): FilterSpec {
  return toSpec(root) ?? { op: 'and', children: [] };
}

/** The same filter written the same way: tells the file's own change from the user's edit. */
export const specKey = (root: Group): string => JSON.stringify(rootSpec(root));

/** How many conditions (rows that count; groups do not) the filter holds. */
export function countRows(node: FilterNode): number {
  if (node.kind === 'group') return node.children.reduce((n, c) => n + countRows(c), 0);
  return toSpec(node) === null ? 0 : 1;
}

// --- Edits (all return a new tree) -----------------------------------------------------------

export function newCond(prop = 'file.name', ptype: PropType = 'text'): Cond {
  return {
    kind: 'cond',
    id: nextId(),
    prop,
    ptype,
    op: operatorsFor(ptype)[0] as Operator,
    value: '',
  };
}

export const newGroup = (op: Conj = 'and'): Group => ({
  kind: 'group',
  id: nextId(),
  op,
  children: [],
});

function mapTree(node: Group, fn: (n: FilterNode) => FilterNode | null): Group {
  const children: FilterNode[] = [];
  for (const c of node.children) {
    const r = fn(c);
    if (r === null) continue;
    children.push(r.kind === 'group' ? mapTree(r, fn) : r);
  }
  return { ...node, children };
}

/** Replaces the node with this id (null removes it); the root is replaced by a group only. */
export function replaceNode(root: Group, id: number, next: FilterNode | null): Group {
  if (root.id === id) return next?.kind === 'group' ? next : root;
  return mapTree(root, (n) => (n.id === id ? next : n));
}

/** Adds a row or a group at the end of a group. */
export function addChild(root: Group, groupId: number, child: FilterNode): Group {
  if (root.id === groupId) return { ...root, children: [...root.children, child] };
  return mapTree(root, (n) =>
    n.kind === 'group' && n.id === groupId ? { ...n, children: [...n.children, child] } : n,
  );
}

function edited(c: Cond): Omit<Cond, 'src'> {
  const { src, ...rest } = c;
  void src;
  return rest;
}

/** A condition on another property: the operator stays when the new type has it, else the first one. */
export function withProp(c: Cond, prop: string, ptype: PropType): Cond {
  const ops = operatorsFor(ptype);
  const keep = ops.includes(c.op) && ptype === c.ptype;
  return {
    ...edited(c),
    prop,
    ptype,
    op: keep ? c.op : (ops[0] as Operator),
    value: keep ? c.value : '',
  };
}

export function withOperator(c: Cond, op: Operator): Cond {
  return { ...edited(c), op, value: takesValue(op) ? c.value : '' };
}

export function withValue(c: Cond, value: string): Cond {
  return { ...edited(c), value };
}

/** A row as its expression (</>), and back: the expression is read again, and stays code if unknown. */
export function toggleCode(n: Cond | Code, typeOf: Typer): Cond | Code {
  if (n.kind === 'cond') return { kind: 'code', id: n.id, src: n.src ?? condToExpr(n) ?? '' };
  const c = recognise(n.src, typeOf);
  return c ? { ...c, id: n.id } : n;
}

export function withCode(n: Code, src: string): Code {
  return { ...n, src };
}

// --- Types of properties ---------------------------------------------------------------------

const FILE_TYPES: Record<string, PropType> = {
  name: 'text',
  path: 'text',
  folder: 'text',
  ext: 'text',
  fullname: 'text',
  heading: 'text',
  size: 'number',
  ctime: 'date',
  mtime: 'date',
  tags: 'list',
  links: 'list',
  backlinks: 'list',
  embeds: 'list',
};

/** The kind a column or the schema of the vault reports, as a type of the builder. */
export function typeFromKind(kind: string | undefined): PropType {
  switch (kind) {
    case 'number':
      return 'number';
    case 'date':
    case 'datetime':
      return 'date';
    case 'list':
    case 'tags':
      return 'list';
    case 'checkbox':
      return 'checkbox';
    default:
      return 'text';
  }
}

/** The type of a property: of the file, else the kind the vault knows, else the one of the column. */
export function propType(
  prop: string,
  schema: Readonly<Record<string, string>>,
  columns: readonly { id: string; kind: string }[],
): PropType {
  if (prop === 'file') return 'file';
  const f = /^file\.(\w+)$/.exec(prop);
  if (f) return FILE_TYPES[f[1] ?? ''] ?? 'text';
  const key = prop.replace(/^note\./, '');
  const known = schema[key];
  if (known) return typeFromKind(known);
  const col = columns.find((c) => c.id === prop || c.id === key);
  return col ? typeFromKind(col.kind) : 'text';
}
