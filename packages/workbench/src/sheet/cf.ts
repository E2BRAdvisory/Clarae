// Conditional formatting (ADR-0080, second wave): the quick rules of the toolbar menu, the choices of the
// rule editor, and the words that describe a rule. The engine evaluates the rules (the cells come with
// `cf`) and owns their order; this builds its commands (addCfRule, updateCfRule, deleteCfRule,
// moveCfRule) from what the user chose. Nothing here touches React.
import type { SheetModel } from '../app/api';
import type { Rect } from './model';

type Op = SheetModel.Op;
export type CfRule = SheetModel.CfRuleDTO;
export type CfStyle = SheetModel.CfStyleDTO;
export type CfValue = SheetModel.CfValueDTO;

const mkOp = (o: Partial<Op> & { op: string }): Op => o;

/** A new rule: the ids the engine gives when it reads the list mean nothing to a command. */
const rule = (r: Omit<CfRule, 'id' | 'priority'>): CfRule => ({ id: 0, priority: 0, ...r });

/** The ready-made formats of the quick rules ("light red fill with dark red text" and friends). */
export const CF_STYLES = [
  { id: 'red', fill: '#ffc7ce', fontColor: '#9c0006' },
  { id: 'yellow', fill: '#ffeb9c', fontColor: '#9c5700' },
  { id: 'green', fill: '#c6efce', fontColor: '#006100' },
  { id: 'redFill', fill: '#ffc7ce' },
  { id: 'redText', fontColor: '#9c0006' },
  { id: 'bold', bold: true },
] as const satisfies readonly ({ id: string } & CfStyle)[];
export type CfStyleId = (typeof CF_STYLES)[number]['id'];

export const cfStyleOf = (id: string): CfStyle => {
  const found = CF_STYLES.find((s) => s.id === id) ?? CF_STYLES[0];
  // the format without the id of its preset
  return Object.fromEntries(Object.entries(found).filter(([k]) => k !== 'id'));
};

export const TIME_PERIODS = [
  'yesterday',
  'today',
  'tomorrow',
  'last7Days',
  'lastWeek',
  'thisWeek',
  'nextWeek',
  'lastMonth',
  'thisMonth',
  'nextMonth',
] as const;

/** The operators of a "cell value" rule, with the symbol the list shows. */
export const CF_OPERATORS = [
  { id: 'greaterThan', symbol: '>' },
  { id: 'lessThan', symbol: '<' },
  { id: 'greaterThanOrEqual', symbol: '>=' },
  { id: 'lessThanOrEqual', symbol: '<=' },
  { id: 'equal', symbol: '=' },
  { id: 'notEqual', symbol: '<>' },
  { id: 'between', symbol: '' },
  { id: 'notBetween', symbol: '' },
] as const;

/** The scales of colour: the colours from the lowest to the highest value. */
export const COLOR_SCALES: readonly { id: string; colors: readonly string[] }[] = [
  { id: 'greenYellowRed', colors: ['#63be7b', '#ffeb84', '#f8696b'] },
  { id: 'redYellowGreen', colors: ['#f8696b', '#ffeb84', '#63be7b'] },
  { id: 'blueWhiteRed', colors: ['#5a8ac6', '#fcfcff', '#f8696b'] },
  { id: 'redWhiteBlue', colors: ['#f8696b', '#fcfcff', '#5a8ac6'] },
  { id: 'whiteGreen', colors: ['#fcfcff', '#63be7b'] },
  { id: 'whiteRed', colors: ['#fcfcff', '#f8696b'] },
];

/** The bar colours. */
export const BAR_COLORS: readonly { id: string; color: string }[] = [
  { id: 'blue', color: '#638ec6' },
  { id: 'green', color: '#63c384' },
  { id: 'red', color: '#ff555a' },
  { id: 'orange', color: '#ffb628' },
  { id: 'purple', color: '#d6007b' },
];

/** The icon sets of the file format, in the order the menu lists them (icons.ts draws them). */
export const ICON_SETS: readonly { id: string; count: number }[] = [
  { id: '3Arrows', count: 3 },
  { id: '3ArrowsGray', count: 3 },
  { id: '3Triangles', count: 3 },
  { id: '3TrafficLights1', count: 3 },
  { id: '3TrafficLights2', count: 3 },
  { id: '3Signs', count: 3 },
  { id: '3Symbols', count: 3 },
  { id: '3Symbols2', count: 3 },
  { id: '3Flags', count: 3 },
  { id: '3Stars', count: 3 },
  { id: '4Arrows', count: 4 },
  { id: '4ArrowsGray', count: 4 },
  { id: '4RedToBlack', count: 4 },
  { id: '4Rating', count: 4 },
  { id: '4TrafficLights', count: 4 },
  { id: '5Arrows', count: 5 },
  { id: '5ArrowsGray', count: 5 },
  { id: '5Rating', count: 5 },
  { id: '5Quarters', count: 5 },
  { id: '5Boxes', count: 5 },
];

