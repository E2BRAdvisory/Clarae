// The pane that edits the chart in front (ADR-0081): its type, title, legend, axis titles, and the series
// with their ranges and colors. Every change is one setChart command of the engine (a step of undo); a chart the
// model cannot change (a combination, a type that is not drawn) says why and only takes a title and a legend.
import { useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import type { ChartInfo } from '../app/sheetModel';
import { seriesColor } from '../office/chart/palette';
import {
  CHART_TYPES,
  LEGEND_POSITIONS,
  categoriesRef,
  editableType,
  seriesPatch,
  seriesReorder,
  setChartOp,
  valuesRef,
} from './objects';
import type { SheetModel } from '../app/api';

type Patch = NonNullable<SheetModel.Op['chart']>;

/** A text that is sent when it is left or confirmed, not at every key. */
function CommitInput({
  label,
  value,
  disabled,
  onCommit,
  testId,
}: {
  label: string;
  value: string;
  disabled?: boolean;
  onCommit: (v: string) => void;
  testId?: string;
}) {
  const [v, setV] = useState(value);
  // what the engine says now replaces a draft the user has left
  const [seen, setSeen] = useState(value);
  if (seen !== value) {
    setSeen(value);
    setV(value);
  }
  const send = (): void => {
    if (v !== value) onCommit(v);
  };
  return (
    <label className="sheet-field">
      <span>{label}</span>
      <input
        type="text"
        value={v}
        disabled={disabled}
        data-testid={testId}
        spellCheck={false}
        onChange={(e) => setV(e.target.value)}
        onBlur={send}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault();
            send();
          }
        }}
      />
    </label>
  );
}

