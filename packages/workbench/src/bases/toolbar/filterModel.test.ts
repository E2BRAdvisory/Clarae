import { describe, expect, it } from 'vitest';
import {
  FILE_OPS,
  addChild,
  condToExpr,
  countRows,
  newCond,
  newGroup,
  operatorsFor,
  parseFilter,
  propRef,
  propType,
  quote,
  replaceNode,
  rootSpec,
  specFromYaml,
  specKey,
  takesMany,
  takesValue,
  toSpec,
  toggleCode,
  userPart,
  withOperator,
  withProp,
  withValue,
  type Cond,
  type Operator,
  type PropType,
} from './filterModel';

const typer =
  (m: Record<string, PropType> = {}) =>
  (p: string): PropType =>
    m[p] ?? 'text';
const first = (spec: Parameters<typeof parseFilter>[0], types = typer()): Cond => {
  const g = parseFilter(spec, types);
  const c = g.children[0];
  if (c?.kind !== 'cond') throw new Error('not a condition: ' + JSON.stringify(c));
  return c;
};
const cond = (prop: string, ptype: PropType, op: Operator, value: string): Cond => ({
  ...newCond(prop, ptype),
  op,
  value,
});

describe('the expressions of the table of the plan', () => {
  const rows: [Cond, string][] = [
    [cond('file', 'file', 'links', 'Note A'), 'file.hasLink("Note A")'],
    [cond('file', 'file', 'notLinks', 'Note A'), '!file.hasLink("Note A")'],
    [cond('file', 'file', 'inFolder', 'Work'), 'file.inFolder("Work")'],
    [cond('file', 'file', 'notInFolder', 'Work'), '!file.inFolder("Work")'],
    [cond('file', 'file', 'hasTag', 'todo'), 'file.hasTag("todo")'],
    [cond('file', 'file', 'notHasTag', 'todo'), '!file.hasTag("todo")'],
    [cond('file', 'file', 'hasProperty', 'status'), 'file.hasProperty("status")'],
    [cond('file', 'file', 'notHasProperty', 'status'), '!file.hasProperty("status")'],
    [cond('status', 'text', 'is', 'Todo'), 'status == "Todo"'],
    [cond('status', 'text', 'isNot', 'Todo'), 'status != "Todo"'],
    [cond('status', 'text', 'startsWith', 'To'), 'status.startsWith("To")'],
    [cond('status', 'text', 'notStartsWith', 'To'), '!status.startsWith("To")'],
    [cond('status', 'text', 'endsWith', 'do'), 'status.endsWith("do")'],
    [cond('status', 'text', 'notEndsWith', 'do'), '!status.endsWith("do")'],
    [cond('status', 'text', 'contains', 'o'), 'status.contains("o")'],
    [cond('status', 'text', 'notContains', 'o'), '!status.contains("o")'],
    [cond('status', 'list', 'containsAny', 'a, b'), 'status.containsAny("a", "b")'],
    [cond('status', 'list', 'notContainsAny', 'a, b'), '!status.containsAny("a", "b")'],
    [cond('status', 'list', 'containsAll', 'a, b'), 'status.containsAll("a", "b")'],
    [cond('status', 'list', 'notContainsAll', 'a, b'), '!status.containsAll("a", "b")'],
    [cond('status', 'text', 'containsAny', 'a, b'), 'status.contains("a") || status.contains("b")'],
    [
      cond('status', 'text', 'notContainsAny', 'a, b'),
      '!(status.contains("a") || status.contains("b"))',
    ],
    [cond('status', 'text', 'containsAll', 'a, b'), 'status.contains("a") && status.contains("b")'],
    [
      cond('status', 'text', 'notContainsAll', 'a, b'),
      '!(status.contains("a") && status.contains("b"))',
    ],
    [cond('status', 'text', 'isEmpty', ''), 'status.isEmpty()'],
    [cond('status', 'text', 'notEmpty', ''), '!status.isEmpty()'],
    [cond('effort', 'number', 'is', '3'), 'effort == 3'],
    [cond('effort', 'number', 'gte', '2.5'), 'effort >= 2.5'],
    [cond('effort', 'number', 'lt', '-1'), 'effort < -1'],
    [cond('due', 'date', 'lt', '2026-12-31'), 'due < date("2026-12-31")'],
    [cond('due', 'date', 'is', '2026-12-31'), 'due == date("2026-12-31")'],
    [cond('done', 'checkbox', 'is', 'true'), 'done == true'],
    [cond('file.name', 'text', 'contains', 'x'), 'file.name.contains("x")'],
    [cond('my prop', 'text', 'is', 'x'), 'note["my prop"] == "x"'],
  ];
  it.each(rows)('writes %# as an expression the engine reads', (c, expr) => {
    expect(condToExpr(c)).toBe(expr);
  });

  it.each(rows)('reads %# back: same row, same expression, before and after an edit', (c, expr) => {
    const back = first(expr, typer({ [c.prop]: c.ptype }));
    expect(back).toMatchObject({ prop: c.prop, op: c.op, value: c.value, ptype: c.ptype });
    // Untouched: written as it was read. Edited (same value): written the canonical way.
    expect(toSpec(back)).toBe(expr);
    expect(condToExpr(withValue(back, back.value))).toBe(expr);
  });

  it('covers every operator of every type', () => {
    for (const type of ['file', 'text', 'number', 'date', 'list', 'checkbox'] as PropType[])
      for (const op of operatorsFor(type)) {
        const value = !takesValue(op)
          ? ''
          : type === 'number'
            ? '4'
            : type === 'date'
              ? '2026-01-02'
              : type === 'checkbox'
                ? 'false'
                : takesMany(op)
                  ? 'a, b'
                  : 'v';
        const c = cond(type === 'file' ? 'file' : 'p', type, op, value);
        const expr = condToExpr(c);
        expect(expr, type + ' ' + op).not.toBeNull();
        const back = first(expr as string, typer({ p: type }));
        expect(back, type + ' ' + op).toMatchObject({ op, value, prop: c.prop });
      }
  });

  it('offers the file operators for the file, and the others by type', () => {
    expect(operatorsFor('file')).toEqual(FILE_OPS);
    expect(operatorsFor('number')).toContain('gt');
    expect(operatorsFor('text')).not.toContain('gt');
    expect(operatorsFor('list')).not.toContain('startsWith');
  });
});

