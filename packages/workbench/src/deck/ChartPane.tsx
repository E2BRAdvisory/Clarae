// The chart section of the format pane (ADR-0081): the kind, the titles and the legend of the selected chart, and
// the editor of its data table (a grid of categories and series with rows and series to add and remove). Each
// edit is a step of the deck's history; the core writes the table into the chart and its embedded workbook at the
// next save. A chart the core cannot edit says why, and can still be moved, resized, deleted and titled. A lazy chunk.
import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import type { DeckActions } from './actions';
import {
  CHART_GROUPS,
  CHART_KINDS,
  LEGENDS,
  addRow,
  addSeries,
  canAddRow,
  canAddSeries,
  cellText,
  isPie,
  isScatter,
  parseCell,
  removeRow,
  removeSeries,
  rowsOf,
  setCategory,
  setSeriesName,
  setValue,
} from './chartOps';
import type { ChartInfo, ChartTable } from './model';

/** The most rows and series the grid draws: a larger table is edited in its first part (the rest is kept). */
const GRID_ROWS = 200;
const GRID_SERIES = 30;

/** A box of text committed when it is left or Enter is pressed; Escape gives the value back. */
function Cell({
  label,
  value,
  disabled,
  onCommit,
  className,
}: {
  label: string;
  value: string;
  disabled: boolean;
  onCommit: (text: string) => boolean | void;
  className?: string;
}) {
  return (
    <input
      key={value}
      type="text"
      className={className}
      aria-label={label}
      defaultValue={value}
      disabled={disabled}
      onBlur={(e) => {
        if (e.target.value === value) return;
        // false: the text is not a value the cell takes (the old one comes back)
        if (onCommit(e.target.value) === false) e.target.value = value;
      }}
      onKeyDown={(e) => {
        e.stopPropagation();
        if (e.key === 'Enter') e.currentTarget.blur();
        else if (e.key === 'Escape') {
          e.currentTarget.value = value;
          e.currentTarget.blur();
        }
      }}
    />
  );
}

