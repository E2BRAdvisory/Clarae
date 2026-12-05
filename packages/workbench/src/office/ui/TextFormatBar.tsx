// The text formatting row the document and the deck editors share (ADR-0074, ADR-0080): font, size,
// bold, italic, underline, strike, superscript, subscript, colour, highlighter, clear formatting and
// alignment, over the format of the selection. It only reads the state it is given and calls the
// actions: each editor maps them to its own commands (ProseMirror, the deck store). The parts an
// editor does not support are left out by leaving their action out.
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Icon } from '../../shell/icons';
import { ColorInput, OfficeToolbar, ToolButton, ToolGroup, ToolSelect } from './OfficeToolbar';
import { ThemeColorButton, type ThemeSwatch } from './ThemeColors';

export type TextMark = 'bold' | 'italic' | 'underline' | 'strike';
export type TextScript = 'sup' | 'sub';
export type TextAlign = 'left' | 'center' | 'right' | 'justify';

export interface TextFormatState {
  bold: boolean;
  italic: boolean;
  underline: boolean;
  strike: boolean;
  /** Hex without '#', empty for automatic. */
  color: string;
  align: TextAlign | null;
  /** The font of the selection, '' for the default (shown when `actions.setFont` is given). */
  fontFamily?: string;
  /** Size of the selection (the editor's unit), 0 for the default. */
  fontSize?: number;
  sup?: boolean;
  sub?: boolean;
  /** A highlight name ('yellow'...), '' for none. */
  highlight?: string;
  /** The theme color the text has (a scheme name), when it has one. */
  colorScheme?: string;
}

export interface TextFormatActions {
  toggle(mark: TextMark): void;
  setColor(hex: string | null): void;
  /** Grows or shrinks the text; the unit is the editor's. */
  bumpSize(direction: 1 | -1): void;
  setAlign(align: TextAlign): void;
  /** Present: the font selector is shown. */
  setFont?(name: string | null): void;
  /** Present: the size selector is shown. */
  setSize?(size: number | null): void;
  /** Present: superscript and subscript are shown. */
  toggleScript?(script: TextScript): void;
  /** Present: the highlighter is shown. */
  setHighlight?(name: string | null): void;
  /** Present: "Clear formatting" is shown. */
  clearFormat?(): void;
  /** Present (with `themeColors`): the palette of the theme is shown beside the color button. */
  setThemeColor?(key: string): void;
}

/** The highlighter colours of ST_HighlightColor the selector offers (the names are the file's). */
export const HIGHLIGHTS = [
  'yellow',
  'green',
  'cyan',
  'magenta',
  'blue',
  'red',
  'darkBlue',
  'darkCyan',
  'darkGreen',
  'darkMagenta',
  'darkRed',
  'darkYellow',
  'darkGray',
  'lightGray',
  'black',
] as const;

const MARKS: readonly { mark: TextMark; icon: 'bold' | 'italic' | 'underline' | 'strike' }[] = [
  { mark: 'bold', icon: 'bold' },
  { mark: 'italic', icon: 'italic' },
  { mark: 'underline', icon: 'underline' },
  { mark: 'strike', icon: 'strike' },
];
const ALIGNS: readonly TextAlign[] = ['left', 'center', 'right', 'justify'];
const ALIGN_KEY: Record<TextAlign, string> = {
  left: 'alignLeft',
  center: 'alignCenter',
  right: 'alignRight',
  justify: 'alignJustify',
};

export interface TextFormatOptions {
  /** The fonts of the selector (the current one is added when it is not among them). */
  fonts?: readonly string[];
  /** The sizes of the selector. */
  sizes?: readonly number[];
  /** The colors of the document's theme (the palette shows when `actions.setThemeColor` is given too). */
  themeColors?: readonly ThemeSwatch[];
}

