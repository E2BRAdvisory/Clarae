// The ProseMirror schema of the document editor. It is the contract of internal/office/docx/schema.md:
// the nodes, marks and attributes (and the order of the marks) are those the engine writes, because
// SaveDocx takes back the editor's JSON and an untouched document must serialize to what OpenDocx
// returned. The "opaque" attributes are tokens of XML the engine keeps in its session: every node
// and mark that has one declares it (default null) so no command can drop it.
//
// The DOM is built without a style attribute (the CSP forbids it): looks that come from the file
// (colours, sizes, indents) are set through the CSSOM on elements the spec returns.
import {
  Schema,
  type DOMOutputSpec,
  type MarkSpec,
  type NodeSpec,
} from '@milkdown/kit/prose/model';
import i18next from 'i18next';
import { normalizeUrl } from './url';

/** twips (1/20 pt) to CSS pixels. */
export const twipToPx = (twips: number): number => twips / 15;
/** points to CSS pixels. */
export const ptToPx = (pt: number): number => (pt * 96) / 72;

export interface Indent {
  left?: number;
  right?: number;
  firstLine?: number;
  hanging?: number;
}

export const ALIGNS = ['left', 'center', 'right', 'justify'] as const;
export type Align = (typeof ALIGNS)[number];

type Defaults = Record<string, { default: unknown }>;

/** Spacing of a paragraph (twips; `line` is in 240ths of a line for "auto", in twips otherwise). */
export interface Spacing {
  before?: number;
  after?: number;
  line?: number;
  lineRule?: 'auto' | 'exact' | 'atLeast';
}
export interface TabStop {
  pos: number;
  align: 'left' | 'center' | 'right' | 'decimal' | 'bar' | 'clear';
  leader?: 'dot' | 'hyphen' | 'underscore' | 'heavy' | 'middleDot';
}
export interface Border {
  style: string;
  /** Eighths of a point. */
  size?: number;
  /** Points. */
  space?: number;
  /** RRGGBB or "auto". */
  color?: string;
}
export type Borders = Partial<
  Record<'top' | 'left' | 'bottom' | 'right' | 'between' | 'bar', Border>
>;
export interface Shading {
  pattern: string;
  fill?: string;
  color?: string;
}

/** Attributes of a paragraph or heading that the engine models (schema.md, "Paragraph properties"). */
export const PARAGRAPH_ATTRS = [
  'spacing',
  'keepNext',
  'keepLines',
  'pageBreakBefore',
  'tabs',
  'borders',
  'shading',
] as const;

const BLOCK_ATTRS: Defaults = {
  style: { default: null },
  // w:pPrChange: {id, author, date, before, opaque?}
  formatChange: { default: null },
  align: { default: null },
  indent: { default: null },
  spacing: { default: null },
  keepNext: { default: null },
  keepLines: { default: null },
  pageBreakBefore: { default: null },
  tabs: { default: null },
  borders: { default: null },
  shading: { default: null },
  // the id of the section that ends at this paragraph (ADR-0083); only a top-level paragraph carries one
  sect: { default: null },
  opaque: { default: null },
};
const headingDefaults: Defaults = { ...BLOCK_ATTRS, level: { default: 1 } };
const listDefaults: Defaults = {
  numId: { default: null },
  level: { default: 0 },
  format: { default: 'decimal' },
  start: { default: 1 },
};
const tableDefaults: Defaults = { opaque: { default: null } };
const rowDefaults: Defaults = {
  header: { default: null },
  // a tracked insertion or deletion of the row: {type, id, author, date}
  revision: { default: null },
  opaque: { default: null },
};
const cellDefaults: Defaults = {
  colspan: { default: 1 },
  rowspan: { default: 1 },
  // twips of the grid columns the cell covers; null leaves the grid as the file has it
  colwidth: { default: null },
  opaque: { default: null },
};
const fieldDefaults: Defaults = {
  instr: { default: 'PAGE' },
  result: { default: '' },
  opaque: { default: null },
};
const imageDefaults: Defaults = {
  rId: { default: null },
  width: { default: null },
  height: { default: null },
  alt: { default: null },
  // null, not false: the engine writes the attribute only for a floating picture
  anchored: { default: null },
  opaque: { default: null },
};
const opaqueDefaults: Defaults = {
  opaque: { default: null },
  kind: { default: 'other' },
  label: { default: null },
};
const linkDefaults: Defaults = {
  href: { default: null },
  anchor: { default: null },
  opaque: { default: null },
};
const valueDefaults: Defaults = { value: { default: null }, opaque: { default: null } };
const langDefaults: Defaults = valueDefaults;
const underlineDefaults: Defaults = { style: { default: null }, opaque: { default: null } };
const opaqueOnly: Defaults = { opaque: { default: null } };
const revisionDefaults: Defaults = {
  id: { default: null },
  author: { default: null },
  date: { default: null },
  move: { default: null },
  opaque: { default: null },
};
const idDefaults: Defaults = { id: { default: null } };
const formatChangeDefaults: Defaults = {
  id: { default: null },
  author: { default: null },
  date: { default: null },
  before: { default: null },
  opaque: { default: null },
};

