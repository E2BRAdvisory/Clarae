// Addresses of links: what the document may hold and what the interface may open.

/**
 * The address a link dialog answer stands for: http, https and mailto stay, a bare e-mail address
 * becomes mailto:, a host gets https://. Anything with another scheme (javascript:, data:...) is
 * refused (null): the engine would not write it.
 */
export function normalizeUrl(input: string): string | null {
  const v = input.trim();
  if (v === '' || /\s/.test(v)) return null;
  if (/^(https?:|mailto:)/i.test(v)) return v;
  if (/^[^\s@/:]+@[^\s@/:]+\.[^\s@/:]+$/.test(v)) return 'mailto:' + v;
  if (/^[a-z][a-z0-9+.-]*:/i.test(v) && !/^(localhost|[^/:]+\.[^/:]+):\d+(\/|$)/i.test(v))
    return null;
  return 'https://' + v;
}

/** Only these are opened from the interface (the engine refuses to write the others anyway). */
export const isOpenable = (href: string): boolean => /^(https?:|mailto:)/i.test(href.trim());
