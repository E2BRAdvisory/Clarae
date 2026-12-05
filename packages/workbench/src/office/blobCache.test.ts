import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { BlobCache } from './blobCache';
import { encodeBase64 } from '../util/base64';

const bytes = (...n: number[]) => ({
  data: encodeBase64(new Uint8Array(n)),
  contentType: 'image/png',
});

let created: string[];
let revoked: string[];
beforeEach(() => {
  created = [];
  revoked = [];
  URL.createObjectURL = vi.fn(() => {
    const u = 'blob:' + created.length;
    created.push(u);
    return u;
  });
  URL.revokeObjectURL = vi.fn((u: string) => void revoked.push(u));
});
afterEach(() => vi.restoreAllMocks());

describe('BlobCache', () => {
  it('reads a part once, however many ask, and tells the subscribers', async () => {
    const c = new BlobCache();
    const load = vi.fn(() => Promise.resolve(bytes(1)));
    const l = vi.fn();
    c.subscribe(l);
    const [a, b] = await Promise.all([c.get('r1', load), c.get('r1', load)]);
    expect(a).toBe(b);
    expect(load).toHaveBeenCalledTimes(1);
    expect(await c.get('r1', load)).toBe(a);
    expect(load).toHaveBeenCalledTimes(1);
    expect(l).toHaveBeenCalledTimes(1);
    expect(c.getVersion()).toBe(1);
    expect(c.peek('r1')).toBe(a);
  });

  it('request gives undefined while loading, then the URL; failures are remembered when asked to', async () => {
    const c = new BlobCache({ rememberFailures: true });
    const ok = vi.fn(() => Promise.resolve(bytes(1)));
    expect(c.request('a', ok)).toBeUndefined();
    expect(c.request('a', ok)).toBeUndefined();
    await c.whenIdle();
    expect(c.request('a', ok)).toBe('blob:0');
    const bad = vi.fn(() => Promise.reject(new Error('gone')));
    expect(c.request('b', bad)).toBeUndefined();
    await c.whenIdle();
    expect(c.request('b', bad)).toBeUndefined();
    expect(bad).toHaveBeenCalledTimes(1);
  });

  it('retries a failed part when it does not remember failures', async () => {
    const c = new BlobCache();
    const load = vi.fn().mockRejectedValueOnce(new Error('x')).mockResolvedValue(bytes(2));
    await expect(c.get('k', load)).rejects.toThrow('x');
    await expect(c.get('k', load)).resolves.toBe('blob:0');
    expect(load).toHaveBeenCalledTimes(2);
  });

  it('inline keeps bytes the editor has, without reading them', () => {
    const c = new BlobCache();
    const u = c.inline('new', { data: new Uint8Array([1, 2]), contentType: 'image/png' });
    expect(c.inline('new', { data: new Uint8Array([9]), contentType: 'image/png' })).toBe(u);
    expect(created).toHaveLength(1);
  });

  it('revokes every URL on dispose, and one that arrives after it', async () => {
    const c = new BlobCache();
    await c.get('a', () => Promise.resolve(bytes(1)));
    let late: (v: ReturnType<typeof bytes>) => void = () => undefined;
    const pending = c.get('b', () => new Promise((r) => (late = r)));
    c.dispose();
    expect(revoked).toEqual(['blob:0']);
    late(bytes(3));
    await pending;
    expect(revoked).toEqual(['blob:0', 'blob:1']);
    expect(c.request('z', () => Promise.resolve(bytes(1)))).toBeUndefined();
  });
});