describe('rows that are not complete', () => {
  it('give no expression and are left out of what is written', () => {
    expect(condToExpr(cond('status', 'text', 'is', ''))).toBeNull();
    expect(condToExpr(cond('effort', 'number', 'is', 'abc'))).toBeNull();
    expect(condToExpr(cond('due', 'date', 'is', 'tomorrow'))).toBeNull();
    expect(condToExpr(cond('file', 'file', 'hasTag', '  '))).toBeNull();
    let root = parseFilter(undefined, typer());
    root = addChild(root, root.id, cond('status', 'text', 'is', ''));
    root = addChild(root, root.id, cond('status', 'text', 'is', 'Todo'));
    expect(rootSpec(root)).toEqual({ op: 'and', children: ['status == "Todo"'] });
    expect(countRows(root)).toBe(1);
  });

  it('write an empty group when nothing is left, which the core takes as "no filters"', () => {
    const root = addChild(parseFilter(undefined, typer()), 0, cond('s', 'text', 'is', ''));
    expect(rootSpec(root)).toEqual({ op: 'and', children: [] });
  });
});

describe('strings', () => {
  it('quote the characters the engine reads as escapes', () => {
    expect(quote('say "hi" \\ \n')).toBe('"say \\"hi\\" \\\\ \\n"');
    const c = first(condToExpr(cond('t', 'text', 'is', 'say "hi" \\ \n')) as string);
    expect(c.value).toBe('say "hi" \\ \n');
  });

  it('name a property by the shortest form that parses', () => {
    expect(propRef('status')).toBe('status');
    expect(propRef('file.size')).toBe('file.size');
    expect(propRef('formula.total')).toBe('formula.total');
    expect(propRef('due-date')).toBe('note["due-date"]');
    expect(propRef('note.due-date')).toBe('note["due-date"]');
    expect(propRef('file')).toBe('note["file"]');
    expect(propRef('é')).toBe('é');
  });

  it('reads the single-quoted forms and the note[...] form', () => {
    expect(first("status == 'Todo'")).toMatchObject({ prop: 'status', op: 'is', value: 'Todo' });
    expect(first('note["due-date"].isEmpty()')).toMatchObject({ prop: 'due-date', op: 'isEmpty' });
    // note.x and x are the same property.
    expect(condToExpr(cond('note.status', 'text', 'is', 'x'))).toBe('note.status == "x"');
    expect(first('note.status == "x"')).toMatchObject({ prop: 'status', op: 'is' });
  });
});

