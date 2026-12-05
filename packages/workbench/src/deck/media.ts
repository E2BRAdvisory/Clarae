// The images of a deck. A picture the file has is read through the core (PptxAPI.ReadMedia) once and
// kept as a blob: URL; one the user just added carries its bytes in the model. Every URL is revoked
// when the tab goes away. The cache itself is office/blobCache.ts; this one knows the deck's keys.
import { BlobCache, type BlobSource } from '../office/blobCache';
import type { Shape } from './model';

export type MediaBytes = BlobSource & { data: string }; // base64

type Loader = (owner: string, rId: string) => Promise<MediaBytes>;

export class MediaCache {
  private readonly cache = new BlobCache({ rememberFailures: true });

  constructor(private readonly load: Loader) {}

  subscribe = (l: () => void): (() => void) => this.cache.subscribe(l);
  getVersion = (): number => this.cache.getVersion();

  /**
   * The URL of a picture, or undefined while it loads (or when it cannot be read). `owner` is the
   * slide id, or the part name of the layout or master the shape belongs to; a copy of a slide that
   * is not saved yet reads from the slide it was copied from.
   */
  urlFor(owner: string, shape: Shape): string | undefined {
    const pic = shape.picture;
    if (!pic) return undefined;
    if (pic.media) return this.cache.inline(`new|${owner}|${shape.id}`, pic.media);
    const rId = pic.rId;
    if (!rId) return undefined;
    return this.cache.request(`${owner}|${rId}`, () => this.load(owner, rId));
  }

  /**
   * The preview of a video or sound (its poster), or undefined while it loads or when the file has none.
   * A media just added carries its own in the model.
   */
  posterFor(owner: string, shape: Shape): string | undefined {
    const m = shape.media;
    if (!m) return undefined;
    if (m.new?.poster) return this.cache.inline(`poster|${owner}|${shape.id}`, m.new.poster);
    if (!m.posterRId) return undefined;
    const rId = m.posterRId;
    return this.cache.request(`${owner}|${rId}`, () => this.load(owner, rId));
  }

  /**
   * The playable URL of a video or sound: the whole file is read once through the core and kept as a blob:
   * URL (no streaming: the file is in memory before it starts, ADR-0086). Rejects when it cannot be read.
   */
  async fileFor(owner: string, shape: Shape): Promise<string> {
    const m = shape.media;
    if (!m) throw new Error('not a media shape');
    if (m.new)
      return this.cache.inline(`file|${owner}|${shape.id}`, {
        contentType: m.new.contentType ?? m.contentType ?? 'application/octet-stream',
        data: m.new.data,
      });
    const rId = m.rId;
    if (!rId) throw new Error('media without a file');
    return this.cache.get(`file|${owner}|${rId}`, () => this.load(owner, rId));
  }

  /**
   * The bytes of a picture, for a copy that travels to another slide or deck (the relationship of a slide
   * means nothing elsewhere: the copy carries the image itself). Undefined when it cannot be read.
   */
  async bytesFor(
    owner: string,
    shape: Shape,
  ): Promise<{ contentType: string; data: string } | undefined> {
    const pic = shape.picture;
    if (!pic) return undefined;
    if (pic.media) return pic.media;
    if (!pic.rId) return undefined;
    try {
      const b = await this.load(owner, pic.rId);
      return { contentType: b.contentType, data: b.data };
    } catch {
      return undefined;
    }
  }

  /** Resolves once every picture asked for so far has loaded or failed (at once when none is pending). */
  whenIdle(): Promise<void> {
    return this.cache.whenIdle();
  }

  dispose(): void {
    this.cache.dispose();
  }
}
