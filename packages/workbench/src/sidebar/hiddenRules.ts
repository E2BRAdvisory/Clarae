// Folders hidden from the file explorer by their name (setting `hiddenFolders` of editor.json).
// A rule is one line: an exact folder name ("_Library"), "startsWith::<prefix>" or
// "endsWith::<suffix>". Names are compared as they are on disk (case-sensitive), on every segment of
// a path: a matching folder hides itself and everything under it. Only the explorer applies them;
// search, links, the graph and the quick switcher still see every file.

export type HiddenRule =
  | { kind: 'exact'; value: string }
  | { kind: 'prefix'; value: string }
  | { kind: 'suffix'; value: string };

export interface ParsedRules {
  rules: HiddenRule[];
  /** Lines that are not a rule (an unknown "kind::", or an empty prefix or suffix), as written. */
  invalid: string[];
}

const PREFIX = 'startsWith::';
const SUFFIX = 'endsWith::';

/** The rules of the setting's lines; blank lines are skipped, invalid ones reported. */
export function parseRules(lines: readonly string[]): ParsedRules {
  const rules: HiddenRule[] = [];
  const invalid: string[] = [];
  for (const raw of lines) {
    const line = raw.trim();
    if (!line) continue;
    if (line.startsWith(PREFIX)) {
      const value = line.slice(PREFIX.length);
      if (value) rules.push({ kind: 'prefix', value });
      else invalid.push(raw);
    } else if (line.startsWith(SUFFIX)) {
      const value = line.slice(SUFFIX.length);
      if (value) rules.push({ kind: 'suffix', value });
      else invalid.push(raw);
    } else if (line.includes('::') || line.includes('/')) {
      // An unknown kind ("contains::x"), or a path: rules match names, not paths.
      invalid.push(raw);
    } else {
      rules.push({ kind: 'exact', value: line });
    }
  }
  return { rules, invalid };
}

/** Whether a folder name matches one of the rules. */
export function matchesName(name: string, rules: readonly HiddenRule[]): boolean {
  return rules.some((r) =>
    r.kind === 'exact'
      ? name === r.value
      : r.kind === 'prefix'
        ? name.startsWith(r.value)
        : name.endsWith(r.value),
  );
}

/**
 * Whether a path lies in (or is) a folder the rules hide. `isDir` tells whether the last segment is
 * a folder: a file named like a rule is not hidden, only folders are.
 */
export function hiddenByRules(path: string, isDir: boolean, rules: readonly HiddenRule[]): boolean {
  if (rules.length === 0) return false;
  const segments = path.split('/');
  const folders = isDir ? segments : segments.slice(0, -1);
  return folders.some((s) => matchesName(s, rules));
}
