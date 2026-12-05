import { describe, expect, it, vi } from 'vitest';
import {
  CF_STYLES,
  COLOR_SCALES,
  ICON_SETS,
  QUICK_ASK,
  QUICK_KINDS,
  addRuleOp,
  cfStyleOf,
  defaultRule,
  deleteRuleOp,
  iconThresholds,
  isEditable,
  moveRuleOp,
  quickRule,
  ruleDetail,
  ruleProblem,
  updateRuleOp,
  type CfRule,
} from './cf';
import { drawCfIcon } from './cfIcons';

const red = cfStyleOf('red');

describe('the quick rules', () => {
  it('makes a cell value rule with the formula as typed, without "="', () => {
    expect(quickRule('greater', { a: ' =100 ', style: red })).toMatchObject({
      type: 'cellIs',
      operator: 'greaterThan',
      formulas: ['100'],
      style: { fill: '#ffc7ce', fontColor: '#9c0006' },
    });
    expect(quickRule('less', { a: '5' })?.operator).toBe('lessThan');
    expect(quickRule('equal', { a: 'A1' })?.operator).toBe('equal');
    expect(quickRule('between', { a: '1', b: '9' })).toMatchObject({
      operator: 'between',
      formulas: ['1', '9'],
    });
  });

  it('needs what it asks for', () => {
    expect(quickRule('greater', { a: ' ' })).toBeNull();
    expect(quickRule('between', { a: '1' })).toBeNull();
    expect(quickRule('text', { text: '' })).toBeNull();
    expect(quickRule('top', { n: 0 })).toBeNull();
    expect(quickRule('top', { n: Number.NaN })).toBeNull();
  });

  it('makes the text, date, duplicate and average rules', () => {
    expect(quickRule('text', { text: 'late' })).toMatchObject({
      type: 'containsText',
      text: 'late',
    });
    expect(quickRule('date', { period: 'lastWeek' })).toMatchObject({
      type: 'timePeriod',
      timePeriod: 'lastWeek',
    });
    expect(quickRule('date', {})?.timePeriod).toBe('today');
    expect(quickRule('duplicates', {})?.type).toBe('duplicateValues');
    expect(quickRule('above-average', {})).toMatchObject({ type: 'aboveAverage' });
    expect(quickRule('below-average', {})).toMatchObject({ type: 'aboveAverage', below: true });
  });

  it('makes the top and bottom rules, by count or by percent', () => {
    expect(quickRule('top', { n: 5 })).toMatchObject({ type: 'top10', rank: 5 });
    expect(quickRule('top', { n: 5 })?.percent).toBeUndefined();
    expect(quickRule('bottom', { n: 3 })).toMatchObject({ rank: 3, bottom: true });
    expect(quickRule('top-percent', { n: 10 })).toMatchObject({ rank: 10, percent: true });
    expect(quickRule('bottom-percent', { n: 10 })).toMatchObject({ percent: true, bottom: true });
  });

  it('makes bars, scales and icon sets with the engine thresholds', () => {
    expect(quickRule('data-bars', { bar: 'green' })).toMatchObject({
      type: 'dataBar',
      values: [{ type: 'min' }, { type: 'max' }],
      colors: ['#63c384'],
    });
    const three = quickRule('color-scale', { scale: 'greenYellowRed' });
    expect(three?.values).toEqual([
      { type: 'min' },
      { type: 'percentile', value: '50' },
      { type: 'max' },
    ]);
    expect(three?.colors).toHaveLength(3);
    expect(quickRule('color-scale', { scale: 'whiteGreen' })?.values).toHaveLength(2);
    const icons = quickRule('icon-set', { iconSet: '5Arrows' });
    expect(icons).toMatchObject({ type: 'iconSet', iconSet: '5Arrows' });
    expect(icons?.values?.map((v) => v.value)).toEqual(['0', '20', '40', '60', '80']);
  });

  it('has an ask and a rule for every kind, and a color for every scale', () => {
    for (const k of QUICK_KINDS) expect(QUICK_ASK[k]).toBeDefined();
    expect(QUICK_KINDS).toHaveLength(16);
    for (const s of COLOR_SCALES) expect([2, 3]).toContain(s.colors.length);
    expect(CF_STYLES.map((s) => s.id)).toContain('red');
    expect(iconThresholds(4).map((v) => v.value)).toEqual(['0', '25', '50', '75']);
  });
});

describe('the commands of a rule', () => {
  const rule = quickRule('greater', { a: '1' }) as CfRule;
  const r = { r1: 0, c1: 0, r2: 9, c2: 1 };

  it('adds, updates (and moves), deletes and reorders by the id the engine gave', () => {
    expect(addRuleOp('S', r, rule)).toEqual({
      op: 'addCfRule',
      sheet: 'S',
      range: r,
      cfRule: rule,
    });
    expect(updateRuleOp('S', 2, rule)).toEqual({
      op: 'updateCfRule',
      sheet: 'S',
      ruleId: 2,
      cfRule: rule,
    });
    expect(updateRuleOp('S', 2, rule, r)).toMatchObject({ range: r });
    expect(deleteRuleOp('S', 3)).toEqual({ op: 'deleteCfRule', sheet: 'S', ruleId: 3 });
    expect(moveRuleOp('S', 3, 0)).toEqual({ op: 'moveCfRule', sheet: 'S', ruleId: 3, index: 0 });
  });
});