/**
 * Attributes travel with the copied DOM (a data attribute), so a copy pasted inside the document
 * keeps its opaque tokens and its properties. Defaults are not written.
 */
function carry(dom: HTMLElement, attrs: Record<string, unknown>, defaults: Defaults): void {
  const out: Record<string, unknown> = {};
  for (const k of Object.keys(attrs)) {
    const v = attrs[k];
    if (v !== null && v !== undefined && v !== defaults[k]?.default) out[k] = v;
  }
  if (Object.keys(out).length > 0) dom.setAttribute('data-pm', JSON.stringify(out));
}

function carried(dom: HTMLElement): Record<string, unknown> {
  const raw = dom.getAttribute('data-pm');
  if (!raw) return {};
  try {
    const v: unknown = JSON.parse(raw);
    return typeof v === 'object' && v !== null && !Array.isArray(v)
      ? (v as Record<string, unknown>)
      : {};
  } catch {
    return {};
  }
}

function element(tag: string, attrs: Record<string, unknown>, defaults: Defaults): HTMLElement {
  const el = document.createElement(tag);
  carry(el, attrs, defaults);
  return el;
}

function blockDom(tag: string, attrs: Record<string, unknown>): DOMOutputSpec {
  const el = element(tag, attrs, headingDefaults);
  const align = attrs.align as string | null;
  if (align && (ALIGNS as readonly string[]).includes(align)) el.classList.add('td-align-' + align);
  const ind = attrs.indent as Indent | null;
  if (ind) {
    // The CSSOM, not a style attribute: the CSP allows it.
    if (ind.left) el.style.marginLeft = twipToPx(ind.left) + 'px';
    if (ind.right) el.style.marginRight = twipToPx(ind.right) + 'px';
    if (ind.hanging) el.style.textIndent = -twipToPx(ind.hanging) + 'px';
    else if (ind.firstLine) el.style.textIndent = twipToPx(ind.firstLine) + 'px';
  }
  paragraphLooks(el, attrs);
  if (typeof attrs.style === 'string') el.setAttribute('data-style', attrs.style);
  const fc = attrs.formatChange as { author?: string } | null;
  if (fc) el.classList.add('td-pfmt', 'td-rev-' + authorSlot(fc.author));
  return { dom: el, contentDOM: el };
}

const hexColor = (c: unknown): string | null =>
  typeof c === 'string' && /^[0-9a-fA-F]{6}$/.test(c) ? '#' + c : null;

/** The looks of the modelled paragraph properties, through the CSSOM (no style attribute). */
function paragraphLooks(el: HTMLElement, attrs: Record<string, unknown>): void {
  const sp = attrs.spacing as Spacing | null;
  if (sp) {
    if (sp.before !== undefined) el.style.marginTop = twipToPx(sp.before) + 'px';
    if (sp.after !== undefined) el.style.marginBottom = twipToPx(sp.after) + 'px';
    if (sp.line !== undefined && sp.line > 0) {
      if (sp.lineRule === 'exact') el.style.lineHeight = twipToPx(sp.line) + 'px';
      else if (sp.lineRule === 'atLeast') el.style.minHeight = twipToPx(sp.line) + 'px';
      else el.style.lineHeight = String((sp.line / 240) * 1.4);
    }
  }
  if (attrs.pageBreakBefore === true) el.classList.add('td-pbb');
  const bd = attrs.borders as Borders | null;
  if (bd) {
    const sides = { top: 'Top', left: 'Left', bottom: 'Bottom', right: 'Right' } as const;
    for (const side of Object.keys(sides) as (keyof typeof sides)[]) {
      const b = bd[side];
      if (!b || b.style === 'nil' || b.style === 'none') continue;
      const px = Math.max(1, Math.round((b.size ?? 4) / 6));
      const css =
        b.style === 'dotted'
          ? 'dotted'
          : b.style === 'dashed'
            ? 'dashed'
            : b.style === 'double'
              ? 'double'
              : 'solid';
      const color = hexColor(b.color) ?? 'currentColor';
      el.style[('border' + sides[side]) as 'borderTop'] =
        `${css === 'double' ? Math.max(3, px * 3) : px}px ${css} ${color}`;
    }
  }
  const sh = attrs.shading as Shading | null;
  const fill = hexColor(sh?.fill);
  if (fill) el.style.backgroundColor = fill;
}

