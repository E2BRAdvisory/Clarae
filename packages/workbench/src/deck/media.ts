// The images of a deck. A picture the file has is read through the core (PptxAPI.ReadMedia) once and
// kept as a blob: URL; one the user just added carries its bytes in the model. Every URL is revoked
// when the tab goes away.
import { decodeBase64 } from '../util/base64';
import type { Shape } from './model';

export interface MediaBytes {
  data: string; // base64
  contentType: string;
}

type Loader = (owner: string, rId: string) => Promise<MediaBytes>;

function toUrl(m: MediaBytes): string {
  if (typeof URL.createObjectURL !== 'function') return `data:${m.contentType};base64,${m.data}`;
  const bytes = decodeBase64(m.data);
  return URL.createObjectURL(new Blob([bytes as BlobPart], { type: m.contentType }));
}

export class MediaCache {
  private urls = new Map<string, string>();
  private failed = new Set<string>();
  private pending = new Set<string>();
  private listeners = new Set<() => void>();
  private version = 0;
  private disposed = false;

  constructor(private readonly load: Loader) {}

  subscribe = (l: () => void): (() => void) => {
    this.listeners.add(l);
    return () => this.listeners.delete(l);
  };
  getVersion = (): number => this.version;

  private bump(): void {
    this.version++;
    for (const l of this.listeners) l();
  }

  /**
   * The URL of a picture, or undefined while it loads (or when it cannot be read). `owner` is the
   * slide id, or the part name of the layout or master the shape belongs to; a copy of a slide that
   * is not saved yet reads from the slide it was copied from.
   */
  urlFor(owner: string, shape: Shape): string | undefined {
    const pic = shape.picture;
    if (!pic) return undefined;
    if (pic.media) {
      const key = `new|${owner}|${shape.id}`;
      let url = this.urls.get(key);
      if (!url) {
        url = toUrl(pic.media);
        this.urls.set(key, url);
      }
      return url;
    }
    if (!pic.rId) return undefined;
    const key = `${owner}|${pic.rId}`;
    const url = this.urls.get(key);
    if (url || this.failed.has(key) || this.pending.has(key) || this.disposed) return url;
    this.pending.add(key);
    void this.load(owner, pic.rId).then(
      (m) => {
        this.pending.delete(key);
        if (this.disposed) return;
        this.urls.set(key, toUrl(m));
        this.bump();
      },
      () => {
        this.pending.delete(key);
        this.failed.add(key);
        if (!this.disposed) this.bump();
      },
    );
    return undefined;
  }

  /** Resolves once every picture asked for so far has loaded or failed (at once when none is pending). */
  whenIdle(): Promise<void> {
    if (this.pending.size === 0 || this.disposed) return Promise.resolve();
    return new Promise((resolve) => {
      const off = this.subscribe(() => {
        if (this.pending.size > 0) return;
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
