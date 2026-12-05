// The chart model a chart shape is drawn from (ADR-0081): the model of the file while the shape is as it was read,
// else one made from its data table (a new chart, or one the user changed), keeping the colors of the series the
// file gave. The shared ChartSvg draws it. This is in the lazy chunk of the charts with the drawing.
import type { ChartModel, ChartPlot, ChartSeries } from '../app/sheetModel';
import { LAYOUT } from '../sheet/objects';
import type { ChartInfo } from './model';

/** The chart model of a chart shape, or null when it has neither a model nor a table that can be drawn. */
export function chartModelOf(chart: ChartInfo): ChartModel | null {
  if (chart.model) return chart.model;
  const table = chart.table;
  const L = LAYOUT[chart.kind];
  if (!table || !L || table.series.length === 0) return null;
  const xy = L.family === 'scatter';
  const series: ChartSeries[] = table.series.map((s, i) => {
    const out: ChartSeries = {
      idx: i,
      order: i,
      name: s.name ?? '',
      val: { kind: 'num', num: s.values as number[] },
    };
    if (xy) {
      out.xVal = { kind: 'num', num: (s.x ?? s.values.map((_, k) => k + 1)) as number[] };
      out.yVal = out.val as NonNullable<ChartSeries['val']>;
    } else if (table.categories) out.cat = { kind: 'str', str: table.categories };
    return out;
  });
  const plot: ChartPlot = {
    type: L.family,
    series,
    ...(L.dir ? { dir: L.dir } : {}),
    ...(L.grouping ? { grouping: L.grouping } : {}),
    ...(L.markers ? { markers: true } : {}),
    ...(L.style ? { style: L.style } : {}),
    ...(L.hole ? { hole: L.hole } : {}),
    axisIds: [1, 2],
  };
  const pie = L.family === 'pie' || L.family === 'doughnut';
  const barH = L.dir === 'bar';
  const axis = (
    id: number,
    kind: string,
    pos: string,
    title: string | undefined,
    grid: boolean,
  ) => ({
    id,
    kind,
    pos,
    ...(grid ? { gridlines: true } : {}),
    ...(title ? { title } : {}),
  });
  return {
    format: 'c',
    kind: chart.kind,
    drawn: true,
    editable: true,
    plotVisOnly: true,
    plots: [plot],
    axes: pie
      ? []
      : xy
        ? [axis(1, 'val', 'b', chart.catTitle, false), axis(2, 'val', 'l', chart.valTitle, true)]
        : [
            axis(1, 'cat', barH ? 'l' : 'b', chart.catTitle, false),
            axis(2, 'val', barH ? 'b' : 'l', chart.valTitle, true),
          ],
    ...(chart.title ? { title: chart.title } : {}),
    ...(chart.legend ? { legend: { pos: chart.legend } } : {}),
  };
}
