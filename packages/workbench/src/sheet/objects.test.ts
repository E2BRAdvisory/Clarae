import { describe, expect, it } from 'vitest';
import type { ChartAnchor, ChartModel, PivotInfo } from '../app/sheetModel';
import { colName, geometryOf } from './model';
import {
  EMU_PX,
  anchorBox,
  anchorFromBox,
  addChartOp,
  changeData,
  changePage,
  defaultFields,
  dragBox,
  moveChartOp,
  moveWithin,
  nudgedAnchor,
  parseCellNumber,
  pivotAt,
  placeField,
  previewChart,
  removeData,
  seriesPatch,
  seriesReorder,
  sheetRef,
  sourceRef,
  toggleItem,
  touchesPivot,
  zoneOf,
} from './objects';

const geo = geometryOf(null); // 64 x 20 px cells

const two: ChartAnchor = {
  kind: 'twoCell',
  from: { col: 2, row: 1 },
  to: { col: 6, row: 11 },
};

describe('the anchor of a chart', () => {
  it('is a box on the grid: cells and offsets in EMU', () => {
    expect(anchorBox(two, geo)).toEqual({ x: 128, y: 20, w: 256, h: 200 });
    const off: ChartAnchor = {
      kind: 'twoCell',
      from: { col: 0, colOff: 9525 * 10, row: 0, rowOff: 0 },
      to: { col: 1, colOff: 0, row: 2, rowOff: 0 },
    };
    expect(anchorBox(off, geo)).toEqual({ x: 10, y: 0, w: 54, h: 40 });
    const one: ChartAnchor = {
      kind: 'oneCell',
      from: { col: 1, row: 1 },
      ext: { cx: 9525 * 300, cy: 9525 * 200 },
    };
    expect(anchorBox(one, geo)).toEqual({ x: 64, y: 20, w: 300, h: 200 });
    const abs: ChartAnchor = {
      kind: 'absolute',
      pos: { x: 9525 * 5, y: 9525 * 6 },
      ext: { cx: 9525 * 100, cy: 9525 * 50 },
    };
    expect(anchorBox(abs, geo)).toEqual({ x: 5, y: 6, w: 100, h: 50 });
    expect(anchorBox({ kind: 'twoCell' }, geo)).toBeNull();
  });

  it('follows the zoom of the grid', () => {
    const z = geometryOf(null, 2);
    const one: ChartAnchor = {
      kind: 'oneCell',
      from: { col: 1, row: 0 },
      ext: { cx: 9525 * 100, cy: 9525 * 50 },
    };
    const b = anchorBox(one, z)!;
    expect(b.x).toBe(z.cols.offset(1));
    expect(b.w).toBe(200);
    // and what a drag makes goes back to 100%
    const back = anchorFromBox(one, b, z);
    expect(back).toMatchObject({ kind: 'oneCell', ext: { cx: 9525 * 100, cy: 9525 * 50 } });
  });

  it('comes back from a box as an anchor of the same kind', () => {
    const moved = anchorFromBox(two, { x: 160, y: 40, w: 256, h: 200 }, geo);
    expect(moved).toEqual({
      kind: 'twoCell',
      from: { col: 2, colOff: 32 * EMU_PX, row: 2, rowOff: 0 },
      to: { col: 6, colOff: 32 * EMU_PX, row: 12, rowOff: 0 },
    });
    expect(anchorBox(moved, geo)).toEqual({ x: 160, y: 40, w: 256, h: 200 });
    const abs = anchorFromBox(
      { kind: 'absolute', editAs: 'absolute' },
      { x: 10, y: 20, w: 100, h: 50 },
      geo,
    );
    expect(abs).toEqual({
      kind: 'absolute',
      editAs: 'absolute',
      pos: { x: 10 * EMU_PX, y: 20 * EMU_PX },
      ext: { cx: 100 * EMU_PX, cy: 50 * EMU_PX },
    });
  });

  it('stays on the grid and at a size that can be seen when it is dragged', () => {
    const box = { x: 100, y: 50, w: 200, h: 150 };
    expect(dragBox(box, 'move', -500, -500)).toEqual({ x: 0, y: 0, w: 200, h: 150 });
    expect(dragBox(box, 'se', 50, 10)).toEqual({ x: 100, y: 50, w: 250, h: 160 });
    expect(dragBox(box, 'se', -500, -500)).toMatchObject({ w: 80, h: 60 });
    expect(dragBox(box, 'nw', 20, 10)).toEqual({ x: 120, y: 60, w: 180, h: 140 });
    expect(dragBox(box, 'w', 500, 0)).toMatchObject({ w: 80, x: 220 });
  });

  it('moves by a cell with the arrow keys and resizes with Shift', () => {
    const right = nudgedAnchor(two, geo, 1, 0, false)!;
    expect(anchorBox(right, geo)).toEqual({ x: 192, y: 20, w: 256, h: 200 });
    const left = nudgedAnchor(two, geo, -1, 0, false)!;
    expect(anchorBox(left, geo)?.x).toBe(64);
    const down = nudgedAnchor(two, geo, 0, 1, true)!;
    expect(anchorBox(down, geo)).toMatchObject({ w: 256, h: 220 });
    expect(nudgedAnchor({ kind: 'twoCell' }, geo, 1, 0, false)).toBeNull();
  });
});

