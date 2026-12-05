// The fill of a shape or of a slide's background, as the format pane edits it (ADR-0080): none, solid with
// an opacity, or a linear or radial gradient with stops that can be added, moved, recolored and removed.
// It reports every change as a whole Fill; the pane turns it into an undoable step (a drag of the opacity or
// of a stop is folded into one).
import { useTranslation } from 'react-i18next';
import { ColorInput } from '../office/ui/OfficeToolbar';
import { swatchesOf, ThemeColorButton } from '../office/ui/ThemeColors';
import { addStop, alphaOf, fillColorOf, fillOfKind, removeStop, setStop, withAlpha } from './fill';
import { colorHex, type Fill, type Theme } from './model';
import { NumField } from './NumField';

export type FillKind = 'inherit' | 'none' | 'solid' | 'linear' | 'radial' | 'other';

export const fillKind = (fill: Fill | undefined): FillKind => {
  if (!fill) return 'inherit';
  if (fill.type === 'solid') return 'solid';
  if (fill.type === 'gradient') return fill.gradient?.kind === 'linear' ? 'linear' : 'radial';
  return fill.type === 'none' ? 'none' : 'other';
};

const hexOf = (theme: Theme, c: Fill['color'], fallback = '#4472C4'): string =>
  colorHex(theme, c, fallback).slice(0, 7).toLowerCase();

export function FillEditor({
  label,
  theme,
  fill,
  disabled,
  allowInherit = false,
  onChange,
  onLive,
  onInherit,
}: {
  label: string;
  theme: Theme;
  fill: Fill | undefined;
  disabled: boolean;
  /** A slide's background can inherit the layout's; a shape's fill cannot. */
  allowInherit?: boolean;
  onChange: (fill: Fill) => void;
  /** A change that is part of a drag (the opacity slider): the pane folds them into one step. */
  onLive: (fill: Fill, key: string) => void;
  onInherit?: () => void;
}) {
  const { t } = useTranslation();
  const kind = fillKind(fill);
  const solidColor = fillColorOf(fill);
  const g = fill?.type === 'gradient' ? fill.gradient : undefined;
  return (
    <div className="pp-fill" role="group" aria-label={label}>
      <label className="pp-row">
        <span>{t('office.deck.pane.fillKind')}</span>
        <select
          aria-label={`${label}: ${t('office.deck.pane.fillKind')}`}
          value={kind === 'other' ? 'other' : kind}
          disabled={disabled}
          onChange={(e) => {
            const v = e.target.value as FillKind;
            if (v === 'inherit') onInherit?.();
            else if (v !== 'other') onChange(fillOfKind(theme, fill, v));
          }}
        >
          {allowInherit && <option value="inherit">{t('office.deck.pane.fillInherit')}</option>}
          <option value="none">{t('office.deck.pane.fillNone')}</option>
          <option value="solid">{t('office.deck.pane.fillSolid')}</option>
          <option value="linear">{t('office.deck.pane.fillLinear')}</option>
          <option value="radial">{t('office.deck.pane.fillRadial')}</option>
          {kind === 'other' && <option value="other">{t('office.deck.pane.fillOther')}</option>}
        </select>
      </label>
      {kind === 'solid' && fill && (
        <>
          <div className="pp-row">
            <span>{t('office.deck.pane.color')}</span>
            <ColorInput
              label={`${label}: ${t('office.deck.pane.color')}`}
              value={hexOf(theme, solidColor)}
              disabled={disabled}
              onCommit={(hex) =>
                onChange({
                  type: 'solid',
                  color: { ...withAlpha({ hex: hex.toUpperCase() }, alphaOf(solidColor)) },
                })
              }
            />
            <ThemeColorButton
              label={`${label}: ${t('office.format.themeColors')}`}
              swatches={swatchesOf(theme.colors)}
              selected={solidColor?.scheme}
              value={hexOf(theme, solidColor)}
              disabled={disabled}
              onPick={(key) =>
                onChange({
                  type: 'solid',
                  color: withAlpha(
                    { scheme: key, hex: theme.colors?.[key] ?? '#4472C4' },
                    alphaOf(solidColor),
                  ),
                })
              }
            />
          </div>
          <label className="pp-row">
            <span>{t('office.deck.pane.opacity')}</span>
            <input
              type="range"
              min={0}
              max={100}
              value={Math.round(alphaOf(solidColor) * 100)}
              disabled={disabled}
              aria-label={`${label}: ${t('office.deck.pane.opacity')} (%)`}
              onChange={(e) =>
                onLive(
                  { type: 'solid', color: withAlpha(solidColor, Number(e.target.value) / 100) },
                  'fill-alpha',
                )
              }
            />
            <span className="pp-num-suffix">{Math.round(alphaOf(solidColor) * 100)}%</span>
          </label>
        </>
      )}
      {g && fill && (
        <>
          {g.kind === 'linear' && (
            <NumField
              label={t('office.deck.pane.angle')}
              suffix="°"
              value={((g.angle ?? 0) / 60000) % 360}
              min={0}
              max={359}
              decimals={0}
              disabled={disabled}
              onCommit={(v) =>
                onChange({ type: 'gradient', gradient: { ...g, angle: Math.round(v * 60000) } })
              }
            />
          )}
          <ul className="pp-stops" aria-label={t('office.deck.pane.stops')}>
            {g.stops.map((s, i) => (
              <li key={i} className="pp-stop">
                <ColorInput
                  label={t('office.deck.pane.stopColor', { n: i + 1 })}
                  value={hexOf(theme, s.color, '#808080')}
                  disabled={disabled}
                  onCommit={(hex) =>
                    onChange({
                      type: 'gradient',
                      gradient: setStop(g, i, {
                        color: withAlpha({ hex: hex.toUpperCase() }, alphaOf(s.color)),
                      }),
                    })
                  }
                />
                <NumField
                  label={t('office.deck.pane.stopPos', { n: i + 1 })}
                  suffix="%"
                  value={s.pos / 1000}
                  min={0}
                  max={100}
                  decimals={0}
                  disabled={disabled}
                  onCommit={(v) =>
                    onChange({
                      type: 'gradient',
                      gradient: setStop(g, i, { pos: Math.round(v * 1000) }),
                    })
                  }
                />
                <button
                  type="button"
                  className="pp-small"
                  disabled={disabled || g.stops.length <= 2}
                  aria-label={t('office.deck.pane.stopRemove', { n: i + 1 })}
                  title={t('office.deck.pane.stopRemove', { n: i + 1 })}
                  onClick={() => onChange({ type: 'gradient', gradient: removeStop(g, i) })}
                >
                  ×
                </button>
              </li>
            ))}
          </ul>
          <button
            type="button"
            className="pp-small"
            disabled={disabled || g.stops.length >= 16}
            onClick={() => onChange({ type: 'gradient', gradient: addStop(g) })}
          >
            {t('office.deck.pane.stopAdd')}
          </button>
        </>
      )}
      {kind === 'other' && <p className="pp-hint">{t('office.deck.pane.fillOtherHint')}</p>}
    </div>
  );
}
