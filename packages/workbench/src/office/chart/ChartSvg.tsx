// The chart as SVG elements (ADR-0081): the one component of the sheet, of the slide and of the print.
// The elements are React's: no innerHTML, every text of the chart is a text node. The colors of the document
// (series, slices) come from the file; the interface (axes, grid, labels, background) from the theme the
// caller resolves from the tokens (readChartTheme), so a dark theme gets a dark chart.
import { memo, useEffect, useMemo, useState, type RefObject } from 'react';
import type { TFunction } from 'i18next';
import { useTranslation } from 'react-i18next';
import type { ChartModel } from '../../app/sheetModel';
import { layoutChart, type ChartScene, type ChartTheme, type Prim } from './layout';

/** The theme of the interface for a chart, from the tokens of the element it is shown in. */
export function readChartTheme(el: Element | null): ChartTheme {
  const cs = el ? getComputedStyle(el) : null;
  const v = (name: string, fallback: string): string =>
    cs?.getPropertyValue(name).trim() || fallback;
  return {
    text: v('--text', '#1b1b1b'),
    muted: v('--text-muted', '#555555'),
    grid: v('--border', '#d0d0d0'),
    axis: v('--text-muted', '#555555'),
    bg: v('--bg', '#ffffff'),
    font: v('--font-ui', 'sans-serif'),
  };
}

/** A chart on paper: dark on white, whatever the theme of the screen. */
export const PRINT_THEME: ChartTheme = {
  text: '#000000',
  muted: '#333333',
  grid: '#cccccc',
  axis: '#555555',
  bg: '#ffffff',
  font: 'sans-serif',
};

function PrimElement({ p, font }: { p: Prim; font: string }) {
  switch (p.t) {
    case 'rect':
      return (
        <rect
          x={p.x}
          y={p.y}
          width={p.w}
          height={p.h}
          fill={p.fill ?? 'none'}
          stroke={p.stroke}
          strokeWidth={p.sw}
          opacity={p.opacity}
        >
          {p.title && <title>{p.title}</title>}
        </rect>
      );
    case 'line':
      return (
        <line
          x1={p.x1}
          y1={p.y1}
          x2={p.x2}
          y2={p.y2}
          stroke={p.stroke}
          strokeWidth={p.sw}
          strokeDasharray={p.dash}
        />
      );
    case 'path':
      return (
        <path
          d={p.d}
          fill={p.fill ?? 'none'}
          stroke={p.stroke}
          strokeWidth={p.sw}
          opacity={p.opacity}
          strokeLinejoin="round"
        >
          {p.title && <title>{p.title}</title>}
        </path>
      );
    case 'circle':
      return (
        <circle
          cx={p.cx}
          cy={p.cy}
          r={p.r}
          fill={p.fill ?? 'none'}
          stroke={p.stroke}
          strokeWidth={p.sw}
        >
          {p.title && <title>{p.title}</title>}
        </circle>
      );
    case 'text':
      return (
        <text
          x={p.x}
          y={p.y}
          fill={p.fill}
          fontSize={p.size}
          fontFamily={font}
          fontWeight={p.bold ? 700 : undefined}
          textAnchor={p.anchor}
          dominantBaseline={p.baseline}
          transform={p.rotate ? `rotate(${p.rotate} ${p.x} ${p.y})` : undefined}
        >
          {p.s}
        </text>
      );
  }
}

/** What a chart is called for assistive technology: its title, or its type. */
export function chartLabel(chart: ChartModel, t: TFunction): string {
  const kind = t(`office.chart.kinds.${chart.kind || 'other'}`, { defaultValue: chart.kind });
  return chart.title && chart.title !== '' ? `${chart.title} (${kind})` : kind;
}

export function sceneOf(
  chart: ChartModel,
  width: number,
  height: number,
  theme: ChartTheme,
  t: TFunction,
): ChartScene {
  return layoutChart(chart, width, height, theme, {
    note: chart.reason
      ? t('office.chart.notDrawn', { reason: chart.reason })
      : t('office.chart.notDrawnType'),
    seriesName: (n) => t('office.chart.series', { n }),
  });
}

export const ChartSvg = memo(function ChartSvg({
  chart,
  width,
  height,
  theme,
}: {
  chart: ChartModel;
  width: number;
  height: number;
  theme: ChartTheme;
}) {
  const { t, i18n } = useTranslation();
  // the language is read so the text of the legend and of the frame follows it
  const scene = useMemo(
    () => sceneOf(chart, width, height, theme, t),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [chart, width, height, theme, t, i18n.language],
  );
  const label = chartLabel(chart, t);
  const desc = scene.stats.drawn
    ? t('office.chart.summary', { series: scene.stats.series, points: scene.stats.points })
    : (chart.reason ?? t('office.chart.notDrawnType'));
  return (
    <svg
      className="chart-svg"
      role="img"
      width={scene.width}
      height={scene.height}
      viewBox={`0 0 ${scene.width} ${scene.height}`}
      aria-label={`${label}. ${desc}`}
      focusable="false"
    >
      <title>{label}</title>
      <desc>{desc}</desc>
      {scene.prims.map((p, i) => (
        <PrimElement key={i} p={p} font={theme.font} />
      ))}
    </svg>
  );
});

/**
 * The theme of a chart read from the tokens around `ref`, read again when the theme of the application
 * changes (a class or an attribute of the root), so a chart left on screen follows the switch.
 */
export function useChartTheme(ref: RefObject<Element | null>): ChartTheme {
  const [theme, setTheme] = useState<ChartTheme>(() => readChartTheme(null));
  useEffect(() => {
    const read = (): void => {
      const next = readChartTheme(ref.current);
      setTheme((cur) => (JSON.stringify(cur) === JSON.stringify(next) ? cur : next));
    };
    read();
    if (typeof MutationObserver === 'undefined') return;
    const mo = new MutationObserver(read);
    mo.observe(document.documentElement, { attributes: true });
    return () => mo.disconnect();
  }, [ref]);
  return theme;
}
