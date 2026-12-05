import { describe, expect, it } from 'vitest';
import {
  newLayoutName,
  pageSetupOp,
  paperDims,
  paperName,
  parseScale,
  plotPrintCss,
  plotProblem,
  plotRequest,
  printableRect,
  ratioOf,
  scaleLabel,
  settingsOf,
  standardScale,
  STANDARD_SCALES,
  svgSizeMM,
  viewportAt,
  DEFAULT_PLOT,
  type LayoutInfo,
  type ViewportInfo,
} from './layout';

const papers = [
  { name: 'A4', w: 297, h: 210 },
  { name: 'A3', w: 420, h: 297 },
];

const layout = (extra: Partial<LayoutInfo> = {}): LayoutInfo =>
  ({
    name: 'Layout1',
    handle: '1A',
    tab: 1,
    model: false,
    paper: { w: 420, h: 297, units: 1, margins: { l: 5, b: 6, r: 7, t: 8 } },
    rotation: 0,
    plotArea: 'layout',
    scale: { num: 1, den: 50 },
    fit: false,
    center: true,
    viewports: 1,
    ...extra,
  }) as LayoutInfo;

const vp = (id: string, rect: number[], extra: Partial<ViewportInfo> = {}): ViewportInfo =>
  ({
    id,
    number: 2,
    layer: '0',
    rect,
    center: [0, 0],
    height: 100,
    twist: 0,
    scale: 0.02,
    on: true,
    primitives: [],
    ...extra,
  }) as ViewportInfo;

describe('scales', () => {
  it('reads a paper per unit as a ratio, on the list or not', () => {
    expect(ratioOf(0.02)).toEqual({ num: 1, den: 50 });
    expect(ratioOf(2)).toEqual({ num: 2, den: 1 });
    expect(ratioOf(1)).toEqual({ num: 1, den: 1 });
    expect(ratioOf(0.0125)).toEqual({ num: 1, den: 80 });
    expect(ratioOf(3)).toEqual({ num: 3, den: 1 });
    expect(ratioOf(0)).toBeNull();
    expect(ratioOf(Number.NaN)).toBeNull();
  });

  it('labels and parses the usual spellings', () => {
    expect(scaleLabel({ num: 1, den: 50 })).toBe('1:50');
    expect(scaleLabel({ num: 2.5, den: 1 })).toBe('2.5:1');
    expect(parseScale('1:50')).toEqual({ num: 1, den: 50 });
    expect(parseScale(' 1/100 ')).toEqual({ num: 1, den: 100 });
    expect(parseScale('2:1')).toEqual({ num: 2, den: 1 });
    expect(parseScale('50')).toEqual({ num: 1, den: 50 });
    expect(parseScale('0:5')).toBeNull();
    expect(parseScale('a:b')).toBeNull();
    expect(parseScale('')).toBeNull();
  });

  it('finds the standard scale equal to a ratio', () => {
    expect(standardScale({ num: 2, den: 100 })).toEqual({ num: 1, den: 50 });
    expect(standardScale({ num: 1, den: 80 })).toBeNull();
    expect(STANDARD_SCALES.some((s) => s.num === 1 && s.den === 50)).toBe(true);
  });
});

describe('layouts', () => {
  it('names a new layout with the first free number', () => {
    expect(newLayoutName([])).toBe('Layout1');
    expect(newLayoutName(['Layout1', 'layout2'])).toBe('Layout3');
  });

  it('finds the viewport under a point, the smallest first, never the system one', () => {
    const big = vp('A', [0, 0, 100, 100]);
    const small = vp('B', [10, 10, 30, 30]);
    const sys = vp('S', [0, 0, 420, 297], { system: true });
    expect(viewportAt([sys, big, small], { x: 20, y: 20 })?.id).toBe('B');
    expect(viewportAt([sys, big, small], { x: 60, y: 60 })?.id).toBe('A');
    expect(viewportAt([sys, big, small], { x: 200, y: 200 })).toBeNull();
    // a rect given with the corners the other way round
    expect(viewportAt([vp('C', [30, 30, 10, 10])], { x: 20, y: 20 })?.id).toBe('C');
  });

  it('gives the printable rectangle inside the margins', () => {
    expect(printableRect(layout())).toEqual({ x1: 5, y1: 6, x2: 413, y2: 289 });
  });

  it('sizes a named sheet in either orientation', () => {
    expect(paperDims(papers, 'A4', 'landscape')).toEqual({ w: 297, h: 210 });
    expect(paperDims(papers, 'A4', 'portrait')).toEqual({ w: 210, h: 297 });
    expect(paperDims(papers, 'A0', 'portrait')).toBeNull();
    expect(paperName(papers, 210, 297)).toBe('A4');
    expect(paperName(papers, 200, 100)).toBe('');
  });
});