/** CSS list-style-type of the formats of w:numFmt the editor draws; others fall back to decimal. */
const LIST_CLASS: Record<string, string> = {
  lowerLetter: 'td-list-lower-alpha',
  upperLetter: 'td-list-upper-alpha',
  lowerRoman: 'td-list-lower-roman',
  upperRoman: 'td-list-upper-roman',
};

/** What a node the editor does not model shows: its label, else the name of its kind. */
export function opaqueLabel(kind: string, label: unknown): string {
  if (typeof label === 'string' && label !== '') return label;
  return i18next.t(`office.textdoc.opaque.${kind}`, { defaultValue: '' });
}

const EM_SPACE = String.fromCharCode(0x2003);

/** A reference to a footnote or an endnote: the number is drawn by CSS counters (see textdoc.css). */
function noteRefSpec(kind: 'footnote' | 'endnote'): NodeSpec {
  const cls = 'td-' + kind + '-ref';
  return {
    group: 'inline',
    inline: true,
    atom: true,
    marks: '_',
    attrs: idDefaults,
    parseDOM: [{ tag: 'span.' + cls, getAttrs: (d) => carried(d) }],
    toDOM: (n) => {
      const el = element('span', n.attrs, idDefaults);
      el.className = 'td-noteref ' + cls;
      el.setAttribute('data-note', String(n.attrs.id));
      el.setAttribute('contenteditable', 'false');
      return el;
    },
  };
}