describe('the commands of the charts', () => {
  it('are the engine ones', () => {
    expect(
      addChartOp(
        'S',
        { r1: 0, c1: 0, r2: 4, c2: 2 },
        { type: 'pie', title: '', seriesInRows: true, legend: 'b' },
      ),
    ).toEqual({
      op: 'addChart',
      sheet: 'S',
      range: { r1: 0, c1: 0, r2: 4, c2: 2 },
      chart: { type: 'pie', seriesInRows: true, legend: 'b' },
    });
    expect(moveChartOp('xl/charts/chart1.xml', two)).toEqual({
      op: 'moveChart',
      chartId: 'xl/charts/chart1.xml',
      chart: { anchor: two },
    });
  });
});

const model: ChartModel = {
  format: 'c',
  kind: 'column',
  drawn: true,
  editable: true,
  plotVisOnly: true,
  plots: [
    {
      type: 'bar',
      series: [
        { idx: 3, order: 0, name: 'A', val: { f: 'S!$B$2:$B$4' }, cat: { f: 'S!$A$2:$A$4' } },
        { idx: 5, order: 1, name: 'B', val: { f: 'S!$C$2:$C$4' } },
      ],
    },
  ],
};

describe('the series of a chart', () => {
  it('keeps every series (from) and changes the one asked', () => {
    expect(seriesPatch(model, 1, { color: '#ff0000', val: 'S!$D$2:$D$4' })).toEqual([
      { from: 3 },
      { from: 5, color: '#ff0000', val: 'S!$D$2:$D$4' },
    ]);
    const xy: ChartModel = {
      ...model,
      plots: [{ type: 'scatter', series: model.plots[0]!.series }],
    };
    expect(seriesPatch(xy, 0, { val: 'S!$D$1', cat: 'S!$E$1' })).toEqual([
      { from: 3, yVal: 'S!$D$1', xVal: 'S!$E$1' },
      { from: 5 },
    ]);
  });

  it('reorders and removes', () => {
    expect(seriesReorder(model, 0, 'down')).toEqual([{ from: 5 }, { from: 3 }]);
    expect(seriesReorder(model, 0, 'up')).toEqual([{ from: 3 }, { from: 5 }]);
    expect(seriesReorder(model, 0, 'remove')).toEqual([{ from: 5 }]);
  });
});

