// The document as Markdown text (the "Export as Markdown" command). It reads the live ProseMirror
// document of schema.ts, so unsaved edits are included. It is a lossy export, on purpose: headings,
// emphasis (bold, italic, strikethrough), links, bullet and numbered lists (nested), GFM tables and
// the alternative text of pictures are kept; colours, fonts, sizes, alignment, indents, page breaks
// and content the editor does not model (opaque nodes) are not. Text deleted by a tracked change is
// left out, text inserted by one is kept: the export is the document as it would read if accepted.
import type { Mark, Node as PMNode } from '@milkdown/kit/prose/model';

/** Characters that would be read as Markdown syntax inside text. */
const SPECIAL = /([\\`*_[\]<>|~&])/g;

function escapeText(text: string): string {
  return text.replace(SPECIAL, '\\$1');
}

/** Every line of a text (a hard break starts a new one) that would start a block once its marker is escaped. */
function escapeLineStart(text: string): string {
  return text.split('\n').map(escapeOneLine).join('\n');
}

function escapeOneLine(line: string): string {
  return line
    .replace(/^(\s*)(#{1,6}(?:\s|$))/, '$1\\$2')
    .replace(/^(\s*)([-+](?:\s|$))/, '$1\\$2')
    .replace(/^(\s*)(\d+)([.)](?:\s|$))/, '$1$2\\$3')
    .replace(/^(\s*)(=+|-{3,}|_{3,})\s*$/, '$1\\$2');
}

function linkTarget(href: string): string {
  return href.replace(/ /g, '%20').replace(/\(/g, '%28').replace(/\)/g, '%29');
}

type Wrap = 'link' | 'bold' | 'italic' | 'strike';
const ORDER: Wrap[] = ['link', 'bold', 'italic', 'strike'];

function wrapsOf(marks: readonly Mark[]): { set: Set<Wrap>; href: string } {
  const set = new Set<Wrap>();
  let href = '';
  for (const m of marks) {
    const n = m.type.name;
    if (n === 'bold' || n === 'italic' || n === 'strike') set.add(n);
    else if (n === 'link' && typeof m.attrs.href === 'string' && m.attrs.href !== '') {
      set.add('link');
      href = m.attrs.href;
    }
  }
  return { set, href };
}

const MARK: Record<Exclude<Wrap, 'link'>, string> = { bold: '**', italic: '_', strike: '~~' };

/** The inline content of a text block as Markdown. */
export function inlineMarkdown(block: PMNode): string {
  let out = '';
  const open: { wrap: Wrap; href: string }[] = [];

  const close = (w: { wrap: Wrap; href: string }): void => {
    if (w.wrap === 'link') {
      out += `](${linkTarget(w.href)})`;
      return;
    }
    // "**a **" is not emphasis: the spaces go after the closing marker
    const trail = /\s+$/.exec(out)?.[0] ?? '';
    if (trail) out = out.slice(0, out.length - trail.length);
    out += MARK[w.wrap] + trail;
  };
  const openMark = (w: { wrap: Wrap; href: string }): void => {
    out += w.wrap === 'link' ? '[' : MARK[w.wrap];
    open.push(w);
  };

  block.forEach((child) => {
    if (child.marks.some((m) => m.type.name === 'deletion')) return;
    const { set, href } = wrapsOf(child.marks);
    // keep the open marks that still apply (in order); close the first that does not and all after it
    let keep = 0;
    while (keep < open.length) {
      const o = open[keep]!;
      if (!set.has(o.wrap) || (o.wrap === 'link' && o.href !== href)) break;
      keep++;
    }
    while (open.length > keep) close(open.pop()!);
    for (const wrap of ORDER) {
      if (set.has(wrap) && !open.some((o) => o.wrap === wrap)) openMark({ wrap, href });
    }
    switch (child.type.name) {
      case 'text':
        out += escapeText(child.text ?? '');
        break;
      case 'hard_break':
        out += '  \n';
        break;
      case 'tab':
        out += ' ';
        break;
      case 'image':
        out += escapeText(typeof child.attrs.alt === 'string' ? child.attrs.alt : '');
        break;
      default:
        break; // page breaks and opaque inline content are not part of the export
    }
  });
  while (open.length) close(open.pop()!);
  return out;
}

const indentLines = (text: string, pad: string): string =>
  text
    .split('\n')
    .map((l, i) => (i === 0 || l === '' ? l : pad + l))
    .join('\n');

/** The text of a table cell on one line: its blocks joined with <br>, pipes escaped. */
function cellText(cell: PMNode): string {
  const parts: string[] = [];
  cell.forEach((b) => {
    const text = b.isTextblock ? inlineMarkdown(b) : escapeText(b.textContent);
    if (text.trim() !== '') parts.push(text.replace(/\s*\n\s*/g, ' '));
  });
  return parts.join('<br>');
}

function tableMarkdown(table: PMNode): string {
  const rows: string[][] = [];
  table.forEach((row) => {
    const cells: string[] = [];
    row.forEach((cell) => {
      cells.push(cellText(cell));
      // a merged cell takes the room of the columns it spans, empty
      for (let i = 1; i < Number(cell.attrs.colspan || 1); i++) cells.push('');
    });
    rows.push(cells);
  });
  const width = rows.reduce((n, r) => Math.max(n, r.length), 1);
  const line = (r: string[]): string =>
    `| ${Array.from({ length: width }, (_, i) => r[i] ?? '').join(' | ')} |`;
  const head = rows[0] ?? [];
  const rule = `| ${Array.from({ length: width }, () => '---').join(' | ')} |`;
  return [line(head), rule, ...rows.slice(1).map(line)].join('\n');
}

function listMarkdown(list: PMNode): string {
  const ordered = list.type.name === 'ordered_list';
  const start = ordered ? Number(list.attrs.start) || 1 : 1;
  const items: string[] = [];
  list.forEach((item, _o, index) => {
    const marker = ordered ? `${start + index}. ` : '- ';
    const pad = ' '.repeat(marker.length);
    const blocks: string[] = [];
    item.forEach((b) => {
      const type = b.type.name;
      if (type === 'bullet_list' || type === 'ordered_list') blocks.push(listMarkdown(b));
      else blocks.push(escapeLineStart(inlineMarkdown(b)));
    });
    items.push(marker + indentLines(blocks.join('\n'), pad));
  });
  return items.join('\n');
}

function blockMarkdown(node: PMNode): string | null {
  switch (node.type.name) {
    case 'heading': {
      const level = Math.min(6, Math.max(1, Number(node.attrs.level) || 1));
      // a heading is a single line: a hard break becomes a space
      return `${'#'.repeat(level)} ${inlineMarkdown(node)
        .replace(/ *\n\s*/g, ' ')
        .trim()}`;
    }
    case 'paragraph': {
      const text = escapeLineStart(inlineMarkdown(node));
      return text.trim() === '' ? null : text;
    }
    case 'bullet_list':
    case 'ordered_list':
      return listMarkdown(node);
    case 'table':
      return tableMarkdown(node);
    default:
      return null; // opaque blocks (the editor does not model them)
  }
}

/** The whole document as GitHub-flavoured Markdown, ending with one line break. */
export function docToMarkdown(doc: PMNode): string {
  const blocks: string[] = [];
  doc.forEach((node) => {
    const md = blockMarkdown(node);
    if (md !== null) blocks.push(md);
  });
  return blocks.length ? blocks.join('\n\n') + '\n' : '';
}
