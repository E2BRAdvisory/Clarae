import { describe, expect, it } from 'vitest';
import {
  addStop,
  alphaOf,
  fillCss,
  fillOfKind,
  gradientCss,
  removeStop,
  rgba,
  setStop,
  shade,
  svgGradient,
  withAlpha,
} from './fill';
import type { Gradient, Theme } from './model';

const theme: Theme = { colors: { accent1: '#4472C4', dk1: '#000000', lt1: '#FFFFFF' } };
const grad: Gradient = {
  kind: 'linear',
  angle: 0,
  stops: [
    { pos: 100000, color: { hex: '#0000FF' } },
    { pos: 0, color: { hex: '#FF0000', alpha: 50000 } },
  ],
};

describe('colors', () => {
  it('turns the opacity of the model into rgba', () => {
    expect(alphaOf({ hex: '#000' })).toBe(1);
    expect(alphaOf({ alpha: 25000 })).toBe(0.25);
    expect(rgba('#FF0000', 0.5)).toBe('rgba(255, 0, 0, 0.5)');
    expect(rgba('#abc', 1)).toBe('#aabbcc');
  });
  it('withAlpha sets and clears the opacity', () => {
    expect(withAlpha({ hex: '#112233' }, 0.4).alpha).toBe(40000);
    expect(withAlpha({ hex: '#112233', alpha: 40000 }, 1).alpha).toBeUndefined();
  });
  it('shade lightens and darkens', () => {
    expect(shade('#000000', 1)).toBe('#FFFFFF');
    expect(shade('#FFFFFF', -0.5)).toBe('#808080');
  });
});

describe('css and svg', () => {
  it('orders the stops and turns the angle of the file into the CSS one', () => {
    expect(gradientCss(theme, grad)).toBe(
      'linear-gradient(90deg, rgba(255, 0, 0, 0.5) 0%, #0000FF 100%)',
    );
    expect(gradientCss(theme, { ...grad, kind: 'radial' })).toMatch(
      /^radial-gradient\(circle at 50% 50%/,
    );
  });
  it('picks the right css for each kind of fill', () => {
    expect(fillCss(theme, { type: 'solid', color: { scheme: 'accent1' } }, 'x')).toBe('#4472C4');
    expect(fillCss(theme, { type: 'gradient', gradient: grad }, 'x')).toMatch(/^linear/);
    expect(fillCss(theme, { type: 'none' }, 'paper')).toBe('paper');
    expect(fillCss(theme, undefined, 'paper')).toBe('paper');
  });
  it('gives an svg gradient along the angle', () => {
    const s = svgGradient(theme, { ...grad, angle: 5400000 });
    expect(s.x1).toBeCloseTo(0.5);
    expect(s.y1).toBeCloseTo(0);
    expect(s.y2).toBeCloseTo(1);
    expect(s.stops.map((x) => x.offset)).toEqual([0, 1]);
    expect(s.stops[0]!.opacity).toBe(0.5);
  });
});

describe('the pane values', () => {
  it('changes the kind of a fill and keeps its color', () => {
    const solid = { type: 'solid', color: { hex: '#FF0000' } };
    const g = fillOfKind(theme, solid, 'linear');
    expect(g.type).toBe('gradient');
    expect(g.gradient!.stops[0]!.color).toEqual({ hex: '#FF0000' });
    expect(g.gradient!.stops).toHaveLength(2);
    expect(fillOfKind(theme, g, 'solid').color).toEqual({ hex: '#FF0000' });
    expect(fillOfKind(theme, g, 'none')).toEqual({ type: 'none' });
    expect(fillOfKind(theme, undefined, 'radial').gradient!.kind).toBe('radial');
  });
  it('adds a stop in the widest gap, and keeps two at least', () => {
    const two = fillOfKind(theme, undefined, 'linear').gradient!;
    const three = addStop(two);
    expect(three.stops.map((s) => s.pos).sort((a, b) => a - b)).toEqual([0, 50000, 100000]);
    expect(removeStop(three, 2).stops).toHaveLength(2);
    expect(removeStop(two, 0)).toBe(two);
    expect(setStop(two, 1, { pos: 70000 }).stops[1]!.pos).toBe(70000);
  });
});
