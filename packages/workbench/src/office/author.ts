// The name that signs what the user writes in a shared document: comments and tracked changes (ADR-0080,
// wave 2). It is the name of the signed-in account when there is one, else a local setting the user types
// once (the browser's own storage: nothing of it is a file of the vault or goes over the network).
import { dialog } from '../ui/dialogs';
import i18next from 'i18next';
import { useAppStore } from '../state/store';

const KEY = 'clarae.office.author';
const MAX_BYTES = 255;

/**
 * A name as it may be written in a file: without control characters, trimmed, and at most 255 bytes of UTF-8
 * (cut between characters, never in the middle of one). '' when nothing is left.
 */
export function cleanAuthor(name: string): string {
  const text = name
    .replace(/\p{Cc}/gu, ' ')
    .replace(/\s+/g, ' ')
    .trim();
  const enc = new TextEncoder();
  let out = '';
  let bytes = 0;
  for (const ch of text) {
    bytes += enc.encode(ch).length;
    if (bytes > MAX_BYTES) break;
    out += ch;
  }
  return out.trim();
}

/** The name the user typed for themselves, '' when none. */
export function storedAuthor(): string {
  try {
    return cleanAuthor(globalThis.localStorage?.getItem(KEY) ?? '');
  } catch {
    return '';
  }
}

export function setStoredAuthor(name: string): void {
  const clean = cleanAuthor(name);
  try {
    if (clean === '') globalThis.localStorage?.removeItem(KEY);
    else globalThis.localStorage?.setItem(KEY, clean);
  } catch {
    // storage is off (private browsing): the name lasts until the next question
  }
}

/** The author to sign with: the account's name, else the local setting; '' when neither is known. */
export function authorName(): string {
  const profile = useAppStore.getState().auth?.profile;
  return cleanAuthor(profile?.displayName || profile?.username || storedAuthor());
}

/** Asks for the name the first time it is needed; null when the user cancels. */
export async function ensureAuthor(): Promise<string | null> {
  const known = authorName();
  if (known !== '') return known;
  return askAuthor();
}

/** The "Author name" setting: asks, stores and returns it; null when cancelled. */
export async function askAuthor(): Promise<string | null> {
  const input = await dialog.prompt(
    i18next.t('office.author.title'),
    authorName(),
    i18next.t('office.author.label'),
  );
  if (input === null) return null;
  const name = cleanAuthor(input);
  setStoredAuthor(name);
  return name === '' ? null : name;
}
