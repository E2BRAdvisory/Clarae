// The dialogs of conditional formatting (ADR-0080, second wave): the quick rules of the toolbar menu,
// the manager of the rules of a sheet or a selection, and the editor of one rule. Each gathers choices
// (cf.ts builds the rule); the view sends the commands and the engine evaluates and orders the rules.
import { useEffect, useId, useMemo, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Dialog } from '@clarae/ui';
import { api, type SheetModel } from '../app/api';
import { errorMessage } from '../util/errors';
import { dialog } from '../ui/dialogs';
import {
  addRuleOp,
  BAR_COLORS,
  CF_OPERATORS,
  CF_STYLES,
  COLOR_SCALES,
  EDITABLE_TYPES,
  ICON_SETS,
  QUICK_ASK,
  QUICK_STYLED,
  THRESHOLD_TYPES,
  TIME_PERIODS,
  cfStyleOf,
  defaultRule,
  deleteRuleOp,
  hasStyle,
  isEditable,
  iconThresholds,
  moveRuleOp,
  previewOf,
  quickRule,
  ruleDetail,
  ruleProblem,
  updateRuleOp,
  type CfRule,
  type CfStyle,
  type CfValue,
  type QuickKind,
} from './cf';
import { SheetDialog } from './SheetDialogs';
import { parseRange, rangeRef, rectOf, type Rect } from './model';
import type { TryRun } from './NamesDialog';

/** A small square showing the format of a rule or a choice (its colours are the document's own). */
function Swatch({
  fill,
  color,
  label,
}: {
  fill?: string | undefined;
  color?: string | undefined;
  label?: string | undefined;
}) {
  return (
    <span
      className="sheet-cf-swatch"
      aria-hidden="true"
      style={{ background: fill || undefined, color: color || undefined }}
    >
      {label ?? 'Aa'}
    </span>
  );
}

function StyleChoice({ value, onChange }: { value: string; onChange: (id: string) => void }) {
  const { t } = useTranslation();
  return (
    <label className="sheet-field">
      <span>{t('office.sheet.cf.format')}</span>
      <span className="sheet-cf-choice">
        <select
          aria-label={t('office.sheet.cf.format')}
          value={value}
          onChange={(e) => onChange(e.target.value)}
        >
          {CF_STYLES.map((s) => (
            <option key={s.id} value={s.id}>
              {t(`office.sheet.cf.styles.${s.id}`)}
            </option>
          ))}
        </select>
        <Swatch fill={cfStyleOf(value).fill} color={cfStyleOf(value).fontColor} />
      </span>
    </label>
  );
}

// ---- the quick rules ----