const nodes: Record<string, NodeSpec> = {
  doc: { content: 'block+' },
  paragraph: {
    group: 'block',
    content: 'inline*',
    attrs: BLOCK_ATTRS,
    parseDOM: [{ tag: 'p', getAttrs: (d) => carried(d) }],
    toDOM: (n) => blockDom('p', n.attrs),
  },
  heading: {
    group: 'block',
    content: 'inline*',
    defining: true,
    attrs: headingDefaults,
    parseDOM: [1, 2, 3, 4, 5, 6].map((level) => ({
      tag: 'h' + level,
      getAttrs: (d: HTMLElement | string) => ({ ...carried(d as HTMLElement), level }),
    })),
    toDOM: (n) => blockDom('h' + Math.min(6, Math.max(1, Number(n.attrs.level) || 1)), n.attrs),
  },
  bullet_list: {
    group: 'block',
    content: 'list_item+',
    attrs: { numId: { default: null }, level: { default: 0 } },
    parseDOM: [{ tag: 'ul', getAttrs: (d) => carried(d) }],
    toDOM: (n) => {
      const el = element('ul', n.attrs, listDefaults);
      return { dom: el, contentDOM: el };
    },
  },
  ordered_list: {
    group: 'block',
    content: 'list_item+',
    attrs: listDefaults,
    parseDOM: [{ tag: 'ol', getAttrs: (d) => carried(d) }],
    toDOM: (n) => {
      const el = element('ol', n.attrs, listDefaults);
      const cls = LIST_CLASS[String(n.attrs.format)];
      if (cls) el.classList.add(cls);
      const start = Number(n.attrs.start);
      if (Number.isFinite(start) && start !== 1) el.setAttribute('start', String(start));
      return { dom: el, contentDOM: el };
    },
  },
  list_item: {
    content: '(paragraph | heading) (bullet_list | ordered_list)*',
    defining: true,
    parseDOM: [{ tag: 'li' }],
    toDOM: () => ['li', 0],
  },
  table: {
    group: 'block',
    content: 'table_row+',
    tableRole: 'table',
    isolating: true,
    attrs: tableDefaults,
    parseDOM: [{ tag: 'table', getAttrs: (d) => carried(d) }],
    toDOM: (n) => {
      const table = element('table', n.attrs, tableDefaults);
      const body = document.createElement('tbody');
      table.append(body);
      return { dom: table, contentDOM: body };
    },
  },
  table_row: {
    content: 'table_cell+',
    tableRole: 'row',
    attrs: rowDefaults,
    parseDOM: [{ tag: 'tr', getAttrs: (d) => carried(d) }],
    toDOM: (n) => {
      const el = element('tr', n.attrs, rowDefaults);
      if (n.attrs.header === true) el.classList.add('td-header-row');
      const rev = n.attrs.revision as { type?: string; author?: string } | null;
      if (rev?.type === 'insertion' || rev?.type === 'deletion') {
        el.classList.add(rev.type === 'insertion' ? 'td-row-ins' : 'td-row-del');
        el.classList.add('td-rev-' + authorSlot(rev.author));
      }
      return { dom: el, contentDOM: el };
    },
  },
  table_cell: {
    content: 'block+',
    tableRole: 'cell',
    isolating: true,
    attrs: cellDefaults,
    parseDOM: [
      {
        tag: 'td',
        getAttrs: (d) => {
          const el = d;
          return {
            ...carried(el),
            colspan: Number(el.getAttribute('colspan')) || 1,
            rowspan: Number(el.getAttribute('rowspan')) || 1,
          };
        },
      },
    ],
    toDOM: (n) => {
      const el = element('td', n.attrs, cellDefaults);
      const { colspan, rowspan, colwidth } = n.attrs as {
        colspan: number;
        rowspan: number;
        colwidth: number[] | null;
      };
      if (colspan > 1) el.setAttribute('colspan', String(colspan));
      if (rowspan > 1) el.setAttribute('rowspan', String(rowspan));
      const w = (colwidth ?? []).reduce((a, b) => a + (Number(b) > 0 ? Number(b) : 0), 0);
      if (w > 0) el.style.width = twipToPx(w) + 'px';
      return { dom: el, contentDOM: el };
    },
  },
  text: { group: 'inline' },
  image: {
    group: 'inline',
    inline: true,
    atom: true,
    draggable: true,
    marks: '_',
    attrs: imageDefaults,
    // A picture pasted from outside has no relationship in the package: only ours (data-pm) are kept.
    parseDOM: [{ tag: 'img[data-pm]', getAttrs: (d) => carried(d) }],
    toDOM: (n) => {
      const img = element('img', n.attrs, imageDefaults) as HTMLImageElement;
      if (typeof n.attrs.alt === 'string') img.alt = n.attrs.alt;
      if (Number(n.attrs.width) > 0) img.style.width = ptToPx(Number(n.attrs.width)) + 'px';
      if (Number(n.attrs.height) > 0) img.style.height = ptToPx(Number(n.attrs.height)) + 'px';
      return img;
    },
  },
  hard_break: {
    group: 'inline',
    inline: true,
    selectable: false,
    marks: '_',
    parseDOM: [{ tag: 'br' }],
    toDOM: () => ['br'],
  },
  page_break: {
    group: 'inline',
    inline: true,
    atom: true,
    marks: '_',
    parseDOM: [{ tag: 'span.td-pagebreak' }],
    toDOM: () => [
      'span',
      {
        class: 'td-pagebreak',
        contenteditable: 'false',
        'data-label': i18next.t('office.textdoc.pageBreak'),
      },
    ],
  },
  tab: {
    group: 'inline',
    inline: true,
    atom: true,
    marks: '_',
    parseDOM: [{ tag: 'span.td-tab' }],
    toDOM: () => ['span', { class: 'td-tab' }, EM_SPACE],
  },
  field: {
    group: 'inline',
    inline: true,
    atom: true,
    marks: '_',
    attrs: fieldDefaults,
    parseDOM: [{ tag: 'span.td-field', getAttrs: (d) => carried(d) }],
    toDOM: (n) => {
      const el = element('span', n.attrs, fieldDefaults);
      el.className = 'td-field';
      el.setAttribute('data-instr', String(n.attrs.instr));
      el.setAttribute('contenteditable', 'false');
      el.textContent = String(n.attrs.result ?? '');
      return el;
    },
  },
  comment_anchor: {
    group: 'inline',
    inline: true,
    atom: true,
    marks: '_',
    attrs: idDefaults,
    parseDOM: [{ tag: 'span.td-comment-anchor', getAttrs: (d) => carried(d) }],
    toDOM: (n) => {
      const el = element('span', n.attrs, idDefaults);
      el.className = 'td-comment-anchor';
      el.setAttribute('data-comment', String(n.attrs.id));
      el.setAttribute('contenteditable', 'false');
      return el;
    },
  },
  footnote_ref: noteRefSpec('footnote'),
  endnote_ref: noteRefSpec('endnote'),
  opaque_inline: {
    group: 'inline',
    inline: true,
    atom: true,
    marks: '_',
    attrs: opaqueDefaults,
    parseDOM: [{ tag: 'span.td-opaque', getAttrs: (d) => carried(d) }],
    toDOM: (n) => {
      const el = element('span', n.attrs, opaqueDefaults);
      el.className = 'td-opaque';
      el.setAttribute('data-kind', String(n.attrs.kind));
      el.setAttribute('contenteditable', 'false');
      el.textContent = opaqueLabel(String(n.attrs.kind), n.attrs.label);
      return el;
    },
  },
  opaque_block: {
    group: 'block',
    atom: true,
    selectable: true,
    attrs: opaqueDefaults,
    parseDOM: [{ tag: 'div.td-opaque-block', getAttrs: (d) => carried(d) }],
    toDOM: (n) => {
      const el = element('div', n.attrs, opaqueDefaults);
      el.className = 'td-opaque-block';
      el.setAttribute('data-kind', String(n.attrs.kind));
      el.setAttribute('contenteditable', 'false');
      el.textContent = opaqueLabel(String(n.attrs.kind), n.attrs.label);
      return el;
    },
  },
};

