// The dialogs of the spreadsheet (ADR-0080): Format Cells, Sort, Remove Duplicates, Insert Function and
// the conditions of a filter. Each one gathers choices and gives them back; the view sends the
// commands (actions.ts, data.ts). They are the workbench's Dialog (focus, Escape, labelling), and the
// texts are the translations of office.sheet.
import {
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
} from 'react';
import { useTranslation } from 'react-i18next';
import { Dialog } from '@clarae/ui';
import {
  COND_OPS,
  COND_WITHOUT_VALUE,
  condsOf,
  type Cond,
  type CondOp,
  type Criterion,
} from './data';
import {
  BORDER_PRESETS,
  BORDER_STYLES,
  FONT_FAMILIES,
  NUM_FMT_IDS,
  decimalsOf,
  hexOf,
  inputColor,
  presetCode,
  presetOf,
  withDecimals,
  type BorderPreset,
  type FormatState,
  type NumFmtId,
  type StylePatch,
} from './format';
import { colName, refOf, type Rect } from './model';
import { helpFor, type FuncInfo } from './signature';

const CLASSES = { backdrop: 'modal-backdrop', dialog: 'modal dialog sheet-dialog' };

export function SheetDialog({
  title,
  onClose,
  onSubmit,
  okLabel,
  okDisabled,
  testId,
  extraActions,
  children,
}: {
  title: string;
  onClose: () => void;
  onSubmit: () => void;
  okLabel?: string;
  okDisabled?: boolean;
  testId: string;
  /** Buttons that go before Cancel (a "Clear all"). */
  extraActions?: ReactNode;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  return (
    <Dialog title={title} onClose={onClose} classNames={CLASSES} closeOnBackdrop>
      <form
        data-testid={testId}
        noValidate
        onSubmit={(e) => {
          e.preventDefault();
          if (!okDisabled) onSubmit();
        }}
      >
        {children}
        <div className="actions">
          {extraActions}
          <button type="button" onClick={onClose}>
            {t('common.cancel')}
          </button>
          <button type="submit" className="primary" disabled={okDisabled}>
            {okLabel ?? t('common.ok')}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

// ---- Format Cells ----

type FormatTab = 'number' | 'alignment' | 'font' | 'border' | 'fill';
const TABS: readonly FormatTab[] = ['number', 'alignment', 'font', 'border', 'fill'];

export interface BorderChoice {
  preset: BorderPreset;
  style: string;
  color: string;
}

export function FormatCellsDialog({
  state,
  lang,
  onApply,
  onClose,
}: {
  state: FormatState;
  lang: 'it' | 'en';
  onApply: (patch: StylePatch, border: BorderChoice | null) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [tab, setTab] = useState<FormatTab>('number');
  const [code, setCode] = useState(state.numFmt);
  const [hAlign, setHAlign] = useState<string>(state.hAlign);
  const [vAlign, setVAlign] = useState<string>(state.vAlign);
  const [wrap, setWrap] = useState(state.wrap);
  const [indent, setIndent] = useState(state.indent);
  const [fontName, setFontName] = useState(state.fontName);
  const [fontSize, setFontSize] = useState(String(state.fontSize));
  const [bold, setBold] = useState(state.bold);
  const [italic, setItalic] = useState(state.italic);
  const [underline, setUnderline] = useState(state.underline);
  const [strike, setStrike] = useState(state.strike);
  const [fontAuto, setFontAuto] = useState(state.fontColor === '');
  const [fontColor, setFontColor] = useState(inputColor(state.fontColor));
  const [noFill, setNoFill] = useState(state.fill === '');
  const [fill, setFill] = useState(inputColor(state.fill, 'ffffff'));
  const [border, setBorder] = useState<BorderPreset | null>(null);
  const [borderStyle, setBorderStyle] = useState<string>('thin');
  const [borderColor, setBorderColor] = useState('#000000');
  const tabIds = useId();

  const preset = presetOf(code);
  const decimalsUsed =
    preset === 'number' || preset === 'currency' || preset === 'percent' || preset === 'scientific';

  const submit = (): void => {
    const p: StylePatch = {};
    if (code !== state.numFmt && code.trim() !== '') p.NumFmt = code.trim();
    if (hAlign !== state.hAlign) p.HAlign = hAlign;
    if (vAlign !== state.vAlign) p.VAlign = vAlign;
    if (wrap !== state.wrap) p.Wrap = wrap;
    if (indent !== state.indent) p.Indent = indent;
    if (fontName !== state.fontName && fontName.trim() !== '') p.FontName = fontName.trim();
    const size = Number(fontSize);
    if (size !== state.fontSize && size >= 1 && size < 410) p.FontSize = size;
    if (bold !== state.bold) p.Bold = bold;
    if (italic !== state.italic) p.Italic = italic;
    if (underline !== state.underline) p.Underline = underline;
    if (strike !== state.strike) p.Strike = strike;
    if (fontAuto) {
      if (state.fontColor !== '') p.FontColor = '';
    } else if (hexOf(fontColor).toUpperCase() !== '#' + state.fontColor)
      p.FontColor = hexOf(fontColor);
    if (noFill) {
      if (state.fill !== '') p.Fill = '';
    } else if (hexOf(fill).toUpperCase() !== '#' + state.fill) p.Fill = hexOf(fill);
    onApply(p, border ? { preset: border, style: borderStyle, color: borderColor } : null);
  };

  const onTabKey = (e: KeyboardEvent<HTMLButtonElement>): void => {
    const d = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
    if (!d) return;
    e.preventDefault();
    const next = TABS[(TABS.indexOf(tab) + d + TABS.length) % TABS.length] ?? 'number';
    setTab(next);
    document.getElementById(tabIds + next)?.focus();
  };

  const field = (label: string, control: ReactNode) => (
    <label className="sheet-field">
      <span>{label}</span>
      {control}
    </label>
  );

  return (
    <SheetDialog
      title={t('office.sheet.fmt.dialogTitle')}
      onClose={onClose}
      onSubmit={submit}
      testId="sheet-format-dialog"
    >
      <div
        role="tablist"
        className="sheet-dialog-tabs"
        aria-label={t('office.sheet.fmt.dialogTitle')}
      >
        {TABS.map((id) => (
          <button
            key={id}
            id={tabIds + id}
            type="button"
            role="tab"
            aria-selected={tab === id}
            aria-controls={tabIds + 'panel'}
            tabIndex={tab === id ? 0 : -1}
            className={'sheet-tab' + (tab === id ? ' active' : '')}
            onClick={() => setTab(id)}
            onKeyDown={onTabKey}
          >
            {t(`office.sheet.fmt.tab.${id}`)}
          </button>
        ))}
      </div>
      <div
        role="tabpanel"
        id={tabIds + 'panel'}
        aria-labelledby={tabIds + tab}
        className="sheet-dialog-panel"
      >
        {tab === 'number' && (
          <>
            {field(
              t('office.sheet.fmt.category'),
              <select
                value={preset}
                onChange={(e) => {
                  const v = e.target.value;
                  if (v !== 'custom') setCode(presetCode(v as NumFmtId, lang));
                }}
              >
                {NUM_FMT_IDS.map((id) => (
                  <option key={id} value={id}>
                    {t(`office.sheet.fmt.numfmt.${id}`)}
                  </option>
                ))}
                <option value="custom">{t('office.sheet.fmt.numfmt.custom')}</option>
              </select>,
            )}
            {decimalsUsed &&
              field(
                t('office.sheet.fmt.decimals'),
                <input
                  type="number"
                  min={0}
                  max={30}
                  value={decimalsOf(code)}
                  onChange={(e) =>
                    setCode(
                      withDecimals(code, Math.max(0, Math.min(30, Number(e.target.value) || 0))),
                    )
                  }
                />,
              )}
            {field(
              t('office.sheet.fmt.code'),
              <input
                className="sheet-code"
                value={code}
                spellCheck={false}
                autoComplete="off"
                onChange={(e) => setCode(e.target.value)}
              />,
            )}
            <p className="muted sheet-hint">{t('office.sheet.fmt.codeHint')}</p>
          </>
        )}
        {tab === 'alignment' && (
          <>
            {field(
              t('office.sheet.fmt.horizontal'),
              <select value={hAlign} onChange={(e) => setHAlign(e.target.value)}>
                {['general', 'left', 'center', 'right'].map((v) => (
                  <option key={v} value={v}>
                    {t(`office.sheet.fmt.halign.${v}`)}
                  </option>
                ))}
              </select>,
            )}
            {field(
              t('office.sheet.fmt.vAlign'),
              <select value={vAlign} onChange={(e) => setVAlign(e.target.value)}>
                {['top', 'center', 'bottom'].map((v) => (
                  <option key={v} value={v}>
                    {t(`office.sheet.fmt.valign.${v}`)}
                  </option>
                ))}
              </select>,
            )}
            {field(
              t('office.sheet.fmt.indent'),
              <input
                type="number"
                min={0}
                max={15}
                value={indent}
                onChange={(e) => setIndent(Math.max(0, Math.min(15, Number(e.target.value) || 0)))}
              />,
            )}
            <label className="sheet-check">
              <input type="checkbox" checked={wrap} onChange={(e) => setWrap(e.target.checked)} />
              <span>{t('office.sheet.fmt.wrap')}</span>
            </label>
          </>
        )}
        {tab === 'font' && (
          <>
            {field(
              t('office.sheet.fmt.fontName'),
              <>
                <input
                  list={tabIds + 'fonts'}
                  value={fontName}
                  spellCheck={false}
                  onChange={(e) => setFontName(e.target.value)}
                />
                <datalist id={tabIds + 'fonts'}>
                  {FONT_FAMILIES.map((f) => (
                    <option key={f} value={f} />
                  ))}
                </datalist>
              </>,
            )}
            {field(
              t('office.sheet.fmt.fontSize'),
              <input
                type="number"
                min={1}
                max={409}
                step={0.5}
                value={fontSize}
                onChange={(e) => setFontSize(e.target.value)}
              />,
            )}
            {(
              [
                ['bold', bold, setBold],
                ['italic', italic, setItalic],
                ['underline', underline, setUnderline],
                ['strike', strike, setStrike],
              ] as const
            ).map(([k, v, set]) => (
              <label key={k} className="sheet-check">
                <input type="checkbox" checked={v} onChange={(e) => set(e.target.checked)} />
                <span>{t(`office.sheet.fmt.${k}`)}</span>
              </label>
            ))}
            {field(
              t('office.sheet.fmt.fontColor'),
              <input
                type="color"
                className="office-color"
                value={fontColor}
                disabled={fontAuto}
                onChange={(e) => setFontColor(e.target.value)}
              />,
            )}
            <label className="sheet-check">
              <input
                type="checkbox"
                checked={fontAuto}
                onChange={(e) => setFontAuto(e.target.checked)}
              />
              <span>{t('office.sheet.fmt.automatic')}</span>
            </label>
          </>
        )}
        {tab === 'border' && (
          <>
            <div
              className="sheet-border-presets"
              role="radiogroup"
              aria-label={t('office.sheet.fmt.borders')}
            >
              {BORDER_PRESETS.map((p) => (
                <button
                  key={p}
                  type="button"
                  role="radio"
                  aria-checked={border === p}
                  className="sheet-border-preset"
                  onClick={() => setBorder(border === p ? null : p)}
                >
                  {t(`office.sheet.fmt.border.${p}`)}
                </button>
              ))}
            </div>
            {field(
              t('office.sheet.fmt.borderStyle'),
              <select value={borderStyle} onChange={(e) => setBorderStyle(e.target.value)}>
                {BORDER_STYLES.map((s) => (
                  <option key={s} value={s}>
                    {t(`office.sheet.fmt.borderStyles.${s}`)}
                  </option>
                ))}
              </select>,
            )}
            {field(
              t('office.sheet.fmt.borderColor'),
              <input
                type="color"
                className="office-color"
                value={borderColor}
                onChange={(e) => setBorderColor(e.target.value)}
              />,
            )}
          </>
        )}
        {tab === 'fill' && (
          <>
            {field(
              t('office.sheet.fmt.fill'),
              <input
                type="color"
                className="office-color"
                value={fill}
                disabled={noFill}
                onChange={(e) => setFill(e.target.value)}
              />,
            )}
            <label className="sheet-check">
              <input
                type="checkbox"
                checked={noFill}
                onChange={(e) => setNoFill(e.target.checked)}
              />
              <span>{t('office.sheet.fmt.noFill')}</span>
            </label>
          </>
        )}
      </div>
    </SheetDialog>
  );
}

// ---- Sort ----

export interface SortChoice {
  hasHeader: boolean;
  orientation: 'rows' | 'columns';
  keys: { index: number; desc: boolean }[];
}

export function SortDialog({
  range,
  hasHeader: initialHeader,
  headerText,
  onApply,
  onClose,
}: {
  /** The cells to sort. */
  range: Rect;
  hasHeader: boolean;
  /** The text of a cell of the first row, for naming a column. */
  headerText: (col: number) => string;
  onApply: (c: SortChoice) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [hasHeader, setHasHeader] = useState(initialHeader);
  const [orientation, setOrientation] = useState<'rows' | 'columns'>('rows');
  const [keys, setKeys] = useState<{ index: number; desc: boolean }[]>([
    { index: range.c1, desc: false },
  ]);
  const indexes = useMemo(
    () =>
      orientation === 'rows'
        ? Array.from({ length: range.c2 - range.c1 + 1 }, (_, i) => range.c1 + i)
        : Array.from({ length: range.r2 - range.r1 + 1 }, (_, i) => range.r1 + i),
    [orientation, range],
  );
  const label = (i: number): string => {
    if (orientation === 'columns') return t('office.sheet.sort.row', { n: i + 1 });
    const head = hasHeader ? headerText(i).trim() : '';
    return head !== '' ? head : t('office.sheet.sort.column', { name: colName(i) });
  };
  const switchTo = (o: 'rows' | 'columns'): void => {
    setOrientation(o);
    setKeys([{ index: o === 'rows' ? range.c1 : range.r1, desc: false }]);
  };
  const update = (n: number, patch: Partial<{ index: number; desc: boolean }>): void =>
    setKeys((ks) => ks.map((k, i) => (i === n ? { ...k, ...patch } : k)));
  const taken = new Set(keys.map((k) => k.index));
  const free = indexes.find((i) => !taken.has(i));

  return (
    <SheetDialog
      title={t('commands.sheet_sort')}
      onClose={onClose}
      onSubmit={() => onApply({ hasHeader, orientation, keys })}
      testId="sheet-sort-dialog"
    >
      <label className="sheet-check">
        <input
          type="checkbox"
          checked={hasHeader}
          onChange={(e) => setHasHeader(e.target.checked)}
        />
        <span>{t('office.sheet.sort.header')}</span>
      </label>
      <label className="sheet-field">
        <span>{t('office.sheet.sort.orientation')}</span>
        <select
          value={orientation}
          onChange={(e) => switchTo(e.target.value as 'rows' | 'columns')}
        >
          <option value="rows">{t('office.sheet.sort.byRows')}</option>
          <option value="columns">{t('office.sheet.sort.byColumns')}</option>
        </select>
      </label>
      <ol className="sheet-sort-keys">
        {keys.map((k, n) => (
          <li key={n} className="sheet-sort-key">
            <span>{n === 0 ? t('office.sheet.sort.sortBy') : t('office.sheet.sort.thenBy')}</span>
            <select
              aria-label={t('office.sheet.sort.key', { n: n + 1 })}
              value={k.index}
              onChange={(e) => update(n, { index: Number(e.target.value) })}
            >
              {indexes.map((i) => (
                <option key={i} value={i} disabled={taken.has(i) && i !== k.index}>
                  {label(i)}
                </option>
              ))}
            </select>
            <select
              aria-label={t('office.sheet.sort.order', { n: n + 1 })}
              value={k.desc ? 'desc' : 'asc'}
              onChange={(e) => update(n, { desc: e.target.value === 'desc' })}
            >
              <option value="asc">{t('office.sheet.sort.asc')}</option>
              <option value="desc">{t('office.sheet.sort.desc')}</option>
            </select>
            <button
              type="button"
              disabled={keys.length === 1}
              aria-label={t('office.sheet.sort.removeLevel', { n: n + 1 })}
              onClick={() => setKeys((ks) => ks.filter((_, i) => i !== n))}
            >
              −
            </button>
          </li>
        ))}
      </ol>
      <button
        type="button"
        disabled={free === undefined || keys.length >= 8}
        onClick={() => free !== undefined && setKeys((ks) => [...ks, { index: free, desc: false }])}
      >
        {t('office.sheet.sort.addLevel')}
      </button>
    </SheetDialog>
  );
}

// ---- Remove duplicates ----

export function DuplicatesDialog({
  range,
  hasHeader: initialHeader,
  headerText,
  onApply,
  onClose,
}: {
  range: Rect;
  hasHeader: boolean;
  headerText: (col: number) => string;
  onApply: (hasHeader: boolean, cols: number[]) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const all = useMemo(
    () => Array.from({ length: range.c2 - range.c1 + 1 }, (_, i) => range.c1 + i),
    [range],
  );
  const [hasHeader, setHasHeader] = useState(initialHeader);
  const [chosen, setChosen] = useState<Set<number>>(() => new Set(all));
  const name = (c: number): string => {
    const head = hasHeader ? headerText(c).trim() : '';
    return head !== '' ? head : t('office.sheet.sort.column', { name: colName(c) });
  };
  const toggle = (c: number): void =>
    setChosen((s) => {
      const n = new Set(s);
      if (n.has(c)) n.delete(c);
      else n.add(c);
      return n;
    });
  return (
    <SheetDialog
      title={t('commands.sheet_remove_duplicates')}
      onClose={onClose}
      onSubmit={() =>
        onApply(
          hasHeader,
          all.filter((c) => chosen.has(c)),
        )
      }
      okDisabled={chosen.size === 0}
      testId="sheet-duplicates-dialog"
    >
      <p className="muted">
        {t('office.sheet.dup.hint', {
          range: refOf(range.r1, range.c1) + ':' + refOf(range.r2, range.c2),
        })}
      </p>
      <label className="sheet-check">
        <input
          type="checkbox"
          checked={hasHeader}
          onChange={(e) => setHasHeader(e.target.checked)}
        />
        <span>{t('office.sheet.sort.header')}</span>
      </label>
      <div className="sheet-dup-actions">
        <button type="button" onClick={() => setChosen(new Set(all))}>
          {t('office.sheet.dup.selectAll')}
        </button>
        <button type="button" onClick={() => setChosen(new Set())}>
          {t('office.sheet.dup.selectNone')}
        </button>
      </div>
      <ul className="sheet-dup-cols">
        {all.map((c) => (
          <li key={c}>
            <label className="sheet-check">
              <input type="checkbox" checked={chosen.has(c)} onChange={() => toggle(c)} />
              <span>{name(c)}</span>
            </label>
          </li>
        ))}
      </ul>
    </SheetDialog>
  );
}

// ---- Insert function ----

const CATEGORY_ALL = 'all';

export function FunctionDialog({
  functions,
  error,
  lang,
  onPick,
  onClose,
}: {
  /** The catalog of the engine; null while it is being asked for. */
  functions: readonly FuncInfo[] | null;
  error: string;
  lang: 'it' | 'en';
  onPick: (name: string) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [query, setQuery] = useState('');
  const [category, setCategory] = useState(CATEGORY_ALL);
  const [at, setAt] = useState(0);
  const listId = useId();
  const list = useRef<HTMLUListElement>(null);
  const categories = useMemo(
    () => [...new Set((functions ?? []).map((f) => f.category))].sort(),
    [functions],
  );
  const shown = useMemo(() => {
    const q = query.trim().toUpperCase();
    return (functions ?? []).filter(
      (f) =>
        (category === CATEGORY_ALL || f.category === category) && (q === '' || f.name.includes(q)),
    );
  }, [functions, query, category]);
  const current = shown[Math.min(at, shown.length - 1)];
  const describe = (f: FuncInfo): string => t(`office.sheet.fn.${f.name}`, { defaultValue: '' });
  const sep = lang === 'it' ? '; ' : ', ';
  const signature = (f: FuncInfo): string =>
    f.name +
    '(' +
    helpFor(f, -1)
      .parts.map((p) => (p.optional ? '[' + p.text + ']' : p.text))
      .join(sep) +
    (helpFor(f, -1).variadic ? sep + '…' : '') +
    ')';

  useEffect(() => {
    list.current?.querySelector('[aria-selected="true"]')?.scrollIntoView?.({ block: 'nearest' });
  }, [at, shown]);

  const keys = (e: KeyboardEvent<HTMLDivElement>): void => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      setAt((i) => Math.max(0, Math.min(shown.length - 1, i + (e.key === 'ArrowDown' ? 1 : -1))));
    } else if (e.key === 'Enter' && e.target instanceof HTMLInputElement && current) {
      e.preventDefault();
      onPick(current.name);
    }
  };

  return (
    <Dialog
      title={t('commands.sheet_insert_function')}
      onClose={onClose}
      classNames={CLASSES}
      closeOnBackdrop
    >
      <div data-testid="sheet-function-dialog" onKeyDown={keys}>
        <div className="sheet-function-filters">
          <input
            autoFocus
            role="combobox"
            aria-expanded="true"
            aria-controls={listId}
            aria-activedescendant={current ? listId + '-' + current.name : undefined}
            aria-label={t('office.sheet.fn.search')}
            placeholder={t('office.sheet.fn.search')}
            spellCheck={false}
            autoComplete="off"
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setAt(0);
            }}
          />
          <select
            aria-label={t('office.sheet.fn.category')}
            value={category}
            onChange={(e) => {
              setCategory(e.target.value);
              setAt(0);
            }}
          >
            <option value={CATEGORY_ALL}>{t('office.sheet.fn.all')}</option>
            {categories.map((c) => (
              <option key={c} value={c}>
                {t(`office.sheet.fn.categories.${c}`, { defaultValue: c })}
              </option>
            ))}
          </select>
        </div>
        {error !== '' && (
          <p className="sheet-error" role="alert">
            {error}
          </p>
        )}
        {functions === null && error === '' && <p className="muted">{t('office.loading')}</p>}
        <ul
          ref={list}
          id={listId}
          role="listbox"
          aria-label={t('commands.sheet_insert_function')}
          className="pick-list sheet-function-list"
        >
          {functions !== null && shown.length === 0 && (
            <li className="muted">{t('dialog.nothing')}</li>
          )}
          {shown.map((f, i) => (
            <li
              key={f.name}
              id={listId + '-' + f.name}
              role="option"
              aria-selected={current?.name === f.name}
              className={current?.name === f.name ? 'active' : undefined}
              onClick={() => setAt(i)}
              onDoubleClick={() => onPick(f.name)}
            >
              {f.name}
            </li>
          ))}
        </ul>
        {current && (
          <div className="sheet-function-detail" aria-live="polite">
            <code>{signature(current)}</code>
            {describe(current) !== '' && <p>{describe(current)}</p>}
          </div>
        )}
        <div className="actions">
          <button type="button" onClick={onClose}>
            {t('common.cancel')}
          </button>
          <button
            type="button"
            className="primary"
            disabled={!current}
            onClick={() => current && onPick(current.name)}
          >
            {t('common.ok')}
          </button>
        </div>
      </div>
    </Dialog>
  );
}

// ---- the conditions of a filter ----

export function ConditionsDialog({
  columnLabel,
  criterion,
  onApply,
  onClose,
}: {
  columnLabel: string;
  criterion: Criterion | undefined;
  onApply: (conds: Cond[], and: boolean) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const initial = useMemo(() => condsOf(criterion), [criterion]);
  const [conds, setConds] = useState<[Cond, Cond]>(initial.conds);
  const [and, setAnd] = useState(initial.and);
  const set = (n: 0 | 1, patch: Partial<Cond>): void =>
    setConds((c) => (n === 0 ? [{ ...c[0], ...patch }, c[1]] : [c[0], { ...c[1], ...patch }]));
  const row = (n: 0 | 1) => {
    const c = conds[n];
    return (
      <div className="sheet-cond-row" key={n}>
        <select
          aria-label={t('office.sheet.filter.condition', { n: n + 1 })}
          value={c.op}
          onChange={(e) => set(n, { op: e.target.value as CondOp | '' })}
        >
          <option value="">
            {n === 0 ? t('office.sheet.filter.choose') : t('office.sheet.filter.none')}
          </option>
          {COND_OPS.map((op) => (
            <option key={op} value={op}>
              {t(`office.sheet.filter.ops.${op}`)}
            </option>
          ))}
        </select>
        <input
          aria-label={t('office.sheet.filter.value', { n: n + 1 })}
          value={c.val}
          disabled={c.op === '' || COND_WITHOUT_VALUE.has(c.op)}
          spellCheck={false}
          onChange={(e) => set(n, { val: e.target.value })}
        />
      </div>
    );
  };
  return (
    <SheetDialog
      title={t('office.sheet.filter.conditionsTitle', { column: columnLabel })}
      onClose={onClose}
      onSubmit={() => onApply([...conds], and)}
      testId="sheet-conditions-dialog"
    >
      {row(0)}
      <div role="radiogroup" className="sheet-cond-join" aria-label={t('office.sheet.filter.join')}>
        <label className="sheet-check">
          <input type="radio" name="join" checked={and} onChange={() => setAnd(true)} />
          <span>{t('office.sheet.filter.and')}</span>
        </label>
        <label className="sheet-check">
          <input type="radio" name="join" checked={!and} onChange={() => setAnd(false)} />
          <span>{t('office.sheet.filter.or')}</span>
        </label>
      </div>
      {row(1)}
    </SheetDialog>
  );
}
