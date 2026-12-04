// Bytes <-> base64, the form binary files cross the bindings in (VaultAPI.ReadBinary / WriteBinary).

const CHUNK = 0x8000;

/** The bytes as base64 (in chunks: String.fromCharCode(...bytes) overflows the stack on large files). */
export function encodeBase64(bytes: Uint8Array): string {
  let bin = '';
  for (let i = 0; i < bytes.length; i += CHUNK) {
    bin += String.fromCharCode(...bytes.subarray(i, i + CHUNK));
  }
  return btoa(bin);
}

export function decodeBase64(base64: string): Uint8Array {
  const raw = atob(base64);
  const bytes = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; i++) bytes[i] = raw.charCodeAt(i);
  return bytes;
}
