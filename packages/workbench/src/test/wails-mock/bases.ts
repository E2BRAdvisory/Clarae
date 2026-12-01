// Mock of BasesAPI for UI tests and Playwright: a tiny subset of the Go engine (equality and
// inFolder filters, sort, order, one level of groupBy). The real semantics are tested in Go.
import { parse } from 'yaml';
import { extract } from '@clarae/markdown';
import type { WriteResult } from '../../app/api';
import type { BaseCell, BaseInfo, BaseResult, KanbanOptions } from '../../bases/types';

interface Deps {
  files: (vaultId: string) => Map<string, string>;
  hashOf: (s: string) => string;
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
    meta: list(k['meta']),
    dueWarnDays: n(k['dueWarnDays'], 7),
    doneColumns: list(k['doneColumns']),
    doneCutoffDays: n(k['doneCutoffDays'], 3),
  };
}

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
  m = /^file\.ext == "(.*)"$/.exec(expr);
  if (m) return path.endsWith('.' + (m[1] ?? ''));
  m = /^(\w+) (==|!=) "(.*)"$/.exec(expr);
  if (m) return (str(props[m[1] ?? '']) === m[3]) === (m[2] === '==');
  return true;
}

export function makeBasesAPI(d: Deps) {
  const read = (id: string, path: string): { doc: Dict; text: string } => {
    const text = d.files(id).get(path);
    if (text === undefined) throw new Error('not-found: no such file');
    return { doc: (parse(text) as Dict | null) ?? {}, text };
  };
  return {
    Load: (id: string, path: string): Promise<BaseInfo> => {
      try {
        const { doc, text } = read(id, path);
        const views = ((doc['views'] as Dict[] | undefined) ?? []).map((v) => ({
          name: str(v['name']),
          type: str(v['type']),
          supported: v['type'] === 'table' || v['type'] === 'cards' || v['type'] === 'kanban',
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
        });
      } catch (e) {
        return Promise.reject(e instanceof Error ? e : new Error('mock failure'));
      }
    },
    Run: (id: string, path: string, viewIndex: number): Promise<BaseResult> => {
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
                group ?? '',
                kanban.priority,
                kanban.due,
                kanban.statusChanged,
                kanban.order,
                ...kanban.meta,
                'file.mtime',
              ].filter(Boolean),
            ),
          ]
        : ((view['order'] as string[] | undefined) ?? ['file.name']);
      type R = { path: string; hash: string; props: Dict };
      let rows: R[] = [];
      for (const [p, text] of d.files(id)) {
        if (!p.endsWith('.md')) continue;
        const props = extract(p, text).properties as Dict;
        if (exprs.every((e) => matches(e, p, props)))
          rows.push({ path: p, hash: d.hashOf(text), props });
      }
      const sort = (view['sort'] as { property: string; direction: string }[] | undefined) ?? [];
      const keyOf = (r: R, p: string): string => str(r.props[p.replace(/^note\./, '')]);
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
          const x = str(a.props[s.property]),
            y = str(b.props[s.property]);
          const c = x.localeCompare(y, undefined, { numeric: true });
          if (c) return s.direction === 'DESC' ? -c : c;
        }
        return a.path.localeCompare(b.path);
      });
      const total = rows.length;
      const limit = Number(view['limit'] ?? 0);
      if (limit > 0) rows = rows.slice(0, limit);
      const cell = (r: R, id2: string): BaseCell => {
        if (id2 === 'file.name') {
          const n = (r.path.split('/').pop() ?? r.path).replace(/\.md$/, '');
          return { k: 'link', v: `[[${r.path}|${n}]]` };
        }
        if (id2 === 'file.mtime') return { k: 'null' };
        if (id2.startsWith('file.')) return { k: 'text', v: r.path };
        const v = r.props[id2.replace(/^note\./, '')];
        return { k: kindOf(v), v: v ?? undefined };
      };
      return Promise.resolve({
        view: str(view['name']),
        type: str(view['type']) || 'table',
        columns: order.map((c) => ({
          id: c,
          key: c.startsWith('file.') || c.startsWith('formula.') ? '' : c,
          name: c === 'file.name' ? 'Name' : c,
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
              const v = r.props[group.replace(/^note\./, '')];
              const last = gs[gs.length - 1];
              if (last && str(rows[last.start]?.props[group.replace(/^note\./, '')]) === str(v))
                last.count++;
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
    },
    UpdateView: (): Promise<WriteResult> =>
      Promise.reject(new Error('mock: UpdateView is not implemented')),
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
    NewKanbanContent: (folder: string): Promise<string> =>
      Promise.resolve(
        `filters:\n  and:\n    - file.ext == "md"\n${folder ? `    - 'file.inFolder("${folder}")'\n` : ''}views:\n  - type: kanban\n    name: Kanban\n    groupBy:\n      property: status\n      direction: ASC\n    kanban:\n      columns:\n        - Todo\n        - Doing\n        - Done\n      doneColumns:\n        - Done\n`,
      ),
    NewBaseContent: (folder: string): Promise<string> =>
      Promise.resolve(
        `filters:\n  and:\n    - file.ext == "md"\n${folder ? `    - 'file.inFolder("${folder}")'\n` : ''}views:\n  - type: table\n    name: Table\n    order:\n      - file.name\n      - file.mtime\n`,
      ),
  };
}
