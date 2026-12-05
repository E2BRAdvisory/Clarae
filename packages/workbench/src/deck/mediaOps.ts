// Video and sound in a deck (ADR-0086): what a file the user picks must be before the core is asked to embed it,
// the preview ("poster") the editor makes for it, and the options of its playback. Nothing here decodes
// media: the player of the WebView or the browser does, and the core checks the bytes again at save.
import i18next from 'i18next';
import { encodeBase64 } from '../util/base64';
import type { MediaInfo, MediaPlayback, Shape } from './model';

export type MediaKind = 'video' | 'audio';

/** What PowerPoint plays and the core embeds: video .mp4 and .m4v; audio .mp3, .m4a and .wav. */
const EXTENSIONS: Record<string, { kind: MediaKind; type: string }> = {
  mp4: { kind: 'video', type: 'video/mp4' },
  m4v: { kind: 'video', type: 'video/mp4' },
  mp3: { kind: 'audio', type: 'audio/mpeg' },
  m4a: { kind: 'audio', type: 'audio/mp4' },
  wav: { kind: 'audio', type: 'audio/wav' },
};

/** The `accept` of the file chooser of each kind. */
export const MEDIA_ACCEPT: Record<MediaKind, string> = {
  video: '.mp4,.m4v,video/mp4',
  audio: '.mp3,.m4a,.wav,audio/mpeg,audio/mp4,audio/x-m4a,audio/wav,audio/x-wav',
};

/** The size a presentation may reach with its media (the editor's limit for any binary file). */
export const MAX_MEDIA_BYTES = 32 << 20;

/** The limits of the core: media per slide and per presentation. */
export const MAX_MEDIA_PER_SLIDE = 64;
export const MAX_MEDIA_PER_DECK = 256;

/** Volume in thousandths of a percent: full, and what a file that says nothing plays at. */
export const FULL_VOLUME = 100000;
export const DEFAULT_VOLUME = 50000;

const extOf = (name: string): string => {
  const i = name.lastIndexOf('.');
  return i < 0 ? '' : name.slice(i + 1).toLowerCase();
};

/** Whether the first bytes are of the family of the extension (the core checks the same). */
export function sniffMedia(ext: string, b: Uint8Array): boolean {
  const ascii = (from: number, to: number): string => String.fromCharCode(...b.slice(from, to));
  switch (ext) {
    case 'mp4':
    case 'm4v':
    case 'm4a':
      return b.length >= 12 && ascii(4, 8) === 'ftyp';
    case 'mp3':
      return (
        ascii(0, 3) === 'ID3' || (b.length >= 2 && b[0] === 0xff && ((b[1] ?? 0) & 0xe0) === 0xe0)
      );
    case 'wav':
      return b.length >= 12 && ascii(0, 4) === 'RIFF' && ascii(8, 12) === 'WAVE';
  }
  return false;
}

/** The media a command of `kind` can embed from this file, or the translated reason it cannot. */
export function checkMediaFile(kind: MediaKind, name: string, size: number): string | null {
  const known = EXTENSIONS[extOf(name)];
  if (!known) return i18next.t('office.deck.media.errType');
  if (known.kind !== kind) return i18next.t(`office.deck.media.errKind_${kind}`);
  if (size > MAX_MEDIA_BYTES) return i18next.t('office.deck.media.errSize');
  return null;
}

/** A file read to be embedded: the bytes for the core, the preview and the proportions of the picture. */
export interface ReadMediaFile {
  media: MediaInfo;
  /** Width over height of the video, 0 when the host cannot tell. */
  ratio: number;
}

/** The default options of a media just added: on click, at full volume. */
export const newPlayback = (): MediaPlayback => ({
  start: 'click',
  loop: false,
  volume: FULL_VOLUME,
  muted: false,
});

/** Reads a file the user picked into the `new` of a media shape; throws a translated Error when it cannot be embedded. */
export async function readMediaFile(kind: MediaKind, file: File): Promise<ReadMediaFile> {
  const problem = checkMediaFile(kind, file.name, file.size);
  if (problem) throw new Error(problem);
  const bytes = new Uint8Array(await file.arrayBuffer());
  const ext = extOf(file.name);
  if (!sniffMedia(ext, bytes)) throw new Error(i18next.t('office.deck.media.errContent'));
  const type = EXTENSIONS[ext]!.type;
  const shot = kind === 'video' ? await captureFrame(file, type) : undefined;
  const poster = shot?.poster ?? (kind === 'audio' ? await audioPoster() : undefined);
  const media: MediaInfo = {
    kind,
    contentType: type,
    name: file.name,
    size: file.size,
    alt: file.name,
    playback: newPlayback(),
    new: {
      name: file.name,
      contentType: type,
      data: encodeBase64(bytes),
      ...(poster ? { poster } : {}),
    },
  };
  return { media, ratio: shot?.ratio ?? 0 };
}

