// The name that signs comments and changes: whatever the account or the user gives, what reaches the file is a
// short plain name.
import { afterEach, describe, expect, it } from 'vitest';
import { useAppStore } from '../state/store';
import { authorName, cleanAuthor, setStoredAuthor, storedAuthor } from './author';

const ch = (n: number): string => String.fromCharCode(n);

afterEach(() => {
  localStorage.clear();
  useAppStore.setState({ auth: null });
});

describe('author name', () => {
  it('drops control characters and keeps the name plain', () => {
    expect(cleanAuthor('  Ada' + ch(0) + ' ' + ch(10) + ' Lovelace ')).toBe('Ada Lovelace');
    expect(cleanAuthor(ch(7) + ch(8))).toBe('');
  });

  it('cuts at 255 bytes of UTF-8 without splitting a character', () => {
    const out = cleanAuthor('é'.repeat(300));
    expect(new TextEncoder().encode(out).length).toBeLessThanOrEqual(255);
    expect(out).toBe('é'.repeat(127));
    expect(Array.from(cleanAuthor('😀'.repeat(100)))).toHaveLength(63);
  });

  it('cleans the stored name, and the one of the account', () => {
    setStoredAuthor('  Grace' + ch(0) + 'Hopper ');
    expect(storedAuthor()).toBe('Grace Hopper');
    expect(authorName()).toBe('Grace Hopper');
    useAppStore.setState({
      auth: { profile: { displayName: 'A' + ch(1) + 'B', username: 'ab' } } as never,
    });
    expect(authorName()).toBe('A B');
  });
});
