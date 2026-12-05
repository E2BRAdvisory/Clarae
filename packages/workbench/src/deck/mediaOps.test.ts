import { beforeAll, describe, expect, it, vi } from 'vitest';
import { initI18n } from '../i18n';
import {
  DEFAULT_VOLUME,
  FULL_VOLUME,
  checkMediaFile,
  elementVolume,
  mmss,
  newPlayback,
  readMediaFile,
  sniffMedia,
  trimWindow,
} from './mediaOps';
import {
  adoptIds,
  buildIdMap,
  newMediaShape,
  canDuplicate,
  type Deck,
  type MediaInfo,
} from './model';
import { testDeck } from './testFixtures';

beforeAll(() => {
  initI18n('en');
  // jsdom has no canvas: no poster is made
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null);
});

const bytes = (...codes: (string | number)[]): Uint8Array =>
  Uint8Array.from(
    codes.flatMap((c) => (typeof c === 'number' ? [c] : [...c].map((x) => x.charCodeAt(0)))),
  );

const MP4 = bytes(0, 0, 0, 24, 'ftypmp42', 0, 0, 0, 0);
const WAV = bytes('RIFF', 36, 0, 0, 0, 'WAVEfmt ');
const MP3 = bytes('ID3', 4, 0, 0, 0, 0, 0, 0);

const file = (data: Uint8Array, name: string): File => new File([data as BlobPart], name);

describe('what can be embedded', () => {
  it('knows the formats by the first bytes of their family', () => {
    expect(sniffMedia('mp4', MP4)).toBe(true);
    expect(sniffMedia('m4a', MP4)).toBe(true);
    expect(sniffMedia('wav', WAV)).toBe(true);
    expect(sniffMedia('mp3', MP3)).toBe(true);
    expect(sniffMedia('mp3', bytes(0xff, 0xfb, 0x90))).toBe(true);
    expect(sniffMedia('wav', MP4)).toBe(false);
    expect(sniffMedia('mp4', bytes('RIFF'))).toBe(false);
    expect(sniffMedia('ogg', MP4)).toBe(false);
  });

  it('refuses a name, a kind or a size the core would refuse, with a translated reason', () => {
    expect(checkMediaFile('video', 'clip.mp4', 10)).toBeNull();
    expect(checkMediaFile('video', 'clip.M4V', 10)).toBeNull();
    expect(checkMediaFile('audio', 'a.wav', 10)).toBeNull();
    expect(checkMediaFile('audio', 'a.m4a', 10)).toBeNull();
    expect(checkMediaFile('video', 'clip.webm', 10)).toMatch(/PowerPoint/);
    expect(checkMediaFile('audio', 'a.ogg', 10)).toMatch(/PowerPoint/);
    expect(checkMediaFile('audio', 'clip.mp4', 10)).toMatch(/not a sound/);
    expect(checkMediaFile('video', 'a.mp3', 10)).toMatch(/not a video/);
    expect(checkMediaFile('video', 'big.mp4', 33 << 20)).toMatch(/32 MiB/);
    expect(checkMediaFile('video', 'noext', 1)).not.toBeNull();
  });

  it('reads a file into the `new` of a media shape, with the type of the extension and its default options', async () => {
    const { media, ratio } = await readMediaFile('audio', file(WAV, 'beep.wav'));
    expect(ratio).toBe(0);
    expect(media.kind).toBe('audio');
    expect(media.contentType).toBe('audio/wav');
    expect(media.alt).toBe('beep.wav');
    expect(media.playback).toEqual({
      start: 'click',
      loop: false,
      volume: FULL_VOLUME,
      muted: false,
    });
    expect(media.new?.name).toBe('beep.wav');
    expect(atob(media.new!.data).slice(0, 4)).toBe('RIFF');
  });

  it('rejects content that is not what the extension says, and a kind that does not match', async () => {
    await expect(readMediaFile('audio', file(MP4, 'x.wav'))).rejects.toThrow(/content/);
    await expect(readMediaFile('video', file(WAV, 'x.wav'))).rejects.toThrow(/not a video/);
    await expect(readMediaFile('audio', file(WAV, 'x.ogg'))).rejects.toThrow(/PowerPoint/);
  });
});

