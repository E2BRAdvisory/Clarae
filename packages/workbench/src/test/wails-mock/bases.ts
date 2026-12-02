// Mock of BasesAPI for UI tests and Playwright: a tiny subset of the Go engine (equality and
// inFolder filters, sort, order, one level of groupBy). The real semantics are tested in Go.
import { isMap, isSeq, parse, parseDocument, type Document, type YAMLSeq } from 'yaml';
import { extract } from '@clarae/markdown';
import type { SourceWriteResult, WriteResult } from '../../app/api';
import type {
  BaseCell,
  BaseInfo,
  BasePatch,
  BaseResult,
  FilterSpec,
  KanbanOptions,
  ViewPatch,
} from '../../bases/types';

interface Deps {
  files: (vaultId: string) => Map<string, string>;
  hashOf: (s: string) => string;
  /** Writes a file guarded by its hash (VaultAPI.WriteNote). */
  write: (vaultId: string, path: string, content: string, hash: string) => Promise<WriteResult>;
  updateProperty: (
    vaultId: string,
    path: string,
    key: string,
    valueJSON: string,
    hash: string,
  ) => Promise<WriteResult>;
  removeProperty: (
    vaultId: string,
    path: string,
    key: string,
    hash: string,
  ) => Promise<WriteResult>;
}

/** The options of a kanban view, with the defaults of the Go engine (bases/kanban.go). */
function kanbanOf(v: Dict): KanbanOptions {
  const k = (v['kanban'] as Dict | undefined) ?? {};
  const list = (x: unknown): string[] => (Array.isArray(x) ? x.map(String) : []);
  const s = (x: unknown, d: string): string => (typeof x === 'string' && x ? x : d);
  const n = (x: unknown, d: number): number => (typeof x === 'number' ? x : d);
  return {
    columns: list(k['columns']),
    priority: s(k['priority'], 'priority'),
    due: s(k['due'], 'due'),
    statusChanged: s(k['statusChanged'], 'status_changed'),
    order: s(k['order'], 'order'),
    progress: s(k['progress'], 'progress'),
    meta: list(k['meta']),
    dueWarnDays: n(k['dueWarnDays'], 7),
    doneColumns: list(k['doneColumns']),
    doneCutoffDays: n(k['doneCutoffDays'], 3),
  };
}

/** The name the user gave a property in the file (`properties.<id>.displayName`), if any. */
const displayOf = (doc: Dict, id: string): string | undefined => {
  const entry = (doc['properties'] as Dict | undefined)?.[id] as Dict | undefined;
  const n = entry?.['displayName'];
  return typeof n === 'string' && n ? n : undefined;
};

const groupOf = (v: Dict): { property: string; direction: 'ASC' | 'DESC' } | null =>
  (v['groupBy'] as { property: string; direction: 'ASC' | 'DESC' } | undefined) ??
  (v['type'] === 'kanban' ? { property: 'status', direction: 'ASC' } : null);

type Dict = Record<string, unknown>;

const str = (v: unknown): string =>
  typeof v === 'string' ? v : typeof v === 'number' || typeof v === 'boolean' ? String(v) : '';

const kindOf = (v: unknown): string =>
  typeof v === 'boolean'
    ? 'checkbox'
    : typeof v === 'number'
      ? 'number'
      : Array.isArray(v)
        ? 'list'
        : v === null || v === undefined
          ? 'null'
          : /^\d{4}-\d{2}-\d{2}$/.test(str(v))
            ? 'date'
            : 'text';

const chips = (f: unknown): BaseInfo['views'][number]['filters'] => {
  const list = (f as Dict | undefined)?.['and'];
  if (!Array.isArray(list)) return [];
  return list.map((x, i) => ({ text: String(x), simple: typeof x === 'string', index: i }));
};

