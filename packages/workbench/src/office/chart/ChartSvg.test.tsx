import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import type { ChartModel } from '../../app/sheetModel';
import { initI18n } from '../../i18n';
import { ChartSvg, PRINT_THEME, readChartTheme } from './ChartSvg';

const chart = (over: Partial<ChartModel> = {}): ChartModel => ({
  format: 'c',
  kind: 'column',
  drawn: true,
  editable: true,
  plotVisOnly: true,
  title: '<b>Q1</b> sales',
  plots: [
    {
      type: 'bar',
      dir: 'col',
      grouping: 'clustered',
      axisIds: [1, 2],
      series: [
        {
          idx: 0,
          order: 0,
          name: 'A',
          cat: { kind: 'str', str: ['x', 'y'] },
          val: { kind: 'num', num: [1, 2] },
        },
      ],
    },
  ],
  axes: [
    { id: 1, kind: 'cat', pos: 'b' },
    { id: 2, kind: 'val', pos: 'l' },
  ],
  ...over,
});

beforeEach(() => initI18n('en'));
afterEach(cleanup);

describe('ChartSvg', () => {
  it('is an image with a name and a summary, and its texts are text nodes', () => {
    const { container } = render(
      <ChartSvg chart={chart()} width={320} height={200} theme={PRINT_THEME} />,
    );
    const svg = screen.getByRole('img');
    expect(svg.getAttribute('aria-label')).toContain('<b>Q1</b> sales (Clustered column)');
    expect(svg.getAttribute('aria-label')).toContain('1 series, 2 points');
    // the title is a text node: no element was made of it
    expect(container.querySelector('b')).toBeNull();
    expect(container.querySelectorAll('rect[fill="#4472c4"]').length).toBe(2);
    expect(svg.getAttribute('style')).toBeNull();
    expect(container.querySelector('[style]')).toBeNull();
  });

  it('says why a chart is not drawn, in the language of the interface', () => {
    initI18n('it');
    render(
      <ChartSvg
        chart={chart({
          kind: 'other',
          drawn: false,
          reason: 'radar',
          plots: [{ type: 'radar', series: [] }],
        })}
        width={300}
        height={160}
        theme={PRINT_THEME}
      />,
    );
    expect(screen.getByText('Grafico non disegnato: radar')).toBeInTheDocument();
  });

  it('reads its colors from the tokens around it', () => {
    const el = document.createElement('div');
    el.style.setProperty('--text', '#010203');
    el.style.setProperty('--bg', '#fefefe');
    document.body.append(el);
    const t = readChartTheme(el);
    expect(t.text).toBe('#010203');
    expect(t.bg).toBe('#fefefe');
    el.remove();
    expect(readChartTheme(null).font).toBe('sans-serif');
  });
});