describe('playback', () => {
  it('reads the trim in seconds and the volume as the elements take it', () => {
    const m: MediaInfo = {
      kind: 'video',
      playback: newPlayback(),
      trim: { startMs: 1500, endMs: 4000 },
    };
    expect(trimWindow(m)).toEqual({ start: 1.5, end: 4 });
    expect(trimWindow({ kind: 'audio', playback: newPlayback() })).toEqual({ start: 0, end: 0 });
    expect(elementVolume({ start: 'click', volume: 25000 })).toBe(0.25);
    expect(elementVolume({ start: 'click' })).toBe(DEFAULT_VOLUME / 100000);
    expect(elementVolume({ start: 'click', volume: 250000 })).toBe(1);
    expect(mmss(65000)).toBe('1:05');
    expect(mmss(0)).toBe('0:00');
  });
});

describe('a media shape in the model', () => {
  const deck = (): Deck => testDeck();
  const clip = (): MediaInfo => ({
    kind: 'video',
    contentType: 'video/mp4',
    playback: newPlayback(),
    new: { name: 'a.mp4', contentType: 'video/mp4', data: 'AA==' },
  });

  it('starts in the middle of the slide, at the proportions of the video, or as a small square for a sound', () => {
    const d = deck();
    const v = newMediaShape(d, clip(), 16 / 9);
    expect(v.kind).toBe('media');
    expect(v.id).toBeLessThan(0);
    const f = v.xfrm!;
    expect(f.cx / f.cy).toBeCloseTo(16 / 9, 1);
    expect(f.cx).toBeLessThanOrEqual(d.slideW / 2);
    expect(f.x + f.cx / 2).toBeCloseTo(d.slideW / 2, -1);
    const tall = newMediaShape(d, clip(), 0.5).xfrm!;
    expect(tall.cy).toBeLessThanOrEqual(d.slideH / 2);
    const a = newMediaShape(d, { ...clip(), kind: 'audio' }, 0).xfrm!;
    expect(a.cx).toBe(a.cy);
    expect(a.cx).toBeLessThan(d.slideH / 4);
    expect(newMediaShape(d, clip(), 0).xfrm!.cx / newMediaShape(d, clip(), 0).xfrm!.cy).toBeCloseTo(
      16 / 9,
      1,
    );
  });

  it('cannot be copied inside its slide: it names the relationships of its own file', () => {
    expect(canDuplicate(newMediaShape(deck(), clip(), 1))).toBe(false);
  });

  it('takes the relationships the core made for the file it was sent, once, and keeps its options', () => {
    const d = deck();
    const shape = newMediaShape(d, clip(), 1);
    const sent: Deck = {
      ...d,
      slides: d.slides.map((s, i) => (i === 0 ? { ...s, shapes: [...s.shapes, shape] } : s)),
    };
    const saved: Deck = {
      ...sent,
      slides: sent.slides.map((s, i) =>
        i === 0
          ? {
              ...s,
              shapes: s.shapes.map((x) =>
                x.id === shape.id
                  ? {
                      id: 40,
                      kind: 'media',
                      media: {
                        kind: 'video',
                        rId: 'rId7',
                        embedRId: 'rId8',
                        posterRId: 'rId9',
                        contentType: 'video/mp4',
                        name: 'media1.mp4',
                        size: 1,
                        playback: { start: 'click', volume: 100000 },
                      },
                    }
                  : x,
              ),
            }
          : s,
      ),
    };
    const out = adoptIds(sent, buildIdMap(sent, saved));
    const got = out.slides[0]!.shapes.at(-1)!;
    expect(got.id).toBe(40);
    expect(got.media).toMatchObject({
      rId: 'rId7',
      embedRId: 'rId8',
      posterRId: 'rId9',
      name: 'media1.mp4',
    });
    expect(got.media?.new).toBeUndefined();
    expect(got.media?.playback).toEqual(shape.media!.playback);
    // adopting again changes nothing, and a shape that has no `new` keeps its own relationships
    const again = adoptIds(out, buildIdMap(sent, saved));
    expect(again.slides[0]!.shapes.at(-1)).toBe(got);
  });
});