describe('parseCellNumber', () => {
  it('reads the numbers a cell shows, in both conventions, and refuses text', () => {
    expect(parseCellNumber('1,234.5')).toBe(1234.5);
    expect(parseCellNumber('1.234,5')).toBe(1234.5);
    expect(parseCellNumber('1,234')).toBe(1234);
    expect(parseCellNumber('12,5')).toBe(12.5);
    expect(parseCellNumber('€ 3')).toBe(3);
    expect(parseCellNumber('25%')).toBe(0.25);
    expect(parseCellNumber('(4)')).toBe(-4);
    expect(parseCellNumber('-7')).toBe(-7);
    expect(parseCellNumber('North')).toBeNull();
    expect(parseCellNumber('')).toBeNull();
    expect(parseCellNumber('1.2.3')).toBeNull();
  });
});

describe('previewChart', () => {
  const block = [
    ['', 'Q1', 'Q2'],
    ['North', '10', '20'],
    ['South', '5', '8'],
  ];

  it('takes the series from the columns: a first row names them, a first column gives the categories', () => {
    const c = previewChart(block, 'column', false, { title: 'T', legend: 'r' })!;
    expect(c.plots[0]!.series.map((s) => s.name)).toEqual(['Q1', 'Q2']);
    expect(c.plots[0]!.series[0]!.cat?.str).toEqual(['North', 'South']);
    expect(c.plots[0]!.series[1]!.val?.num).toEqual([20, 8]);
    expect(c.title).toBe('T');
    expect(c.legend?.pos).toBe('r');
    expect(c.plots[0]).toMatchObject({ type: 'bar', dir: 'col', grouping: 'clustered' });
  });

  it('turns the block around when the series are in rows', () => {
    const c = previewChart(block, 'line', true)!;
    expect(c.plots[0]!.series.map((s) => s.name)).toEqual(['North', 'South']);
    expect(c.plots[0]!.series[0]!.cat?.str).toEqual(['Q1', 'Q2']);
  });

  it('uses a numeric first column as the x of a scatter', () => {
    const c = previewChart(
      [
        ['x', 'y'],
        ['1', '2'],
        ['2', '5'],
      ],
      'scatterLines',
      false,
    )!;
    expect(c.plots[0]!.series[0]!.xVal?.num).toEqual([1, 2]);
    expect(c.plots[0]!.series[0]!.yVal?.num).toEqual([2, 5]);
    expect(c.axes?.every((a) => a.kind === 'val')).toBe(true);
  });

  it('gives a pie no axes, and nothing for a block without numbers', () => {
    expect(previewChart(block, 'pie', false)?.axes).toEqual([]);
    expect(
      previewChart(
        [
          ['a', 'b'],
          ['c', 'd'],
        ],
        'column',
        false,
      ),
    ).toBeNull();
    expect(previewChart([], 'column', false)).toBeNull();
  });
});

const pivot = (over: Partial<PivotInfo> = {}): PivotInfo => ({
  id: 'xl/pivotTables/pivotTable1.xml',
  name: 'Sales',
  sheet: 'Pivots',
  location: { r1: 2, c1: 0, r2: 6, c2: 2 },
  area: { r1: 0, c1: 0, r2: 6, c2: 2 },
  source: { sheet: 'Data', ref: 'A1:D9' },
  fields: [
    { name: 'Region', subtotals: true, items: ['N', 'S'] },
    { name: 'Product', subtotals: true },
    { name: 'Month', subtotals: true },
    { name: 'Amount', subtotals: true },
  ],
  rows: [0],
  cols: [1],
  pages: [{ field: 2 }],
  data: [{ field: 3, fn: 'sum', name: 'Sum of Amount', numFmt: '#,##0' }],
  rowGrandTotals: true,
  colGrandTotals: true,
  layout: 'compact',
  ...over,
});