/** The groups of the row, to be put inside the editor's own toolbar. */
export function TextFormatGroups({
  state,
  actions,
  disabled = false,
  fonts = [],
  sizes = [],
  themeColors = [],
  after,
}: {
  state: TextFormatState;
  actions: TextFormatActions;
  disabled?: boolean;
  /** Groups the editor adds after the alignment. */
  after?: ReactNode;
} & TextFormatOptions) {
  const { t } = useTranslation();
  const family = state.fontFamily ?? '';
  const size = state.fontSize ?? 0;
  return (
    <>
      {(actions.setFont || actions.setSize) && (
        <ToolGroup>
          {actions.setFont && (
            <ToolSelect
              label={t('office.format.font')}
              value={family}
              disabled={disabled}
              onChange={(v) => actions.setFont?.(v === '' ? null : v)}
            >
              <option value="">{t('office.format.fontDefault')}</option>
              {family !== '' && !fonts.includes(family) && <option value={family}>{family}</option>}
              {fonts.map((f) => (
                <option key={f} value={f}>
                  {f}
                </option>
              ))}
            </ToolSelect>
          )}
          {actions.setSize && (
            <ToolSelect
              label={t('office.format.size')}
              value={String(size)}
              disabled={disabled}
              onChange={(v) => actions.setSize?.(Number(v) || null)}
            >
              <option value="0">{t('office.format.sizeDefault')}</option>
              {size > 0 && !sizes.includes(size) && <option value={String(size)}>{size}</option>}
              {sizes.map((s) => (
                <option key={s} value={String(s)}>
                  {s}
                </option>
              ))}
            </ToolSelect>
          )}
        </ToolGroup>
      )}
      <ToolGroup>
        {MARKS.map(({ mark, icon }) => (
          <ToolButton
            key={mark}
            label={t(`office.format.${mark}`)}
            pressed={state[mark]}
            disabled={disabled}
            onClick={() => actions.toggle(mark)}
          >
            <Icon name={icon} size={16} />
          </ToolButton>
        ))}
        {actions.toggleScript && (
          <>
            <ToolButton
              label={t('office.format.superscript')}
              pressed={state.sup ?? false}
              disabled={disabled}
              onClick={() => actions.toggleScript?.('sup')}
            >
              <Icon name="superscript" size={16} />
            </ToolButton>
            <ToolButton
              label={t('office.format.subscript')}
              pressed={state.sub ?? false}
              disabled={disabled}
              onClick={() => actions.toggleScript?.('sub')}
            >
              <Icon name="subscript" size={16} />
            </ToolButton>
          </>
        )}
      </ToolGroup>
      <ToolGroup>
        <ToolButton
          label={t('office.format.smaller')}
          disabled={disabled}
          onClick={() => actions.bumpSize(-1)}
        >
          A-
        </ToolButton>
        <ToolButton
          label={t('office.format.larger')}
          disabled={disabled}
          onClick={() => actions.bumpSize(1)}
        >
          A+
        </ToolButton>
        <ColorInput
          label={t('office.format.color')}
          value={'#' + (state.color || '000000').toLowerCase()}
          disabled={disabled}
          onCommit={(hex) => actions.setColor(hex.slice(1).toUpperCase())}
        />
        {actions.setThemeColor && themeColors.length > 0 && (
          <ThemeColorButton
            label={t('office.format.themeColors')}
            swatches={themeColors}
            selected={state.colorScheme}
            value={state.color ? '#' + state.color.toLowerCase() : undefined}
            disabled={disabled}
            onPick={(key) => actions.setThemeColor?.(key)}
          />
        )}
        <ToolButton
          label={t('office.format.noColor')}
          disabled={disabled || state.color === ''}
          onClick={() => actions.setColor(null)}
        >
          <Icon name="noColor" size={16} />
        </ToolButton>
        {actions.setHighlight && (
          <ToolSelect
            label={t('office.format.highlight')}
            value={state.highlight ?? ''}
            disabled={disabled}
            onChange={(v) => actions.setHighlight?.(v === '' ? null : v)}
          >
            <option value="">{t('office.format.noHighlight')}</option>
            {HIGHLIGHTS.map((h) => (
              <option key={h} value={h}>
                {t(`office.format.highlights.${h}`)}
              </option>
            ))}
          </ToolSelect>
        )}
        {actions.clearFormat && (
          <ToolButton
            label={t('office.format.clear')}
            disabled={disabled}
            onClick={() => actions.clearFormat?.()}
          >
            <Icon name="clearFormat" size={16} />
          </ToolButton>
        )}
      </ToolGroup>
      <ToolGroup>
        {ALIGNS.map((a) => (
          <ToolButton
            key={a}
            label={t(`office.format.${ALIGN_KEY[a]}`)}
            pressed={state.align === a}
            disabled={disabled}
            onClick={() => actions.setAlign(a)}
          >
            {t(`office.format.${ALIGN_KEY[a]}`).slice(0, 1)}
          </ToolButton>
        ))}
      </ToolGroup>
      {after}
    </>
  );
}

export function TextFormatBar({
  state,
  actions,
  disabled = false,
  className,
  fonts,
  sizes,
  themeColors,
}: {
  state: TextFormatState;
  actions: TextFormatActions;
  disabled?: boolean;
  className?: string;
} & TextFormatOptions) {
  const { t } = useTranslation();
  return (
    <OfficeToolbar label={t('office.format.toolbar')} {...(className ? { className } : {})}>
      <TextFormatGroups
        state={state}
        actions={actions}
        disabled={disabled}
        {...(fonts ? { fonts } : {})}
        {...(sizes ? { sizes } : {})}
        {...(themeColors ? { themeColors } : {})}
      />
    </OfficeToolbar>
  );
}
