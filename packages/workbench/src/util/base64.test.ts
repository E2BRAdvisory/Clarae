import { describe, expect, it } from 'vitest';
import { decodeBase64, encodeBase64 } from './base64';

describe('base64', () => {
  it('round-trips every byte value, also past one chunk', () => {
    const bytes = new Uint8Array(100_000).map((_, i) => i % 256);
    expect(decodeBase64(encodeBase64(bytes))).toEqual(bytes);
  });

  it('encodes like btoa and handles the empty input', () => {
    expect(encodeBase64(new TextEncoder().encode('PK'))).toBe(btoa('PK'));
    expect(decodeBase64('')).toEqual(new Uint8Array(0));
  });
});