describe('groups', () => {
  const nested = {
    op: 'and' as const,
    children: [
      'file.hasTag("a")',
      {
        op: 'or' as const,
        children: [
          'status == "Todo"',
          { op: 'not' as const, children: ['file.inFolder("X")', 'p > 2'] },
        ],
      },
    ],
  };

  it('are read and written back unchanged, as deep as they go', () => {
    const root = parseFilter(nested, typer());
    expect(root.op).toBe('and');
    const or = root.children[1];
    expect(or).toMatchObject({ kind: 'group', op: 'or' });
    expect(rootSpec(root)).toEqual(nested);
    expect(specKey(root)).toBe(JSON.stringify(nested));
  });

  it('turn one expression into "all of" one row', () => {
    const root = parseFilter('status == "Todo"', typer());
    expect(root.op).toBe('and');
    expect(root.children).toHaveLength(1);
  });

  it('are read from the YAML of a file', () => {
    expect(specFromYaml({ and: ['a', { or: ['b', 'c'] }] })).toEqual({
      op: 'and',
      children: ['a', { op: 'or', children: ['b', 'c'] }],
    });
    expect(specFromYaml('a == 1')).toBe('a == 1');
    expect(specFromYaml(undefined)).toBeUndefined();
    expect(specFromYaml({ not: 'x' })).toEqual({ op: 'not', children: ['x'] });
    expect(specFromYaml({ and: [], or: [] })).toBeNull();
    expect(specFromYaml(['a'])).toBeNull();
    expect(specFromYaml({ and: [{ nope: 1 }] })).toBeNull();
  });

  it('are edited by id: add, change, remove', () => {
    let root = parseFilter(undefined, typer());
    const inner = newGroup('or');
    root = addChild(root, root.id, inner);
    const c = cond('status', 'text', 'is', 'Todo');
    root = addChild(root, inner.id, c);
    expect(rootSpec(root)).toEqual({
      op: 'and',
      children: [{ op: 'or', children: ['status == "Todo"'] }],
    });
    root = replaceNode(root, c.id, withOperator(c, 'isNot'));
    expect(JSON.stringify(rootSpec(root))).toContain('status != \\"Todo\\"');
    root = replaceNode(root, inner.id, { ...inner, op: 'not', children: [c] });
    expect(JSON.stringify(rootSpec(root))).toContain('"not"');
    root = replaceNode(root, inner.id, null);
    expect(root.children).toHaveLength(0);
  });
});

