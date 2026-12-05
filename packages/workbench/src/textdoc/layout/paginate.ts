// The pagination of the body (ADR-0083, decision 2): a pure function from the blocks of the body, measured, and the sections to
// the PageMap. No DOM here: the heights come in the input, so the rules are tested alone (paginate.test.ts).
//
// The rules: a paragraph breaks between lines with at least two lines on each side (widow and orphan control) unless it keeps
// its lines together; a block that keeps with the next one stays with the first lines of it (a chain longer than a page is
// interrupted, as in Word); an explicit page break or "page break before" starts a page; the rows of a table never break and
// the header rows come back on every page that continues it; the footnotes of a page are drawn at its bottom (a line whose
// reference does not leave room for the note moves to the next page); a section starts a page, or goes on in the same page
// (continuous), or starts on an even or odd page, with a blank page when the numbers do not match. Every page takes at least
// one unit (the progress is guaranteed, however tall a unit is) and the layout stops at the limit of pages.
import {
  MAX_PAGES,
  type Band,
  type LayoutSection,
  type MeasuredBlock,
  type NoteHeight,
  type Page,
  type PageMap,
  type PaginateInput,
  type PartSlot,
  type Slice,
} from './types';

const EPS = 0.5;
export const ORPHANS = 2;
export const WIDOWS = 2;

/** The page number in a format of `w:pgNumType` (decimal when the format is not one the layout knows). */
export function formatPageNumber(n: number, fmt: string): string {
  const v = Math.max(1, Math.floor(n));
  switch (fmt) {
    case 'lowerRoman':
      return roman(v).toLowerCase();
    case 'upperRoman':
      return roman(v);
    case 'lowerLetter':
      return letters(v).toLowerCase();
    case 'upperLetter':
      return letters(v);
    default:
      return String(v);
  }
}

const ROMAN: [number, string][] = [
  [1000, 'M'],
  [900, 'CM'],
  [500, 'D'],
  [400, 'CD'],
  [100, 'C'],
  [90, 'XC'],
  [50, 'L'],
  [40, 'XL'],
  [10, 'X'],
  [9, 'IX'],
  [5, 'V'],
  [4, 'IV'],
  [1, 'I'],
];
function roman(n: number): string {
  let rest = Math.min(n, 3999);
  let out = '';
  for (const [v, s] of ROMAN)
    while (rest >= v) {
      out += s;
      rest -= v;
    }
  return out;
}
/** A, B... Z, AA, BB... (Word repeats the letter, it does not count in base 26). */
function letters(n: number): string {
  const c = String.fromCharCode(65 + ((n - 1) % 26));
  return c.repeat(Math.floor((n - 1) / 26) + 1);
}

interface Frame {
  slices: Slice[];
  y: number;
}
interface BandState {
  section: number;
  cols: number;
  top: number;
  frames: Frame[];
  frame: number;
}
interface PageState {
  page: Page;
  bands: BandState[];
}

class Stop extends Error {}

