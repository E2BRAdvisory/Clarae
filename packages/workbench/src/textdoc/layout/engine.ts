// The layout of a document: reads the sections, the parts of the headers and footers and the notes, measures what the
// layout needs on the DOM (measure.ts) and runs the pure pagination (paginate.ts). One engine per editor: it keeps the
// measure of the blocks that did not change.
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import type { OfficeModel } from '../../app/api';
import { parseDoc } from '../editing';
import { HF_SLOTS, type HFKind, type HFModel } from '../headerFooter';
import { noteRefs, type NotesModel } from '../notes';
import { Measurer, type MeasureRun } from './measure';
import { paginate } from './paginate';
import type { PagesContext } from './pages';
import {
  columnWidths,
  partKeysOf,
  sectionLayout,
  textWidth,
  toLayoutSection,
  type SectionsModel,
} from './sections';
import type { LayoutSection, MeasuredBlock, PageMap, PartKeys } from './types';

export interface LayoutInputs {
  doc: PMNode;
  sections: SectionsModel;
  /** The parts of the sections other than the last (by relationship id), as the engine hands them over. */
  hfParts: Readonly<Record<string, OfficeModel.DocxHFPart>> | undefined;
  /** The headers and footers of the last section, with the user's edits. */
  hf: HFModel;
  notes: NotesModel;
  /** Fill the columns of the sections (preview and print) or lay out in one column (the editor). */
  columns: boolean;
  /**
   * Lay every section out at the width of the first one: the editor is one column of text of one width, so its cuts are made
   * with that width (preview and print use the true width of each section).
   */
  uniform?: boolean;
  /** 'blocks': a paragraph is never cut between two pages (the editor's fallback, see cuts.ts). */
  cutMode?: 'lines' | 'blocks';
}

export interface LayoutResult {
  map: PageMap;
  /** The sections the map was made with, in document order, and the ids of them. */
  ids: string[];
  /** The document of a header or footer part by key. */
  part: (key: string) => PMNode | null;
  footnoteIds: string[];
  endnoteIds: string[];
  /** The endnotes the layout drew as blocks after the body (the ones it can draw). */
  endnoteBlocks: string[];
  /** The section of each child of the document. */
  blockSection: number[];
  footnote: (id: string) => PMNode | null;
  endnote: (id: string) => PMNode | null;
}

const FINAL = 'final:';

export class LayoutEngine {
  private readonly measurer: Measurer;
  private readonly parsedParts = new Map<string, PMNode | null>();
  private readonly partHeights = new WeakMap<PMNode, Map<number, number>>();
  private readonly noteHeights = new WeakMap<PMNode, Map<number, number>>();
  private parts: Readonly<Record<string, OfficeModel.DocxHFPart>> | undefined;

  constructor(scope: string) {
    this.measurer = new Measurer(scope);
  }

  /** The styles or the fonts changed: nothing measured so far holds. */
  invalidate(): void {
    this.measurer.reset();
  }

  dispose(): void {
    this.measurer.dispose();
  }

  private partDoc(rid: string): PMNode | null {
    if (this.parsedParts.has(rid)) return this.parsedParts.get(rid) ?? null;
    const p = this.parts?.[rid];
    let doc: PMNode | null = null;
    if (p && p.locked !== true && p.doc) {
      try {
        doc = parseDoc(p.doc);
      } catch {
        doc = null;
      }
    }
    this.parsedParts.set(rid, doc);
    return doc;
  }