describe('the plot settings', () => {
  it('starts from a layout', () => {
    const s = settingsOf(layout(), papers);
    expect(s).toMatchObject({
      source: 'layout',
      paper: 'A3',
      w: 420,
      h: 297,
      orientation: 'landscape',
      margins: [5, 6, 7, 8],
      area: 'layout',
      fit: false,
      scale: { num: 1, den: 50 },
      units: 1,
      rotation: 0,
    });
  });

  it("builds the request of a layout: the paper and the scale are the layout's", () => {
    const r = plotRequest(settingsOf(layout(), papers), 'Layout1');
    expect(r).toEqual({
      source: 'layout',
      layout: 'Layout1',
      margins: [5, 6, 7, 8],
      lineweights: true,
      minLineMM: 0.05,
      color: 'color',
    });
  });

  it('builds the request of the model: area, paper, orientation and scale', () => {
    const r = plotRequest(
      {
        ...DEFAULT_PLOT,
        area: 'window',
        window: [0, 0, 100, 50],
        fit: false,
        scale: { num: 1, den: 2 },
        color: 'mono',
      },
      '',
    );
    expect(r).toMatchObject({
      source: 'model',
      area: 'window',
      window: [0, 0, 100, 50],
      paper: { name: 'A4' },
      orientation: 'landscape',
      scale: { num: 1, den: 2 },
      center: true,
      color: 'mono',
    });
    expect(plotRequest(DEFAULT_PLOT, '')).toMatchObject({ scale: { num: 0, den: 0 } });
    expect(plotRequest({ ...DEFAULT_PLOT, paper: '', w: 100, h: 50 }, '')).toMatchObject({
      paper: { w: 100, h: 50 },
    });
  });

  it('builds the page setup of a layout', () => {
    expect(pageSetupOp({ ...settingsOf(layout(), papers), rotation: 90 }, 'Layout1')).toEqual({
      op: 'setPageSetup',
      layout: 'Layout1',
      paper: { name: 'A3' },
      pageRotation: 90,
      units: 1,
      margins: [5, 6, 7, 8],
      plotArea: 'layout',
      scale: { num: 1, den: 50 },
      plotCenter: true,
    });
  });

  it('finds what is wrong before the engine is asked', () => {
    expect(plotProblem(DEFAULT_PLOT)).toBe('');
    expect(plotProblem({ ...DEFAULT_PLOT, paper: '', w: 0 })).toBe('paper');
    expect(plotProblem({ ...DEFAULT_PLOT, margins: [200, 0, 100, 0] })).toBe('margins');
    expect(plotProblem({ ...DEFAULT_PLOT, margins: [-1, 0, 0, 0] })).toBe('margins');
    expect(plotProblem({ ...DEFAULT_PLOT, fit: false, scale: { num: 0, den: 1 } })).toBe('scale');
    expect(plotProblem({ ...DEFAULT_PLOT, area: 'window', window: null })).toBe('window');
    expect(plotProblem({ ...DEFAULT_PLOT, area: 'window', window: [1, 1, 1, 5] })).toBe('window');
    expect(plotProblem({ ...DEFAULT_PLOT, minLineMM: 9 })).toBe('minLine');
  });
});

describe('the print layer', () => {
  it('reads the size in millimetres the SVG declares', () => {
    const svg =
      '<svg xmlns="http://www.w3.org/2000/svg" width="297mm" height="210mm" viewBox="0 0 297 210"></svg>';
    expect(svgSizeMM(svg)).toEqual({ w: 297, h: 210 });
    expect(svgSizeMM('<svg width="10" height="10"></svg>')).toBeNull();
    expect(svgSizeMM('no svg')).toBeNull();
  });

  it('puts the page at the size of the sheet, with no margin', () => {
    const css = plotPrintCss('/* base */', 297, 210);
    expect(css).toContain('@page { size: 297mm 210mm; margin: 0; }');
    expect(css).toContain('width: 297mm');
    expect(css).toContain('height: 210mm');
    expect(css.startsWith('/* base */')).toBe(true);
  });
});
