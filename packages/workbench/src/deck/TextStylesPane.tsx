// The text styles of a master (ADR-0087): the nine levels of the titles, the body and the other text, one level
// at a time: size, bold, italic, color, font, alignment, indents, bullet, line spacing and the space around
// a paragraph. Each change is a step of the deck's history; the core writes only the fields that differ.
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ColorInput } from '../office/ui/OfficeToolbar';
import { swatchesOf, ThemeColorButton } from '../office/ui/ThemeColors';
import { NumField } from './NumField';
import { colorHex, themeFont, type Deck, type Master, type TextLevel } from './model';
import { LEVELS, STYLE_NAMES, type LevelPatch, type StyleName } from './schema';

const EMU_PT = 12700;
const FONTS = [
  'Arial',
  'Calibri',
  'Cambria',
  'Georgia',
  'Times New Roman',
  'Trebuchet MS',
  'Verdana',
];
const ALIGNS = ['l', 'ctr', 'r', 'just'] as const;
/** The key of the name of each style (a key may not end in _other: that is a plural form). */
const STYLE_LABEL: Record<StyleName, string> = {
  title: 'styleTitle',
  body: 'styleBody',
  other: 'styleRest',
};

/** The bullet of the "list" select: inherit (none set), none, a character or a number. */
const bulletKind = (l: TextLevel): string => l.bullet?.type ?? '';