export function CfQuickDialog({
  kind,
  onApply,
  onClose,
}: {
  kind: QuickKind;
  onApply: (r: CfRule) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const ask = QUICK_ASK[kind];
  const [a, setA] = useState('');
  const [b, setB] = useState('');
  const [text, setText] = useState('');
  const [period, setPeriod] = useState('today');
  const [n, setN] = useState(kind.endsWith('percent') ? '10' : '10');
  const [styleId, setStyleId] = useState('red');
  const [scale, setScale] = useState(COLOR_SCALES[0]?.id ?? '');
  const [bar, setBar] = useState(BAR_COLORS[0]?.id ?? '');
  const [iconSet, setIconSet] = useState(ICON_SETS[0]?.id ?? '');
  const built = quickRule(kind, {
    a,
    b,
    text,
    period,
    n: Number(n),
    style: cfStyleOf(styleId),
    scale,
    bar,
    iconSet,
  });
  return (
    <SheetDialog
      title={t(`commands.sheet_cf_${kind.replace(/-/g, '_')}`)}
      onClose={onClose}
      onSubmit={() => built && onApply(built)}
      okDisabled={!built}
      testId="sheet-cf-quick-dialog"
    >
      {(ask === 'value' || ask === 'values') && (
        <label className="sheet-field">
          <span>{ask === 'values' ? t('office.sheet.cf.from') : t('office.sheet.cf.value')}</span>
          <input autoFocus value={a} spellCheck={false} onChange={(e) => setA(e.target.value)} />
        </label>
      )}
      {ask === 'values' && (
        <label className="sheet-field">
          <span>{t('office.sheet.cf.to')}</span>
          <input value={b} spellCheck={false} onChange={(e) => setB(e.target.value)} />
        </label>
      )}
      {ask === 'text' && (
        <label className="sheet-field">
          <span>{t('office.sheet.cf.text')}</span>
          <input autoFocus value={text} onChange={(e) => setText(e.target.value)} />
        </label>
      )}
      {ask === 'period' && (
        <label className="sheet-field">
          <span>{t('office.sheet.cf.period')}</span>
          <select value={period} onChange={(e) => setPeriod(e.target.value)}>
            {TIME_PERIODS.map((p) => (
              <option key={p} value={p}>
                {t(`office.sheet.cf.periods.${p}`)}
              </option>
            ))}
          </select>
        </label>
      )}
      {(ask === 'rank' || ask === 'percent') && (
        <label className="sheet-field">
          <span>
            {ask === 'percent' ? t('office.sheet.cf.percent') : t('office.sheet.cf.count')}
          </span>
          <input
            autoFocus
            type="number"
            min={1}
            max={ask === 'percent' ? 100 : 1000}
            value={n}
            onChange={(e) => setN(e.target.value)}
          />
        </label>
      )}
      {QUICK_STYLED(kind) && <StyleChoice value={styleId} onChange={setStyleId} />}
      {kind === 'color-scale' && (
        <label className="sheet-field">
          <span>{t('office.sheet.cf.scale')}</span>
          <span className="sheet-cf-choice">
            <select value={scale} onChange={(e) => setScale(e.target.value)}>
              {COLOR_SCALES.map((s) => (
                <option key={s.id} value={s.id}>
                  {t(`office.sheet.cf.scales.${s.id}`)}
                </option>
              ))}
            </select>
            {(COLOR_SCALES.find((s) => s.id === scale)?.colors ?? []).map((c) => (
              <Swatch key={c} fill={c} label=" " />
            ))}
          </span>
        </label>
      )}
      {kind === 'data-bars' && (
        <label className="sheet-field">
          <span>{t('office.sheet.cf.barColor')}</span>
          <span className="sheet-cf-choice">
            <select value={bar} onChange={(e) => setBar(e.target.value)}>
              {BAR_COLORS.map((c) => (
                <option key={c.id} value={c.id}>
                  {t(`office.sheet.cf.bars.${c.id}`)}
                </option>
              ))}
            </select>
            <Swatch fill={BAR_COLORS.find((c) => c.id === bar)?.color} label=" " />
          </span>
        </label>
      )}
      {kind === 'icon-set' && (
        <label className="sheet-field">
          <span>{t('office.sheet.cf.iconSet')}</span>
          <select value={iconSet} onChange={(e) => setIconSet(e.target.value)}>
            {ICON_SETS.map((s) => (
              <option key={s.id} value={s.id}>
                {t(`office.sheet.cf.iconSets.${s.id}`)}
              </option>
            ))}
          </select>
        </label>
      )}
    </SheetDialog>
  );
}

// ---- the editor of one rule ----

function Thresholds({
  label,
  values,
  onChange,
}: {
  label: string;
  values: readonly CfValue[];
  onChange: (v: CfValue[]) => void;
}) {
  const { t } = useTranslation();
  const set = (i: number, p: Partial<CfValue>): void =>
    onChange(values.map((v, j) => (j === i ? { ...v, ...p } : v)));
  return (
    <fieldset className="sheet-cf-thresholds">
      <legend>{label}</legend>
      {values.map((v, i) => (
        <div className="sheet-cond-row" key={i}>
          <select
            aria-label={t('office.sheet.cf.thresholdType', { n: i + 1 })}
            value={v.type}
            onChange={(e) => set(i, { type: e.target.value })}
          >
            {THRESHOLD_TYPES.map((tt) => (
              <option key={tt} value={tt}>
                {t(`office.sheet.cf.thresholds.${tt}`)}
              </option>
            ))}
          </select>
          <input
            aria-label={t('office.sheet.cf.thresholdValue', { n: i + 1 })}
            value={v.value ?? ''}
            disabled={v.type === 'min' || v.type === 'max'}
            spellCheck={false}
            onChange={(e) => set(i, { value: e.target.value })}
          />
        </div>
      ))}
    </fieldset>
  );
}

function StyleFields({ style, onChange }: { style: CfStyle; onChange: (s: CfStyle) => void }) {
  const { t } = useTranslation();
  const flag = (k: 'bold' | 'italic' | 'underline' | 'strike'): ReactNode => (
    <label className="sheet-check">
      <input
        type="checkbox"
        checked={!!style[k]}
        onChange={(e) => onChange({ ...style, [k]: e.target.checked })}
      />
      <span>{t(`office.sheet.fmt.${k}`)}</span>
    </label>
  );
  return (
    <fieldset className="sheet-cf-style">
      <legend>{t('office.sheet.cf.format')}</legend>
      <label className="sheet-field">
        <span className="sheet-check">
          <input
            type="checkbox"
            checked={!!style.fill}
            onChange={(e) => onChange({ ...style, fill: e.target.checked ? '#ffc7ce' : '' })}
          />
          {t('office.sheet.fmt.fill')}
        </span>
        <input
          type="color"
          className="office-color"
          aria-label={t('office.sheet.fmt.fill')}
          disabled={!style.fill}
          value={style.fill || '#ffc7ce'}
          onChange={(e) => onChange({ ...style, fill: e.target.value })}
        />
      </label>
      <label className="sheet-field">
        <span className="sheet-check">
          <input
            type="checkbox"
            checked={!!style.fontColor}
            onChange={(e) => onChange({ ...style, fontColor: e.target.checked ? '#9c0006' : '' })}
          />
          {t('office.sheet.fmt.fontColor')}
        </span>
        <input
          type="color"
          className="office-color"
          aria-label={t('office.sheet.fmt.fontColor')}
          disabled={!style.fontColor}
          value={style.fontColor || '#9c0006'}
          onChange={(e) => onChange({ ...style, fontColor: e.target.value })}
        />
      </label>
      <div className="sheet-cf-flags">
        {flag('bold')}
        {flag('italic')}
        {flag('underline')}
        {flag('strike')}
      </div>
    </fieldset>
  );
}

export function CfRuleEditor({
  initial,
  range,
  onApply,
  onClose,
}: {
  /** The rule being changed; null for a new one. */
  initial: CfRule | null;
  /** The cells the rule applies to (the selection for a new rule). */
  range: Rect;
  onApply: (r: CfRule, range: Rect) => Promise<string | null>;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [rule, setRule] = useState<CfRule>(initial ?? defaultRule('cellIs'));
  const [rangeText, setRangeText] = useState(rangeRef(range));
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const target = parseRange(rangeText);
  const problem = ruleProblem(rule);
  const set = (p: Partial<CfRule>): void => {
    setRule((r) => ({ ...r, ...p }));
    setError('');
  };
  const f = rule.formulas ?? [];
  const setFormula = (i: number, v: string): void => {
    const next = [...f];
    next[i] = v;
    set({ formulas: next });
  };
  const changeType = (type: string): void =>
    setRule((r) => ({
      ...defaultRule(type, r.style ?? cfStyleOf('red')),
      ...(r.stopIfTrue ? { stopIfTrue: true } : {}),
    }));
  const scalePoints = rule.colors?.length ?? 0;
  const iconCount = ICON_SETS.find((s) => s.id === rule.iconSet)?.count ?? 3;

  const submit = async (): Promise<void> => {
    if (busy || !target) return;
    setBusy(true);
    const e = await onApply(rule, target);
    setBusy(false);
    if (e) setError(e);
  };

  return (
    <SheetDialog
      title={initial ? t('office.sheet.cf.editRule') : t('office.sheet.cf.newRule')}
      onClose={onClose}
      onSubmit={() => void submit()}
      okDisabled={!target || problem !== '' || busy}
      testId="sheet-cf-rule-editor"
    >
      <label className="sheet-field">
        <span>{t('office.sheet.cf.type')}</span>
        <select value={rule.type} onChange={(e) => changeType(e.target.value)}>
          {EDITABLE_TYPES.map((ty) => (
            <option key={ty} value={ty}>
              {t(`office.sheet.cf.types.${ty}`)}
            </option>
          ))}
        </select>
      </label>
      <label className="sheet-field">
        <span>{t('office.sheet.cf.appliesTo')}</span>
        <input
          value={rangeText}
          spellCheck={false}
          aria-invalid={!target}
          onChange={(e) => setRangeText(e.target.value)}
        />
      </label>
      {rule.type === 'cellIs' && (
        <>
          <label className="sheet-field">
            <span>{t('office.sheet.cf.operator')}</span>
            <select
              value={rule.operator ?? 'greaterThan'}
              onChange={(e) => set({ operator: e.target.value })}
            >
              {CF_OPERATORS.map((o) => (
                <option key={o.id} value={o.id}>
                  {t(`office.sheet.validation.operators.${o.id}`)}
                </option>
              ))}
            </select>
          </label>
          <label className="sheet-field">
            <span>{t('office.sheet.cf.value')}</span>
            <input
              value={f[0] ?? ''}
              spellCheck={false}
              onChange={(e) => setFormula(0, e.target.value)}
            />
          </label>
          {(rule.operator === 'between' || rule.operator === 'notBetween') && (
            <label className="sheet-field">
              <span>{t('office.sheet.cf.to')}</span>
              <input
                value={f[1] ?? ''}
                spellCheck={false}
                onChange={(e) => setFormula(1, e.target.value)}
              />
            </label>
          )}
        </>
      )}
      {rule.type === 'expression' && (
        <label className="sheet-field">
          <span>{t('office.sheet.cf.formula')}</span>
          <input
            className="sheet-code"
            value={f[0] ?? ''}
            spellCheck={false}
            onChange={(e) => setFormula(0, e.target.value)}
          />
        </label>
      )}
      {['containsText', 'notContainsText', 'beginsWith', 'endsWith'].includes(rule.type) && (
        <label className="sheet-field">
          <span>{t('office.sheet.cf.text')}</span>
          <input value={rule.text ?? ''} onChange={(e) => set({ text: e.target.value })} />
        </label>
      )}
      {rule.type === 'top10' && (
        <>
          <label className="sheet-field">
            <span>{t('office.sheet.cf.count')}</span>
            <input
              type="number"
              min={1}
              value={rule.rank ?? 10}
              onChange={(e) => set({ rank: Number(e.target.value) })}
            />
          </label>
          <label className="sheet-check">
            <input
              type="checkbox"
              checked={!!rule.percent}
              onChange={(e) => set({ percent: e.target.checked })}
            />
            <span>{t('office.sheet.cf.asPercent')}</span>
          </label>
          <label className="sheet-check">
            <input
              type="checkbox"
              checked={!!rule.bottom}
              onChange={(e) => set({ bottom: e.target.checked })}
            />
            <span>{t('office.sheet.cf.bottom')}</span>
          </label>
        </>
      )}
      {rule.type === 'aboveAverage' && (
        <>
          <label className="sheet-check">
            <input
              type="checkbox"
              checked={!!rule.below}
              onChange={(e) => set({ below: e.target.checked })}
            />
            <span>{t('office.sheet.cf.below')}</span>
          </label>
          <label className="sheet-check">
            <input
              type="checkbox"
              checked={!!rule.equalAverage}
              onChange={(e) => set({ equalAverage: e.target.checked })}
            />
            <span>{t('office.sheet.cf.equalAverage')}</span>
          </label>
        </>
      )}
      {rule.type === 'timePeriod' && (
        <label className="sheet-field">
          <span>{t('office.sheet.cf.period')}</span>
          <select
            value={rule.timePeriod ?? 'today'}
            onChange={(e) => set({ timePeriod: e.target.value })}
          >
            {TIME_PERIODS.map((p) => (
              <option key={p} value={p}>
                {t(`office.sheet.cf.periods.${p}`)}
              </option>
            ))}
          </select>
        </label>
      )}
      {rule.type === 'colorScale' && (
        <>
          <label className="sheet-field">
            <span>{t('office.sheet.cf.points')}</span>
            <select
              value={scalePoints}
              onChange={(e) => {
                const three = e.target.value === '3';
                const colors = [...(rule.colors ?? [])];
                if (three && colors.length === 2) colors.splice(1, 0, '#ffeb84');
                if (!three && colors.length === 3) colors.splice(1, 1);
                set({
                  colors,
                  values: three
                    ? [{ type: 'min' }, { type: 'percentile', value: '50' }, { type: 'max' }]
                    : [{ type: 'min' }, { type: 'max' }],
                });
              }}
            >
              <option value={2}>{t('office.sheet.cf.twoColors')}</option>
              <option value={3}>{t('office.sheet.cf.threeColors')}</option>
            </select>
          </label>
          <Thresholds
            label={t('office.sheet.cf.thresholdsLabel')}
            values={rule.values ?? []}
            onChange={(values) => set({ values })}
          />
          <div className="sheet-cf-colors">
            {(rule.colors ?? []).map((c, i) => (
              <input
                key={i}
                type="color"
                className="office-color"
                aria-label={t('office.sheet.cf.colorN', { n: i + 1 })}
                value={c}
                onChange={(e) =>
                  set({ colors: (rule.colors ?? []).map((x, j) => (j === i ? e.target.value : x)) })
                }
              />
            ))}
          </div>
        </>
      )}
      {rule.type === 'dataBar' && (
        <>
          <label className="sheet-field">
            <span>{t('office.sheet.cf.barColor')}</span>
            <input
              type="color"
              className="office-color"
              aria-label={t('office.sheet.cf.barColor')}
              value={rule.colors?.[0] ?? '#638ec6'}
              onChange={(e) => set({ colors: [e.target.value] })}
            />
          </label>
          <Thresholds
            label={t('office.sheet.cf.thresholdsLabel')}
            values={rule.values ?? []}
            onChange={(values) => set({ values })}
          />
          <label className="sheet-check">
            <input
              type="checkbox"
              checked={!!rule.hideValue}
              onChange={(e) => set({ hideValue: e.target.checked })}
            />
            <span>{t('office.sheet.cf.hideValue')}</span>
          </label>
        </>
      )}
      {rule.type === 'iconSet' && (
        <>
          <label className="sheet-field">
            <span>{t('office.sheet.cf.iconSet')}</span>
            <select
              value={rule.iconSet ?? ''}
              onChange={(e) => {
                const count = ICON_SETS.find((s) => s.id === e.target.value)?.count ?? 3;
                set({ iconSet: e.target.value, values: iconThresholds(count) });
              }}
            >
              {ICON_SETS.map((s) => (
                <option key={s.id} value={s.id}>
                  {t(`office.sheet.cf.iconSets.${s.id}`)}
                </option>
              ))}
            </select>
          </label>
          <Thresholds
            label={t('office.sheet.cf.iconThresholds', { count: iconCount })}
            values={rule.values ?? []}
            onChange={(values) => set({ values })}
          />
          <label className="sheet-check">
            <input
              type="checkbox"
              checked={!!rule.reverse}
              onChange={(e) => set({ reverse: e.target.checked })}
            />
            <span>{t('office.sheet.cf.reverse')}</span>
          </label>
          <label className="sheet-check">
            <input
              type="checkbox"
              checked={!!rule.hideValue}
              onChange={(e) => set({ hideValue: e.target.checked })}
            />
            <span>{t('office.sheet.cf.hideValue')}</span>
          </label>
        </>
      )}
      {hasStyle(rule.type) && (
        <StyleFields style={rule.style ?? {}} onChange={(style) => set({ style })} />
      )}
      <label className="sheet-check">
        <input
          type="checkbox"
          checked={!!rule.stopIfTrue}
          onChange={(e) => set({ stopIfTrue: e.target.checked })}
        />
        <span>{t('office.sheet.cf.stopIfTrue')}</span>
      </label>
      {problem !== '' && (
        <p className="sheet-hint muted" role="status">
          {t(`office.sheet.cf.problem.${problem}`)}
        </p>
      )}
      {error !== '' && (
        <p className="sheet-error" role="alert">
          {error}
        </p>
      )}
    </SheetDialog>
  );
}

// ---- the manager ----

type Scope = 'sheet' | 'selection';

export function CfRulesDialog({
  sid,
  sheet,
  selection,
  readOnly,
  version,
  tryRun,
  onClose,
}: {
  sid: string;
  sheet: string;
  selection: Rect;
  readOnly: boolean;
  /** Changes whenever the document does, so the list is read again (an undo behind the dialog's back). */
  version: number;
  tryRun: TryRun;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [scope, setScope] = useState<Scope>('sheet');
  const [set, setSet] = useState<SheetModel.CfRuleSet>({ rules: [] });
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [picked, setPicked] = useState<number | null>(null);
  const [editor, setEditor] = useState<{ rule: CfRule | null } | null>(null);
  const listId = useId();

  // the list is read again when the document changes (an undo behind the dialog) and after its own commands
  const [tick, setTick] = useState(0);
  const { r1, c1, r2, c2 } = selection;
  useEffect(() => {
    let live = true;
    void Promise.resolve()
      .then(() =>
        api.sheet.cfRules(
          sid,
          sheet,
          // the engine reads a missing range (null) as the whole sheet
          (scope === 'selection' ? { r1, c1, r2, c2 } : null) as SheetModel.Range,
        ),
      )
      .then((s) => {
        if (!live) return;
        setSet({ rules: s.rules ?? [], ...(s.unsupported ? { unsupported: s.unsupported } : {}) });
        setLoading(false);
        setError('');
      })
      .catch((e: unknown) => {
        if (!live) return;
        setLoading(false);
        setError(errorMessage(e));
      });
    return () => {
      live = false;
    };
  }, [sid, sheet, scope, r1, c1, r2, c2, version, tick]);

  const rules = set.rules;
  const current = rules.find((r) => r.id === picked) ?? null;
  const run = async (ops: SheetModel.Op[]): Promise<string | null> => {
    const e = await tryRun(ops);
    if (e) setError(e);
    else setTick((n) => n + 1);
    return e;
  };
  const move = (delta: -1 | 1): void => {
    if (!current) return;
    const at = rules.findIndex((r) => r.id === current.id);
    const to = at + delta;
    const neighbour = rules[to];
    if (!neighbour) return;
    // the position is the priority order of the whole sheet: the neighbour's, not the list's own
    void run([moveRuleOp(sheet, current.id, neighbour.priority - 1)]);
  };
  const remove = async (): Promise<void> => {
    if (!current) return;
    const ok = await dialog.confirm(
      t('office.sheet.cf.deleteRule'),
      t('office.sheet.cf.deleteConfirm'),
      true,
    );
    if (ok) {
      await run([deleteRuleOp(sheet, current.id)]);
      setPicked(null);
    }
  };
  const describe = (r: CfRule): string =>
    [t(`office.sheet.cf.types.${r.type}`, { defaultValue: r.type }), ruleDetail(r)]
      .filter((s) => s !== '')
      .join(' ');
  const rangesOf = (r: CfRule): string =>
    (r.ranges ?? []).map((x) => rangeRef(rectOf(x))).join(', ');
  const editorRange = useMemo(() => {
    const first = editor?.rule?.ranges?.[0];
    return first ? rectOf(first) : selection;
  }, [editor, selection]);

  return (
    <>
      <Dialog
        title={t('commands.sheet_cf_rules')}
        onClose={onClose}
        classNames={{
          backdrop: 'modal-backdrop',
          dialog: 'modal dialog sheet-dialog sheet-cf-dialog',
        }}
        closeOnBackdrop
      >
        <div data-testid="sheet-cf-rules-dialog">
          <label className="sheet-field">
            <span>{t('office.sheet.cf.show')}</span>
            <select value={scope} onChange={(e) => setScope(e.target.value as Scope)}>
              <option value="sheet">{t('office.sheet.cf.scopeSheet')}</option>
              <option value="selection">{t('office.sheet.cf.scopeSelection')}</option>
            </select>
          </label>
          <ul
            id={listId}
            role="listbox"
            aria-label={t('commands.sheet_cf_rules')}
            className="pick-list sheet-cf-list"
          >
            {!loading && rules.length === 0 && (
              <li className="muted">{t('office.sheet.cf.none')}</li>
            )}
            {rules.map((r) => (
              <li
                key={r.id}
                role="option"
                tabIndex={0}
                aria-selected={r.id === picked}
                className={r.id === picked ? 'active' : undefined}
                data-rule-type={r.type}
                onClick={() => setPicked(r.id)}
                onDoubleClick={() => !readOnly && isEditable(r) && setEditor({ rule: r })}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' || e.key === ' ') {
                    e.preventDefault();
                    setPicked(r.id);
                  }
                }}
              >
                <Swatch {...previewOf(r)} />
                <span>{describe(r)}</span>
                <span className="muted">{rangesOf(r)}</span>
                {r.stopIfTrue && <span className="muted">{t('office.sheet.cf.stopShort')}</span>}
                {r.unsupported && (
                  <span className="sheet-warn" title={r.unsupported}>
                    {t('office.sheet.cf.unsupported')}
                  </span>
                )}
                {r.extension && !r.unsupported && (
                  <span className="muted">{t('office.sheet.cf.extension')}</span>
                )}
              </li>
            ))}
          </ul>
          {!!set.unsupported && (
            <p className="sheet-hint muted" role="status">
              {t('office.sheet.cf.hiddenUnsupported', { count: set.unsupported })}
            </p>
          )}
          {current && (
            <label className="sheet-check">
              <input
                type="checkbox"
                checked={!!current.stopIfTrue}
                disabled={readOnly || !isEditable(current)}
                onChange={(e) =>
                  void run([
                    updateRuleOp(sheet, current.id, { ...current, stopIfTrue: e.target.checked }),
                  ])
                }
              />
              <span>{t('office.sheet.cf.stopIfTrue')}</span>
            </label>
          )}
          {error !== '' && (
            <p className="sheet-error" role="alert">
              {error}
            </p>
          )}
          <div className="actions">
            <button type="button" disabled={readOnly} onClick={() => setEditor({ rule: null })}>
              {t('office.sheet.cf.newRule')}
            </button>
            <button
              type="button"
              disabled={readOnly || !current || !isEditable(current)}
              onClick={() => current && setEditor({ rule: current })}
            >
              {t('office.sheet.cf.editRule')}
            </button>
            <button type="button" disabled={readOnly || !current} onClick={() => void remove()}>
              {t('office.sheet.cf.deleteRule')}
            </button>
            <button
              type="button"
              aria-label={t('office.sheet.cf.moveUp')}
              title={t('office.sheet.cf.moveUp')}
              disabled={readOnly || !current || rules[0]?.id === current.id}
              onClick={() => move(-1)}
            >
              ↑
            </button>
            <button
              type="button"
              aria-label={t('office.sheet.cf.moveDown')}
              title={t('office.sheet.cf.moveDown')}
              disabled={readOnly || !current || rules[rules.length - 1]?.id === current.id}
              onClick={() => move(1)}
            >
              ↓
            </button>
            <button type="button" className="primary" onClick={onClose}>
              {t('common.close')}
            </button>
          </div>
        </div>
      </Dialog>
      {editor && (
        <CfRuleEditor
          initial={editor.rule}
          range={editorRange}
          onApply={async (rule, range) => {
            const old = editor.rule;
            const e = await run([
              old ? updateRuleOp(sheet, old.id, rule, range) : addRuleOp(sheet, range, rule),
            ]);
            if (!e) setEditor(null);
            return e;
          }}
          onClose={() => setEditor(null)}
        />
      )}
    </>
  );
}
