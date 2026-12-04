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

const BLOCK_ATTRS: Defaults = {
  style: { default: null },
  align: { default: null },
  indent: { default: null },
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
const cellDefaults: Defaults = {
  colspan: { default: 1 },
  rowspan: { default: 1 },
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
const underlineDefaults: Defaults = { style: { default: null }, opaque: { default: null } };
const opaqueOnly: Defaults = { opaque: { default: null } };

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
  if (typeof attrs.style === 'string') el.setAttribute('data-style', attrs.style);
  return { dom: el, contentDOM: el };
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
    attrs: tableDefaults,
    parseDOM: [{ tag: 'tr', getAttrs: (d) => carried(d) }],
    toDOM: (n) => {
      const el = element('tr', n.attrs, tableDefaults);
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
      const { colspan, rowspan } = n.attrs as { colspan: number; rowspan: number };
      if (colspan > 1) el.setAttribute('colspan', String(colspan));
      if (rowspan > 1) el.setAttribute('rowspan', String(rowspan));
      return { dom: el, contentDOM: el };
    },
  },
  text: { group: 'inline' },
  image: {
    group: 'inline',
    inline: true,
    atom: true,
    draggable: true,
    marks: 'link',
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
  opaque_inline: {
    group: 'inline',
    inline: true,
    atom: true,
    marks: 'link',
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

const who = (a: Record<string, unknown>): string =>
  [a.author, a.date].filter((x) => typeof x === 'string' && x !== '').join(' ');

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
    attrs: { author: { default: null }, date: { default: null } },
    toDOM: (m) => ['ins', { class: 'td-ins', title: who(m.attrs) }, 0],
    parseDOM: [{ tag: 'ins.td-ins' }],
  },
  deletion: {
    attrs: { author: { default: null }, date: { default: null } },
    toDOM: (m) => ['del', { class: 'td-del', title: who(m.attrs) }, 0],
    parseDOM: [{ tag: 'del.td-del' }],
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
