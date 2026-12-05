import type { LayoutSection, MeasuredBlock, Unit } from './types';

export const LINE = 20;

export const section = (o: Partial<LayoutSection> = {}): LayoutSection => ({
  id: 's1',
  type: 'nextPage',
  pageW: 600,
  pageH: 500,
  top: 50,
  right: 50,
  bottom: 50,
  left: 50,
  header: 20,
  footer: 20,
  gutter: 0,
  landscape: false,
  columns: 1,
  colSpace: 20,
  titlePg: false,
  pageNumFmt: 'decimal',
  headerParts: {},
  footerParts: {},
  ...o,
});
// the body of a default page: 400 high = 20 lines

export function para(
  index: number,
  lines: number,
  o: Partial<MeasuredBlock> & { notesAt?: Record<number, number>; breakAt?: number } = {},
): MeasuredBlock {
  const units = (): Unit[] =>
    Array.from({ length: lines }, (_, i) => ({
      h: LINE,
      offset: 1 + i * 10,
      ...(o.notesAt?.[i] ? { notes: [{ id: 'n' + index + '-' + i, h: o.notesAt[i] }] } : {}),
      ...(o.breakAt === i ? { breakAfter: true } : {}),
    }));
  const { notesAt, breakAt, ...rest } = o;
  void notesAt;
  return {
    index,
    section: 0,
    kind: 'flow',
    height: lines * LINE,
    gap: 10,
    keepNext: false,
    keepLines: false,
    pageBreakBefore: false,
    needsUnits: o.notesAt !== undefined || breakAt !== undefined,
    units,
    headerRows: 0,
    size: lines * 10 + 2,
    ...rest,
  };
}

export function table(index: number, rows: number, headerRows = 0, rowH = 30): MeasuredBlock {
  return {
    index,
    section: 0,
    kind: 'rows',
    height: rows * rowH,
    gap: 10,
    keepNext: false,
    keepLines: false,
    pageBreakBefore: false,
    needsUnits: false,
    units: () => Array.from({ length: rows }, (_, i) => ({ h: rowH, offset: 1 + i * 5 })),
    headerRows,
    size: rows * 5 + 2,
  };
}
