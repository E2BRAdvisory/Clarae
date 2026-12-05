// The object snap menu of the status bar: one check box per snap mode. The button shows how many are on;
// Escape or a click outside closes it and the focus goes back to the button.
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

export const SNAP_MODES = [
  'endpoint',
  'midpoint',
  'center',
  'quadrant',
  'intersection',
  'perpendicular',
  'tangent',
  'node',
  'insertion',
  'extension',
  'parallel',
] as const;
export type SnapMode = (typeof SNAP_MODES)[number];

export const DEFAULT_SNAP_MODES: Record<SnapMode, boolean> = {
  endpoint: true,
  midpoint: true,
  center: true,
  quadrant: false,
  intersection: true,
  perpendicular: false,
  tangent: false,
  node: false,
  insertion: false,
  extension: false,
  parallel: false,
};

interface Props {
  modes: Record<SnapMode, boolean>;
  disabled?: boolean;
  onToggle: (m: SnapMode) => void;
  onAll: (on: boolean) => void;
}

export function SnapMenu({ modes, disabled, onToggle, onAll }: Props) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const count = SNAP_MODES.filter((m) => modes[m]).length;

  useEffect(() => {
    if (!open) return;
    const away = (e: PointerEvent): void => {
      if (!root.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('pointerdown', away);
    return () => document.removeEventListener('pointerdown', away);
  }, [open]);

  return (
    <div
      className="cad-snapmenu"
      ref={root}
      onKeyDown={(e) => {
        if (e.key === 'Escape' && open) {
          e.stopPropagation();
          setOpen(false);
          button.current?.focus();
        }
      }}
    >
      <button
        ref={button}
        className="cad-toggle"
        aria-haspopup="true"
        aria-expanded={open}
        disabled={disabled}
        title={t('office.cad.snapModes')}
        onClick={() => setOpen((v) => !v)}
      >
        {t('office.cad.snapModesButton', { count })}
      </button>
      {open && (
        <div className="cad-snapmenu-pop" role="group" aria-label={t('office.cad.snapModes')}>
          {SNAP_MODES.map((m) => (
            <label key={m} className="cad-check">
              <input type="checkbox" checked={modes[m]} onChange={() => onToggle(m)} />
              <span>{t(`office.cad.snapKind.${m}`)}</span>
            </label>
          ))}
          <div className="cad-panel-actions">
            <button className="cad-small-btn" onClick={() => onAll(true)}>
              {t('office.cad.snapAll')}
            </button>
            <button className="cad-small-btn" onClick={() => onAll(false)}>
              {t('office.cad.snapNone')}
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
