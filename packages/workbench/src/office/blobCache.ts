// The binary parts of an open document (the pictures of a document, the media of a deck) as blob: URLs,
// read through the engine session on first use and revoked with it: a URL is a copy of the bytes in
// memory, so it must not outlive the tab. textdoc/session.ts (ImageStore) and deck/media.ts
// (MediaCache) are the two uses, each with the keys and the loader of its own engine.
import { decodeBase64, encodeBase64 } from '../util/base64';

/** Bytes as the engine gives them (base64) or as the editor has them (just added by the user). */
export interface BlobSource {
  data: string | Uint8Array;
  contentType: string;
}

function toUrl(m: BlobSource): string {
  if (typeof URL.createObjectURL !== 'function') {
    // no Blob URLs here (a test environment): the bytes travel in the address itself
    const b64 = typeof m.data === 'string' ? m.data : encodeBase64(m.data);
    return `data:${m.contentType};base64,${b64}`;
  }
  const bytes = typeof m.data === 'string' ? decodeBase64(m.data) : m.data;
  return URL.createObjectURL(new Blob([bytes as BlobPart], { type: m.contentType }));
}

export class BlobCache {
  private urls = new Map<string, string>();
  private loading = new Map<string, Promise<string>>();
  private failed = new Set<string>();
  private listeners = new Set<() => void>();
  private version = 0;
  private disposed = false;

  /** `rememberFailures`: a part that could not be read is not asked for again (else the next ask retries). */
  constructor(private readonly opts: { rememberFailures?: boolean } = {}) {}

  /** For useSyncExternalStore: told when a part has loaded or failed. */
  subscribe = (l: () => void): (() => void) => {
    this.listeners.add(l);
    return () => this.listeners.delete(l);
  };
  getVersion = (): number => this.version;

  private bump(): void {
    this.version++;
    for (const l of this.listeners) l();
  }

  /** The URL of a part already known, or undefined. */
  peek(key: string): string | undefined {
    return this.urls.get(key);
  }

  /** The URL of bytes the editor already has: no read through the engine. */
  inline(key: string, source: BlobSource): string {
    let url = this.urls.get(key);
    if (!url) {
      url = toUrl(source);
      if (this.disposed) URL.revokeObjectURL(url);
      else this.urls.set(key, url);
    }
    return url;
  }

  private read(key: string, load: () => Promise<BlobSource>): Promise<string> {
    const known = this.urls.get(key);
    if (known) return Promise.resolve(known);
    let p = this.loading.get(key);
    if (!p) {
      p = load().then(
        (m) => {
          this.loading.delete(key);
          const url = toUrl(m);
          if (this.disposed) URL.revokeObjectURL(url);
          else {
            this.urls.set(key, url);
            this.bump();
          }
          return url;
        },
        (e: unknown) => {
          this.loading.delete(key);
          if (this.opts.rememberFailures) this.failed.add(key);
          if (!this.disposed) this.bump();
          throw e;
        },
      );
      this.loading.set(key, p);
    }
    return p;
  }

  /** The URL of a part, read once; rejects when it cannot be read. */
  get(key: string, load: () => Promise<BlobSource>): Promise<string> {
    return this.read(key, load);
  }

  /** The URL of a part, or undefined while it loads (or when it cannot be read): the read starts here. */
  request(key: string, load: () => Promise<BlobSource>): string | undefined {
    const url = this.urls.get(key);
    if (url || this.failed.has(key) || this.loading.has(key) || this.disposed) return url;
    this.read(key, load).catch(() => undefined);
    return undefined;
  }

  /** Resolves once every part asked for so far has loaded or failed (at once when none is pending). */
  whenIdle(): Promise<void> {
    if (this.loading.size === 0 || this.disposed) return Promise.resolve();
    return new Promise((resolve) => {
      const off = this.subscribe(() => {
        if (this.loading.size > 0) return;
        off();
        resolve();
      });
    });
  }

  dispose(): void {
    this.disposed = true;
    for (const u of this.urls.values()) if (u.startsWith('blob:')) URL.revokeObjectURL(u);
    this.urls.clear();
    this.listeners.clear();
  }
}