/** The quick rules, by the id of their command (sheet:cf-<id>). */
export type QuickKind =
  | 'greater'
  | 'less'
  | 'between'
  | 'equal'
  | 'text'
  | 'date'
  | 'duplicates'
  | 'top'
  | 'bottom'
  | 'top-percent'
  | 'bottom-percent'
  | 'above-average'
  | 'below-average'
  | 'data-bars'
  | 'color-scale'
  | 'icon-set';

export const QUICK_KINDS: readonly QuickKind[] = [
  'greater',
  'less',
  'between',
  'equal',
  'text',
  'date',
  'duplicates',
  'top',
  'bottom',
  'top-percent',
  'bottom-percent',
  'above-average',
  'below-average',
  'data-bars',
  'color-scale',
  'icon-set',
];

/** What a quick rule asks the user, besides the format. */
export type QuickAsk = 'value' | 'values' | 'text' | 'period' | 'rank' | 'percent' | 'none';

export const QUICK_ASK: Record<QuickKind, QuickAsk> = {
  greater: 'value',
  less: 'value',
  between: 'values',
  equal: 'value',
  text: 'text',
  date: 'period',
  duplicates: 'none',
  top: 'rank',
  bottom: 'rank',
  'top-percent': 'percent',
  'bottom-percent': 'percent',
  'above-average': 'none',
  'below-average': 'none',
  'data-bars': 'none',
  'color-scale': 'none',
  'icon-set': 'none',
};

/** The quick rules that colour with a chosen format (the others have their own look). */
export const QUICK_STYLED = (k: QuickKind): boolean =>
  k !== 'data-bars' && k !== 'color-scale' && k !== 'icon-set';

export interface QuickInput {
  a?: string;
  b?: string;
  text?: string;
  period?: string;
  n?: number;
  style?: CfStyle;
  scale?: string;
  bar?: string;
  iconSet?: string;
}

/** A formula the user typed: no leading "=" (the engine wants none). */
const bare = (f: string | undefined): string => (f ?? '').trim().replace(/^=\s*/, '');

/** The thresholds of an icon set: one per icon, by percent, the lowest at 0. */
export function iconThresholds(count: number): CfValue[] {
  return Array.from({ length: count }, (_, i) => ({
    type: 'percent',
    value: String(Math.round((i * 100) / count)),
  }));
}

/** The rule of a quick command; null when what the user typed cannot make one. */
export function quickRule(kind: QuickKind, i: QuickInput): CfRule | null {
  const style = i.style ?? cfStyleOf('red');
  switch (kind) {
    case 'greater':
    case 'less':
    case 'equal': {
      if (bare(i.a) === '') return null;
      const operator = { greater: 'greaterThan', less: 'lessThan', equal: 'equal' }[kind];
      return rule({ type: 'cellIs', operator, formulas: [bare(i.a)], style });
    }
    case 'between':
      if (bare(i.a) === '' || bare(i.b) === '') return null;
      return rule({ type: 'cellIs', operator: 'between', formulas: [bare(i.a), bare(i.b)], style });
    case 'text':
      return (i.text ?? '') === ''
        ? null
        : rule({ type: 'containsText', text: i.text ?? '', style });
    case 'date':
      return rule({ type: 'timePeriod', timePeriod: i.period ?? 'today', style });
    case 'duplicates':
      return rule({ type: 'duplicateValues', style });
    case 'top':
    case 'bottom':
    case 'top-percent':
    case 'bottom-percent': {
      const rank = Math.floor(i.n ?? 0);
      const percent = kind.endsWith('percent');
      if (!(rank >= 1) || rank > (percent ? 100 : 1000)) return null;
      return rule({
        type: 'top10',
        rank,
        ...(kind.endsWith('percent') ? { percent: true } : {}),
        ...(kind.startsWith('bottom') ? { bottom: true } : {}),
        style,
      });
    }
    case 'above-average':
      return rule({ type: 'aboveAverage', style });
    case 'below-average':
      return rule({ type: 'aboveAverage', below: true, style });
    case 'data-bars': {
      const color =
        BAR_COLORS.find((b) => b.id === i.bar)?.color ?? BAR_COLORS[0]?.color ?? '#638ec6';
      return rule({
        type: 'dataBar',
        values: [{ type: 'min' }, { type: 'max' }],
        colors: [color],
        minLength: 10,
        maxLength: 90,
      });
    }
    case 'color-scale': {
      const scale = COLOR_SCALES.find((s) => s.id === i.scale) ?? COLOR_SCALES[0];
      if (!scale) return null;
      const values: CfValue[] =
        scale.colors.length === 3
          ? [{ type: 'min' }, { type: 'percentile', value: '50' }, { type: 'max' }]
          : [{ type: 'min' }, { type: 'max' }];
      return rule({ type: 'colorScale', values, colors: [...scale.colors] });
    }
    case 'icon-set': {
      const set = ICON_SETS.find((s) => s.id === i.iconSet) ?? ICON_SETS[0];
      if (!set) return null;
      return rule({ type: 'iconSet', iconSet: set.id, values: iconThresholds(set.count) });
    }
  }
}