/** ST_HighlightColor to CSS colour names (document data, not interface colours). */
const HIGHLIGHT: Record<string, string> = {
  green: 'lime',
  darkYellow: 'olive',
  darkBlue: 'darkblue',
  darkCyan: 'darkcyan',
  darkGreen: 'darkgreen',
  darkMagenta: 'darkmagenta',
  darkRed: 'darkred',
  darkGray: 'darkgray',
  lightGray: 'lightgray',
};

function markDom(
  tag: string,
  attrs: Record<string, unknown>,
  defaults: Defaults,
  apply?: (el: HTMLElement) => void,
): DOMOutputSpec {
  const el = element(tag, attrs, defaults);
  apply?.(el);
  return { dom: el, contentDOM: el };
}

const str = (v: unknown): string => (typeof v === 'string' ? v : '');

const who = (a: Record<string, unknown>): string =>
  [a.author, a.date].filter((x) => typeof x === 'string' && x !== '').join(' ');

/** How many colours the authors of the revisions share (the classes td-rev-0 ... in textdoc.css). */
export const AUTHOR_SLOTS = 8;

/** A stable slot for an author, so a person keeps one colour across sessions. */
export function authorSlot(author: unknown): number {
  const s = typeof author === 'string' ? author : '';
  let h = 0;
  for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) % 9973;
  return h % AUTHOR_SLOTS;
}

function revisionDom(tag: string, cls: string, attrs: Record<string, unknown>): DOMOutputSpec {
  return markDom(tag, attrs, revisionDefaults, (el) => {
    el.className = cls + ' td-rev-' + authorSlot(attrs.author);
    el.setAttribute('title', who(attrs));
    el.setAttribute('data-author', str(attrs.author));
  });
}