  async compute(inp: LayoutInputs, run: MeasureRun = {}): Promise<LayoutResult | null> {
    if (this.parts !== inp.hfParts) {
      this.parts = inp.hfParts;
      this.parsedParts.clear();
    }
    const sl = sectionLayout(inp.doc, inp.sections);
    const finalIndex = sl.ids.length - 1;
    const finalDocs = new Map<string, PMNode | null>();
    const finalKeys = (kind: HFKind): PartKeys => {
      const k: PartKeys = {};
      for (const slot of HF_SLOTS) {
        const part = inp.hf[kind][slot];
        if (part.doc && !part.locked) {
          const key = `${FINAL}${kind}:${slot}`;
          finalDocs.set(key, part.doc);
          k[slot] = key;
        }
      }
      return k;
    };
    const sections: LayoutSection[] = sl.infos.map((info, i) =>
      i === finalIndex
        ? toLayoutSection(
            { ...info, titlePg: inp.hf.titlePg },
            { header: finalKeys('header'), footer: finalKeys('footer') },
          )
        : toLayoutSection(info, {
            header: partKeysOf(info, 'header'),
            footer: partKeysOf(info, 'footer'),
          }),
    );
    const part = (key: string): PMNode | null =>
      key.startsWith(FINAL) ? (finalDocs.get(key) ?? null) : this.partDoc(key);

    // the height of each part, at the width of the first section that shows it
    const partHeights: Record<string, number> = {};
    for (const s of sections) {
      for (const keys of [s.headerParts, s.footerParts]) {
        for (const key of Object.values(keys)) {
          if (key === undefined || key in partHeights) continue;
          const doc = part(key);
          partHeights[key] = doc ? this.partHeight(doc, textWidth(s)) : 0;
        }
      }
    }

    // footnotes: the height of each referenced note; endnotes follow the body as blocks
    const refs = noteRefs(inp.doc);
    const footnoteIds: string[] = [];
    const endnoteIds: string[] = [];
    for (const r of refs) {
      const list = r.kind === 'footnote' ? footnoteIds : endnoteIds;
      if (!list.includes(r.id)) list.push(r.id);
    }
    const noteDoc = (kind: 'footnote' | 'endnote', id: string): PMNode | null =>
      inp.notes[kind].find((n) => n.id === id)?.doc ?? null;
    const first = sections[0]!;
    const noteWidth = textWidth(first);
    const heights = new Map<string, number>();
    for (const id of footnoteIds) {
      const d = noteDoc('footnote', id);
      if (d) heights.set(id, this.noteHeight(d, noteWidth));
    }

    const widthOf = (s: number): number => {
      const sec = inp.uniform ? first : (sections[s] ?? first);
      return inp.columns ? (columnWidths(sec)[0] ?? textWidth(sec)) : textWidth(sec);
    };
    const blocks = await this.measurer.measureBlocks(
      inp.doc,
      sl.blockSection,
      widthOf,
      heights,
      run,
    );
    if (!blocks) return null;
    const live: MeasuredBlock[] = blocks;
    let n = inp.doc.childCount;
    const endnoteBlocks: string[] = [];
    for (const id of endnoteIds) {
      const d = noteDoc('endnote', id);
      if (!d) continue;
      endnoteBlocks.push(id);
      const h = this.noteHeight(d, noteWidth);
      live.push({
        index: n++,
        section: finalIndex,
        kind: 'solid',
        height: h,
        gap: 0,
        keepNext: false,
        keepLines: false,
        pageBreakBefore: false,
        needsUnits: false,
        units: () => [{ h, offset: 0 }],
        headerRows: 0,
        size: 0,
        endnote: id,
      });
    }
    const map = paginate({
      blocks: live,
      sections,
      partHeights,
      noteSeparator: this.measurer.measureSeparator(noteWidth),
      columns: inp.columns,
      evenAndOdd: inp.hf.evenAndOdd,
      unsplitParagraphs: inp.cutMode === 'blocks',
    });
    return {
      map,
      ids: sl.ids,
      part,
      footnoteIds,
      endnoteIds,
      endnoteBlocks,
      blockSection: sl.blockSection,
      footnote: (id) => noteDoc('footnote', id),
      endnote: (id) => noteDoc('endnote', id),
    };
  }

  private partHeight(doc: PMNode, width: number): number {
    const w = Math.round(width * 10) / 10;
    let per = this.partHeights.get(doc);
    if (!per) this.partHeights.set(doc, (per = new Map<number, number>()));
    let h = per.get(w);
    if (h === undefined) per.set(w, (h = this.measurer.measureDoc(doc, w)));
    return h;
  }

  private noteHeight(doc: PMNode, width: number): number {
    const w = Math.round(width * 10) / 10;
    let per = this.noteHeights.get(doc);
    if (!per) this.noteHeights.set(doc, (per = new Map<number, number>()));
    let h = per.get(w);
    if (h === undefined) per.set(w, (h = this.measurer.measureNote(doc, w)));
    return h;
  }
}

/** What the preview, the print and the cuts of the editor draw a layout from. */
export function pagesContextOf(result: LayoutResult, doc: PMNode, scope: string): PagesContext {
  return {
    doc,
    map: result.map,
    part: result.part,
    footnote: result.footnote,
    endnote: result.endnote,
    footnoteIds: result.footnoteIds,
    endnoteIds: result.endnoteIds,
    endnoteBlocks: result.endnoteBlocks,
    scope,
  };
}
