// The dialogs of the document editor (ADR-0080): Paragraph (spacing, indents, keep options, tab stops,
// borders and shading) and the edit dialog of a style. Each one gathers choices and gives them back;
// the editor applies them as one transaction. They are the workbench's Dialog (focus, Escape,
// labelling) and the texts are the translations of office.textdoc.
import { useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Dialog } from '@clarae/ui';
import {
  ALIGNS,
  type Align,
  type Borders,
  type Indent,
  type Spacing,
  type TabStop,
} from './schema';
import {
  COMMON_FONTS,
  bordersOf,
  cleanTabs,
  linesOf,
  shadingOf,
  type BorderPreset,
  type ParagraphInfo,
  type ParagraphPatch,
} from './format';
import { formOf, styleOf, nameTaken, type StyleDef, type StyleForm } from './styles';

const CLASSES = { backdrop: 'modal-backdrop', dialog: 'modal dialog td-dialog' };

export function DocDialog({
  title,
  onClose,
  onSubmit,
  okDisabled,
  testId,
  children,
}: {
  title: string;
  onClose: () => void;
  onSubmit: () => void;
  okDisabled?: boolean;
  testId: string;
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
          <button type="button" onClick={onClose}>
            {t('common.cancel')}
          </button>
          <button type="submit" className="primary" disabled={okDisabled}>
            {t('common.ok')}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

export const field = (label: string, control: ReactNode) => (
  <label className="td-field-row">
    <span>{label}</span>
    {control}
  </label>
);

/** A length in points as the field holds it; '' for none. */
const ptText = (twips: number | undefined): string =>
  twips === undefined ? '' : String(Math.round((twips / 20) * 100) / 100);
const toTwips = (text: string, max = 1584): number | undefined => {
  const n = Number(text.replace(',', '.'));
  return text.trim() !== '' && Number.isFinite(n) && n >= 0
    ? Math.round(Math.min(max, n) * 20)
    : undefined;
};

type LineKind = 'single' | '1.15' | '1.5' | 'double' | 'multiple' | 'exact' | 'atLeast';
function lineKindOf(sp: Spacing | null): { kind: LineKind; value: string } {
  if (sp?.lineRule === 'exact' || sp?.lineRule === 'atLeast')
    return { kind: sp.lineRule, value: ptText(sp.line) };
  const lines = linesOf(sp) ?? 1;
  if (lines === 1) return { kind: 'single', value: '1' };
  if (lines === 1.15) return { kind: '1.15', value: '1.15' };
  if (lines === 1.5) return { kind: '1.5', value: '1.5' };
  if (lines === 2) return { kind: 'double', value: '2' };
  return { kind: 'multiple', value: String(lines) };
}

const BORDER_PRESETS: readonly BorderPreset[] = ['none', 'box', 'top', 'bottom', 'left', 'right'];
const BORDER_SIZES = [
  { id: '4', pt: 0.5 },
  { id: '8', pt: 1 },
  { id: '12', pt: 1.5 },
  { id: '18', pt: 2.25 },
  { id: '24', pt: 3 },
];
const TAB_ALIGNS: readonly TabStop['align'][] = ['left', 'center', 'right', 'decimal', 'bar'];
const TAB_LEADERS = ['', 'dot', 'hyphen', 'underscore', 'heavy', 'middleDot'] as const;

/** The border preset a paragraph has now (box when the four sides are the same), for the dialog. */
function presetOfBorders(b: Borders | null): BorderPreset {
  if (!b) return 'none';
  const sides = (['top', 'left', 'bottom', 'right'] as const).filter((s) => b[s]);
  if (sides.length === 4) return 'box';
  if (sides.length === 1) return sides[0]!;
  return 'none';
}

export function ParagraphDialog({
  info,
  onApply,
  onClose,
}: {
  info: ParagraphInfo;
  onApply: (patch: ParagraphPatch) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const ind = info.indent ?? {};
  const line0 = lineKindOf(info.spacing);
  const first = ind.hanging
    ? { kind: 'hanging', value: ptText(ind.hanging) }
    : ind.firstLine
      ? { kind: 'first', value: ptText(ind.firstLine) }
      : { kind: 'none', value: '' };
  const [align, setAlign] = useState<string>(info.align ?? '');
  const [left, setLeft] = useState(ptText(ind.left));
  const [right, setRight] = useState(ptText(ind.right));
  const [special, setSpecial] = useState(first.kind);
  const [specialBy, setSpecialBy] = useState(first.value);
  const [before, setBefore] = useState(ptText(info.spacing?.before));
  const [after, setAfter] = useState(ptText(info.spacing?.after));
  const [lineKind, setLineKind] = useState<LineKind>(line0.kind);
  const [lineValue, setLineValue] = useState(line0.value);
  const [keepNext, setKeepNext] = useState(info.keepNext);
  const [keepLines, setKeepLines] = useState(info.keepLines);
  const [pageBreak, setPageBreak] = useState(info.pageBreakBefore);
  const [tabs, setTabs] = useState<{ pos: string; align: TabStop['align']; leader: string }[]>(
    info.tabs
      .filter((x) => x.align !== 'clear')
      .map((x) => ({ pos: ptText(x.pos), align: x.align, leader: x.leader ?? '' })),
  );
  const [preset, setPreset] = useState<BorderPreset>(presetOfBorders(info.borders));
  const firstBorder =
    info.borders?.top ?? info.borders?.bottom ?? info.borders?.left ?? info.borders?.right;
  const [bSize, setBSize] = useState(String(firstBorder?.size ?? 4));
  const [bColor, setBColor] = useState(
    firstBorder?.color && firstBorder.color !== 'auto' ? firstBorder.color.toLowerCase() : '000000',
  );
  const [fillOn, setFillOn] = useState(!!info.shading?.fill && info.shading.fill !== 'auto');
  const [fill, setFill] = useState(
    info.shading?.fill && info.shading.fill !== 'auto' ? info.shading.fill.toLowerCase() : 'ffff00',
  );

  const submit = (): void => {
    const patch: ParagraphPatch = {};
    patch.align = (ALIGNS as readonly string[]).includes(align) ? (align as Align) : null;
    const indent: Indent = { ...ind };
    const set = (k: 'left' | 'right', v: string): void => {
      const n = toTwips(v);
      if (n) indent[k] = n;
      else delete indent[k];
    };
    set('left', left);
    set('right', right);
    delete indent.firstLine;
    delete indent.hanging;
    const by = toTwips(specialBy);
    if (special === 'first' && by) indent.firstLine = by;
    if (special === 'hanging' && by) indent.hanging = by;
    patch.indent = indent;
    const sp: Spacing = {};
    const b = toTwips(before);
    const a = toTwips(after);
    if (b !== undefined) sp.before = b;
    if (a !== undefined) sp.after = a;
    const lv = Number(lineValue.replace(',', '.'));
    if (lineKind === 'exact' || lineKind === 'atLeast') {
      const pts = toTwips(lineValue);
      if (pts) {
        sp.line = pts;
        sp.lineRule = lineKind;
      }
    } else {
      const lines =
        lineKind === 'single'
          ? 1
          : lineKind === '1.15'
            ? 1.15
            : lineKind === '1.5'
              ? 1.5
              : lineKind === 'double'
                ? 2
                : Number.isFinite(lv) && lv > 0
                  ? Math.min(132, lv)
                  : 1;
      // single is the default: it is not written unless the paragraph had a line spacing already
      if (lines !== 1 || info.spacing?.line !== undefined) {
        sp.line = Math.round(lines * 240);
        sp.lineRule = 'auto';
      }
    }
    patch.spacing = sp;
    patch.keepNext = keepNext || null;
    patch.keepLines = keepLines || null;
    patch.pageBreakBefore = pageBreak || null;
    const stops: TabStop[] = [];
    for (const x of tabs) {
      const pos = toTwips(x.pos, 50000);
      if (pos === undefined) continue;
      stops.push({
        pos,
        align: x.align,
        ...(x.leader ? { leader: x.leader as NonNullable<TabStop['leader']> } : {}),
      });
    }
    patch.tabs = cleanTabs(stops);
    patch.borders = bordersOf(preset, bColor.toUpperCase(), Number(bSize));
    patch.shading = shadingOf(fillOn ? fill : null);
    onApply(patch);
  };

  return (
    <DocDialog
      title={t('office.textdoc.para.title')}
      onClose={onClose}
      onSubmit={submit}
      testId="textdoc-paragraph-dialog"
    >
      <fieldset className="td-fieldset">
        <legend>{t('office.textdoc.para.indentSpacing')}</legend>
        {field(
          t('office.textdoc.align'),
          <select value={align} onChange={(e) => setAlign(e.target.value)}>
            <option value="">{t('office.textdoc.para.alignDefault')}</option>
            {ALIGNS.map((x) => (
              <option key={x} value={x}>
                {t(`office.textdoc.aligns.${x}`)}
              </option>
            ))}
          </select>,
        )}
        {field(
          t('office.textdoc.para.left'),
          <input inputMode="decimal" value={left} onChange={(e) => setLeft(e.target.value)} />,
        )}
        {field(
          t('office.textdoc.para.right'),
          <input inputMode="decimal" value={right} onChange={(e) => setRight(e.target.value)} />,
        )}
        {field(
          t('office.textdoc.para.special'),
          <span className="td-inline">
            <select
              aria-label={t('office.textdoc.para.special')}
              value={special}
              onChange={(e) => setSpecial(e.target.value)}
            >
              <option value="none">{t('office.textdoc.para.specialNone')}</option>
              <option value="first">{t('office.textdoc.para.specialFirst')}</option>
              <option value="hanging">{t('office.textdoc.para.specialHanging')}</option>
            </select>
            <input
              aria-label={t('office.textdoc.para.specialBy')}
              inputMode="decimal"
              value={specialBy}
              disabled={special === 'none'}
              onChange={(e) => setSpecialBy(e.target.value)}
            />
          </span>,
        )}
        {field(
          t('office.textdoc.para.before'),
          <input inputMode="decimal" value={before} onChange={(e) => setBefore(e.target.value)} />,
        )}
        {field(
          t('office.textdoc.para.after'),
          <input inputMode="decimal" value={after} onChange={(e) => setAfter(e.target.value)} />,
        )}
        {field(
          t('office.textdoc.para.lineSpacing'),
          <span className="td-inline">
            <select
              aria-label={t('office.textdoc.para.lineSpacing')}
              value={lineKind}
              onChange={(e) => setLineKind(e.target.value as LineKind)}
            >
              {(['single', '1.15', '1.5', 'double', 'multiple', 'exact', 'atLeast'] as const).map(
                (k) => (
                  <option key={k} value={k}>
                    {t(`office.textdoc.para.line.${k}`)}
                  </option>
                ),
              )}
            </select>
            <input
              aria-label={t('office.textdoc.para.lineValue')}
              inputMode="decimal"
              value={lineValue}
              disabled={!['multiple', 'exact', 'atLeast'].includes(lineKind)}
              onChange={(e) => setLineValue(e.target.value)}
            />
          </span>,
        )}
      </fieldset>
      <fieldset className="td-fieldset">
        <legend>{t('office.textdoc.para.pagination')}</legend>
        <label className="td-check">
          <input
            type="checkbox"
            checked={keepNext}
            onChange={(e) => setKeepNext(e.target.checked)}
          />
          {t('office.textdoc.para.keepNext')}
        </label>
        <label className="td-check">
          <input
            type="checkbox"
            checked={keepLines}
            onChange={(e) => setKeepLines(e.target.checked)}
          />
          {t('office.textdoc.para.keepLines')}
        </label>
        <label className="td-check">
          <input
            type="checkbox"
            checked={pageBreak}
            onChange={(e) => setPageBreak(e.target.checked)}
          />
          {t('office.textdoc.para.pageBreakBefore')}
        </label>
      </fieldset>
      <fieldset className="td-fieldset">
        <legend>{t('office.textdoc.para.tabs')}</legend>
        <ul className="td-tabs-list">
          {tabs.map((x, i) => (
            <li key={i} className="td-inline">
              <input
                aria-label={t('office.textdoc.para.tabPos')}
                inputMode="decimal"
                value={x.pos}
                onChange={(e) =>
                  setTabs((l) => l.map((y, j) => (j === i ? { ...y, pos: e.target.value } : y)))
                }
              />
              <select
                aria-label={t('office.textdoc.para.tabAlign')}
                value={x.align}
                onChange={(e) =>
                  setTabs((l) =>
                    l.map((y, j) =>
                      j === i ? { ...y, align: e.target.value as TabStop['align'] } : y,
                    ),
                  )
                }
              >
                {TAB_ALIGNS.map((a) => (
                  <option key={a} value={a}>
                    {t(`office.textdoc.para.tabAligns.${a}`)}
                  </option>
                ))}
              </select>
              <select
                aria-label={t('office.textdoc.para.tabLeader')}
                value={x.leader}
                onChange={(e) =>
                  setTabs((l) => l.map((y, j) => (j === i ? { ...y, leader: e.target.value } : y)))
                }
              >
                {TAB_LEADERS.map((a) => (
                  <option key={a} value={a}>
                    {t(`office.textdoc.para.tabLeaders.${a === '' ? 'none' : a}`)}
                  </option>
                ))}
              </select>
              <button type="button" onClick={() => setTabs((l) => l.filter((_, j) => j !== i))}>
                {t('office.textdoc.para.tabRemove')}
              </button>
            </li>
          ))}
        </ul>
        <button
          type="button"
          onClick={() => setTabs((l) => [...l, { pos: '72', align: 'left', leader: '' }])}
        >
          {t('office.textdoc.para.tabAdd')}
        </button>
      </fieldset>
      <fieldset className="td-fieldset">
        <legend>{t('office.textdoc.para.bordersShading')}</legend>
        {field(
          t('office.textdoc.para.borders'),
          <select value={preset} onChange={(e) => setPreset(e.target.value as BorderPreset)}>
            {BORDER_PRESETS.map((p) => (
              <option key={p} value={p}>
                {t(`office.textdoc.para.borderPresets.${p}`)}
              </option>
            ))}
          </select>,
        )}
        {field(
          t('office.textdoc.para.borderWidth'),
          <select
            value={bSize}
            disabled={preset === 'none'}
            onChange={(e) => setBSize(e.target.value)}
          >
            {BORDER_SIZES.map((s) => (
              <option key={s.id} value={s.id}>
                {s.pt} pt
              </option>
            ))}
          </select>,
        )}
        {field(
          t('office.textdoc.para.borderColor'),
          <input
            type="color"
            value={'#' + bColor}
            disabled={preset === 'none'}
            onChange={(e) => setBColor(e.target.value.slice(1))}
          />,
        )}
        <label className="td-check">
          <input type="checkbox" checked={fillOn} onChange={(e) => setFillOn(e.target.checked)} />
          {t('office.textdoc.para.shading')}
        </label>
        {field(
          t('office.textdoc.para.shadingColor'),
          <input
            type="color"
            value={'#' + fill}
            disabled={!fillOn}
            onChange={(e) => setFill(e.target.value.slice(1))}
          />,
        )}
      </fieldset>
    </DocDialog>
  );
}

// ---- the edit dialog of a style ----

export function StyleDialog({
  style,
  styles,
  onApply,
  onClose,
}: {
  style: StyleDef;
  /** All the styles of the file, for "based on" and "next". */
  styles: readonly StyleDef[];
  onApply: (style: StyleDef) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [f, setF] = useState<StyleForm>(() => formOf(style));
  const set = <K extends keyof StyleForm>(k: K, v: StyleForm[K]): void =>
    setF((x) => ({ ...x, [k]: v }));
  const paragraph = style.kind === 'paragraph';
  const others = styles.filter((s) => s.kind === style.kind && s.id !== style.id);
  const taken = nameTaken(styles, f.name, style.id);
  const empty = f.name.trim() === '';
  const text = (
    k: 'fontSize' | 'before' | 'after' | 'lines' | 'left' | 'firstLine',
    label: string,
  ) =>
    field(
      label,
      <input inputMode="decimal" value={f[k]} onChange={(e) => set(k, e.target.value)} />,
    );
  return (
    <DocDialog
      title={t('office.textdoc.styleDialog.title', { name: style.name })}
      onClose={onClose}
      onSubmit={() => onApply(styleOf(style, f))}
      okDisabled={empty || taken}
      testId="textdoc-style-dialog"
    >
      {field(
        t('office.textdoc.styleDialog.name'),
        <input
          value={f.name}
          onChange={(e) => set('name', e.target.value)}
          aria-invalid={empty || taken}
        />,
      )}
      {(empty || taken) && (
        <p className="td-hint" role="alert">
          {t(
            empty ? 'office.textdoc.styleDialog.nameEmpty' : 'office.textdoc.styleDialog.nameTaken',
          )}
        </p>
      )}
      {field(
        t('office.textdoc.styleDialog.basedOn'),
        <select value={f.basedOn} onChange={(e) => set('basedOn', e.target.value)}>
          <option value="">{t('office.textdoc.styleDialog.none')}</option>
          {others.map((s) => (
            <option key={s.id} value={s.id}>
              {s.name}
            </option>
          ))}
        </select>,
      )}
      {paragraph &&
        field(
          t('office.textdoc.styleDialog.next'),
          <select value={f.next} onChange={(e) => set('next', e.target.value)}>
            <option value="">{t('office.textdoc.styleDialog.none')}</option>
            {styles
              .filter((s) => s.kind === 'paragraph')
              .map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
          </select>,
        )}
      <fieldset className="td-fieldset">
        <legend>{t('office.textdoc.styleDialog.character')}</legend>
        {field(
          t('office.format.font'),
          <select value={f.fontFamily} onChange={(e) => set('fontFamily', e.target.value)}>
            <option value="">{t('office.format.fontDefault')}</option>
            {f.fontFamily !== '' && !COMMON_FONTS.includes(f.fontFamily) && (
              <option value={f.fontFamily}>{f.fontFamily}</option>
            )}
            {COMMON_FONTS.map((x) => (
              <option key={x} value={x}>
                {x}
              </option>
            ))}
          </select>,
        )}
        {text('fontSize', t('office.format.size'))}
        <div className="td-inline">
          {(['bold', 'italic', 'underline', 'strike'] as const).map((k) => (
            <label key={k} className="td-check">
              <input type="checkbox" checked={f[k]} onChange={(e) => set(k, e.target.checked)} />
              {t(`office.format.${k}`)}
            </label>
          ))}
        </div>
        {field(
          t('office.format.color'),
          <span className="td-inline">
            <input
              type="color"
              aria-label={t('office.format.color')}
              value={'#' + (f.color || '000000').toLowerCase()}
              onChange={(e) => set('color', e.target.value.slice(1).toUpperCase())}
            />
            <button type="button" disabled={f.color === ''} onClick={() => set('color', '')}>
              {t('office.format.noColor')}
            </button>
          </span>,
        )}
      </fieldset>
      {paragraph && (
        <fieldset className="td-fieldset">
          <legend>{t('office.textdoc.styleDialog.paragraph')}</legend>
          {field(
            t('office.textdoc.align'),
            <select value={f.align} onChange={(e) => set('align', e.target.value)}>
              <option value="">{t('office.textdoc.para.alignDefault')}</option>
              {ALIGNS.map((x) => (
                <option key={x} value={x}>
                  {t(`office.textdoc.aligns.${x}`)}
                </option>
              ))}
            </select>,
          )}
          {text('before', t('office.textdoc.para.before'))}
          {text('after', t('office.textdoc.para.after'))}
          {text('lines', t('office.textdoc.styleDialog.lines'))}
          {text('left', t('office.textdoc.para.left'))}
          {text('firstLine', t('office.textdoc.para.specialFirst'))}
          <label className="td-check">
            <input
              type="checkbox"
              checked={f.keepNext}
              onChange={(e) => set('keepNext', e.target.checked)}
            />
            {t('office.textdoc.para.keepNext')}
          </label>
          <label className="td-check">
            <input
              type="checkbox"
              checked={f.keepLines}
              onChange={(e) => set('keepLines', e.target.checked)}
            />
            {t('office.textdoc.para.keepLines')}
          </label>
          <label className="td-check">
            <input
              type="checkbox"
              checked={f.pageBreakBefore}
              onChange={(e) => set('pageBreakBefore', e.target.checked)}
            />
            {t('office.textdoc.para.pageBreakBefore')}
          </label>
        </fieldset>
      )}
    </DocDialog>
  );
}
