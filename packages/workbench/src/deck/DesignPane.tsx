// The design pane of the deck (ADR-0080, M45): the built-in themes with a preview of their colors and fonts, the
// twelve colors of the color scheme of the theme and its heading and body fonts. A change goes to the core, which
// rewrites the theme of every slide master (see DeckView.tsx for the way: save, call, adopt the deck it returns).
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useStore } from 'zustand';
import { api } from '../app/api';
import { ColorInput } from '../office/ui/OfficeToolbar';
import { THEME_COLOR_KEYS } from '../office/ui/ThemeColors';
import { errorMessage } from '../util/errors';
import type { DeckStore } from './store';

/** A built-in theme as the core lists it (PptxThemes). */
export interface ThemePreset {
  id: string;
  name: string;
  majorFont: string;
  minorFont: string;
  colors: Record<string, string>;
}

const PREVIEW = ['dk2', 'accent1', 'accent2', 'accent3', 'accent4', 'accent5', 'accent6'] as const;

/** The typefaces the selectors offer next to those of the theme (those a presentation usually has). */
export const THEME_FONTS = [
  'Arial',
  'Calibri',
  'Cambria',
  'Courier New',
  'Georgia',
  'Helvetica',
  'Palatino Linotype',
  'Times New Roman',
  'Trebuchet MS',
  'Verdana',
];

function FontSelect({
  label,
  value,
  disabled,
  onChange,
}: {
  label: string;
  value: string;
  disabled: boolean;
  onChange: (name: string) => void;
}) {
  const options =
    THEME_FONTS.includes(value) || value === '' ? THEME_FONTS : [value, ...THEME_FONTS];
  return (
    <label className="pp-row">
      <span>{label}</span>
      <select
        aria-label={label}
        value={value}
        disabled={disabled}
        onChange={(e) => onChange(e.target.value)}
      >
        {value === '' && <option value="" />}
        {options.map((f) => (
          <option key={f} value={f}>
            {f}
          </option>
        ))}
      </select>
    </label>
  );
}

export function DesignPane({
  ds,
  readOnly,
  busy,
  onApply,
  onColors,
  onFonts,
}: {
  ds: DeckStore;
  readOnly: boolean;
  /** A theme change is in progress: the controls wait. */
  busy: boolean;
  onApply: (id: string) => void;
  onColors: (colors: Record<string, string>) => void;
  onFonts: (major: string, minor: string) => void;
}) {
  const { t } = useTranslation();
  const theme = useStore(ds.store, (s) => s.deck.theme);
  const [presets, setPresets] = useState<ThemePreset[] | null>(null);
  const [failed, setFailed] = useState('');
  useEffect(() => {
    let live = true;
    void (async () => {
      try {
        const list = (await api.pptx.pptxThemes()) as unknown as ThemePreset[];
        if (live) setPresets(list);
      } catch (e) {
        if (live) setFailed(errorMessage(e));
      }
    })();
    return () => {
      live = false;
    };
  }, []);
  const off = readOnly || busy;
  return (
    <div
      className="pp-pane"
      role="region"
      aria-label={t('office.deck.design.label')}
      aria-busy={busy}
      data-testid="deck-design-pane"
    >
      <h2 className="pp-pane-title">{t('office.deck.design.title')}</h2>
      <section className="pp-section">
        <h3>{t('office.deck.design.themes')}</h3>
        {failed !== '' && (
          <p className="pp-hint" role="alert">
            {t('office.deck.design.loadFailed', { error: failed })}
          </p>
        )}
        {presets === null && failed === '' && <p className="pp-hint">{t('office.loading')}</p>}
        <div className="pp-themes">
          {(presets ?? []).map((p) => (
            <button
              key={p.id}
              type="button"
              className="pp-theme"
              aria-pressed={theme.preset === p.id}
              aria-label={t('office.deck.design.apply', { name: p.name })}
              data-testid={`deck-theme-${p.id}`}
              disabled={off}
              onClick={() => onApply(p.id)}
            >
              <span className="pp-theme-swatches" aria-hidden="true">
                {PREVIEW.map((k) => (
                  <span key={k} style={{ background: p.colors[k] }} />
                ))}
              </span>
              <span className="pp-theme-name">{p.name}</span>
              <span
                className="pp-theme-fonts"
                style={{ fontFamily: `"${p.majorFont}", sans-serif` }}
              >
                {p.majorFont} / {p.minorFont}
              </span>
            </button>
          ))}
        </div>
        {theme.name !== undefined && theme.name !== '' && (
          <p className="pp-hint">{t('office.deck.design.current', { name: theme.name })}</p>
        )}
      </section>
      <section className="pp-section">
        <h3>{t('office.deck.design.colors')}</h3>
        <div className="pp-theme-colors">
          {THEME_COLOR_KEYS.map((key) => {
            const hex = theme.colors?.[key];
            if (!hex) return null;
            const name = t(`office.theme.colors.${key}`);
            return (
              <label key={key} className="pp-row">
                <span>{name}</span>
                <ColorInput
                  label={name}
                  value={hex.slice(0, 7).toLowerCase()}
                  disabled={off}
                  testId={`deck-theme-color-${key}`}
                  onCommit={(next) => {
                    if (next.toLowerCase() !== hex.slice(0, 7).toLowerCase())
                      onColors({ [key]: next.toUpperCase() });
                  }}
                />
              </label>
            );
          })}
        </div>
      </section>
      <section className="pp-section">
        <h3>{t('office.deck.design.fonts')}</h3>
        <FontSelect
          label={t('office.deck.design.headingFont')}
          value={theme.majorFont ?? ''}
          disabled={off}
          onChange={(name) => onFonts(name, '')}
        />
        <FontSelect
          label={t('office.deck.design.bodyFont')}
          value={theme.minorFont ?? ''}
          disabled={off}
          onChange={(name) => onFonts('', name)}
        />
      </section>
    </div>
  );
}
