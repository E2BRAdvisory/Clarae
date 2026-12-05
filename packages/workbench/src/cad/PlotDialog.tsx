// Page setup and plot of the technical drawing (ADR-0084): the sheet (a standard one or its sides, the
// orientation, the margins), what is plotted (the layout, the extents, the limits, the last view or a window),
// the scale (fit, a standard one or "N mm = M units"), the strokes (physical lineweights, a minimum, color,
// gray or all black) and a preview of the page with its margins and viewports. From a layout the dialog also
// keeps the page setup in the drawing; "Plot" sends the request and opens the print dialog with a page of
// the sheet's size. The view runs both: the dialog only gathers the choices and shows what was refused.
import { useId, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Dialog } from '@clarae/ui';
import { NumberField } from './CadFields';
import {
  orientationOf,
  paperDims,
  plotProblem,
  rectOf,
  scaleLabel,
  standardScale,
  STANDARD_SCALES,
  type LayoutInfo,
  type PaperSize,
  type PlotArea,
  type PlotColor,
  type PlotSettings,
  type ViewportInfo,
} from './layout';

const CLASSES = { backdrop: 'modal-backdrop', dialog: 'modal dialog cad-dialog' };
const CUSTOM = '';

interface Props {
  /** The layout the dialog was opened from, or null for the model. */
  layout: LayoutInfo | null;
  viewports: readonly ViewportInfo[];
  papers: readonly PaperSize[];
  initial: PlotSettings;
  readOnly: boolean;
  /** The last thing refused (translated), shown in the dialog. */
  error: string;
  busy: boolean;
  onPlot: (s: PlotSettings) => void;
  /** Keeps the page setup in the layout (only from a layout). */
  onApply: (s: PlotSettings) => void;
  /** The window is drawn on the screen: the dialog closes and comes back with the corners. */
  onPickWindow: (s: PlotSettings) => void;
  onClose: () => void;
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="cad-field">
      <span>{label}</span>
      {children}
    </label>
  );
}