export function PaneFrame({
  title,
  onClose,
  testId,
  children,
}: {
  title: string;
  onClose: () => void;
  testId: string;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  return (
    <aside className="sheet-pane" role="complementary" aria-label={title} data-testid={testId}>
      <header className="sheet-pane-head">
        <h2>{title}</h2>
        <button
          type="button"
          className="icon-button"
          aria-label={t('common.close')}
          onClick={onClose}
        >
          <span aria-hidden="true">×</span>
        </button>
      </header>
      <div className="sheet-pane-body">{children}</div>
    </aside>
  );
}

/** A pane with nothing to show yet: it says what to select. */
export function EmptyPane({
  title,
  message,
  onClose,
}: {
  title: string;
  message: string;
  onClose: () => void;
}) {
  return (
    <PaneFrame title={title} onClose={onClose} testId="sheet-empty-pane">
      <p className="sheet-pane-note" role="status">
        {message}
      </p>
    </PaneFrame>
  );
}

export function ChartPane({
  info,
  readOnly,
  apply,
  onDelete,
  onClose,
}: {
  info: ChartInfo;
  readOnly: boolean;
  /** Sends a change of the chart as one step. */
  apply: (op: ReturnType<typeof setChartOp>) => void;
  onDelete: () => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const chart = info.chart;
  const set = (patch: Patch): void => apply(setChartOp(info.id, patch));
  if (!chart)
    return (
      <PaneFrame title={t('office.chart.paneTitle')} onClose={onClose} testId="sheet-chart-pane">
        <p className="sheet-pane-note" role="status">
          {t('office.chart.unreadable')} {info.error ?? ''}
        </p>
        <button type="button" disabled={readOnly} onClick={onDelete}>
          {t('commands.sheet_chart_delete')}
        </button>
      </PaneFrame>
    );
  const kind = editableType(chart);
  const editable = chart.editable && !readOnly;
  const all = chart.plots.flatMap((p) => p.series);
  const cat = chart.axes?.find((a) => a.kind === 'cat' || a.kind === 'date');
  const val = chart.axes?.find((a) => a.kind === 'val');
  return (
    <PaneFrame title={t('office.chart.paneTitle')} onClose={onClose} testId="sheet-chart-pane">
      {(!chart.editable || !chart.drawn) && (
        <p className="sheet-pane-note" role="status" data-testid="sheet-chart-reason">
          {chart.reason
            ? t('office.chart.notEditable', { reason: chart.reason })
            : t('office.chart.notEditableType')}
        </p>
      )}
      <label className="sheet-field">
        <span>{t('office.chart.type')}</span>
        <select
          value={kind ?? chart.kind}
          disabled={!editable}
          data-testid="sheet-chart-type"
          onChange={(e) => set({ type: e.target.value })}
        >
          {kind === null && (
            <option value={chart.kind}>
              {t(`office.chart.kinds.${chart.kind}`, { defaultValue: chart.kind })}
            </option>
          )}
          {CHART_TYPES.map((g) => (
            <optgroup key={g.group} label={t(`office.chart.groups.${g.group}`)}>
              {g.types.map((x) => (
                <option key={x} value={x}>
                  {t(`office.chart.kinds.${x}`)}
                </option>
              ))}
            </optgroup>
          ))}
        </select>
      </label>
      <CommitInput
        label={t('office.chart.title')}
        value={chart.title ?? ''}
        disabled={readOnly}
        testId="sheet-chart-title"
        onCommit={(v) => set({ title: v })}
      />
      <label className="sheet-field">
        <span>{t('office.chart.legend')}</span>
        <select
          value={chart.legend?.pos ?? ''}
          disabled={readOnly}
          data-testid="sheet-chart-legend"
          onChange={(e) => set({ legend: e.target.value })}
        >
          {LEGEND_POSITIONS.map((pos) => (
            <option key={pos} value={pos}>
              {t(`office.chart.legends.${pos === '' ? 'none' : pos}`)}
            </option>
          ))}
        </select>
      </label>
      {editable && chart.plots[0]?.type !== 'pie' && chart.plots[0]?.type !== 'doughnut' && (
        <>
          <CommitInput
            label={t('office.chart.catTitle')}
            value={cat?.title ?? ''}
            onCommit={(v) => set({ catTitle: v })}
          />
          <CommitInput
            label={t('office.chart.valTitle')}
            value={val?.title ?? ''}
            onCommit={(v) => set({ valTitle: v })}
          />
        </>
      )}
      {editable && (
        <>
          <label className="sheet-check">
            <input
              type="checkbox"
              checked={chart.plotVisOnly}
              onChange={(e) => set({ plotVisOnly: e.target.checked })}
            />
            <span>{t('office.chart.visibleOnly')}</span>
          </label>
          <label className="sheet-field">
            <span>{t('office.chart.blanks')}</span>
            <select
              value={chart.dispBlanksAs ?? 'gap'}
              onChange={(e) => set({ dispBlanksAs: e.target.value })}
            >
              {['gap', 'zero', 'span'].map((b) => (
                <option key={b} value={b}>
                  {t(`office.chart.blanksAs.${b}`)}
                </option>
              ))}
            </select>
          </label>
          <h3 className="sheet-pane-sub">{t('office.chart.seriesTitle')}</h3>
          <ol className="sheet-series-list" aria-label={t('office.chart.seriesTitle')}>
            {all.map((s, i) => (
              <li key={s.idx} className="sheet-series" data-testid="sheet-chart-series">
                <div className="sheet-series-head">
                  <input
                    type="color"
                    className="office-color"
                    aria-label={t('office.chart.seriesColor', { n: i + 1 })}
                    value={
                      /^#[0-9a-f]{6}$/i.test(s.color ?? '')
                        ? (s.color as string)
                        : seriesColor(s, i)
                    }
                    onChange={(e) =>
                      set({ series: seriesPatch(chart, i, { color: e.target.value }) })
                    }
                  />
                  <span className="sheet-series-n">{t('office.chart.series', { n: i + 1 })}</span>
                  <button
                    type="button"
                    className="icon-button"
                    aria-label={t('office.chart.seriesUp', { n: i + 1 })}
                    disabled={i === 0}
                    onClick={() => set({ series: seriesReorder(chart, i, 'up') })}
                  >
                    <span aria-hidden="true">↑</span>
                  </button>
                  <button
                    type="button"
                    className="icon-button"
                    aria-label={t('office.chart.seriesDown', { n: i + 1 })}
                    disabled={i === all.length - 1}
                    onClick={() => set({ series: seriesReorder(chart, i, 'down') })}
                  >
                    <span aria-hidden="true">↓</span>
                  </button>
                  <button
                    type="button"
                    className="icon-button"
                    aria-label={t('office.chart.seriesRemove', { n: i + 1 })}
                    disabled={all.length < 2}
                    onClick={() => set({ series: seriesReorder(chart, i, 'remove') })}
                  >
                    <span aria-hidden="true">×</span>
                  </button>
                </div>
                <CommitInput
                  label={t('office.chart.seriesName')}
                  value={s.name ?? ''}
                  onCommit={(v) => set({ series: seriesPatch(chart, i, { name: v }) })}
                />
                <CommitInput
                  label={t('office.chart.seriesValues')}
                  value={valuesRef(s)}
                  testId="sheet-chart-values"
                  onCommit={(v) => set({ series: seriesPatch(chart, i, { val: v }) })}
                />
                <CommitInput
                  label={t('office.chart.seriesCategories')}
                  value={categoriesRef(s)}
                  onCommit={(v) => set({ series: seriesPatch(chart, i, { cat: v }) })}
                />
              </li>
            ))}
          </ol>
        </>
      )}
      <div className="sheet-pane-actions">
        <button type="button" className="danger" disabled={readOnly} onClick={onDelete}>
          {t('commands.sheet_chart_delete')}
        </button>
      </div>
    </PaneFrame>
  );
}