export function paginate(input: PaginateInput): PageMap {
  const { blocks, sections, partHeights } = input;
  const maxPages = input.maxPages ?? MAX_PAGES;
  const states: PageState[] = [];
  const pendingRestart = new Set<number>();
  let truncated = false;
  let cur: PageState | null = null;
  let band: BandState | null = null;
  let curSection = -1;
  let pendingBreak = false;

  const sec = (i: number): LayoutSection =>
    sections[Math.min(Math.max(i, 0), sections.length - 1)]!;

  const freshBand = (s: number, top: number): BandState => {
    const cols = input.columns ? Math.max(1, sec(s).columns) : 1;
    return {
      section: s,
      cols,
      top,
      frames: Array.from({ length: cols }, () => ({ slices: [], y: 0 })),
      frame: 0,
    };
  };
  const bandHeight = (b: BandState): number => Math.max(0, ...b.frames.map((f) => f.y));

  const nextNumber = (s: number): number => {
    const prev = states[states.length - 1]?.page;
    const sc = sec(s);
    if (!prev) return sc.pageNumStart ?? 1;
    if (pendingRestart.has(s) && sc.pageNumStart !== undefined) return sc.pageNumStart;
    return prev.number + 1;
  };

  const openPage = (s: number, blank = false): void => {
    if (states.length >= maxPages) {
      truncated = true;
      throw new Stop();
    }
    const sc = sec(s);
    const prev = states[states.length - 1]?.page;
    const number = nextNumber(s);
    pendingRestart.delete(s);
    const sectionPage = prev && prev.section === s ? prev.sectionPage + 1 : 1;
    const slot: PartSlot =
      sc.titlePg && sectionPage === 1
        ? 'first'
        : input.evenAndOdd && number % 2 === 0
          ? 'even'
          : 'default';
    const header = sc.headerParts[slot] ?? null;
    const footer = sc.footerParts[slot] ?? null;
    const topInset = Math.max(sc.top, header ? sc.header + (partHeights[header] ?? 0) : 0);
    const bottomInset = Math.max(sc.bottom, footer ? sc.footer + (partHeights[footer] ?? 0) : 0);
    const bodyHeight = Math.max(24, sc.pageH - topInset - bottomInset);
    const page: Page = {
      index: states.length,
      number,
      label: formatPageNumber(number, sc.pageNumFmt),
      section: s,
      sectionPage,
      blank,
      bands: [],
      header,
      footer,
      topInset,
      bottomInset,
      bodyHeight,
      used: 0,
      notes: [],
      notesHeight: 0,
      overflow: false,
    };
    band = freshBand(s, 0);
    cur = { page, bands: [band] };
    states.push(cur);
  };

  const pageEmpty = (): boolean =>
    !cur || cur.bands.every((b) => b.frames.every((f) => f.slices.length === 0));
  const frame = (): Frame => band!.frames[band!.frame]!;
  const frameEmpty = (): boolean => frame().slices.length === 0;
  /** What is left of the current column, with the room the footnotes of the page already take. */
  const avail = (): number => cur!.page.bodyHeight - band!.top - cur!.page.notesHeight - frame().y;
  const fullFrame = (): number => cur!.page.bodyHeight - band!.top;

  const openNewPage = (s: number): void => openPage(s);
  const advanceFrame = (s: number): void => {
    if (band!.frame + 1 < band!.cols) band!.frame++;
    else openNewPage(s);
  };

  const compatible = (a: LayoutSection, b: LayoutSection): boolean =>
    Math.abs(a.pageW - b.pageW) < 1 &&
    Math.abs(a.pageH - b.pageH) < 1 &&
    a.landscape === b.landscape;

  const startSection = (s: number): void => {
    const sc = sec(s);
    if (sc.pageNumStart !== undefined) pendingRestart.add(s);
    if (!cur) return openPage(s);
    const before = sec(curSection);
    if (sc.type === 'continuous' && compatible(before, sc)) {
      const b = freshBand(s, band!.top + bandHeight(band!));
      band = b;
      cur.bands.push(b);
      return;
    }
    if (sc.type === 'nextColumn' && band!.cols > 1 && band!.frame + 1 < band!.cols) {
      band!.frame++;
      return;
    }
    const n = nextNumber(s);
    if ((sc.type === 'oddPage' && n % 2 === 0) || (sc.type === 'evenPage' && n % 2 === 1)) {
      // the page that makes the numbers match is blank, with the header and footer of the section that ends
      const keep = pendingRestart.has(s);
      pendingRestart.delete(s);
      openPage(curSection, true);
      if (keep) pendingRestart.add(s);
    }
    openPage(s);
  };

  const unitsHeight = (b: MeasuredBlock, from: number, to: number): number => {
    const us = b.units();
    let h = 0;
    for (let i = from; i < to; i++) h += us[i]?.h ?? 0;
    return h;
  };

  /** What a block that keeps with the next one needs, with the first lines of what comes after. */
  const keepGroup = (i: number): { need: number; last: number } | null => {
    const first = blocks[i]!;
    if (!first.keepNext) return null;
    const eligible = (j: number): boolean =>
      j < blocks.length &&
      blocks[j]!.section === blocks[j - 1]!.section &&
      !blocks[j]!.pageBreakBefore;
    let need = first.height;
    let last = i;
    while (blocks[last]!.keepNext && eligible(last + 1)) {
      const nx = blocks[last + 1]!;
      last++;
      if (nx.keepNext) {
        need += nx.gap + nx.height;
        continue;
      }
      need += nx.gap + headHeight(nx);
      break;
    }
    return last > i ? { need, last } : null;
  };

  const headHeight = (b: MeasuredBlock): number => {
    if (b.kind === 'solid' || b.keepLines || (b.kind === 'flow' && input.unsplitParagraphs))
      return b.height;
    const us = b.units();
    const take = b.kind === 'rows' ? Math.min(us.length, b.headerRows + 1) : ORPHANS;
    if (b.kind === 'flow' && us.length < ORPHANS + WIDOWS) return b.height;
    return unitsHeight(b, 0, take);
  };

  const pushSlice = (s: Slice): void => {
    frame().slices.push(s);
    frame().y += s.gap + s.h;
  };

  const place = (b: MeasuredBlock, forceKeep: boolean): void => {
    if (!b.needsUnits) {
      const gap = frameEmpty() ? 0 : b.gap;
      if (gap + b.height <= avail() + EPS) {
        pushSlice({
          block: b.index,
          fromUnit: 0,
          toUnit: -1,
          fromRel: 0,
          toRel: b.size,
          continued: false,
          continues: false,
          repeat: 0,
          gap,
          h: b.height,
        });
        return;
      }
    }
    const us = b.units();
    const n = us.length;
    if (n === 0) {
      const gap = frameEmpty() ? 0 : b.gap;
      if (gap + b.height > avail() + EPS && (!frameEmpty() || band!.top > 0))
        advanceFrame(b.section);
      const g = frameEmpty() ? 0 : b.gap;
      pushSlice({
        block: b.index,
        fromUnit: 0,
        toUnit: -1,
        fromRel: 0,
        toRel: b.size,
        continued: false,
        continues: false,
        repeat: 0,
        gap: g,
        h: b.height,
      });
      return;
    }
    const headerH = b.kind === 'rows' && b.headerRows > 0 ? unitsHeight(b, 0, b.headerRows) : 0;
    let i = 0;
    while (i < n) {
      // the page changes while a block is placed: read it again at every turn
      const page = cur!.page;
      const startsEmpty = frameEmpty();
      const gap = i === 0 && !startsEmpty ? b.gap : 0;
      const rep =
        b.kind === 'rows' && i > 0 && b.headerRows > 0 && i >= b.headerRows ? b.headerRows : 0;
      const repH = rep > 0 ? headerH : 0;
      const limit = fullFrame();
      // the footnotes of a page take room in every column: the other columns of the band must leave it
      const otherY = Math.max(0, ...band!.frames.filter((f) => f !== frame()).map((f) => f.y));
      let sum = 0;
      let cost = 0;
      const added: NoteHeight[] = [];
      let j = i;
      while (j < n) {
        const u = us[j]!;
        const fresh = (u.notes ?? []).filter(
          (x) => !page.notes.some((p) => p.id === x.id) && !added.some((p) => p.id === x.id),
        );
        let c = fresh.reduce((a, x) => a + x.h, 0);
        if (c > 0 && page.notes.length === 0 && added.length === 0) c += input.noteSeparator;
        if (frame().y + gap + repH + sum + u.h + page.notesHeight + cost + c > limit + EPS) break;
        if (cost + c > 0 && otherY + page.notesHeight + cost + c > limit + EPS) break;
        sum += u.h;
        cost += c;
        added.push(...fresh);
        j++;
        if (u.breakAfter) break;
      }
      const raw = j - i;
      const hard = raw > 0 && us[j - 1]!.breakAfter === true;
      let k = raw;
      if (j < n && !hard && b.kind === 'flow') {
        if (b.keepLines || forceKeep || input.unsplitParagraphs === true) k = 0;
        else {
          if (n - i - k < WIDOWS) k = n - i - WIDOWS;
          if (k < ORPHANS) k = 0;
        }
      }
      if (k === 0) {
        // a column that starts below the top of the page (a continuous section) with no room goes to the next column or page
        if (!startsEmpty || band!.top > 0) {
          advanceFrame(b.section);
          continue;
        }
        // an empty column takes at least one unit, whatever the rules say (the progress)
        k = Math.max(1, raw);
        if (raw === 0) page.overflow = true;
      }
      const to = i + k;
      // the notes of the units that stay (k may be less than what fitted)
      let notesCost = 0;
      for (let m = i; m < to; m++) {
        for (const x of us[m]!.notes ?? []) {
          if (page.notes.some((p) => p.id === x.id)) continue;
          if (page.notes.length === 0) notesCost += input.noteSeparator;
          page.notes.push({ id: x.id, h: x.h });
          notesCost += x.h;
        }
      }
      page.notesHeight += notesCost;
      const h = unitsHeight(b, i, to) + repH;
      pushSlice({
        block: b.index,
        fromUnit: i,
        toUnit: to,
        fromRel: i === 0 ? 0 : us[i]!.offset,
        toRel: to === n ? b.size : us[to]!.offset,
        continued: i > 0,
        continues: to < n,
        repeat: rep,
        gap,
        h,
      });
      if (frame().y + page.notesHeight > page.bodyHeight - band!.top + EPS) page.overflow = true;
      const forced = us[to - 1]!.breakAfter === true;
      i = to;
      if (i < n) {
        if (forced) openNewPage(b.section);
        else advanceFrame(b.section);
      } else if (forced) pendingBreak = true;
    }
  };

  try {
    for (let i = 0; i < blocks.length; i++) {
      const b = blocks[i]!;
      if (curSection !== b.section || !cur) {
        startSection(b.section);
        curSection = b.section;
      }
      if (pendingBreak) {
        pendingBreak = false;
        if (!pageEmpty()) openNewPage(b.section);
      }
      if (b.pageBreakBefore && !pageEmpty()) openNewPage(b.section);
      const keep = keepGroup(i);
      if (keep && !frameEmpty()) {
        const gap = b.gap;
        if (gap + keep.need > avail() + EPS && keep.need <= fullFrame() + EPS)
          advanceFrame(b.section);
      }
      place(b, keep !== null && keep.need <= fullFrame() + EPS);
    }
    if (!cur) openPage(0);
  } catch (e) {
    if (!(e instanceof Stop)) throw e;
  }

  const sectionPages = sections.map(() => 0);
  const pages: Page[] = states.map((st) => {
    const bands: Band[] = st.bands.map((b) => ({
      section: b.section,
      cols: b.cols,
      top: b.top,
      height: bandHeight(b),
      frames: b.frames.map((f) => f.slices),
    }));
    const last = bands[bands.length - 1];
    st.page.bands = bands;
    st.page.used = last ? last.top + last.height : 0;
    sectionPages[st.page.section] = (sectionPages[st.page.section] ?? 0) + 1;
    return st.page;
  });
  return { pages, truncated, sections, sectionPages };
}

/** The page a position of the body is on: the block (child of the document), the position relative to its start. */
export function pageAt(map: PageMap, block: number, rel: number): number {
  let last = -1;
  for (const p of map.pages)
    for (const band of p.bands)
      for (const frame of band.frames)
        for (const s of frame) {
          if (s.block !== block) continue;
          // the end of the block belongs to its last slice
          if (rel >= s.fromRel && (rel < s.toRel || !s.continues)) return p.index;
          last = p.index;
        }
  return last;
}
