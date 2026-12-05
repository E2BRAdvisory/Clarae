// The format bar of the spreadsheet (ADR-0080), over the grid: font, size, bold, italic, underline,
// strike, colours, borders, alignment, wrap, indent, merge, number formats and decimals, then the
// filter, the sort and the function list. It shows the format of the cell in front (FormatState) and
// calls the actions (actions.ts), which send the commands to the engine. The same actions are the
// registry's commands, so every button here has a command, a title and, when there is one, a hotkey.
import { useTranslation } from 'react-i18next';
import { formatCombo } from '../commands/hotkeys';
import { Icon } from '../shell/icons';
import {
  ColorInput,
  OfficeToolbar,
  ToolButton,
  ToolGroup,
  ToolPopover,
  ToolSelect,
  ToolSeparator,
  usePopoverClose,
} from '../office/ui/OfficeToolbar';
import type { ActionsApi } from './actions';
import type { SheetAction } from './controller';
import { QUICK_KINDS, type QuickKind } from './cf';
import {
  BORDER_PRESETS,
  BORDER_STYLES,
  FONT_FAMILIES,
  FONT_SIZES,
  NUM_FMT_IDS,
  hexOf,
  inputColor,
  type BorderPreset,
  type FormatState,
} from './format';
import { useState } from 'react';

/** The default combination shown in a tooltip (the registry's own, or the grid's local one). */
const HINTS: Partial<Record<SheetAction, string>> = {
  bold: 'Mod-b',
  italic: 'Mod-i',
  underline: 'Mod-u',
  'format-cells': 'Mod-1',
  filter: 'Mod-Shift-l',
  'insert-function': 'Shift-F3',
  'names-manager': 'Mod-F3',
  'note-edit': 'Shift-F2',
  'chart-insert': 'Alt-F1',
};

/** The panel of the borders button: the sides, the line style and its colour. */
function BordersPanel({
  style,
  color,
  onStyle,
  onColor,
  onPick,
}: {
  style: string;
  color: string;
  onStyle: (s: string) => void;
  onColor: (c: string) => void;
  onPick: (p: BorderPreset) => void;
}) {
  const { t } = useTranslation();
  const close = usePopoverClose();
  return (
    <>
      <div className="sheet-border-presets">
        {BORDER_PRESETS.map((p: BorderPreset) => (
          <button
            key={p}
            type="button"
            className="sheet-border-preset"
            data-preset={p}
            onClick={() => {
              close();
              onPick(p);
            }}
          >
            {t(`office.sheet.fmt.border.${p}`)}
          </button>
        ))}
      </div>
      <label className="sheet-field">
        <span>{t('office.sheet.fmt.borderStyle')}</span>
        <select value={style} onChange={(e) => onStyle(e.target.value)}>
          {BORDER_STYLES.map((s) => (
            <option key={s} value={s}>
              {t(`office.sheet.fmt.borderStyles.${s}`)}
            </option>
          ))}
        </select>
      </label>
      <label className="sheet-field">
        <span>{t('office.sheet.fmt.borderColor')}</span>
        <input
          type="color"
          className="office-color"
          value={color}
          onChange={(e) => onColor(e.target.value)}
        />
      </label>
    </>
  );
}

/** The quick rules of conditional formatting: each opens its small dialog, then adds the rule. */
function CfMenu({ onPick }: { onPick: (a: SheetAction) => void }) {
  const { t } = useTranslation();
  const close = usePopoverClose();
  const item = (a: SheetAction, label: string, last = false) => (
    <button
      key={a}
      type="button"
      className="sheet-cf-item"
      data-action={a}
      data-separator={last ? 'true' : undefined}
      onClick={() => {
        close();
        onPick(a);
      }}
    >
      {label}
    </button>
  );
  return (
    <div className="sheet-cf-menu">
      {QUICK_KINDS.map((k: QuickKind) =>
        item(('cf-' + k) as SheetAction, t(`commands.sheet_cf_${k.replace(/-/g, '_')}`)),
      )}
      {item('cf-clear', t('commands.sheet_cf_clear'))}
      {item('cf-rules', t('commands.sheet_cf_rules'))}
    </div>
  );
}

