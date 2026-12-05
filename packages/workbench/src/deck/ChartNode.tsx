// A chart of a slide, drawn by the shared ChartSvg (ADR-0081). This module, the layout it brings and the model
// of the chart are a lazy chunk: the initial bundle of the workbench does not carry them. A slide has its own
// colors (dark ink on its paper, the accents of its theme), whatever the theme of the interface.
import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { ChartSvg } from '../office/chart/ChartSvg';
import type { ChartTheme } from '../office/chart/layout';
import { chartModelOf } from './chartModel';
import { FALLBACK_INK, FALLBACK_PAPER, colorHex, type ChartInfo, type Theme } from './model';

/** The theme of the chart of a slide: the ink and the paper of its theme and its six accents. */
export function slideChartTheme(theme: Theme): ChartTheme {
  const ink = colorHex(theme, { scheme: 'tx1' }, FALLBACK_INK);
  return {
    text: ink,
    muted: ink,
    grid: '#bfbfbf',
    axis: '#7f7f7f',
    bg: colorHex(theme, { scheme: 'bg1' }, FALLBACK_PAPER),
    font: theme.minorFont ? `"${theme.minorFont.replace(/["\\]/g, '')}", sans-serif` : 'sans-serif',
    accents: [1, 2, 3, 4, 5, 6].map((n) => colorHex(theme, { scheme: `accent${n}` }, '#4472C4')),
  };
}

export default function ChartNode({
  chart,
  theme,
  width,
  height,
}: {
  chart: ChartInfo;
  theme: Theme;
  width: number;
  height: number;
}) {
  const { t } = useTranslation();
  const model = useMemo(() => chartModelOf(chart), [chart]);
  const look = useMemo(() => slideChartTheme(theme), [theme]);
  if (!model)
    return (
      <div className="pp-opaque" role="img" aria-label={t('office.chart.unreadable')}>
        {t('office.chart.unreadable')}
      </div>
    );
  return <ChartSvg chart={model} width={width} height={height} theme={look} />;
}
