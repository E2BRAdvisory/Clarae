// What the measurements print on the command line (CadAPI.Measure): DIST, AREA, LIST and ID. The numbers
// come from the engine; this only words them, in the language of the interface. The first line carries
// the copy of the whole answer.
import type { TFunction } from 'i18next';
import type { CadModel } from '../app/api';
import { formatNum } from './geometry';

type Result = Omit<CadModel.MeasureResult, 'convertValues'>;

export interface MeasureLine {
  text: string;
  /** Set on the first line: everything, to copy. */
  copy?: string;
}

const num = (n: number | undefined): string => formatNum(n ?? 0);

/** The lines of the answer; a measurement the engine could not make for some ids says so last. */
export function measureLines(t: TFunction, r: Result): MeasureLine[] {
  const out: string[] = [];
  switch (r.kind) {
    case 'dist':
      out.push(
        t('office.cad.measure.dist', {
          distance: num(r.distance),
          angle: num(r.angle),
          dx: num(r.dx),
          dy: num(r.dy),
        }),
      );
      break;
    case 'area':
      out.push(t('office.cad.measure.area', { area: num(r.area), perimeter: num(r.perimeter) }));
      break;
    case 'id':
      out.push(t('office.cad.measure.id', { x: num(r.x), y: num(r.y) }));
      break;
    case 'list':
      for (const it of r.items ?? []) {
        out.push(t('office.cad.measure.listItem', { type: it.type, id: it.id, layer: it.layer }));
        const fields = [
          ...Object.entries(it.numbers ?? {}).map(
            ([k, v]) => `${t(`office.cad.measure.field.${k}`, { defaultValue: k })} = ${num(v)}`,
          ),
          ...Object.entries(it.strings ?? {}).map(
            ([k, v]) => `${t(`office.cad.measure.field.${k}`, { defaultValue: k })} = ${v}`,
          ),
        ];
        if (fields.length) out.push('  ' + fields.join(', '));
      }
      break;
  }
  if (r.skipped?.length) out.push(t('office.cad.measure.skipped', { count: r.skipped.length }));
  const copy = out.join('\n');
  return out.map((text, i) => (i === 0 ? { text, copy } : { text }));
}