// The order of this object is the canonical order of the marks (schema.md).
const marks: Record<string, MarkSpec> = {
  link: {
    attrs: linkDefaults,
    inclusive: false,
    parseDOM: [
      {
        tag: 'a[href]',
        getAttrs: (d) => {
          // A pasted address the engine would refuse to write (javascript:, data:, empty...) is
          // not a link: one such mark would make every save of the document fail.
          const href = normalizeUrl(d.getAttribute('href') ?? '');
          return href === null ? false : { ...carried(d), href };
        },
      },
    ],
    toDOM: (m) =>
      markDom('a', m.attrs, linkDefaults, (el) => {
        const href = typeof m.attrs.href === 'string' ? m.attrs.href : '';
        if (href !== '') {
          el.setAttribute('href', href);
          el.setAttribute('title', href);
        }
        el.setAttribute('rel', 'noopener noreferrer');
      }),
  },
  insertion: {
    attrs: revisionDefaults,
    inclusive: false,
    toDOM: (m) => revisionDom('ins', 'td-ins', m.attrs),
    parseDOM: [{ tag: 'ins.td-ins', getAttrs: (d) => carried(d) }],
  },
  deletion: {
    attrs: revisionDefaults,
    inclusive: false,
    toDOM: (m) => revisionDom('del', 'td-del', m.attrs),
    parseDOM: [{ tag: 'del.td-del', getAttrs: (d) => carried(d) }],
  },
  comment: {
    attrs: idDefaults,
    inclusive: false,
    // several comments can overlap: each is its own mark
    excludes: '',
    toDOM: (m) =>
      markDom('span', m.attrs, idDefaults, (el) => {
        el.className = 'td-comment';
        el.setAttribute('data-comment', String(m.attrs.id));
      }),
    parseDOM: [{ tag: 'span.td-comment', getAttrs: (d) => carried(d) }],
  },
  bold: {
    parseDOM: [
      { tag: 'strong' },
      { tag: 'b' },
      { style: 'font-weight=bold' },
      { style: 'font-weight=700' },
    ],
    toDOM: () => ['strong', 0],
  },
  italic: {
    parseDOM: [{ tag: 'em' }, { tag: 'i' }, { style: 'font-style=italic' }],
    toDOM: () => ['em', 0],
  },
  strike: {
    parseDOM: [{ tag: 's' }, { tag: 'del' }, { style: 'text-decoration=line-through' }],
    toDOM: () => ['s', 0],
  },
  underline: {
    attrs: underlineDefaults,
    parseDOM: [{ tag: 'u', getAttrs: (d) => carried(d) }],
    toDOM: (m) => markDom('u', m.attrs, underlineDefaults),
  },
  sup: { excludes: 'sub sup', parseDOM: [{ tag: 'sup' }], toDOM: () => ['sup', 0] },
  sub: { excludes: 'sub sup', parseDOM: [{ tag: 'sub' }], toDOM: () => ['sub', 0] },
  color: {
    attrs: valueDefaults,
    parseDOM: [{ tag: 'span.td-color', getAttrs: (d) => carried(d) }],
    toDOM: (m) =>
      markDom('span', m.attrs, valueDefaults, (el) => {
        el.className = 'td-color';
        const v: unknown = m.attrs.value;
        if (typeof v === 'string' && /^[0-9a-fA-F]{6}$/.test(v)) el.style.color = '#' + v;
      }),
  },
  highlight: {
    attrs: valueDefaults,
    parseDOM: [{ tag: 'mark', getAttrs: (d) => carried(d) }],
    toDOM: (m) =>
      markDom('mark', m.attrs, valueDefaults, (el) => {
        const v = typeof m.attrs.value === 'string' ? m.attrs.value : '';
        if (v !== '' && v !== 'none') el.style.backgroundColor = HIGHLIGHT[v] ?? v;
      }),
  },
  fontSize: {
    attrs: valueDefaults,
    parseDOM: [{ tag: 'span.td-size', getAttrs: (d) => carried(d) }],
    toDOM: (m) =>
      markDom('span', m.attrs, valueDefaults, (el) => {
        el.className = 'td-size';
        const v = Number(m.attrs.value);
        if (v > 0) el.style.fontSize = v + 'pt';
      }),
  },
  fontFamily: {
    attrs: valueDefaults,
    parseDOM: [{ tag: 'span.td-font', getAttrs: (d) => carried(d) }],
    toDOM: (m) =>
      markDom('span', m.attrs, valueDefaults, (el) => {
        el.className = 'td-font';
        if (typeof m.attrs.value === 'string' && m.attrs.value !== '')
          el.style.fontFamily = m.attrs.value;
      }),
  },
  lang: {
    attrs: langDefaults,
    parseDOM: [{ tag: 'span.td-lang', getAttrs: (d) => carried(d) }],
    toDOM: (m) =>
      markDom('span', m.attrs, langDefaults, (el) => {
        el.className = 'td-lang';
        const v: unknown = m.attrs.value;
        // the WebView picks its spelling dictionary from it; only a well-formed tag is set
        if (typeof v === 'string' && /^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$/.test(v))
          el.setAttribute('lang', v);
      }),
  },
  formatChange: {
    attrs: formatChangeDefaults,
    inclusive: false,
    parseDOM: [{ tag: 'span.td-fmt', getAttrs: (d) => carried(d) }],
    toDOM: (m) =>
      markDom('span', m.attrs, formatChangeDefaults, (el) => {
        el.className = 'td-fmt td-rev-' + authorSlot(m.attrs.author);
        el.setAttribute('title', who(m.attrs));
        el.setAttribute('data-author', str(m.attrs.author));
      }),
  },
  opaque: {
    attrs: opaqueOnly,
    parseDOM: [{ tag: 'span.td-run', getAttrs: (d) => carried(d) }],
    toDOM: (m) =>
      markDom('span', m.attrs, opaqueOnly, (el) => {
        el.className = 'td-run';
      }),
  },
};

export const schema = new Schema({ nodes, marks });