export function PlotDialog(p: Props) {
  const { t } = useTranslation();
  const [s, setS] = useState(p.initial);
  const formId = useId();
  const inLayout = p.layout !== null;
  const set = (patch: Partial<PlotSettings>): void => setS((x) => ({ ...x, ...patch }));
  const problem = plotProblem(s);
  const areas: PlotArea[] = inLayout
    ? ['layout', 'extents', 'limits', 'view', 'display', 'window']
    : ['extents', 'limits', 'display', 'window'];
  const scaleOn = !s.fit && (s.area !== 'layout' || !inLayout);
  const std = standardScale(s.scale);

  const setPaper = (name: string): void => {
    if (name === CUSTOM) return set({ paper: '' });
    const d = paperDims(p.papers, name, s.orientation);
    if (d) set({ paper: name, w: d.w, h: d.h });
  };
  const setOrientation = (o: 'landscape' | 'portrait'): void => {
    const long = Math.max(s.w, s.h);
    const short = Math.min(s.w, s.h);
    set({
      orientation: o,
      w: o === 'landscape' ? long : short,
      h: o === 'landscape' ? short : long,
    });
  };
  const margin = (i: 0 | 1 | 2 | 3) => (n: number) => {
    const m: [number, number, number, number] = [...s.margins];
    m[i] = n;
    set({ margins: m });
  };
  const win = s.window ?? [0, 0, 0, 0];
  const setWin = (i: 0 | 1 | 2 | 3) => (n: number) => {
    const w: [number, number, number, number] = [...win] as [number, number, number, number];
    w[i] = n;
    set({ window: w });
  };
  const nonNeg = (n: number): boolean => n >= 0;
  const positive = (n: number): boolean => n > 0;
  const any = (): boolean => true;

  return (
    <Dialog
      title={
        inLayout
          ? t('office.cad.plot.titleLayout', { name: p.layout?.name ?? '' })
          : t('office.cad.plot.titleModel')
      }
      onClose={p.onClose}
      classNames={CLASSES}
      closeOnBackdrop
    >
      <form
        id={formId}
        data-testid="cad-plot"
        noValidate
        onSubmit={(e) => {
          e.preventDefault();
          if (!problem && !p.busy) p.onPlot(s);
        }}
      >
        <div className="cad-dialog-body">
          <div className="cad-dialog-fields">
            <fieldset className="cad-fieldset">
              <legend>{t('office.cad.plot.sheet')}</legend>
              <Field label={t('office.cad.plot.paper')}>
                <select
                  value={s.paper}
                  disabled={inLayout && p.readOnly}
                  onChange={(e) => setPaper(e.target.value)}
                >
                  {p.papers.map((x) => (
                    <option key={x.name} value={x.name}>
                      {x.name} ({Math.max(x.w, x.h)} × {Math.min(x.w, x.h)})
                    </option>
                  ))}
                  <option value={CUSTOM}>{t('office.cad.plot.custom')}</option>
                </select>
              </Field>
              {s.paper === CUSTOM && (
                <div className="cad-row">
                  <Field label={t('office.cad.plot.width')}>
                    <NumberField
                      value={s.w}
                      label={t('office.cad.plot.width')}
                      accept={positive}
                      onCommit={(w) => set({ w })}
                    />
                  </Field>
                  <Field label={t('office.cad.plot.height')}>
                    <NumberField
                      value={s.h}
                      label={t('office.cad.plot.height')}
                      accept={positive}
                      onCommit={(h) => set({ h })}
                    />
                  </Field>
                </div>
              )}
              <Field label={t('office.cad.plot.orientation')}>
                <select
                  value={orientationOf(s.w, s.h)}
                  onChange={(e) => setOrientation(e.target.value as 'landscape' | 'portrait')}
                >
                  <option value="landscape">{t('office.cad.plot.landscape')}</option>
                  <option value="portrait">{t('office.cad.plot.portrait')}</option>
                </select>
              </Field>
              {inLayout && (
                <>
                  <Field label={t('office.cad.plot.rotation')}>
                    <select
                      value={s.rotation}
                      onChange={(e) =>
                        set({ rotation: Number(e.target.value) as 0 | 90 | 180 | 270 })
                      }
                    >
                      {[0, 90, 180, 270].map((r) => (
                        <option key={r} value={r}>
                          {r}°
                        </option>
                      ))}
                    </select>
                  </Field>
                  <Field label={t('office.cad.plot.units')}>
                    <select
                      value={s.units}
                      onChange={(e) => set({ units: Number(e.target.value) === 0 ? 0 : 1 })}
                    >
                      <option value={1}>{t('office.cad.plot.millimetres')}</option>
                      <option value={0}>{t('office.cad.plot.inches')}</option>
                    </select>
                  </Field>
                </>
              )}
              <div className="cad-row" role="group" aria-label={t('office.cad.plot.margins')}>
                {(['marginLeft', 'marginBottom', 'marginRight', 'marginTop'] as const).map(
                  (k, i) => (
                    <Field key={k} label={t(`office.cad.plot.${k}`)}>
                      <NumberField
                        value={s.margins[i as 0 | 1 | 2 | 3]}
                        label={t(`office.cad.plot.${k}`)}
                        accept={nonNeg}
                        onCommit={margin(i as 0 | 1 | 2 | 3)}
                      />
                    </Field>
                  ),
                )}
              </div>
            </fieldset>

            <fieldset className="cad-fieldset">
              <legend>{t('office.cad.plot.what')}</legend>
              <Field label={t('office.cad.plot.area')}>
                <select value={s.area} onChange={(e) => set({ area: e.target.value as PlotArea })}>
                  {areas.map((a) => (
                    <option key={a} value={a}>
                      {t(`office.cad.plot.areas.${a}`)}
                    </option>
                  ))}
                </select>
              </Field>
              {s.area === 'window' && (
                <div className="cad-row" role="group" aria-label={t('office.cad.plot.window')}>
                  {(['x1', 'y1', 'x2', 'y2'] as const).map((k, i) => (
                    <Field key={k} label={k}>
                      <NumberField
                        value={win[i as 0 | 1 | 2 | 3]}
                        label={t('office.cad.plot.window') + ' ' + k}
                        accept={any}
                        onCommit={setWin(i as 0 | 1 | 2 | 3)}
                      />
                    </Field>
                  ))}
                  <button type="button" className="cad-small-btn" onClick={() => p.onPickWindow(s)}>
                    {t('office.cad.plot.pickWindow')}
                  </button>
                </div>
              )}
              <label className="cad-check">
                <input
                  type="checkbox"
                  checked={s.fit}
                  disabled={inLayout && s.area === 'layout'}
                  onChange={(e) => set({ fit: e.target.checked })}
                />
                <span>{t('office.cad.plot.fit')}</span>
              </label>
              <Field label={t('office.cad.plot.scale')}>
                <select
                  value={std ? scaleLabel(std) : CUSTOM}
                  disabled={!scaleOn}
                  onChange={(e) => {
                    const hit = STANDARD_SCALES.find((x) => scaleLabel(x) === e.target.value);
                    if (hit) set({ scale: { ...hit } });
                  }}
                >
                  {STANDARD_SCALES.map((x) => (
                    <option key={scaleLabel(x)} value={scaleLabel(x)}>
                      {scaleLabel(x)}
                    </option>
                  ))}
                  <option value={CUSTOM}>{t('office.cad.plot.custom')}</option>
                </select>
              </Field>
              <div className="cad-row" role="group" aria-label={t('office.cad.plot.customScale')}>
                <Field label={t('office.cad.plot.scaleMm')}>
                  <NumberField
                    value={s.scale.num}
                    label={t('office.cad.plot.scaleMm')}
                    accept={positive}
                    disabled={!scaleOn}
                    onCommit={(num) => set({ scale: { ...s.scale, num } })}
                  />
                </Field>
                <Field label={t('office.cad.plot.scaleUnits')}>
                  <NumberField
                    value={s.scale.den}
                    label={t('office.cad.plot.scaleUnits')}
                    accept={positive}
                    disabled={!scaleOn}
                    onCommit={(den) => set({ scale: { ...s.scale, den } })}
                  />
                </Field>
              </div>
              <label className="cad-check">
                <input
                  type="checkbox"
                  checked={s.center}
                  onChange={(e) => set({ center: e.target.checked })}
                />
                <span>{t('office.cad.plot.center')}</span>
              </label>
            </fieldset>

            <fieldset className="cad-fieldset">
              <legend>{t('office.cad.plot.strokes')}</legend>
              <label className="cad-check">
                <input
                  type="checkbox"
                  checked={s.lineweights}
                  onChange={(e) => set({ lineweights: e.target.checked })}
                />
                <span>{t('office.cad.plot.lineweights')}</span>
              </label>
              <Field label={t('office.cad.plot.minLine')}>
                <NumberField
                  value={s.minLineMM}
                  label={t('office.cad.plot.minLine')}
                  accept={(n) => n >= 0 && n <= 5}
                  onCommit={(minLineMM) => set({ minLineMM })}
                />
              </Field>
              <Field label={t('office.cad.plot.color')}>
                <select
                  value={s.color}
                  onChange={(e) => set({ color: e.target.value as PlotColor })}
                >
                  <option value="color">{t('office.cad.plot.colors.color')}</option>
                  <option value="gray">{t('office.cad.plot.colors.gray')}</option>
                  <option value="mono">{t('office.cad.plot.colors.mono')}</option>
                </select>
              </Field>
            </fieldset>
          </div>
          <PagePreview
            s={s}
            layout={p.layout}
            viewports={p.viewports}
            label={t('office.cad.plot.preview')}
          />
        </div>
        <p className="cad-hint muted">{t('office.cad.plot.hint')}</p>
        {problem && (
          <p className="cad-locked-note" role="alert">
            {t(`office.cad.plot.invalid.${problem}`)}
          </p>
        )}
        {p.error && (
          <p className="cad-locked-note" role="alert">
            {p.error}
          </p>
        )}
        <div className="actions">
          <button type="button" onClick={p.onClose}>
            {t('common.cancel')}
          </button>
          {inLayout && (
            <button
              type="button"
              disabled={!!problem || p.readOnly || p.busy}
              onClick={() => p.onApply(s)}
            >
              {t('office.cad.plot.apply')}
            </button>
          )}
          <button type="submit" className="primary" disabled={!!problem || p.busy}>
            {t('office.cad.plot.plot')}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

/** The sheet drawn small: the paper, the margins and, from a layout, the frames of its viewports. */
function PagePreview({
  s,
  layout,
  viewports,
  label,
}: {
  s: PlotSettings;
  layout: LayoutInfo | null;
  viewports: readonly ViewportInfo[];
  label: string;
}) {
  const w = s.w > 0 ? s.w : 1;
  const h = s.h > 0 ? s.h : 1;
  const [l, b, r, tp] = s.margins;
  const inner = { x: l, y: tp, w: Math.max(0, w - l - r), h: Math.max(0, h - b - tp) };
  const showVps = layout !== null && s.area === 'layout';
  return (
    <svg
      className="cad-preview"
      viewBox={`0 0 ${w} ${h}`}
      role="img"
      aria-label={label}
      preserveAspectRatio="xMidYMid meet"
    >
      <rect className="cad-preview-paper" x={0} y={0} width={w} height={h} />
      <rect
        className="cad-preview-margin"
        x={inner.x}
        y={inner.y}
        width={inner.w}
        height={inner.h}
      />
      {showVps &&
        viewports.map((v) => {
          const rc = rectOf(v);
          if (!rc || v.system) return null;
          return (
            <rect
              key={v.id}
              className="cad-preview-viewport"
              x={rc.x1}
              y={h - rc.y2}
              width={rc.x2 - rc.x1}
              height={rc.y2 - rc.y1}
            />
          );
        })}
    </svg>
  );
}
