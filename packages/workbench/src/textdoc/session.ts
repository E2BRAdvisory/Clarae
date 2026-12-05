// The tab's session of the document engine, and the pictures of the document.
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import { api, type OfficeModel } from '../app/api';
import { BlobCache } from '../office/blobCache';
import { decodeBase64 } from '../util/base64';
import { docJSON } from './editing';
import type { hfInput } from './headerFooter';
import type { StyleDef } from './styles';
import type { DocComment } from './comments';
import type { SectionEdit } from './layout/sections';

/** Closing is best effort (the session may be gone already): a failure, even a synchronous one, is not an error of the tab. */
export async function closeQuietly(token: string): Promise<void> {
  try {
    await api.docx.closeDocx(token);
  } catch {
    // nothing to do: the engine drops sessions it no longer knows
  }
}

/** What an edit carries besides the body: the styles that changed and the headers and footers that did. */
export interface DocExtras {
  styles: readonly StyleDef[];
  headerFooter: ReturnType<typeof hfInput>;
  /** The whole list of comments the document has now; null leaves the file's comments as they are. */
  comments?: readonly DocComment[] | null;
  /** The notes to write (every one that can be rewritten); null when none was touched. */
  notes?: {
    footnotes: { id: string; doc: string }[];
    endnotes: { id: string; doc: string }[];
  } | null;
  /** The "track changes" switch, only once the user changed it; undefined leaves the file's. */
  trackChanges?: boolean | undefined;
  /** The edits of the sections (page setup, section breaks): null until the user changed one. */
  sections?: readonly SectionEdit[] | null;
}

interface Pending {
  run: () => Promise<Uint8Array>;
  /** The save in flight or done; null while it has not run (or failed). */
  started: Promise<Uint8Array> | null;
}

/**
 * An open document of the engine. The tab's save pipeline (useBinaryDocument) asks for the bytes
 * lazily, after a pause in typing: `serializer` gives it a function that serializes the document as it
 * was at that edit, once, however many times it is called (a retry after a failed write reuses the
 * bytes; a failed serialization is forgotten, so the retry runs it again).
 */
export class DocSession {
  private last: Pending | null = null;

  constructor(readonly token: string) {}

  serializer(doc: PMNode, extras?: DocExtras): () => Promise<Uint8Array> {
    const pending: Pending = {
      started: null,
      run: () => {
        pending.started ??= this.save(doc, extras).then(decodeBase64);
        const p = pending.started;
        p.catch(() => {
          if (pending.started === p) pending.started = null;
        });
        return p;
      },
    };
    this.last = pending;
    return pending.run;
  }

  /** SaveDocx for a body alone; SaveDocxFull when styles or headers and footers changed too. */
  private save(doc: PMNode, extras: DocExtras | undefined): Promise<string> {
    const styles = extras?.styles ?? [];
    const hf = extras?.headerFooter ?? null;
    const comments = extras?.comments ?? null;
    const notes = extras?.notes ?? null;
    const track = extras?.trackChanges;
    const sections = extras?.sections ?? null;
    if (styles.length === 0 && !hf && !comments && !notes && track === undefined && !sections)
      return api.docx.saveDocx(this.token, docJSON(doc));
    return api.docx.saveDocxFull(
      this.token,
      // The bindings take plain objects (JSON on the wire); the generated class only adds methods.
      {
        doc: docJSON(doc),
        ...(styles.length > 0 ? { styles } : {}),
        ...(hf ? { headerFooter: hf } : {}),
        // an empty list is meaningful (every comment is gone), a missing one leaves them alone
        ...(comments ? { comments } : {}),
        ...(notes ? { notes } : {}),
        ...(track !== undefined ? { trackChanges: track } : {}),
        ...(sections ? { sections } : {}),
      } as unknown as OfficeModel.DocxSaveInput,
    );
  }

  /**
   * Closes the engine's session once the save in flight is done. When the tab itself goes away
   * (flushPending), the last edit that was never serialized is serialized first: the pipeline's own
   * flush runs after the session is gone and takes the bytes from the memo.
   */
  async close(flushPending: boolean): Promise<void> {
    const last = this.last;
    if (last) {
      try {
        if (last.started) await last.started;
        else if (flushPending) await last.run();
      } catch {
        // the pipeline reports a failed save (and keeps a rescue copy); nothing to add here
      }
    }
    await closeQuietly(this.token);
  }
}

/**
 * The pictures of the document as blob: URLs, read through the session on first use and revoked
 * with it (a URL is a copy of the bytes in memory: it must not outlive the tab). The cache is
 * office/blobCache.ts; the key is the relationship id of the picture.
 */
export class ImageStore {
  private readonly cache = new BlobCache();

  constructor(private readonly token: string) {}

  get(rId: string): Promise<string> {
    return this.cache.get(rId, () => api.docx.readImage(this.token, rId));
  }

  /** The picture as a data: URL (for an exported HTML, which has no blob to point at). */
  async dataUri(rId: string): Promise<string> {
    const img = await api.docx.readImage(this.token, rId);
    return `data:${img.contentType};base64,${img.data}`;
  }

  /** Knows the bytes of a picture just added, so showing it does not read it back. */
  prime(rId: string, bytes: Uint8Array, contentType: string): void {
    this.cache.inline(rId, { data: bytes, contentType });
  }

  dispose(): void {
    this.cache.dispose();
  }
}