describe('the pivot tables', () => {
  it('know the cells they own, filters included', () => {
    const p = pivot();
    expect(pivotAt([p], 'Pivots', 0, 0)).toBe(p);
    expect(pivotAt([p], 'Pivots', 7, 0)).toBeUndefined();
    expect(pivotAt([p], 'Other', 0, 0)).toBeUndefined();
    expect(touchesPivot([p], 'Pivots', { r1: 6, c1: 2, r2: 9, c2: 9 })).toBe(p);
    expect(touchesPivot([p], 'Pivots', { r1: 7, c1: 0, r2: 9, c2: 9 })).toBeUndefined();
  });

  it('say where a field is and put it in another zone: one axis only', () => {
    const p = pivot();
    expect(zoneOf(p, 0)).toBe('rows');
    expect(zoneOf(p, 1)).toBe('cols');
    expect(zoneOf(p, 2)).toBe('pages');
    expect(zoneOf(p, 3)).toBeNull();
    expect(placeField(p, 0, 'cols')).toMatchObject({ rows: [], cols: [1, 0] });
    expect(placeField(p, 1, null)).toMatchObject({ cols: [] });
    expect(placeField(p, 2, 'rows')).toMatchObject({ pages: [], rows: [0, 2] });
    // a value is added and the field stays where it is
    expect(placeField(p, 0, 'data')).toEqual({
      data: [
        { field: 3, fn: 'sum', name: 'Sum of Amount', numFmt: '#,##0' },
        { field: 0, fn: 'sum' },
      ],
    });
  });

  it('move a field within its zone and change what a value or a page says', () => {
    const p = pivot({ rows: [0, 1], cols: [] });
    expect(moveWithin(p, 'rows', 0, 1)).toEqual({ rows: [1, 0] });
    expect(moveWithin(p, 'rows', 0, -1)).toBeNull();
    expect(moveWithin(p, 'data', 0, 1)).toBeNull();
    expect(changeData(p, 0, { fn: 'average', name: '' })).toEqual({
      data: [{ field: 3, fn: 'average', name: '', numFmt: '#,##0' }],
    });
    expect(
      removeData(
        pivot({
          data: [
            { field: 3, fn: 'sum', name: 'a' },
            { field: 2, fn: 'count', name: 'b' },
          ],
        }),
        0,
      ),
    ).toEqual({
      data: [{ field: 2, fn: 'count', name: 'b' }],
    });
    expect(changePage(p, 2, 'May')).toEqual({ pages: [{ field: 2, item: 'May' }] });
    expect(changePage(pivot({ pages: [{ field: 2, item: 'May' }] }), 2, undefined)).toEqual({
      pages: [{ field: 2 }],
    });
  });

  it('hide and show the items of a field', () => {
    const p = pivot();
    expect(toggleItem(p, 0, 'S', false)).toEqual({ fields: [{ field: 0, hidden: ['S'] }] });
    const hid = pivot({
      fields: [{ name: 'Region', subtotals: true, items: ['N', 'S'], hidden: ['S', 'N'] }],
    });
    expect(toggleItem(hid, 0, 'S', true)).toEqual({ fields: [{ field: 0, hidden: ['N'] }] });
  });

  it('write the source as the engine reads it', () => {
    expect(sheetRef('Data')).toBe('Data');
    expect(sheetRef('My data')).toBe("'My data'");
    expect(sheetRef("It's")).toBe("'It''s'");
    expect(sheetRef('A1')).toBe("'A1'");
    expect(sourceRef('Sheet1', { r1: 0, c1: 0, r2: 99, c2: 3 }, colName)).toBe('Sheet1!A1:D100');
  });

  it('start a new pivot with the first text field in the rows and the first numeric one summed', () => {
    expect(defaultFields(['Region', 'Amount'], [{ t: 'North' }, { t: '12', k: 'n' }])).toEqual({
      row: 0,
      value: 1,
    });
    expect(
      defaultFields(
        ['n1', 'n2'],
        [
          { t: '1', k: 'n' },
          { t: '2', k: 'n' },
        ],
      ),
    ).toEqual({ row: 1, value: 0 });
    expect(defaultFields(['a', 'b'], [{ t: 'x' }, { t: 'y' }])).toEqual({ row: 0, value: 1 });
  });
});
