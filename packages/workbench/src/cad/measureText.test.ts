import { beforeAll, describe, expect, it } from 'vitest';
import i18next from 'i18next';
import { initI18n } from '../i18n';
import { measureLines } from './measureText';

beforeAll(() => initI18n('en'));
const t = i18next.t.bind(i18next);

describe('measureLines', () => {
  it('words a distance, an area and a point; the first line carries the copy', () => {
    const d = measureLines(t, { kind: 'dist', distance: 5, dx: 3, dy: 4, angle: 53.13 });
    expect(d[0]?.text).toBe('Distance = 5, angle = 53.13°, dX = 3, dY = 4');
    expect(d[0]?.copy).toBe(d[0]?.text);
    expect(measureLines(t, { kind: 'area', area: 12, perimeter: 14 })[0]?.text).toBe(
      'Area = 12, perimeter = 14',
    );
    expect(measureLines(t, { kind: 'id', x: 1, y: 2 })[0]?.text).toBe('X = 1, Y = 2');
  });
  it('lists the numbers and strings of each object and the ones skipped', () => {
    const lines = measureLines(t, {
      kind: 'list',
      items: [
        {
          id: 'A1',
          type: 'LINE',
          layer: '0',
          numbers: { length: 5 },
          strings: { linetype: 'DASHED' },
        },
      ],
      skipped: ['B'],
    });
    expect(lines.map((l) => l.text)).toEqual([
      'LINE A1 on layer 0',
      '  length = 5, linetype = DASHED',
      '1 objects could not be measured.',
    ]);
    expect(lines[0]?.copy).toContain('length = 5');
    expect(lines[1]?.copy).toBeUndefined();
  });
});
