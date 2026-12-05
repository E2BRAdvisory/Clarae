// A chart scene as an SVG text (ADR-0081): for the print layer, which takes the document as a string that
// goes through sanitizeSvg. Every text of the chart is escaped here, so a title is never markup; the screen
// draws the same primitives as React elements (ChartSvg), never from a string.
import type { ChartScene, Prim } from './layout';

const esc = (s: string): string =>
  s.replace(
    /[&<>"']/g,
    (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c] as string,
  );

const n = (v: number): string => String(Math.round(v * 100) / 100);

function attrs(o: Record<string, string | number | undefined>): string {
  let out = '';
  for (const [k, v] of Object.entries(o))
    if (v !== undefined && v !== '') out += ` ${k}="${esc(String(v))}"`;
  return out;
}

function prim(p: Prim, font: string): string {
  switch (p.t) {
    case 'rect':
      return `<rect${attrs({ x: n(p.x), y: n(p.y), width: n(p.w), height: n(p.h), fill: p.fill ?? 'none', stroke: p.stroke, 'stroke-width': p.sw, opacity: p.opacity })}>${p.title ? `<title>${esc(p.title)}</title>` : ''}</rect>`;
    case 'line':
      return `<line${attrs({ x1: n(p.x1), y1: n(p.y1), x2: n(p.x2), y2: n(p.y2), stroke: p.stroke, 'stroke-width': p.sw, 'stroke-dasharray': p.dash })}/>`;
    case 'path':
      return `<path${attrs({ d: p.d, fill: p.fill ?? 'none', stroke: p.stroke, 'stroke-width': p.sw, opacity: p.opacity, 'stroke-linejoin': 'round' })}>${p.title ? `<title>${esc(p.title)}</title>` : ''}</path>`;
    case 'circle':
      return `<circle${attrs({ cx: n(p.cx), cy: n(p.cy), r: n(p.r), fill: p.fill ?? 'none', stroke: p.stroke, 'stroke-width': p.sw })}>${p.title ? `<title>${esc(p.title)}</title>` : ''}</circle>`;
    case 'text':
      return `<text${attrs({
        x: n(p.x),
        y: n(p.y),
        fill: p.fill,
        'font-size': p.size,
        'font-family': font,
        'font-weight': p.bold ? 700 : undefined,
        'text-anchor': p.anchor,
        'dominant-baseline': p.baseline,
        transform: p.rotate ? `rotate(${p.rotate} ${n(p.x)} ${n(p.y)})` : undefined,
      })}>${esc(p.s)}</text>`;
  }
}

/** The scene as an <svg> text, `label` as its title. */
export function sceneToSvg(scene: ChartScene, font: string, label: string): string {
  const head = attrs({
    xmlns: 'http://www.w3.org/2000/svg',
    width: n(scene.width),
    height: n(scene.height),
    viewBox: `0 0 ${n(scene.width)} ${n(scene.height)}`,
    role: 'img',
  });
  return `<svg${head}><title>${esc(label)}</title>${scene.prims.map((p) => prim(p, font)).join('')}</svg>`;
}
