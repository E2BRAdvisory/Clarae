import { describe, expect, it } from 'vitest';
import {
  constrainable,
  constrainedIds,
  constraintMarks,
  dragSpec,
  entitiesOf,
  markText,
  refPoint,
  referencedIds,
  refsLabel,
  resolveRefs,
  statusCounts,
  totalDof,
  type ConstraintInfo,
  type EntityInfo,
} from './constraints';

const ent = (id: string, type: string, pts: number[]): EntityInfo =>
  ({
    id,
    type,
    layer: '0',
    color: 256,
    trueColor: -1,
    linetype: 'BYLAYER',
    lineweight: -1,
    editable: true,
    pts,
    bounds: { valid: true, minX: 0, minY: 0, maxX: 0, maxY: 0 },
  }) as EntityInfo;

const A = ent('A', 'LINE', [0, 0, 10, 0]);
const B = ent('B', 'LINE', [10, 0, 10, 10]);
const C = ent('C', 'CIRCLE', [5, 5, 3]);
const R = ent('R', 'ARC', [0, 0, 4, 0, 90]);
const P = ent('P', 'LWPOLYLINE', [0, 0, 10, 0, 10, 10]);
const X = ent('X', 'TEXT', [0, 0, 2.5, 0]);
const infos = new Map([A, B, C, R, P, X].map((i) => [i.id, i]));
const pick = (id: string, x: number, y: number) => ({ id, p: { x, y } });

describe('resolving what a tool picked', () => {
  it('coincident takes the end of a line nearest to each click', () => {
    expect(resolveRefs('coincident', [pick('A', 9, 1), pick('B', 10, 1)], infos, 1)).toEqual({
      refs: [
        { id: 'A', part: 'end' },
        { id: 'B', part: 'start' },
      ],
    });
  });

  it('takes the centre of a circle or an arc and the vertex of a polyline', () => {
    expect(resolveRefs('coincident', [pick('C', 5, 5), pick('P', 10, 9)], infos, 1)).toEqual({
      refs: [
        { id: 'C', part: 'center' },
        { id: 'P', part: 'vertex', index: 2 },
      ],
    });
    expect(resolveRefs('concentric', [pick('C', 8, 5), pick('R', 4, 0)], infos, 1)).toEqual({
      refs: [{ id: 'C' }, { id: 'R' }],
    });
  });

  it('names the segment of a polyline nearest to the click', () => {
    expect(resolveRefs('horizontal', [pick('P', 5, 0)], infos, 1)).toEqual({
      refs: [{ id: 'P', part: 'segment', index: 0 }],
    });
    expect(resolveRefs('vertical', [pick('P', 10, 6)], infos, 1)).toEqual({
      refs: [{ id: 'P', part: 'segment', index: 1 }],
    });
    expect(resolveRefs('parallel', [pick('A', 5, 0), pick('B', 10, 5)], infos, 1)).toEqual({
      refs: [{ id: 'A' }, { id: 'B' }],
    });
  });

  it('refuses what the solver cannot take, and the same object twice', () => {
    expect(resolveRefs('horizontal', [pick('X', 0, 0)], infos, 1)).toEqual({
      error: 'constraintKind',
    });
    expect(resolveRefs('horizontal', [pick('C', 5, 5)], infos, 1)).toEqual({
      error: 'constraintKind',
    });
    expect(resolveRefs('radius', [pick('A', 5, 0)], infos, 1)).toEqual({ error: 'constraintKind' });
    expect(resolveRefs('parallel', [pick('A', 1, 0), pick('A', 9, 0)], infos, 1)).toEqual({
      error: 'sameObject',
    });
    expect(resolveRefs('horizontal', [{ p: { x: 0, y: 0 } }], infos, 1)).toEqual({
      error: 'noObject',
    });
    expect(resolveRefs('horizontal', [pick('GONE', 0, 0)], infos, 1)).toEqual({
      error: 'noObject',
    });
  });

  it('tangent needs a circle or an arc; equal does not mix lines and circles', () => {
    expect(resolveRefs('tangent', [pick('A', 5, 0), pick('C', 5, 8)], infos, 1)).toEqual({
      refs: [{ id: 'A' }, { id: 'C' }],
    });
    expect(resolveRefs('tangent', [pick('A', 5, 0), pick('B', 10, 5)], infos, 1)).toEqual({
      error: 'constraintKind',
    });
    expect(resolveRefs('equal', [pick('A', 5, 0), pick('C', 5, 8)], infos, 1)).toEqual({
      error: 'constraintKind',
    });
    expect(resolveRefs('equal', [pick('C', 5, 8), pick('R', 4, 0)], infos, 1)).toEqual({
      refs: [{ id: 'C' }, { id: 'R' }],
    });
  });

  it('fix holds a point when the click is on it, the whole object otherwise', () => {
    expect(resolveRefs('fix', [pick('A', 0.2, 0.1)], infos, 1)).toEqual({
      refs: [{ id: 'A', part: 'start' }],
    });
    expect(resolveRefs('fix', [pick('A', 5, 0)], infos, 1)).toEqual({ refs: [{ id: 'A' }] });
  });

  it('distance takes two points, or one line for its length; radius a circle; angle two lines', () => {
    expect(resolveRefs('distance', [pick('A', 0, 0), pick('B', 10, 10)], infos, 1)).toEqual({
      refs: [
        { id: 'A', part: 'start' },
        { id: 'B', part: 'end' },
      ],
    });
    expect(resolveRefs('distance', [pick('A', 5, 0)], infos, 1)).toEqual({ refs: [{ id: 'A' }] });
    expect(resolveRefs('radius', [pick('R', 4, 0)], infos, 1)).toEqual({ refs: [{ id: 'R' }] });
    expect(resolveRefs('angle', [pick('A', 5, 0), pick('B', 10, 5)], infos, 1)).toEqual({
      refs: [{ id: 'A' }, { id: 'B' }],
    });
  });

  it('knows what can be constrained', () => {
    expect([A, C, R, P, ent('Q', 'POINT', [1, 1])].every(constrainable)).toBe(true);
    expect(constrainable(X)).toBe(false);
  });
});