export function TextStylesPane({
  deck,
  master,
  readOnly,
  onChange,
}: {
  deck: Deck;
  master: Master | undefined;
  readOnly: boolean;
  /** One edit of the master's style: the style, the level (0..8) and the change; the same `mergeKey` folds a drag. */
  onChange: (style: StyleName, level: number, patch: LevelPatch, mergeKey?: string) => void;
}) {
  const { t } = useTranslation();
  const [style, setStyle] = useState<StyleName>('title');
  const [level, setLevel] = useState(0);
  const styles = master?.textStyles;
  const off = readOnly || !styles;
  const cur: TextLevel = styles?.[style][level] ?? {};
  const key = `${style}:${level}`;
  const swatches = swatchesOf(deck.theme.colors);
  const fonts = [
    ...new Set(
      [deck.theme.majorFont, deck.theme.minorFont, ...FONTS, cur.font].filter(
        (f): f is string => !!f,
      ),
    ),
  ];
  const set = (patch: LevelPatch, mergeKey?: string): void =>
    onChange(style, level, patch, mergeKey);
  const hex = colorHex(deck.theme, cur.color, '#000000').slice(0, 7).toLowerCase();

  return (
    <div
      className="pp-pane"
      role="region"
      aria-label={t('office.deck.master.styles.label')}
      data-testid="deck-text-styles-pane"
    >
      <h2 className="pp-pane-title">{t('office.deck.master.styles.title')}</h2>
      {!styles && <p className="pp-hint">{t('office.deck.master.styles.none')}</p>}
      <div className="pp-row">
        <label className="pp-row">
          <span>{t('office.deck.master.styles.style')}</span>
          <select
            aria-label={t('office.deck.master.styles.style')}
            value={style}
            onChange={(e) => setStyle(e.target.value as StyleName)}
          >
            {STYLE_NAMES.map((n) => (
              <option key={n} value={n}>
                {t(`office.deck.master.styles.${STYLE_LABEL[n]}`)}
              </option>
            ))}
          </select>
        </label>
        <label className="pp-row">
          <span>{t('office.deck.master.styles.level')}</span>
          <select
            aria-label={t('office.deck.master.styles.level')}
            value={level}
            onChange={(e) => setLevel(Number(e.target.value))}
          >
            {Array.from({ length: LEVELS }, (_, i) => (
              <option key={i} value={i}>
                {i + 1}
              </option>
            ))}
          </select>
        </label>
      </div>
      <p className="pp-hint">{t('office.deck.master.styles.hint')}</p>
      <section className="pp-section" key={key}>
        <div className="pp-grid">
          <NumField
            label={t('office.deck.master.styles.size')}
            suffix="pt"
            value={(cur.size ?? 0) / 100}
            min={0}
            max={200}
            step={1}
            disabled={off}
            testId="deck-style-size"
            onCommit={(v) => set({ size: v === 0 ? null : Math.round(v * 100) })}
          />
          <NumField
            label={t('office.deck.master.styles.marL')}
            suffix="pt"
            value={(cur.marL ?? 0) / EMU_PT}
            min={0}
            max={1000}
            step={1}
            disabled={off}
            onCommit={(v) => set({ marL: v === 0 ? null : Math.round(v * EMU_PT) })}
          />
          <NumField
            label={t('office.deck.master.styles.indent')}
            suffix="pt"
            value={(cur.indent ?? 0) / EMU_PT}
            min={-1000}
            max={1000}
            step={1}
            disabled={off}
            onCommit={(v) => set({ indent: v === 0 ? null : Math.round(v * EMU_PT) })}
          />
          <NumField
            label={t('office.deck.master.styles.lineSpacing')}
            suffix="×"
            value={(cur.lineSpacing?.pct ?? 0) / 100000}
            min={0}
            max={10}
            step={0.05}
            disabled={off}
            onCommit={(v) => set({ lineSpacing: v === 0 ? null : { pct: Math.round(v * 100000) } })}
          />
          <NumField
            label={t('office.deck.master.styles.spaceBefore')}
            suffix="pt"
            value={(cur.spaceBefore?.pts ?? 0) / 100}
            min={0}
            max={1584}
            step={0.5}
            disabled={off}
            onCommit={(v) => set({ spaceBefore: v === 0 ? null : { pts: Math.round(v * 100) } })}
          />
          <NumField
            label={t('office.deck.master.styles.spaceAfter')}
            suffix="pt"
            value={(cur.spaceAfter?.pts ?? 0) / 100}
            min={0}
            max={1584}
            step={0.5}
            disabled={off}
            onCommit={(v) => set({ spaceAfter: v === 0 ? null : { pts: Math.round(v * 100) } })}
          />
        </div>
        <div className="pp-row">
          <label className="pp-row">
            <input
              type="checkbox"
              checked={!!cur.bold}
              disabled={off}
              onChange={(e) => set({ bold: e.target.checked ? true : null })}
            />
            <span>{t('office.deck.master.styles.bold')}</span>
          </label>
          <label className="pp-row">
            <input
              type="checkbox"
              checked={!!cur.italic}
              disabled={off}
              onChange={(e) => set({ italic: e.target.checked ? true : null })}
            />
            <span>{t('office.deck.master.styles.italic')}</span>
          </label>
        </div>
        <div className="pp-row">
          <span>{t('office.deck.master.styles.color')}</span>
          <ColorInput
            label={t('office.deck.master.styles.color')}
            value={hex}
            disabled={off}
            onCommit={(h) => set({ color: { hex: h.toUpperCase() } })}
          />
          <ThemeColorButton
            label={`${t('office.deck.master.styles.color')}: ${t('office.format.themeColors')}`}
            swatches={swatches}
            selected={cur.color?.scheme}
            value={hex}
            disabled={off}
            onPick={(k) => set({ color: { scheme: k, hex: deck.theme.colors?.[k] ?? '#000000' } })}
          />
          <button type="button" disabled={off || !cur.color} onClick={() => set({ color: null })}>
            {t('office.deck.master.styles.inherit')}
          </button>
        </div>
        <label className="pp-row">
          <span>{t('office.deck.master.styles.font')}</span>
          <select
            aria-label={t('office.deck.master.styles.font')}
            value={cur.font ?? ''}
            disabled={off}
            onChange={(e) => set({ font: e.target.value === '' ? null : e.target.value })}
          >
            <option value="">{t('office.deck.master.styles.inherit')}</option>
            {fonts.map((f) => (
              <option key={f} value={f}>
                {themeFont(deck.theme, f)}
              </option>
            ))}
          </select>
        </label>
        <label className="pp-row">
          <span>{t('office.deck.master.styles.align')}</span>
          <select
            aria-label={t('office.deck.master.styles.align')}
            value={cur.align ?? ''}
            disabled={off}
            onChange={(e) => set({ align: e.target.value === '' ? null : e.target.value })}
          >
            <option value="">{t('office.deck.master.styles.inherit')}</option>
            {ALIGNS.map((a) => (
              <option key={a} value={a}>
                {t(`office.deck.master.styles.align_${a}`)}
              </option>
            ))}
          </select>
        </label>
        <label className="pp-row">
          <span>{t('office.deck.master.styles.bullet')}</span>
          <select
            aria-label={t('office.deck.master.styles.bullet')}
            value={bulletKind(cur)}
            disabled={off}
            onChange={(e) => {
              const k = e.target.value;
              set({
                bullet:
                  k === ''
                    ? null
                    : k === 'char'
                      ? { type: 'char', char: '•' }
                      : k === 'auto'
                        ? { type: 'auto', auto: 'arabicPeriod' }
                        : { type: 'none' },
              });
            }}
          >
            <option value="">{t('office.deck.master.styles.inherit')}</option>
            <option value="none">{t('office.deck.master.styles.bullet_none')}</option>
            <option value="char">{t('office.deck.master.styles.bullet_char')}</option>
            <option value="auto">{t('office.deck.master.styles.bullet_auto')}</option>
          </select>
        </label>
      </section>
    </div>
  );
}