export function FormatBar({
  state,
  actions,
  readOnly,
  hasFilter,
  onFind,
  focusGrid,
  pivots,
}: {
  state: FormatState;
  actions: Pick<ActionsApi, 'run' | 'patch' | 'borders' | 'can'>;
  readOnly: boolean;
  hasFilter: boolean;
  onFind: () => void;
  focusGrid: () => void;
  /** Whether the workbook has pivot tables, and whether the sheet in front has one (from the state, not a ref). */
  pivots: { onSheet: boolean; any: boolean };
}) {
  const { t } = useTranslation();
  const [borderStyle, setBorderStyle] = useState<string>('thin');
  const [borderColor, setBorderColor] = useState('#000000');

  const title = (label: string, a?: SheetAction): string => {
    const h = a ? HINTS[a] : undefined;
    return h ? label + ' (' + formatCombo(h) + ')' : label;
  };
  /** Runs the action, then gives the focus back to the grid (the keys go on working). */
  const go = (p: Promise<unknown> | void): void => {
    void Promise.resolve(p).then(focusGrid);
  };
  const act = (a: SheetAction): void => go(actions.run(a));

  const fonts =
    FONT_FAMILIES.includes(state.fontName) || state.fontName === ''
      ? FONT_FAMILIES
      : [state.fontName, ...FONT_FAMILIES];
  const sizes = FONT_SIZES.includes(state.fontSize)
    ? FONT_SIZES
    : [...FONT_SIZES, state.fontSize].sort((a, b) => a - b);

  const mark = (
    a: 'bold' | 'italic' | 'underline' | 'strike',
    icon: 'bold' | 'italic' | 'underline' | 'strike',
  ) => (
    <ToolButton
      label={t(`office.sheet.fmt.${a}`)}
      title={title(t(`office.sheet.fmt.${a}`), a)}
      pressed={state[a]}
      disabled={readOnly}
      testId={'sheet-' + a}
      onClick={() => act(a)}
    >
      <Icon name={icon} size={16} />
    </ToolButton>
  );

  return (
    <OfficeToolbar className="sheet-toolbar sheet-format" label={t('office.sheet.fmt.toolbar')}>
      <ToolGroup label={t('office.sheet.fmt.font')}>
        <ToolSelect
          className="sheet-font"
          label={t('office.sheet.fmt.fontName')}
          value={state.fontName}
          disabled={readOnly}
          onChange={(v) => go(actions.patch({ FontName: v }))}
        >
          {state.fontName === '' && <option value="">{t('office.sheet.fmt.fontDefault')}</option>}
          {fonts.map((f) => (
            <option key={f} value={f}>
              {f}
            </option>
          ))}
        </ToolSelect>
        <ToolSelect
          className="sheet-font-size"
          label={t('office.sheet.fmt.fontSize')}
          value={String(state.fontSize)}
          disabled={readOnly}
          onChange={(v) => go(actions.patch({ FontSize: Number(v) }))}
        >
          {sizes.map((s) => (
            <option key={s} value={s}>
              {s}
            </option>
          ))}
        </ToolSelect>
        {mark('bold', 'bold')}
        {mark('italic', 'italic')}
        {mark('underline', 'underline')}
        {mark('strike', 'strike')}
        <ColorInput
          label={t('office.sheet.fmt.fontColor')}
          value={inputColor(state.fontColor)}
          disabled={readOnly}
          testId="sheet-font-color"
          onCommit={(hex) => go(actions.patch({ FontColor: hexOf(hex) }))}
        />
        <ToolButton
          label={t('office.sheet.fmt.noFontColor')}
          disabled={readOnly || state.fontColor === ''}
          onClick={() => go(actions.patch({ FontColor: '' }))}
        >
          <Icon name="noColor" size={16} />
        </ToolButton>
        <ColorInput
          label={t('office.sheet.fmt.fill')}
          value={inputColor(state.fill, 'ffffff')}
          disabled={readOnly}
          testId="sheet-fill"
          onCommit={(hex) => go(actions.patch({ Fill: hexOf(hex) }))}
        />
        <ToolButton
          label={t('office.sheet.fmt.noFill')}
          disabled={readOnly || state.fill === ''}
          onClick={() => go(actions.patch({ Fill: '' }))}
        >
          <Icon name="clearFormat" size={16} />
        </ToolButton>
        <ToolPopover
          label={t('office.sheet.fmt.borders')}
          disabled={readOnly}
          testId="sheet-borders"
          button={<Icon name="table" size={16} />}
          panel={
            <BordersPanel
              style={borderStyle}
              color={borderColor}
              onStyle={setBorderStyle}
              onColor={setBorderColor}
              onPick={(p) => go(actions.borders(p, borderStyle, borderColor))}
            />
          }
        />
      </ToolGroup>
      <ToolSeparator />
      <ToolGroup label={t('office.sheet.fmt.alignment')}>
        {(['left', 'center', 'right'] as const).map((h) => (
          <ToolButton
            key={h}
            label={t(`office.sheet.fmt.align.${h}`)}
            pressed={state.hAlign === h}
            disabled={readOnly}
            testId={'sheet-align-' + h}
            onClick={() => act(('align-' + h) as SheetAction)}
          >
            <span aria-hidden="true">{h === 'left' ? '⇤' : h === 'center' ? '↔' : '⇥'}</span>
          </ToolButton>
        ))}
        <ToolSelect
          label={t('office.sheet.fmt.vAlign')}
          value={state.vAlign}
          disabled={readOnly}
          onChange={(v) => go(actions.patch({ VAlign: v }))}
        >
          <option value="top">{t('office.sheet.fmt.valign.top')}</option>
          <option value="center">{t('office.sheet.fmt.valign.center')}</option>
          <option value="bottom">{t('office.sheet.fmt.valign.bottom')}</option>
        </ToolSelect>
        <ToolButton
          label={t('office.sheet.fmt.wrap')}
          pressed={state.wrap}
          disabled={readOnly}
          testId="sheet-wrap"
          onClick={() => act('wrap')}
        >
          <span aria-hidden="true">↵</span>
        </ToolButton>
        <ToolButton
          label={t('office.sheet.fmt.indentLess')}
          disabled={readOnly || state.indent === 0}
          onClick={() => act('indent-less')}
        >
          <span aria-hidden="true">←</span>
        </ToolButton>
        <ToolButton
          label={t('office.sheet.fmt.indentMore')}
          disabled={readOnly}
          onClick={() => act('indent-more')}
        >
          <span aria-hidden="true">→</span>
        </ToolButton>
        <ToolButton
          label={t('office.sheet.fmt.mergeCenter')}
          pressed={state.merged}
          disabled={readOnly}
          testId="sheet-merge-center"
          onClick={() => act('merge-center')}
        >
          <Icon name="group" size={16} />
        </ToolButton>
      </ToolGroup>
      <ToolSeparator />
      <ToolGroup label={t('office.sheet.fmt.number')}>
        <ToolSelect
          className="sheet-numfmt"
          label={t('office.sheet.fmt.numberFormat')}
          value={state.preset}
          disabled={readOnly}
          onChange={(v) => {
            if (v === 'custom') go(actions.run('format-cells'));
            else act(('number-' + v) as SheetAction);
          }}
        >
          {NUM_FMT_IDS.map((id) => (
            <option key={id} value={id}>
              {t(`office.sheet.fmt.numfmt.${id}`)}
            </option>
          ))}
          {state.preset === 'custom' && (
            <option value="custom">{t('office.sheet.fmt.numfmt.custom')}</option>
          )}
        </ToolSelect>
        <ToolButton
          label={t('office.sheet.fmt.decimalsLess')}
          disabled={readOnly}
          onClick={() => act('decimals-less')}
        >
          <span aria-hidden="true">.0</span>
        </ToolButton>
        <ToolButton
          label={t('office.sheet.fmt.decimalsMore')}
          disabled={readOnly}
          onClick={() => act('decimals-more')}
        >
          <span aria-hidden="true">.00</span>
        </ToolButton>
        <ToolButton
          label={t('commands.sheet_format_cells')}
          title={title(t('commands.sheet_format_cells'), 'format-cells')}
          disabled={readOnly}
          testId="sheet-format-cells"
          keepSelection={false}
          onClick={() => act('format-cells')}
        >
          <Icon name="settings" size={16} />
        </ToolButton>
      </ToolGroup>
      <ToolSeparator />
      <ToolGroup label={t('office.sheet.fmt.data')}>
        <ToolButton
          label={t('commands.sheet_filter')}
          title={title(t('commands.sheet_filter'), 'filter')}
          pressed={hasFilter}
          disabled={readOnly}
          testId="sheet-filter"
          onClick={() => act('filter')}
        >
          <Icon name="filter" size={16} />
        </ToolButton>
        <ToolButton
          label={t('office.sheet.sortAsc')}
          disabled={readOnly}
          onClick={() => act('sort-asc')}
        >
          <Icon name="sortUp" size={16} />
        </ToolButton>
        <ToolButton
          label={t('office.sheet.sortDesc')}
          disabled={readOnly}
          onClick={() => act('sort-desc')}
        >
          <Icon name="sortDown" size={16} />
        </ToolButton>
        <ToolButton
          label={t('commands.sheet_insert_function')}
          title={title(t('commands.sheet_insert_function'), 'insert-function')}
          disabled={readOnly}
          testId="sheet-insert-function"
          keepSelection={false}
          onClick={() => act('insert-function')}
        >
          <span aria-hidden="true">fx</span>
        </ToolButton>
        <ToolButton
          label={t('commands.office_find')}
          testId="sheet-find"
          keepSelection={false}
          onClick={onFind}
        >
          <Icon name="search" size={16} />
        </ToolButton>
      </ToolGroup>
      <ToolSeparator />
      <ToolGroup label={t('office.sheet.fmt.rules')}>
        <ToolPopover
          label={t('office.sheet.cf.menu')}
          disabled={readOnly}
          testId="sheet-cf"
          button={<Icon name="highlight" size={16} />}
          panel={<CfMenu onPick={(a) => go(actions.run(a))} />}
        />
        <ToolButton
          label={t('commands.sheet_validation')}
          title={title(t('commands.sheet_validation'), 'validation')}
          disabled={readOnly}
          testId="sheet-validation"
          keepSelection={false}
          onClick={() => act('validation')}
        >
          <Icon name="check" size={16} />
        </ToolButton>
        <ToolButton
          label={t('commands.sheet_names_manager')}
          title={title(t('commands.sheet_names_manager'), 'names-manager')}
          testId="sheet-names"
          keepSelection={false}
          onClick={() => act('names-manager')}
        >
          <Icon name="tag" size={16} />
        </ToolButton>
        <ToolButton
          label={t('commands.sheet_note_edit')}
          title={title(t('commands.sheet_note_edit'), 'note-edit')}
          disabled={readOnly || !actions.can('note-edit')}
          testId="sheet-note"
          keepSelection={false}
          onClick={() => act('note-edit')}
        >
          <Icon name="comment" size={16} />
        </ToolButton>
      </ToolGroup>
      <ToolSeparator />
      <ToolGroup label={t('office.sheet.fmt.insert')}>
        <ToolButton
          label={t('commands.sheet_chart_insert')}
          title={title(t('commands.sheet_chart_insert'), 'chart-insert')}
          disabled={readOnly}
          testId="sheet-chart-insert"
          keepSelection={false}
          onClick={() => act('chart-insert')}
        >
          <Icon name="stats" size={16} />
        </ToolButton>
        <ToolButton
          label={t('commands.sheet_pivot_insert')}
          title={title(t('commands.sheet_pivot_insert'), 'pivot-insert')}
          disabled={readOnly}
          testId="sheet-pivot-insert"
          keepSelection={false}
          onClick={() => act('pivot-insert')}
        >
          <Icon name="table" size={16} />
        </ToolButton>
        <ToolButton
          label={t('commands.sheet_pivot_fields')}
          title={title(t('commands.sheet_pivot_fields'), 'pivot-fields')}
          disabled={!pivots.onSheet}
          testId="sheet-pivot-fields"
          keepSelection={false}
          onClick={() => act('pivot-fields')}
        >
          <Icon name="list" size={16} />
        </ToolButton>
        <ToolButton
          label={t('commands.sheet_pivot_refresh_all')}
          title={title(t('commands.sheet_pivot_refresh_all'), 'pivot-refresh-all')}
          disabled={readOnly || !pivots.any}
          testId="sheet-pivot-refresh-all"
          keepSelection={false}
          onClick={() => act('pivot-refresh-all')}
        >
          <Icon name="refresh" size={16} />
        </ToolButton>
      </ToolGroup>
    </OfficeToolbar>
  );
}