describe('the signs of the constraints', () => {
  const con = (extra: Partial<ConstraintInfo>): ConstraintInfo =>
    ({ id: '1', type: 'horizontal', refs: [{ id: 'A' }], state: 'ok', ...extra }) as ConstraintInfo;

  it('puts a point of the entity under each reference', () => {
    expect(refPoint({ id: 'A', part: 'start' }, A)).toEqual({ x: 0, y: 0 });
    expect(refPoint({ id: 'A' }, A)).toEqual({ x: 5, y: 0 });
    expect(refPoint({ id: 'C', part: 'center' }, C)).toEqual({ x: 5, y: 5 });
    expect(refPoint({ id: 'P', part: 'segment', index: 1 }, P)).toEqual({ x: 10, y: 5 });
    expect(refPoint({ id: 'A' }, undefined)).toBeNull();
    const onArc = refPoint({ id: 'R' }, R);
    expect(Math.hypot(onArc?.x ?? 0, onArc?.y ?? 0)).toBeCloseTo(4);
  });

  it('says each type with a glyph or the number, in brackets for a reference', () => {
    expect(markText(con({ type: 'horizontal' }))).toBe('H');
    expect(markText(con({ type: 'perpendicular' }))).toBe('⊥');
    expect(markText(con({ type: 'distance', value: 50 }))).toBe('↔ 50');
    expect(markText(con({ type: 'radius', value: 2.5, reference: true }))).toBe('(R 2.5)');
    expect(markText(con({ type: 'angle', value: 45 }))).toBe('∠ 45°');
  });

  it('places a sign between its references, in the danger tone for a conflict', () => {
    const list = [
      con({
        id: '1',
        type: 'coincident',
        refs: [
          { id: 'A', part: 'end' },
          { id: 'B', part: 'start' },
        ],
      }),
      con({ id: '2', type: 'horizontal', refs: [{ id: 'A' }], state: 'conflict' }),
      con({ id: '3', type: 'fix', refs: [{ id: 'NOPE' }] }),
      con({ id: '4', type: 'equal', refs: [{ id: 'A' }, { id: 'B' }], state: 'redundant' }),
    ];
    const marks = constraintMarks(list, infos);
    expect(marks.map((m) => m.id)).toEqual(['1', '2', '4']);
    expect(marks[0]).toMatchObject({ x: 10, y: 0, text: '●', tone: 'normal' });
    expect(marks[1]?.tone).toBe('danger');
    expect(marks[2]?.tone).toBe('muted');
  });

  it('lists the ids to describe, the entities of a constraint and the constrained ones', () => {
    const list = [
      con({ id: '1', refs: [{ id: 'A' }, { id: 'B' }] }),
      con({ id: '2', refs: [{ id: 'A' }, { id: 'GONE' }], state: 'orphan' }),
    ];
    expect(referencedIds(list)).toEqual(['A', 'B', 'GONE']);
    expect(referencedIds(list, 2)).toEqual(['A', 'B']);
    expect(entitiesOf(con({ refs: [{ id: 'A' }, { id: 'A', part: 'end' }] }))).toEqual(['A']);
    expect([...constrainedIds(list)].sort()).toEqual(['A', 'B']);
    expect(
      refsLabel(
        con({
          refs: [
            { id: 'A', part: 'start' },
            { id: 'P', part: 'vertex', index: 2 },
          ],
        }),
      ),
    ).toBe('A.start, P.vertex[2]');
  });

  it('counts the groups by status and the degrees of freedom left', () => {
    const comps = [
      { entities: ['A'], constraints: ['1'], dof: 3, status: 'under' },
      { entities: ['B'], constraints: ['2'], dof: 0, status: 'full' },
      { entities: ['C'], constraints: ['3'], dof: 2, status: 'under' },
    ];
    expect(statusCounts(comps as never)).toEqual({ under: 2, full: 1 });
    expect(totalDof(comps as never)).toBe(5);
  });
});

describe('the grip of a constrained entity', () => {
  it('names the point the solver is told to drag', () => {
    expect(dragSpec({ id: 'A', type: 'LINE', index: 1, kind: 'endpoint' })).toEqual({
      id: 'A',
      part: 'end',
    });
    expect(dragSpec({ id: 'A', type: 'LINE', index: 0, kind: 'endpoint' })).toEqual({
      id: 'A',
      part: 'start',
    });
    expect(dragSpec({ id: 'A', type: 'LINE', index: 2, kind: 'midpoint' })).toBeNull();
    expect(dragSpec({ id: 'C', type: 'CIRCLE', index: 0, kind: 'center' })).toEqual({
      id: 'C',
      part: 'center',
    });
    expect(dragSpec({ id: 'C', type: 'CIRCLE', index: 1, kind: 'quadrant' })).toBeNull();
    expect(dragSpec({ id: 'P', type: 'LWPOLYLINE', index: 2, kind: 'vertex' })).toEqual({
      id: 'P',
      part: 'vertex',
      index: 2,
    });
    expect(dragSpec({ id: 'T', type: 'TEXT', index: 0, kind: 'insertion' })).toBeNull();
  });
});