function DataGrid({
  chart,
  table,
  disabled,
  onChange,
}: {
  chart: ChartInfo;
  table: ChartTable;
  disabled: boolean;
  onChange: (t: ChartTable, key?: string) => void;
}) {
  const { t } = useTranslation();
  const scatter = isScatter(chart.kind);
  const rows = rowsOf(table);
  const shownRows = Math.min(rows, GRID_ROWS);
  const shownSeries = table.series.slice(0, GRID_SERIES);
  const seriesName = (i: number): string =>
    table.series[i]?.name || t('office.chart.series', { n: i + 1 });
  const number =
    (apply: (v: number | null) => ChartTable) =>
    (text: string): boolean => {
      const v = parseCell(text);
      if (v === undefined) return false;
      onChange(apply(v), 'cell');
      return true;
    };
  return (
    <div className="pp-chart-data" data-testid="deck-chart-data">
      <div className="pp-chart-scroll">
        <table>
          <thead>
            <tr>
              <th scope="col" className="pp-chart-corner">
                <span className="sr-only">{t('office.deck.chart.row')}</span>
              </th>
              {!scatter && <th scope="col">{t('office.deck.chart.categories')}</th>}
              {shownSeries.map((s, i) => (
                <th scope="col" key={i} colSpan={scatter ? 2 : 1}>
                  <Cell
                    label={t('office.deck.chart.seriesName', { n: i + 1 })}
                    value={s.name ?? ''}
                    disabled={disabled}
                    onCommit={(text) => onChange(setSeriesName(table, i, text), 'name')}
                  />
                  <button
                    type="button"
                    className="pp-chart-x"
                    disabled={disabled || table.series.length <= 1}
                    aria-label={t('office.deck.chart.removeSeries', { name: seriesName(i) })}
                    title={t('office.deck.chart.removeSeries', { name: seriesName(i) })}
                    onClick={() => onChange(removeSeries(table, i))}
                  >
                    ×
                  </button>
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {Array.from({ length: shownRows }, (_, r) => (
              <tr key={r}>
                <th scope="row">
                  <button
                    type="button"
                    className="pp-chart-x"
                    disabled={disabled || rows <= 1}
                    aria-label={t('office.deck.chart.removeRow', { n: r + 1 })}
                    title={t('office.deck.chart.removeRow', { n: r + 1 })}
                    onClick={() => onChange(removeRow(table, r))}
                  >
                    ×
                  </button>
                </th>
                {!scatter && (
                  <td>
                    <Cell
                      label={t('office.deck.chart.categoryOf', { n: r + 1 })}
                      value={table.categories?.[r] ?? ''}
                      disabled={disabled}
                      onCommit={(text) => onChange(setCategory(table, r, text), 'cell')}
                    />
                  </td>
                )}
                {shownSeries.flatMap((s, i) => [
                  ...(scatter
                    ? [
                        <td key={`x${i}`}>
                          <Cell
                            label={t('office.deck.chart.xOf', { name: seriesName(i), n: r + 1 })}
                            value={cellText(s.x?.[r])}
                            disabled={disabled}
                            className="pp-chart-num"
                            onCommit={number((v) => setValue(table, i, r, v, true))}
                          />
                        </td>,
                      ]
                    : []),
                  <td key={i}>
                    <Cell
                      label={t('office.deck.chart.valueOf', { name: seriesName(i), n: r + 1 })}
                      value={cellText(s.values[r])}
                      disabled={disabled}
                      className="pp-chart-num"
                      onCommit={number((v) => setValue(table, i, r, v))}
                    />
                  </td>,
                ])}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {(rows > shownRows || table.series.length > shownSeries.length) && (
        <p className="pp-hint">{t('office.deck.chart.truncated')}</p>
      )}
      <div className="pp-row">
        <button
          type="button"
          disabled={disabled || !canAddRow(table)}
          onClick={() => onChange(addRow(table, chart.kind))}
        >
          {t('office.deck.chart.addRow')}
        </button>
        <button
          type="button"
          disabled={disabled || !canAddSeries(table, chart.kind)}
          onClick={() => onChange(addSeries(table, chart.kind))}
        >
          {t('office.deck.chart.addSeries')}
        </button>
      </div>
      {isPie(chart.kind) && <p className="pp-hint">{t('office.deck.chart.pieOne')}</p>}
    </div>
  );
}

export default function ChartSection({
  chart,
  actions,
  disabled,
}: {
  chart: ChartInfo;
  actions: DeckActions;
  disabled: boolean;
}) {
  const { t } = useTranslation();
  const id = useId();
  const known = CHART_KINDS.includes(chart.kind);
  const pie = isPie(chart.kind);
  const text = (
    label: string,
    value: string,
    key: 'title' | 'catTitle' | 'valTitle',
    testId?: string,
  ) => (
    <label className="pp-row">
      <span>{label}</span>
      <input
        key={value}
        type="text"
        aria-label={label}
        defaultValue={value}
        disabled={disabled}
        {...(testId ? { 'data-testid': testId } : {})}
        onBlur={(e) => {
          if (e.target.value !== value) actions.setChart({ [key]: e.target.value });
        }}
        onKeyDown={(e) => {
          e.stopPropagation();
          if (e.key === 'Enter') e.currentTarget.blur();
          else if (e.key === 'Escape') {
            e.currentTarget.value = value;
            e.currentTarget.blur();
          }
        }}
      />
    </label>
  );
  return (
    <div data-testid="deck-chart-section" id={id}>
      {!chart.editable && (
        <p className="pp-hint">
          {chart.reason
            ? t('office.chart.notEditable', { reason: chart.reason })
            : t('office.chart.notEditableType')}
        </p>
      )}
      <label className="pp-row">
        <span>{t('office.chart.type')}</span>
        <select
          aria-label={t('office.chart.type')}
          value={known ? chart.kind : 'other'}
          disabled={disabled || !chart.editable}
          onChange={(e) => actions.setChart({ kind: e.target.value })}
        >
          {!known && (
            <option value="other">
              {t(`office.chart.kinds.${chart.kind || 'other'}`, { defaultValue: chart.kind })}
            </option>
          )}
          {CHART_GROUPS.map((g) => (
            <optgroup key={g.group} label={t(`office.chart.groups.${g.group}`)}>
              {g.types.map((k) => (
                <option key={k} value={k}>
                  {t(`office.chart.kinds.${k}`)}
                </option>
              ))}
            </optgroup>
          ))}
        </select>
      </label>
      {text(t('office.chart.title'), chart.title ?? '', 'title', 'deck-chart-title')}
      {!pie && text(t('office.chart.catTitle'), chart.catTitle ?? '', 'catTitle')}
      {!pie && text(t('office.chart.valTitle'), chart.valTitle ?? '', 'valTitle')}
      <label className="pp-row">
        <span>{t('office.chart.legend')}</span>
        <select
          aria-label={t('office.chart.legend')}
          value={chart.legend ?? ''}
          disabled={disabled}
          onChange={(e) => actions.setChart({ legend: e.target.value })}
        >
          {LEGENDS.map((p) => (
            <option key={p} value={p}>
              {t(`office.chart.legends.${p === '' ? 'none' : p}`)}
            </option>
          ))}
        </select>
      </label>
      {chart.editable && chart.table ? (
        <DataGrid
          chart={chart}
          table={chart.table}
          disabled={disabled}
          onChange={(table, key) => actions.setChart({ table }, key)}
        />
      ) : (
        chart.editable && <p className="pp-hint">{t('office.deck.chart.noTable')}</p>
      )}
    </div>
  );
}