describe('the editor of a rule', () => {
  it('starts every type with what it needs', () => {
    expect(defaultRule('cellIs')).toMatchObject({ operator: 'greaterThan', formulas: [''] });
    expect(defaultRule('top10').rank).toBe(10);
    expect(defaultRule('timePeriod').timePeriod).toBe('today');
    expect(defaultRule('colorScale').colors?.length).toBeGreaterThan(1);
    expect(defaultRule('dataBar').colors).toHaveLength(1);
    expect(defaultRule('iconSet').iconSet).toBe(ICON_SETS[0]?.id);
    expect(defaultRule('duplicateValues').style).toEqual(red);
  });

  it('says what is missing', () => {
    expect(ruleProblem(defaultRule('cellIs'))).toBe('value');
    expect(ruleProblem({ ...defaultRule('cellIs'), formulas: ['1'] })).toBe('');
    expect(
      ruleProblem({ ...defaultRule('cellIs'), operator: 'between', formulas: ['1', ''] }),
    ).toBe('value');
    expect(ruleProblem(defaultRule('expression'))).toBe('formula');
    expect(ruleProblem(defaultRule('containsText'))).toBe('text');
    expect(ruleProblem({ ...defaultRule('top10'), rank: 0 })).toBe('rank');
    expect(ruleProblem({ ...defaultRule('top10'), rank: 101, percent: true })).toBe('rank');
    expect(ruleProblem(defaultRule('top10'))).toBe('');
    expect(ruleProblem({ ...defaultRule('iconSet'), values: [{ type: 'num', value: '' }] })).toBe(
      'threshold',
    );
    expect(ruleProblem(defaultRule('colorScale'))).toBe('');
    expect(ruleProblem(defaultRule('duplicateValues'))).toBe('');
  });

  it('edits only the rules the engine evaluates and the editor can write', () => {
    expect(isEditable(defaultRule('cellIs'))).toBe(true);
    expect(isEditable({ ...defaultRule('cellIs'), unsupported: 'x14' })).toBe(false);
    expect(isEditable({ ...defaultRule('mystery') })).toBe(false);
  });

  it('describes a rule in a few symbols', () => {
    expect(ruleDetail({ ...defaultRule('cellIs'), formulas: ['100'] })).toBe('> 100');
    expect(
      ruleDetail({ ...defaultRule('cellIs'), operator: 'between', formulas: ['1', '9'] }),
    ).toBe('1 ; 9');
    expect(ruleDetail({ ...defaultRule('containsText'), text: 'x' })).toBe('"x"');
    expect(ruleDetail({ ...defaultRule('top10'), rank: 5, percent: true })).toBe('5%');
    expect(ruleDetail({ ...defaultRule('expression'), formulas: ['A1>0'] })).toBe('=A1>0');
    expect(ruleDetail(defaultRule('duplicateValues'))).toBe('');
  });
});

describe('the icons', () => {
  const ctx = () => {
    const calls: string[] = [];
    const target: Record<string, unknown> = {};
    const proxy = new Proxy(target, {
      get: (t, p: string) => (p in t ? t[p] : (...a: unknown[]) => void calls.push(p + a.length)),
      set: (t, p: string, v) => {
        t[p] = v;
        return true;
      },
    });
    return { c: proxy as unknown as CanvasRenderingContext2D, calls };
  };

  it('draws every icon of every set the file format has, and nothing for what it does not', () => {
    for (const s of ICON_SETS) {
      for (let i = 0; i < s.count; i++) {
        const { c, calls } = ctx();
        expect(drawCfIcon(c, s.id, i, 0, 0, 16), s.id + ' ' + i).toBe(true);
        expect(calls.length, s.id + ' ' + i).toBeGreaterThan(0);
      }
      // an index outside the set draws nothing
      expect(drawCfIcon(ctx().c, s.id, s.count, 0, 0, 16)).toBe(false);
    }
    expect(drawCfIcon(ctx().c, '9Mystery', 0, 0, 0, 16)).toBe(false);
    expect(drawCfIcon(ctx().c, '3Nothing', 0, 0, 0, 16)).toBe(false);
  });

  it('saves and restores the context it draws in', () => {
    const { c } = ctx();
    const save = vi.fn();
    const restore = vi.fn();
    (c as unknown as Record<string, unknown>).save = save;
    (c as unknown as Record<string, unknown>).restore = restore;
    drawCfIcon(c, '3Arrows', 2, 0, 0, 16);
    expect(save).toHaveBeenCalledTimes(restore.mock.calls.length);
  });
});
