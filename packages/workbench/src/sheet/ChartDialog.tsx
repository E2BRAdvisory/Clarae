// "Insert chart" (ADR-0081): the gallery of the types, each drawn with the numbers of the selection by the
// same ChartSvg the sheet uses, a larger preview of the one chosen, and the few options of a new chart.
import { useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ChartSvg, useChartTheme } from '../office/chart/ChartSvg';
import { SheetDialog } from './SheetDialogs';
import { CHART_TYPES, LEGEND_POSITIONS, previewChart, type NewChart } from './objects';

/** The cells the preview reads at most: a chart of a larger block is previewed on its start. */
export const PREVIEW_ROWS = 60;
export const PREVIEW_COLS = 12;

export function InsertChartDialog({
  rangeLabel,
  block,
  onApply,
  onClose,
}: {
  rangeLabel: string;
  /** The texts of the cells of the selection, or null while they are read. */
  block: readonly (readonly string[])[] | null;
  onApply: (c: NewChart) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [type, setType] = useState('column');
  const [title, setTitle] = useState('');
  const [inRows, setInRows] = useState(false);
  const [legend, setLegend] = useState('r');
  const root = useRef<HTMLDivElement>(null);
  const theme = useChartTheme(root);
  const model = useMemo(
    () => (block ? previewChart(block, type, inRows, { title, legend }) : null),
    [block, type, inRows, title, legend],
  );
  const minis = useMemo(
    () =>
      new Map(
        CHART_TYPES.flatMap((g) => g.types).map((x) => [
          x,
          block ? previewChart(block, x, inRows) : null,
        ]),
      ),
    [block, inRows],
  );
  const announce = block && !model ? t('office.chart.noNumbers') : '';
  return (
    <SheetDialog
      title={t('commands.sheet_chart_insert')}
      onClose={onClose}
      onSubmit={() => onApply({ type, title: title.trim(), seriesInRows: inRows, legend })}
      okLabel={t('office.chart.insert')}
      okDisabled={block !== null && !model}
      testId="sheet-chart-dialog"
    >
      <div ref={root} className="sheet-chart-dialog">
        <p className="muted">{t('office.chart.dataFrom', { range: rangeLabel })}</p>
        <div className="sheet-chart-gallery" role="radiogroup" aria-label={t('office.chart.type')}>
          {CHART_TYPES.map((g) => (
            <fieldset key={g.group} className="sheet-chart-group">
              <legend>{t(`office.chart.groups.${g.group}`)}</legend>
              {g.types.map((x) => {
                const mini = minis.get(x) ?? null;
                return (
                  <label key={x} className={'sheet-chart-type' + (x === type ? ' selected' : '')}>
                    <input
                      type="radio"
                      name="chart-type"
                      value={x}
                      checked={x === type}
                      onChange={() => setType(x)}
                      data-testid={'sheet-chart-type-' + x}
                    />
                    <span className="sheet-chart-thumb" aria-hidden="true">
                      {mini ? <ChartSvg chart={mini} width={92} height={60} theme={theme} /> : null}
                    </span>
                    <span>{t(`office.chart.kinds.${x}`)}</span>
                  </label>
                );
              })}
            </fieldset>
          ))}
        </div>
        <div className="sheet-chart-preview" data-testid="sheet-chart-preview">
          {model ? (
            <ChartSvg chart={model} width={380} height={230} theme={theme} />
          ) : (
            <p className="muted" role="status">
              {announce || t('office.loading')}
            </p>
          )}
        </div>
        <label className="sheet-field">
          <span>{t('office.chart.title')}</span>
          <input
            type="text"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            data-testid="sheet-chart-new-title"
          />
        </label>
        <label className="sheet-field">
          <span>{t('office.chart.legend')}</span>
          <select value={legend} onChange={(e) => setLegend(e.target.value)}>
            {LEGEND_POSITIONS.map((pos) => (
              <option key={pos} value={pos}>
                {t(`office.chart.legends.${pos === '' ? 'none' : pos}`)}
              </option>
            ))}
          </select>
        </label>
        <label className="sheet-check">
          <input type="checkbox" checked={inRows} onChange={(e) => setInRows(e.target.checked)} />
          <span>{t('office.chart.seriesInRows')}</span>
        </label>
      </div>
    </SheetDialog>
  );
}
