// The page setup of a section (ADR-0083): the form of the dialog "Page setup" and the edit it makes. Lengths are shown in
// centimetres; the engine takes twips (and refuses a value outside its limits, so the form checks them first).
import { MAX_COLUMNS, MAX_PAGE, MIN_PAGE, type SectionInfo, type SectionPatch } from './sections';
import { BREAK_TYPES, type BreakType } from './types';

export const PAPERS = [
  { id: 'a4', w: 11906, h: 16838 },
  { id: 'a3', w: 16838, h: 23811 },
  { id: 'a5', w: 8391, h: 11906 },
  { id: 'letter', w: 12240, h: 15840 },
  { id: 'legal', w: 12240, h: 20160 },
] as const;

export const NUMBER_FORMATS = [
  'decimal',
  'lowerRoman',
  'upperRoman',
  'lowerLetter',
  'upperLetter',
] as const;

const TWIPS_PER_CM = 1440 / 2.54;
export const cm = (twips: number): string => String(Math.round((twips / TWIPS_PER_CM) * 100) / 100);
const twips = (text: string): number | null => {
  const n = Number(text.replace(',', '.'));
  return text.trim() !== '' && Number.isFinite(n) ? Math.round(n * TWIPS_PER_CM) : null;
};

export interface PageSetupForm {
  /** An id of PAPERS, or 'custom'. */
  paper: string;
  landscape: boolean;
  width: string;
  height: string;
  top: string;
  right: string;
  bottom: string;
  left: string;
  columns: string;
  colSpace: string;
  colSep: boolean;
  type: BreakType;
  restart: boolean;
  startAt: string;
  format: string;
}

/** The paper a size is (in either orientation), or 'custom'. */
export function paperOf(w: number, h: number): string {
  const [lo, hi] = w <= h ? [w, h] : [h, w];
  return PAPERS.find((p) => Math.abs(p.w - lo) <= 2 && Math.abs(p.h - hi) <= 2)?.id ?? 'custom';
}

/** The form of a section as it is now; `pageW` and `pageH` are the sizes in the orientation of the section. */
export function formOf(info: SectionInfo): PageSetupForm {
  const landscape = info.landscape === true || info.pageW > info.pageH;
  return {
    paper: paperOf(info.pageW, info.pageH),
    landscape,
    width: cm(Math.min(info.pageW, info.pageH)),
    height: cm(Math.max(info.pageW, info.pageH)),
    top: cm(info.marginTop),
    right: cm(info.marginRight),
    bottom: cm(info.marginBottom),
    left: cm(info.marginLeft),
    columns: String(info.columns),
    colSpace: cm(info.colSpace),
    colSep: info.colSep === true,
    type: (BREAK_TYPES as readonly string[]).includes(info.type)
      ? (info.type as BreakType)
      : 'nextPage',
    restart: info.pageNumStart !== undefined,
    startAt: String(info.pageNumStart ?? 1),
    format: info.pageNumFmt && info.pageNumFmt !== '' ? info.pageNumFmt : 'decimal',
  };
}

/** The portrait size of the form's paper in twips (the narrow side first), or null when the custom size is not a number. */
function sizeOf(f: PageSetupForm): { w: number; h: number } | null {
  const p = PAPERS.find((x) => x.id === f.paper);
  if (p) return { w: p.w, h: p.h };
  const w = twips(f.width);
  const h = twips(f.height);
  return w === null || h === null ? null : { w, h };
}

export type PageSetupProblem = 'size' | 'margin' | 'columns' | 'columnSpace' | 'startAt';

/**
 * The edit a form makes to a section: only what differs from `info`. Null when nothing changes; a problem when a value is
 * outside what the engine takes.
 */
export function patchOf(
  info: SectionInfo,
  f: PageSetupForm,
): { patch: SectionPatch } | { problem: PageSetupProblem } {
  const patch: SectionPatch = {};
  const size = sizeOf(f);
  if (!size || size.w < MIN_PAGE || size.h < MIN_PAGE || size.w > MAX_PAGE || size.h > MAX_PAGE)
    return { problem: 'size' };
  const [narrow, tall] = size.w <= size.h ? [size.w, size.h] : [size.h, size.w];
  const pageW = f.landscape ? tall : narrow;
  const pageH = f.landscape ? narrow : tall;
  const was = formOf(info);
  if (pageW !== info.pageW || pageH !== info.pageH || f.landscape !== was.landscape) {
    patch.pageW = pageW;
    patch.pageH = pageH;
    patch.landscape = f.landscape;
  }
  const margins = {
    marginTop: twips(f.top),
    marginRight: twips(f.right),
    marginBottom: twips(f.bottom),
    marginLeft: twips(f.left),
  };
  for (const [key, v] of Object.entries(margins) as [keyof typeof margins, number | null][]) {
    if (v === null || v < 0) return { problem: 'margin' };
    const half = Math.floor((key === 'marginTop' || key === 'marginBottom' ? pageH : pageW) / 2);
    if (v > half) return { problem: 'margin' };
    if (v !== info[key] && cm(v) !== cm(info[key])) patch[key] = v;
  }
  const num = Number(f.columns);
  if (!Number.isInteger(num) || num < 1 || num > MAX_COLUMNS) return { problem: 'columns' };
  const space = twips(f.colSpace);
  if (space === null || space < 0 || space > MAX_PAGE) return { problem: 'columnSpace' };
  if (
    num !== info.columns ||
    (num > 1 && (cm(space) !== cm(info.colSpace) || f.colSep !== (info.colSep === true)))
  )
    patch.columns = { num, space, sep: f.colSep };
  if (f.type !== was.type) patch.type = f.type;
  const start = Number(f.startAt);
  if (f.restart && (!Number.isInteger(start) || start < 0 || start > 32767))
    return { problem: 'startAt' };
  if (
    f.restart !== was.restart ||
    (f.restart && start !== info.pageNumStart) ||
    f.format !== was.format
  ) {
    patch.pageNum = { ...(f.restart ? { start } : {}), fmt: f.format };
  }
  return { patch };
}