function matches(expr: string, path: string, props: Dict): boolean {
  let m = /^file\.inFolder\("(.*)"\)$/.exec(expr);
  if (m) return path.startsWith((m[1] ?? '') + '/');
  m = /^file\.ext == ["'](.*)["']$/.exec(expr);
  if (m) return path.endsWith('.' + (m[1] ?? ''));
  m = /^file\.path\.contains\("(.*)"\)$/.exec(expr);
  if (m) return path.includes((m[1] ?? '').replace(/\\(.)/g, '$1'));
  m = /^(\w+) (==|!=) "(.*)"$/.exec(expr);
  if (m) return (str(props[m[1] ?? '']) === m[3]) === (m[2] === '==');
  return true;
}

/** The marker and the system filters of a managed kanban (bases/system.go), as Load reports them. */
function managedOf(
  doc: Dict,
  text: string,
  path: string,
): Pick<BaseInfo, 'managed' | 'systemFilters' | 'protectedLines'> {
  const marker = doc['clarae'] as Dict | undefined;
  if (marker?.['kind'] !== 'kanban')
    return { managed: false, systemFilters: [], protectedLines: [] };
  const lines = text.split('\n');
  const protectedLines: { from: number; to: number }[] = [];
  const at = lines.findIndex((l) => l.startsWith('clarae:'));
  if (at >= 0) {
    let to = at + 1;
    while (to < lines.length && /^\s+\S/.test(lines[to] ?? '')) to++;
    protectedLines.push({ from: at + 1, to });
  }
  const and = lines.findIndex((l) => /^\s+and:\s*$/.test(l));
  for (let i = 0; i < 2 && and >= 0 && /^\s+- /.test(lines[and + 1 + i] ?? ''); i++)
    protectedLines.push({ from: and + 2 + i, to: and + 2 + i });
  return {
    managed: true,
    systemFilters: systemFiltersOf(path),
    protectedLines,
  };
}

const systemFiltersOf = (path: string): string[] => {
  const dir = path.includes('/') ? path.slice(0, path.lastIndexOf('/')) : '';
  return ["file.ext == 'md'", `file.path.contains(${JSON.stringify(dir)})`];
};

export const isManaged = (text: string): boolean => {
  try {
    const marker = (parse(text) as Dict | null)?.['clarae'] as Dict | null | undefined;
    return marker?.['kind'] === 'kanban';
  } catch {
    return false;
  }
};

const isExtFilter = (x: unknown): boolean =>
  typeof x === 'string' && ['file.ext == "md"', "file.ext == 'md'"].includes(x.trim());
const isPathFilter = (x: unknown): boolean =>
  typeof x === 'string' && x.trim().startsWith('file.path.contains(') && x.trim().endsWith(')');

/** The first contiguous pair "extension filter, file.path.contains(...)" (bases/system.go), or -1. */
function systemPair(leaves: unknown[]): number {
  for (let i = 0; i + 1 < leaves.length; i++)
    if (isExtFilter(leaves[i]) && isPathFilter(leaves[i + 1])) return i;
  return -1;
}

/** The marker first and the system filters at the head of filters.and, like bases.EnforceSystem. */
export function enforceSystem(text: string, path: string): { text: string; restored: boolean } {
  const doc = parseDocument(text);
  if (doc.errors.length > 0 || !isMap(doc.contents)) return { text, restored: false };
  let restored = false;
  if (doc.getIn(['clarae', 'kind']) !== 'kanban') {
    doc.delete('clarae');
    doc.contents.items.unshift(
      doc.createPair('clarae', { kind: 'kanban' }) as (typeof doc.contents.items)[number],
    );
    restored = true;
  }
  const sys = systemFiltersOf(path);
  const cur = doc.getIn(['filters', 'and']);
  const raw: unknown[] = isSeq(cur) ? cur.toJSON() : [];
  const pair = systemPair(raw);
  const isSystem = (x: unknown, i: number): boolean =>
    (pair >= 0 && (i === pair || i === pair + 1)) ||
    (typeof x === 'string' && (x === sys[0] || x === sys[1]));
  const want = [...sys, ...raw.filter((x, i) => !isSystem(x, i))];
  if (JSON.stringify(want) !== JSON.stringify(raw)) {
    doc.setIn(['filters', 'and'], doc.createNode(want));
    restored = true;
  }
  return { text: doc.toString(), restored };
}

/** A filter as the core takes it, as the YAML value (null when empty). */
function filterNode(spec: FilterSpec): unknown {
  if (typeof spec === 'string') return spec.trim() || null;
  const kids = spec.children.map(filterNode).filter((k) => k !== null);
  return kids.length ? { [spec.op]: kids } : null;
}

const coded = (code: string, message: string): Error => new Error(`${code}: ${message}`);

/** Edits one view of a .base text like bases.ApplyViewPatch (comments and other keys are kept). */
function applyViewPatch(text: string, viewIndex: number, p: ViewPatch): string {
  const doc = parseDocument(text);
  const managed = isMap(doc.contents) && doc.getIn(['clarae', 'kind']) === 'kanban';
  if (p.removeBaseFilter !== undefined) {
    if (managed) {
      const cur = doc.getIn(['filters', 'and']);
      const pair = systemPair(isSeq(cur) ? cur.toJSON() : []);
      if (pair >= 0 && (p.removeBaseFilter === pair || p.removeBaseFilter === pair + 1))
        throw coded('base-system-filter', 'the system filters of a kanban cannot be changed');
    }
    doc.deleteIn(['filters', 'and', p.removeBaseFilter]);
  }
  const views = doc.get('views');
  const view: unknown = isSeq(views) ? views.items[viewIndex] : undefined;
  if (!isMap(view)) throw new Error(`invalid: view ${viewIndex} does not exist`);
  if (p.order) view.set('order', p.order);
  if (p.sort) {
    if (p.sort.length) view.set('sort', p.sort);
    else view.delete('sort');
  }
  if (p.clearGroupBy) view.delete('groupBy');
  else if (p.groupBy) view.set('groupBy', p.groupBy);
  if (p.limit !== undefined) {
    if (p.limit > 0) view.set('limit', p.limit);
    else view.delete('limit');
  }
  if (p.kanban) view.set('kanban', p.kanban);
  if (p.renameView) view.set('name', p.renameView);
  if (p.setType) {
    if (!['table', 'cards', 'list', 'kanban'].includes(p.setType))
      throw new Error(`invalid: view type "${p.setType}" is not supported`);
    view.set('type', p.setType);
  }
  if (p.setFilters !== undefined) {
    const f = filterNode(p.setFilters);
    if (f === null) view.delete('filters');
    else view.set('filters', f);
  }
  if (p.addFilter) {
    const and = view.getIn(['filters', 'and']);
    if (isSeq(and)) and.add(p.addFilter);
    else view.set('filters', { and: [p.addFilter] });
  }
  if (p.removeFilter !== undefined) {
    view.deleteIn(['filters', 'and', p.removeFilter]);
    const and = view.getIn(['filters', 'and']);
    if (isSeq(and) && and.items.length === 0) view.delete('filters');
  }
  if (p.setDisplayFor) {
    if (p.displayName) doc.setIn(['properties', p.setDisplayFor, 'displayName'], p.displayName);
    else doc.deleteIn(['properties', p.setDisplayFor, 'displayName']);
  }
  return doc.toString();
}

/** Edits the views as a list and the global filters like bases.ApplyBasePatch. */
function applyBasePatch(text: string, p: BasePatch): string {
  const doc: Document = parseDocument(text);
  const managed = doc.getIn(['clarae', 'kind']) === 'kanban';
  const ops = [p.addView, p.removeView, p.duplicateView].filter((x) => x !== undefined).length;
  if (ops > 1) throw new Error('invalid: one change of the list of views at a time');
  if (p.setBaseFilters !== undefined) {
    const f = filterNode(p.setBaseFilters);
    const user = f === null ? [] : isObjectAnd(f) ? f.and : [f];
    const sys = managed
      ? ((doc.getIn(['filters', 'and']) as YAMLSeq | undefined)?.items ?? [])
          .slice(0, 2)
          .map((n) => String((n as { value?: unknown }).value ?? n))
      : [];
    const items = [...sys, ...user.filter((u) => !sys.includes(String(u)))];
    if (items.length) doc.set('filters', { and: items });
    else doc.delete('filters');
  }
  let views = doc.get('views');
  if (!isSeq(views)) {
    if (p.addView) doc.set('views', []);
    views = doc.get('views');
  }
  const seq = views as YAMLSeq | undefined;
  const names = new Set(
    (seq?.items ?? []).map((v) => {
      const n: unknown = isMap(v) ? v.get('name') : '';
      return typeof n === 'string' ? n : '';
    }),
  );
  const unique = (name: string): string => {
    if (!names.has(name)) return name;
    for (let i = 2; ; i++) if (!names.has(`${name} ${i}`)) return `${name} ${i}`;
  };
  if (p.addView) {
    const { type } = p.addView;
    if (!['table', 'cards', 'list', 'kanban'].includes(type))
      throw new Error(`invalid: view type "${type}" is not supported`);
    const name = p.addView.name.trim() || type.charAt(0).toUpperCase() + type.slice(1);
    const nv: Dict = { type, name: unique(name) };
    if (type === 'kanban') {
      nv['groupBy'] = { property: 'status', direction: 'ASC' };
      nv['kanban'] = { columns: ['Todo', 'Doing', 'Done'], doneColumns: ['Done'] };
    } else nv['order'] = type === 'table' ? ['file.name', 'file.mtime'] : ['file.name'];
    seq?.add(doc.createNode(nv));
  } else if (p.removeView !== undefined) {
    if (!seq || p.removeView < 0 || p.removeView >= seq.items.length)
      throw new Error(`invalid: view ${p.removeView} does not exist`);
    if (seq.items.length === 1)
      throw new Error('invalid: the last view of a base cannot be removed');
    seq.items.splice(p.removeView, 1);
  } else if (p.duplicateView !== undefined) {
    const src = seq?.items[p.duplicateView];
    if (!seq || !isMap(src)) throw new Error(`invalid: view ${p.duplicateView} does not exist`);
    const copy = src.clone();
    const n: unknown = src.get('name');
    copy.set(
      'name',
      unique(`${typeof n === 'string' && n ? n : 'View ' + (p.duplicateView + 1)} copy`),
    );
    seq.items.splice(p.duplicateView + 1, 0, copy);
  }
  return doc.toString();
}

const isObjectAnd = (v: unknown): v is { and: unknown[] } =>
  typeof v === 'object' && v !== null && Array.isArray((v as Dict)['and']);

/** "Is this note matched by a search": its text (frontmatter included) or its first H1. */
const matchesQuery = (text: string, q: string): boolean =>
  text.toLowerCase().includes(q.toLowerCase());

export function makeBasesAPI(d: Deps) {
  const read = (id: string, path: string): { doc: Dict; text: string } => {
    const text = d.files(id).get(path);
    if (text === undefined) throw new Error('not-found: no such file');
    return { doc: (parse(text) as Dict | null) ?? {}, text };
  };
  const run = (
    id: string,
    path: string,
    viewIndex: number,
    query: string,
    noLimit: boolean,
  ): Promise<BaseResult> => {
    const { doc } = read(id, path);
    const view = ((doc['views'] as Dict[] | undefined) ?? [])[viewIndex] ?? {};
    const exprs = [...chips(doc['filters']), ...chips(view['filters'])].map((c) => c.text);
    const kanban = view['type'] === 'kanban' ? kanbanOf(view) : undefined;
    const group = groupOf(view)?.property;
    const order = kanban
      ? [
          ...new Set(
            [
              'file.name',
              'file.heading',
              group ?? '',
              kanban.priority,
              kanban.due,
              kanban.statusChanged,
              kanban.order,
              kanban.progress,
              ...kanban.meta,
              'file.mtime',
            ].filter(Boolean),
          ),
        ]
      : ((view['order'] as string[] | undefined) ?? ['file.name']);
    type R = { path: string; hash: string; props: Dict; text: string };
    let rows: R[] = [];
    /** The value of a property of a row: file.* from the path and the text, else the frontmatter. */
    const rawOf = (r: R, prop: string): unknown => {
      if (!prop.startsWith('file.')) return r.props[prop.replace(/^note\./, '')];
      const full = r.path.split('/').pop() ?? r.path;
      switch (prop) {
        case 'file.name':
          return full.replace(/\.[^.]+$/, '');
        case 'file.fullname':
          return full;
        case 'file.path':
          return r.path;
        case 'file.folder':
          return r.path.includes('/') ? r.path.slice(0, r.path.lastIndexOf('/')) : '';
        case 'file.ext':
          return full.includes('.') ? full.slice(full.lastIndexOf('.') + 1) : '';
        case 'file.size':
          return new TextEncoder().encode(r.text).length;
        default:
          return undefined;
      }
    };
    for (const [p, text] of d.files(id)) {
      if (!p.endsWith('.md')) continue;
      const props = extract(p, text).properties as Dict;
      if (exprs.every((e) => matches(e, p, props)) && (!query || matchesQuery(text, query)))
        rows.push({ path: p, hash: d.hashOf(text), props, text });
    }
    const sort = (view['sort'] as { property: string; direction: string }[] | undefined) ?? [];
    const keyOf = (r: R, p: string): string => str(rawOf(r, p));
    rows.sort((a, b) => {
      if (group) {
        const x = keyOf(a, group),
          y = keyOf(b, group);
        // No value last, like the engine.
        if (x !== y) return !x ? 1 : !y ? -1 : x.localeCompare(y);
      }
      if (kanban && sort.length === 0) {
        const x = Number(a.props[kanban.order] ?? NaN),
          y = Number(b.props[kanban.order] ?? NaN);
        if (x !== y && !(isNaN(x) && isNaN(y))) return isNaN(x) ? 1 : isNaN(y) ? -1 : x - y;
      }
      for (const s of sort) {
        const x = str(rawOf(a, s.property)),
          y = str(rawOf(b, s.property));
        const c = x.localeCompare(y, undefined, { numeric: true });
        if (c) return s.direction === 'DESC' ? -c : c;
      }
      return a.path.localeCompare(b.path);
    });
    const total = rows.length;
    const limit = noLimit ? 0 : Number(view['limit'] ?? 0);
    if (limit > 0) rows = rows.slice(0, limit);
    const cell = (r: R, id2: string): BaseCell => {
      if (id2 === 'file.name') {
        const n = (r.path.split('/').pop() ?? r.path).replace(/\.md$/, '');
        return { k: 'link', v: `[[${r.path}|${n}]]` };
      }
      if (id2 === 'file.mtime') return { k: 'null' };
      if (id2 === 'file.heading') {
        // The first H1 of the body, else the basename, as the engine does.
        const h = /^# +(.+?) *#*$/m.exec(r.text.replace(/^---\n[\s\S]*?\n---\n/, ''));
        return {
          k: 'text',
          v: h?.[1] ?? (r.path.split('/').pop() ?? r.path).replace(/\.md$/, ''),
        };
      }
      if (id2.startsWith('file.')) {
        const v = rawOf(r, id2);
        return typeof v === 'number' ? { k: 'number', v } : { k: 'text', v: str(v) || r.path };
      }
      const v = r.props[id2.replace(/^note\./, '')];
      return { k: kindOf(v), v: v ?? undefined };
    };
    return Promise.resolve({
      view: str(view['name']),
      type: str(view['type']) || 'table',
      columns: order.map((c) => ({
        id: c,
        key: c.startsWith('file.') || c.startsWith('formula.') ? '' : c,
        name: displayOf(doc, c) ?? (c === 'file.name' ? 'Name' : c),
        kind: c.startsWith('file.')
          ? 'text'
          : kindOf(rows.find((r) => r.props[c] !== undefined)?.props[c]),
        editable: !c.startsWith('file.') && !c.startsWith('formula.'),
        formula: c.startsWith('formula.'),
      })),
      rows: rows.map((r) => ({
        path: r.path,
        hash: r.hash,
        cells: order.map((c) => cell(r, c)),
      })),
      groups: group
        ? rows.reduce<BaseResult['groups']>((gs, r, i) => {
            const v = rawOf(r, group);
            const last = gs[gs.length - 1];
            const prev = last ? rows[last.start] : undefined;
            if (last && prev && str(rawOf(prev, group)) === str(v)) last.count++;
            else
              gs.push({
                key: v === undefined || v === null ? { k: 'null' } : { k: kindOf(v), v },
                start: i,
                count: 1,
              });
            return gs;
          }, [])
        : [],
      ...(group ? { groupBy: group } : {}),
      ...(kanban ? { kanban } : {}),
      total,
      summaries: [],
      notices: [],
    });
  };
  return {
    Load: (id: string, path: string): Promise<BaseInfo> => {
      try {
        const { doc, text } = read(id, path);
        const views = ((doc['views'] as Dict[] | undefined) ?? []).map((v) => ({
          name: str(v['name']),
          type: str(v['type']),
          supported: ['table', 'cards', 'list', 'kanban'].includes(str(v['type'])),
          notice: '',
          order: (v['order'] as string[] | undefined) ?? [],
          sort: (v['sort'] as { property: string; direction: 'ASC' | 'DESC' }[] | undefined) ?? [],
          groupBy: groupOf(v),
          kanban: v['type'] === 'kanban' ? kanbanOf(v) : null,
          limit: Number(v['limit'] ?? 0),
          filters: chips(v['filters']),
          baseFilters: chips(doc['filters']).map((c) => ({ ...c, simple: false, index: -1 })),
        }));
        return Promise.resolve({
          path,
          hash: d.hashOf(text),
          parseError: '',
          views,
          formulas: [],
          notices: [],
          ...managedOf(doc, text, path),
        });
      } catch (e) {
        return Promise.reject(e instanceof Error ? e : new Error('mock failure'));
      }
    },
    Run: (id: string, path: string, viewIndex: number): Promise<BaseResult> =>
      run(id, path, viewIndex, '', false),
    RunWithOptions: (
      id: string,
      path: string,
      viewIndex: number,
      _thisPath: string,
      optsJSON: string,
    ): Promise<BaseResult> => {
      const o = optsJSON.trim() ? (JSON.parse(optsJSON) as { query?: string }) : {};
      const q = (o.query ?? '').trim();
      if (new TextEncoder().encode(q).length > 512)
        return Promise.reject(new Error('invalid: a search cannot exceed 512 bytes'));
      return run(id, path, viewIndex, q, false);
    },
    UpdateView: (
      id: string,
      path: string,
      viewIndex: number,
      patchJSON: string,
      expectedHash: string,
    ): Promise<WriteResult> => {
      try {
        const { text } = read(id, path);
        const out = applyViewPatch(text, viewIndex, JSON.parse(patchJSON) as ViewPatch);
        return d.write(id, path, out, expectedHash || d.hashOf(text));
      } catch (e) {
        return Promise.reject(e instanceof Error ? e : new Error('mock failure'));
      }
    },
    UpdateBase: (
      id: string,
      path: string,
      patchJSON: string,
      expectedHash: string,
    ): Promise<WriteResult> => {
      try {
        const { text } = read(id, path);
        const out = applyBasePatch(text, JSON.parse(patchJSON) as BasePatch);
        return d.write(id, path, out, expectedHash || d.hashOf(text));
      } catch (e) {
        return Promise.reject(e instanceof Error ? e : new Error('mock failure'));
      }
    },
    /** Replaces the text; in a managed kanban the marker and the system filters are put back. */
    WriteSource: async (
      id: string,
      path: string,
      text: string,
      expectedHash: string,
    ): Promise<SourceWriteResult> => {
      const { text: cur } = read(id, path);
      let out = text;
      let restored = false;
      if (isManaged(cur) || isManaged(text)) ({ text: out, restored } = enforceSystem(text, path));
      const res = await d.write(id, path, out, expectedHash || d.hashOf(cur));
      return { path: res.path, hash: res.hash, size: res.size, restored };
    },
    NewTaskContent: async (
      id: string,
      path: string,
      viewIndex: number,
      title: string,
    ): Promise<string> => {
      const { doc } = read(id, path);
      const view = ((doc['views'] as Dict[] | undefined) ?? [])[viewIndex];
      if (!view || view['type'] !== 'kanban') throw new Error('invalid: the view is not a kanban');
      const k = kanbanOf(view);
      const res = await run(id, path, viewIndex, '', true);
      const orderCol = res.columns.findIndex((c) => c.id === k.order);
      const nums = res.rows
        .map((r) => r.cells[orderCol])
        .filter((c): c is BaseCell => !!c && c.k === 'number' && typeof c.v === 'number')
        .map((c) => c.v as number);
      const next = nums.length ? Math.floor(Math.max(...nums)) + 1 : 1;
      const key = (p: string): string => p.replace(/^note\./, '');
      const status = k.columns[0]?.trim() || 'Todo';
      const fields: [string, string][] = [
        [key(groupOf(view)?.property ?? 'status'), status],
        [key(k.priority), 'medium'],
        [key(k.progress), '0'],
        [key(k.due), ''],
        [key(k.order), String(next)],
        [key(k.statusChanged), new Date().toISOString().slice(0, 10)],
      ];
      const seen = new Set<string>();
      const lines = fields
        .filter(([f]) => !seen.has(f) && !!seen.add(f))
        .map(([f, v]) => (v === '' ? `${f}:` : `${f}: ${v}`));
      const name = title.split(/\s+/).filter(Boolean).join(' ') || 'New task';
      return `---\n${lines.join('\n')}\n---\n\n# ${name}\n`;
    },
    UpdateProperty: (id: string, path: string, key: string, valueJSON: string, hash: string) =>
      d.updateProperty(id, path, key, valueJSON, hash),
    UpdateProperties: async (id: string, path: string, propsJSON: string, hash: string) => {
      // Not one write as in Go: the hash is checked first, then each property follows the last write.
      const props = JSON.parse(propsJSON) as Dict;
      let h = hash;
      let res: WriteResult | null = null;
      for (const key of Object.keys(props).sort()) {
        const value = props[key];
        res =
          value === null
            ? await d.removeProperty(id, path, key, h)
            : await d.updateProperty(id, path, key, JSON.stringify(value), h);
        h = res.hash;
      }
      if (!res) throw new Error('invalid: no property to set');
      return res;
    },
    // A managed kanban, as bases.NewKanban writes it: the marker, the two system filters, the view.
    NewKanbanContent: (folder: string): Promise<string> =>
      Promise.resolve(
        `clarae:\n  kind: kanban\nfilters:\n  and:\n    - file.ext == 'md'\n    - file.path.contains("${folder.replace(/[\\"]/g, '\\$&')}")\nviews:\n  - type: kanban\n    name: Kanban\n    groupBy:\n      property: status\n      direction: ASC\n    kanban:\n      columns:\n        - Todo\n        - Doing\n        - Done\n      doneColumns:\n        - Done\n`,
      ),
    NewBaseContent: (folder: string): Promise<string> =>
      Promise.resolve(
        `filters:\n  and:\n    - file.ext == "md"\n${folder ? `    - 'file.inFolder("${folder}")'\n` : ''}views:\n  - type: table\n    name: Table\n    order:\n      - file.name\n      - file.mtime\n`,
      ),
  };
}
