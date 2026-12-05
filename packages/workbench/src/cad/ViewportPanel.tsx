// The properties of the viewport selected on a layout (ADR-0084): its scale (a standard one, or "N:M"), the
// centre and the twist of its view, the lock that keeps the view, whether it is on, and deletion. Every change
// is one setViewport op; the view of a locked viewport cannot be changed (only unlocked). The layers frozen
// in a viewport are in the layer panel, in its own column.
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { CadModel } from '../app/api';
import { NumberField, TextField } from './CadFields';
import { parseScale, ratioOf, scaleLabel, standardScale, STANDARD_SCALES } from './layout';

const CUSTOM = '__custom__';

interface Props {
  vp: CadModel.LayoutViewport;
  readOnly: boolean;
  /** The centre of the model's extents, for "Centre". */
  modelCenter: { x: number; y: number } | null;
  /** One setViewport op (the fields besides the id). */
  onSet: (patch: Record<string, unknown>) => void;
  onDelete: () => void;
  /** Asks the scale control to take the focus (the command cad:viewport-scale). */
  focusScale: number;
}

export function ViewportPanel({ vp, readOnly, modelCenter, onSet, onDelete, focusScale }: Props) {
  const { t } = useTranslation();
  const ratio = ratioOf(vp.scale);
  const std = standardScale(ratio);
  const [custom, setCustom] = useState(false);
  const select = useRef<HTMLSelectElement>(null);
  // a viewport other than the one the panel showed: back to its own scale
  const [seen, setSeen] = useState(vp.id);
  if (seen !== vp.id) {
    setSeen(vp.id);
    setCustom(false);
  }
  useEffect(() => {
    if (focusScale > 0) select.current?.focus();
  }, [focusScale]);
  const locked = !!vp.locked;
  // a locked viewport keeps its view: the fields of the view wait for the unlock
  const viewOff = readOnly || locked || !!vp.frame || !!vp.system;
  const showCustom = custom || (!std && ratio !== null);
  const set = (patch: Record<string, unknown>): void => onSet(patch);
  return (
    <aside
      className="cad-panel"
      aria-label={t('office.cad.viewport.title', { number: vp.number })}
      data-testid="cad-viewport"
    >
      <h3>{t('office.cad.viewport.title', { number: vp.number })}</h3>
      {vp.frame && (
        <p className="cad-hint muted" role="status">
          {t('office.cad.viewport.frameOnly')}
        </p>
      )}
      <label className="cad-field">
        <span>{t('office.cad.viewport.scale')}</span>
        <select
          ref={select}
          className="cad-dim-style"
          value={showCustom ? CUSTOM : std ? scaleLabel(std) : ''}
          disabled={viewOff}
          onKeyDown={(e) => e.stopPropagation()}
          onChange={(e) => {
            if (e.target.value === CUSTOM) return setCustom(true);
            setCustom(false);
            const hit = STANDARD_SCALES.find((s) => scaleLabel(s) === e.target.value);
            if (hit) set({ scale: { num: hit.num, den: hit.den } });
          }}
        >
          {!ratio && <option value="">—</option>}
          {STANDARD_SCALES.map((s) => (
            <option key={scaleLabel(s)} value={scaleLabel(s)}>
              {scaleLabel(s)}
            </option>
          ))}
          <option value={CUSTOM}>{t('office.cad.viewport.customScale')}</option>
        </select>
      </label>
      {showCustom && (
        <label className="cad-field">
          <span>{t('office.cad.viewport.customHint')}</span>
          <TextField
            value={ratio ? scaleLabel(ratio) : ''}
            label={t('office.cad.viewport.customScale')}
            disabled={viewOff}
            onCommit={(text) => {
              const r = parseScale(text);
              if (r) set({ scale: { num: r.num, den: r.den } });
            }}
          />
        </label>
      )}
      <div className="cad-row">
        <label className="cad-field">
          <span>{t('office.cad.viewport.centerX')}</span>
          <NumberField
            value={vp.center[0] ?? 0}
            label={t('office.cad.viewport.centerX')}
            accept={() => true}
            disabled={viewOff}
            onCommit={(x) => set({ center: [x, vp.center[1] ?? 0] })}
          />
        </label>
        <label className="cad-field">
          <span>{t('office.cad.viewport.centerY')}</span>
          <NumberField
            value={vp.center[1] ?? 0}
            label={t('office.cad.viewport.centerY')}
            accept={() => true}
            disabled={viewOff}
            onCommit={(y) => set({ center: [vp.center[0] ?? 0, y] })}
          />
        </label>
      </div>
      <button
        className="cad-small-btn"
        disabled={viewOff || !modelCenter}
        onClick={() => modelCenter && set({ center: [modelCenter.x, modelCenter.y] })}
      >
        {t('office.cad.viewport.centerOnModel')}
      </button>
      <label className="cad-field">
        <span>{t('office.cad.viewport.twist')}</span>
        <NumberField
          value={vp.twist}
          label={t('office.cad.viewport.twist')}
          accept={(n) => n > -360 && n < 360}
          disabled={viewOff}
          onCommit={(twist) => set({ twist })}
        />
      </label>
      <label className="cad-check">
        <input
          type="checkbox"
          checked={locked}
          disabled={readOnly || !!vp.system}
          onChange={(e) => set({ locked: e.target.checked })}
        />
        <span>{t('office.cad.viewport.locked')}</span>
      </label>
      <label className="cad-check">
        <input
          type="checkbox"
          checked={vp.on}
          disabled={readOnly || locked || !!vp.system}
          onChange={(e) => set({ on: e.target.checked })}
        />
        <span>{t('office.cad.viewport.on')}</span>
      </label>
      {vp.warnings && vp.warnings.length > 0 && (
        <ul className="cad-types">
          {vp.warnings.map((w) => (
            <li key={w}>{t(`office.cad.viewport.warning.${w}`, { defaultValue: w })}</li>
          ))}
        </ul>
      )}
      <button className="cad-small-btn danger" disabled={readOnly} onClick={onDelete}>
        {t('office.cad.viewport.delete')}
      </button>
    </aside>
  );
}
