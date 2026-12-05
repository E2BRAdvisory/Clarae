// The colors of a document's theme as a palette under a button (ADR-0080, M45): the twelve colors of the
// scheme, so that a text, a fill or a line can follow the theme (change the theme and it follows) instead of
// taking a fixed color. The editor says which colors the theme has and what picking one does; the native
// color button next to it stays the way to a color of the user's own.
import { useTranslation } from 'react-i18next';
import { ToolPopover, usePopoverClose } from './OfficeToolbar';

export interface ThemeSwatch {
  /** The scheme name of the file: dk1, lt1, accent1... */
  key: string;
  /** "#rrggbb" the theme gives it. */
  hex: string;
}

/** The order the palette shows them in: backgrounds and texts, then the accents, then the links. */
export const THEME_COLOR_KEYS = [
  'lt1',
  'dk1',
  'lt2',
  'dk2',
  'accent1',
  'accent2',
  'accent3',
  'accent4',
  'accent5',
  'accent6',
  'hlink',
  'folHlink',
] as const;

/** The swatches of a color scheme (the keys it has, in the palette's order). */
export function swatchesOf(colors: Record<string, string> | undefined): ThemeSwatch[] {
  const out: ThemeSwatch[] = [];
  for (const key of THEME_COLOR_KEYS) {
    const hex = colors?.[key];
    if (hex) out.push({ key, hex: hex.slice(0, 7).toLowerCase() });
  }
  return out;
}

function Palette({
  swatches,
  selected,
  onPick,
}: {
  swatches: readonly ThemeSwatch[];
  selected: string | undefined;
  onPick: (key: string) => void;
}) {
  const { t } = useTranslation();
  const close = usePopoverClose();
  return (
    <div className="office-scheme">
      <div className="office-scheme-row">
        {swatches.map((s) => {
          const name = t(`office.theme.colors.${s.key}`);
          return (
            <button
              key={s.key}
              type="button"
              aria-label={name}
              title={`${name} (${s.hex})`}
              aria-pressed={selected === s.key}
              data-testid={`theme-color-${s.key}`}
              style={{ background: s.hex }}
              onClick={() => {
                onPick(s.key);
                close();
              }}
            />
          );
        })}
      </div>
    </div>
  );
}

export function ThemeColorButton({
  label,
  swatches,
  selected,
  value,
  onPick,
  disabled,
  className,
  testId,
}: {
  label: string;
  swatches: readonly ThemeSwatch[];
  /** The key of the theme color the thing has now, when it has one. */
  selected?: string | undefined;
  /** What the button shows as the current color ("#rrggbb"). */
  value?: string | undefined;
  onPick: (key: string) => void;
  disabled?: boolean;
  className?: string;
  testId?: string;
}) {
  if (swatches.length === 0) return null;
  return (
    <ToolPopover
      label={label}
      {...(disabled !== undefined ? { disabled } : {})}
      {...(className !== undefined ? { className } : {})}
      {...(testId !== undefined ? { testId } : {})}
      button={
        <span
          className="office-theme-chip"
          aria-hidden="true"
          style={value ? { background: value } : undefined}
        />
      }
      panel={<Palette swatches={swatches} selected={selected} onPick={onPick} />}
    />
  );
}