export const addRuleOp = (sheet: string, range: Rect, r: CfRule): Op =>
  mkOp({ op: 'addCfRule', sheet, range, cfRule: r });

export const updateRuleOp = (sheet: string, ruleId: number, r: CfRule, range?: Rect): Op =>
  mkOp({ op: 'updateCfRule', sheet, ruleId, cfRule: r, ...(range ? { range } : {}) });

export const deleteRuleOp = (sheet: string, ruleId: number): Op =>
  mkOp({ op: 'deleteCfRule', sheet, ruleId });

export const moveRuleOp = (sheet: string, ruleId: number, index: number): Op =>
  mkOp({ op: 'moveCfRule', sheet, ruleId, index });

/** The types the rule editor can write; a rule of another type is listed and kept, not edited. */
export const EDITABLE_TYPES = [
  'cellIs',
  'expression',
  'top10',
  'aboveAverage',
  'duplicateValues',
  'uniqueValues',
  'containsText',
  'notContainsText',
  'beginsWith',
  'endsWith',
  'containsBlanks',
  'notContainsBlanks',
  'containsErrors',
  'notContainsErrors',
  'timePeriod',
  'colorScale',
  'dataBar',
  'iconSet',
] as const;

export const isEditable = (r: CfRule): boolean =>
  !r.unsupported && (EDITABLE_TYPES as readonly string[]).includes(r.type);

/** Types that colour with a format (a style), as against the scales, bars and icons. */
export const hasStyle = (type: string): boolean =>
  type !== 'colorScale' && type !== 'dataBar' && type !== 'iconSet';

/** A short, language-free summary of what a rule tests, to follow its translated type name. */
export function ruleDetail(r: CfRule): string {
  const f = r.formulas ?? [];
  switch (r.type) {
    case 'cellIs': {
      const op = CF_OPERATORS.find((o) => o.id === r.operator);
      if (r.operator === 'between' || r.operator === 'notBetween') return f.join(' ; ');
      return (op?.symbol ?? '') + ' ' + (f[0] ?? '');
    }
    case 'expression':
      return '=' + (f[0] ?? '');
    case 'containsText':
    case 'notContainsText':
    case 'beginsWith':
    case 'endsWith':
      return '"' + (r.text ?? '') + '"';
    case 'top10':
      return String(r.rank ?? 10) + (r.percent ? '%' : '');
    case 'iconSet':
      return r.iconSet ?? '';
    default:
      return '';
  }
}

/** The format of a rule as a CSS-free preview: its fill and its text colour. */
export const previewOf = (r: CfRule): { fill: string; color: string } => ({
  fill: r.style?.fill ?? '',
  color: r.style?.fontColor ?? '',
});

/** The thresholds a rule type is offered with. */
export const THRESHOLD_TYPES = ['min', 'max', 'num', 'percent', 'percentile', 'formula'] as const;

/** A new rule of a type, with the choices of the editor already filled in. */
export function defaultRule(type: string, style: CfStyle = cfStyleOf('red')): CfRule {
  switch (type) {
    case 'cellIs':
      return rule({ type, operator: 'greaterThan', formulas: [''], style });
    case 'expression':
      return rule({ type, formulas: [''], style });
    case 'top10':
      return rule({ type, rank: 10, style });
    case 'containsText':
    case 'notContainsText':
    case 'beginsWith':
    case 'endsWith':
      return rule({ type, text: '', style });
    case 'timePeriod':
      return rule({ type, timePeriod: 'today', style });
    case 'colorScale':
      return quickRule('color-scale', {}) ?? rule({ type, style });
    case 'dataBar':
      return quickRule('data-bars', {}) ?? rule({ type, style });
    case 'iconSet':
      return quickRule('icon-set', {}) ?? rule({ type, style });
    default:
      return rule({ type, style });
  }
}

/** What is missing from a rule, as a key of office.sheet.cf.problem; '' when it can be sent. */
export function ruleProblem(r: CfRule): '' | 'value' | 'text' | 'formula' | 'rank' | 'threshold' {
  const f = (r.formulas ?? []).map((x) => x.trim());
  switch (r.type) {
    case 'cellIs':
      return f[0] === '' || f[0] === undefined
        ? 'value'
        : (r.operator === 'between' || r.operator === 'notBetween') && !f[1]
          ? 'value'
          : '';
    case 'expression':
      return f[0] ? '' : 'formula';
    case 'containsText':
    case 'notContainsText':
    case 'beginsWith':
    case 'endsWith':
      return (r.text ?? '') === '' ? 'text' : '';
    case 'top10':
      return (r.rank ?? 0) >= 1 && (r.rank ?? 0) <= (r.percent ? 100 : 1000) ? '' : 'rank';
    case 'colorScale':
    case 'dataBar':
    case 'iconSet':
      return (r.values ?? []).every(
        (v) => ['min', 'max'].includes(v.type) || (v.value ?? '').trim() !== '',
      )
        ? ''
        : 'threshold';
    default:
      return '';
  }
}