const POSTER_PX = 640;

async function canvasPng(
  w: number,
  h: number,
  draw: (g: CanvasRenderingContext2D) => void,
): Promise<{ contentType: string; data: string } | undefined> {
  if (typeof document === 'undefined') return undefined;
  try {
    const canvas = document.createElement('canvas');
    canvas.width = w;
    canvas.height = h;
    const g = canvas.getContext('2d');
    if (!g) return undefined;
    draw(g);
    const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/png'));
    if (!blob || blob.size === 0) return undefined;
    return {
      contentType: 'image/png',
      data: encodeBase64(new Uint8Array(await blob.arrayBuffer())),
    };
  } catch {
    return undefined;
  }
}

/** The first frame of a video as a PNG, with the proportions of the picture; undefined when the host cannot decode it. */
async function captureFrame(
  file: Blob,
  type: string,
): Promise<
  { poster: { contentType: string; data: string } | undefined; ratio: number } | undefined
> {
  if (typeof document === 'undefined' || typeof URL.createObjectURL !== 'function')
    return undefined;
  const url = URL.createObjectURL(new Blob([file], { type }));
  const video = document.createElement('video');
  try {
    video.muted = true;
    video.preload = 'auto';
    video.playsInline = true;
    const ready = new Promise<boolean>((resolve) => {
      const timer = setTimeout(() => resolve(false), 5000);
      video.onloadeddata = () => {
        clearTimeout(timer);
        resolve(true);
      };
      video.onerror = () => {
        clearTimeout(timer);
        resolve(false);
      };
    });
    video.src = url;
    if (!(await ready) || !video.videoWidth || !video.videoHeight) return undefined;
    const ratio = video.videoWidth / video.videoHeight;
    const w = Math.min(video.videoWidth, POSTER_PX);
    const h = Math.max(Math.round(w / ratio), 1);
    const poster = await canvasPng(w, h, (g) => g.drawImage(video, 0, 0, w, h));
    return { poster, ratio };
  } catch {
    return undefined;
  } finally {
    video.removeAttribute('src');
    video.load();
    URL.revokeObjectURL(url);
  }
}

/** The preview of a sound: a speaker on a rounded square, drawn here (no asset), as a PNG. */
export function audioPoster(): Promise<{ contentType: string; data: string } | undefined> {
  const s = 256;
  return canvasPng(s, s, (g) => {
    g.fillStyle = '#26323a';
    g.beginPath();
    if (typeof g.roundRect === 'function') g.roundRect(0, 0, s, s, 40);
    else g.rect(0, 0, s, s);
    g.fill();
    g.fillStyle = '#ffffff';
    g.beginPath();
    g.moveTo(64, 104);
    g.lineTo(104, 104);
    g.lineTo(152, 64);
    g.lineTo(152, 192);
    g.lineTo(104, 152);
    g.lineTo(64, 152);
    g.closePath();
    g.fill();
    g.strokeStyle = '#ffffff';
    g.lineWidth = 12;
    g.lineCap = 'round';
    for (const r of [28, 52]) {
      g.beginPath();
      g.arc(152, 128, r, -Math.PI / 3, Math.PI / 3);
      g.stroke();
    }
  });
}

// ---- playback ------------------------------------------------------------------------------------

/** A time as minutes and seconds ("1:05"). */
export function mmss(ms: number): string {
  const s = Math.max(Math.floor(ms / 1000), 0);
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}

/** The window of the file the player plays: the trim of the file, in seconds (end 0: the whole file). */
export function trimWindow(m: MediaInfo): { start: number; end: number } {
  const t = m.trim;
  return { start: Math.max(t?.startMs ?? 0, 0) / 1000, end: Math.max(t?.endMs ?? 0, 0) / 1000 };
}

/** The volume of the `<audio>` and `<video>` elements (0..1) for a media's options. */
export const elementVolume = (p: MediaPlayback): number =>
  Math.min(Math.max((p.volume ?? DEFAULT_VOLUME) / 100000, 0), 1);

/** A media shape the core can write the options of (a plain shape of the model, not an opaque one). */
export const isMedia = (s: Shape): s is Shape & { media: MediaInfo } =>
  s.kind === 'media' && !!s.media;
