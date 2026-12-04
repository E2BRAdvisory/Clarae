// The tab's session of the document engine, and the pictures of the document.
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import { api } from '../app/api';
import { decodeBase64 } from '../util/base64';
import { docJSON } from './editing';

/** Closing is best effort (the session may be gone already): a failure, even a synchronous one, is not an error of the tab. */
export async function closeQuietly(token: string): Promise<void> {
  try {
    await api.docx.closeDocx(token);
  } catch {
    // nothing to do: the engine drops sessions it no longer knows
  }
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

  serializer(doc: PMNode): () => Promise<Uint8Array> {
    const pending: Pending = {
      started: null,
      run: () => {
        pending.started ??= api.docx.saveDocx(this.token, docJSON(doc)).then(decodeBase64);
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
 * with it (a URL is a copy of the bytes in memory: it must not outlive the tab).
 */
export class ImageStore {
  private urls = new Map<string, Promise<string>>();
  private disposed = false;

  constructor(private readonly token: string) {}

  get(rId: string): Promise<string> {
    let p = this.urls.get(rId);
    if (!p) {
      p = api.docx
        .readImage(this.token, rId)
        .then((img) => this.url(decodeBase64(img.data), img.contentType));
      this.urls.set(rId, p);
      p.catch(() => this.urls.delete(rId));
    }
    return p;
  }

  /** Knows the bytes of a picture just added, so showing it does not read it back. */
  prime(rId: string, bytes: Uint8Array, contentType: string): void {
    this.urls.set(rId, Promise.resolve(this.url(bytes, contentType)));
  }

  private url(bytes: Uint8Array, contentType: string): string {
    const url = URL.createObjectURL(new Blob([bytes as BlobPart], { type: contentType }));
    if (this.disposed) URL.revokeObjectURL(url);
    return url;
  }

  dispose(): void {
    this.disposed = true;
    for (const p of this.urls.values())
      void p.then(
        (u) => URL.revokeObjectURL(u),
        () => undefined,
      );
    this.urls.clear();
  }
}
