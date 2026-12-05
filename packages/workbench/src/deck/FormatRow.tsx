// The text formatting groups of the deck toolbar (ADR-0080): the shared TextFormatBar groups (font, size, bold,
// italic, underline, strike, color, alignment) over the text being edited or the text of the selected
// shapes, plus bullets, numbering and the list level. A mark applies to the range selected in the text
// being edited, and to all the text of a shape that is only selected.
import { useTranslation } from 'react-i18next';
import { useStore } from 'zustand';
import { ToolButton, ToolGroup, ToolSelect } from '../office/ui/OfficeToolbar';
import {
  TextFormatGroups,
  type TextFormatActions,
  type TextFormatState,
} from '../office/ui/TextFormatBar';
import type { DeckActions } from './actions';
import { swatchesOf } from '../office/ui/ThemeColors';
import { themeFont } from './model';
import { spacingLabel } from './text';
import type { DeckStore } from './store';

const FONTS = [
  'Arial',
  'Calibri',
  'Cambria',
  'Courier New',
  'Georgia',
  'Helvetica',
  'Times New Roman',
  'Trebuchet MS',
  'Verdana',
];
const SIZES = [8, 9, 10, 11, 12, 14, 16, 18, 20, 24, 28, 32, 36, 40, 44, 48, 54, 60, 72, 80, 96];

export const LINE_PRESETS = [1.15, 1.5, 2];

/** The preset a line spacing is, '' for single, 'custom' for another multiple or points. */
function lineChoice(s: { pct?: number; pts?: number } | undefined): string {
  if (!s || (s.pct === 100000 && s.pts === undefined)) return '';
  const hit = LINE_PRESETS.find((n) => s.pct === Math.round(n * 100000));
  return hit !== undefined ? String(hit) : 'custom';
}

export function FormatGroups({
  ds,
  actions,
  readOnly,
}: {
  ds: DeckStore;
  actions: DeckActions;
  readOnly: boolean;
}) {
  const { t } = useTranslation();
  const deck = useStore(ds.store, (s) => s.deck);
  // the row follows the selection, the text being edited and the range selected in it
  useStore(ds.store, (s) => s.selection);
  useStore(ds.store, (s) => s.editing);
  useStore(ds.store, (s) => s.textRange);
  const snap = actions.textState();
  const disabled = readOnly || !snap;
  const state: TextFormatState = {
    bold: snap?.bold ?? false,
    italic: snap?.italic ?? false,
    underline: snap?.underline ?? false,
    strike: snap?.strike ?? false,
    color: snap?.color ?? '',
    colorScheme: snap?.colorScheme ?? '',
    align: snap?.align ?? null,
    fontFamily: snap ? themeFont(deck.theme, snap.font || undefined) : '',
    fontSize: snap ? Math.round(snap.size) / 100 : 0,
  };
  const handlers: TextFormatActions = {
    toggle: (m) => actions.toggleMark(m),
    setColor: (hex) => actions.setColor(hex),
    setThemeColor: (key) => actions.setThemeColor(key),
    bumpSize: (dir) => actions.bumpSize(dir * 200),
    setAlign: (a) => actions.setAlign(a),
    setFont: (n) => actions.setFont(n),
    setSize: (pt) => actions.setSize(pt === null ? null : pt * 100),
    clearFormat: () => actions.clearFormat(),
  };
  const inheritedLine = snap?.inherited.lineSpacing;
  const fonts = [
    ...new Set(
      [deck.theme.majorFont, deck.theme.minorFont, ...FONTS].filter((f): f is string => !!f),
    ),
  ];
  return (
    <>
      <TextFormatGroups
        state={state}
        actions={handlers}
        disabled={disabled}
        fonts={fonts}
        sizes={SIZES}
        themeColors={swatchesOf(deck.theme.colors)}
        after={
          <ToolGroup label={t('office.deck.list')}>
            <ToolSelect
              label={t('office.deck.lineSpacing')}
              value={
                !snap?.lineSpacing && inheritedLine ? 'inherited' : lineChoice(snap?.lineSpacing)
              }
              disabled={disabled}
              onChange={(v) => {
                if (v === 'custom') return;
                if (v === 'inherited') actions.setSpacing('lineSpacing', null);
                else if (v === '')
                  actions.setSpacing('lineSpacing', inheritedLine ? { pct: 100000 } : null);
                else actions.setSpacing('lineSpacing', { pct: Math.round(Number(v) * 100000) });
              }}
            >
              {inheritedLine && (
                <option value="inherited">
                  {t('office.deck.pane.spacingInheritedValue', {
                    value: spacingLabel(inheritedLine, true),
                  })}
                </option>
              )}
              <option value="">{t('office.deck.lineSingle')}</option>
              {LINE_PRESETS.map((n) => (
                <option key={n} value={String(n)}>
                  {n}
                </option>
              ))}
              {lineChoice(snap?.lineSpacing) === 'custom' && (
                <option value="custom">{t('office.deck.lineCustom')}</option>
              )}
            </ToolSelect>
            <ToolButton
              label={t('office.deck.bullets')}
              pressed={snap?.bullet === 'char'}
              disabled={disabled}
              onClick={() => actions.setBullet('char')}
            >
              •
            </ToolButton>
            <ToolButton
              label={t('office.deck.numbering')}
              pressed={snap?.bullet === 'auto'}
              disabled={disabled}
              onClick={() => actions.setBullet('auto')}
            >
              1.
            </ToolButton>
            <ToolButton
              label={t('office.deck.indentLess')}
              disabled={disabled || (snap?.level ?? 0) === 0}
              onClick={() => actions.indent(-1)}
            >
              ←
            </ToolButton>
            <ToolButton
              label={t('office.deck.indentMore')}
              disabled={disabled || (snap?.level ?? 0) >= 8}
              onClick={() => actions.indent(1)}
            >
              →
            </ToolButton>
          </ToolGroup>
        }
      />
    </>
  );
}