describe('code the builder does not know', () => {
  const codes = [
    'file.mtime > now() - "7d"',
    '  status   ==   "Todo"  &&   priority == "high"  ',
    'status.lower().contains("a")',
    'priority in ["a"]',
    '(effort + 1) > 2',
    'status.contains(other)',
    '!(status == "x")',
    'file.hasLink(link("A"))',
    'status == ',
    'tags.containsAny("a,b")',
  ];
  it.each(codes)('stays a code row, byte for byte: %s', (src) => {
    const root = parseFilter({ op: 'and', children: ['file.hasTag("a")', src] }, typer());
    expect(root.children[1]).toMatchObject({ kind: 'code', src });
    expect(rootSpec(root)).toEqual({ op: 'and', children: ['file.hasTag("a")', src] });
  });

  it('is shown as a row of conditions again when it can be read, and kept when it cannot', () => {
    const g = parseFilter({ op: 'and', children: ['effort + 1 > 2', 'status == "x"'] }, typer());
    const [odd, plain] = g.children;
    const asCode = toggleCode(plain as Cond, typer());
    expect(asCode).toMatchObject({ kind: 'code', src: 'status == "x"' });
    expect(toggleCode(asCode, typer())).toMatchObject({ kind: 'cond', op: 'is', value: 'x' });
    // Unknown code stays code (and the same object).
    expect(toggleCode(odd as never, typer())).toBe(odd);
  });

  it('is dropped when its text is empty', () => {
    const g = parseFilter({ op: 'and', children: ['a == 1'] }, typer());
    expect(toSpec({ kind: 'code', id: 1, src: '  ' })).toBeNull();
    expect(countRows(g)).toBe(1);
  });
});

describe('the system filters of a managed kanban', () => {
  const sys = ["file.ext == 'md'", 'file.path.contains("Work")'];
  it('leave the filters of the user: what follows them', () => {
    expect(userPart({ op: 'and', children: [...sys, 'a == 1', 'b == 2'] }, 2)).toEqual({
      op: 'and',
      children: ['a == 1', 'b == 2'],
    });
    expect(userPart({ op: 'and', children: sys }, 2)).toEqual({ op: 'and', children: [] });
    expect(userPart(undefined, 2)).toBeUndefined();
    expect(userPart({ op: 'and', children: ['a == 1'] }, 0)).toEqual({
      op: 'and',
      children: ['a == 1'],
    });
  });

  it('show a group chosen at the root as the root, not as one group inside "all of"', () => {
    const or = { op: 'or' as const, children: ['a == 1', 'b == 2'] };
    expect(userPart({ op: 'and', children: [...sys, or] }, 2)).toEqual(or);
    const root = parseFilter(userPart({ op: 'and', children: [...sys, or] }, 2), typer());
    expect(root.op).toBe('or');
  });
});

describe('types of the properties', () => {
  const schema = { effort: 'number', due: 'date', labels: 'list', done: 'checkbox', note: 'text' };
  const cols = [{ id: 'extra', kind: 'number' }];
  it('come from the file, the schema of the vault, then the column', () => {
    expect(propType('file', schema, cols)).toBe('file');
    expect(propType('file.size', schema, cols)).toBe('number');
    expect(propType('file.mtime', schema, cols)).toBe('date');
    expect(propType('file.tags', schema, cols)).toBe('list');
    expect(propType('file.name', schema, cols)).toBe('text');
    expect(propType('effort', schema, cols)).toBe('number');
    expect(propType('note.due', schema, cols)).toBe('date');
    expect(propType('labels', schema, cols)).toBe('list');
    expect(propType('done', schema, cols)).toBe('checkbox');
    expect(propType('extra', schema, cols)).toBe('number');
    expect(propType('unknown', schema, cols)).toBe('text');
  });

  it('keep the operator when the new property has it, else start again', () => {
    const c = cond('status', 'text', 'contains', 'x');
    expect(withProp(c, 'labels', 'text')).toMatchObject({ op: 'contains', value: 'x' });
    expect(withProp(c, 'effort', 'number')).toMatchObject({ op: 'is', value: '' });
    expect(withProp(c, 'file', 'file')).toMatchObject({ op: 'links', value: '' });
    expect(withOperator(c, 'isEmpty')).toMatchObject({ op: 'isEmpty', value: '' });
  });
});
