// The gallery of the chart kinds of the toolbar (ADR-0081): each drawn with the sample data a new chart starts
// from, by the same ChartSvg the chart on the slide uses. Picking one inserts it. A lazy chunk with the drawing.
import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { usePopoverClose } from '../office/ui/OfficeToolbar';
import { ChartSvg } from '../office/chart/ChartSvg';
import { CHART_GROUPS, sampleTable } from './chartOps';
import { chartModelOf } from './chartModel';
import { slideChartTheme } from './ChartNode';
import type { Theme } from './model';

export default function ChartGallery({
  theme,
  onPick,
}: {
  theme: Theme;
  onPick: (kind: string) => void;
}) {
  const { t, i18n } = useTranslation();
  const close = usePopoverClose();
  const look = useMemo(() => slideChartTheme(theme), [theme]);
  const minis = useMemo(
    () =>
      new Map(
        CHART_GROUPS.flatMap((g) => g.types).map((k) => [
          k,
          chartModelOf({
            kind: k,
            legend: '',
            drawn: true,
            editable: true,
            workbook: true,
            table: sampleTable(k),
          }),
        ]),
      ),
    // the sample names follow the language
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [i18n.language],
  );
  return (
    <div className="pp-chart-gallery" data-testid="deck-chart-gallery">
      {CHART_GROUPS.map((g) => (
        <div key={g.group} role="group" aria-label={t(`office.chart.groups.${g.group}`)}>
          <h4>{t(`office.chart.groups.${g.group}`)}</h4>
          <div className="pp-chart-gallery-grid">
            {g.types.map((k) => {
              const mini = minis.get(k);
              return (
                <button
                  key={k}
                  type="button"
                  className="pp-chart-kind"
                  title={t(`office.chart.kinds.${k}`)}
                  aria-label={t(`office.chart.kinds.${k}`)}
                  data-testid={`deck-chart-kind-${k}`}
                  onClick={() => {
                    onPick(k);
                    close();
                  }}
                >
                  {mini && <ChartSvg chart={mini} width={92} height={60} theme={look} />}
                </button>
              );
            })}
          </div>
        </div>
      ))}
    </div>
  );
}
