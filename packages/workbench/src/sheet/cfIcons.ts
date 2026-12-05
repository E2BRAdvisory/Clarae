// The icons of the icon sets of conditional formatting (ADR-0080), drawn on the grid's canvas: the file
// format names the set ("3Arrows", "5Rating"...) and the engine says which icon of it a cell gets
// (0 is the lowest), so there is no asset to load and nothing outside the canvas. The colours are the
// document's own (a traffic light is red, yellow and green whatever the theme).
const RED = '#d32f2f';
const AMBER = '#f9a825';
const GREEN = '#2e7d32';
const GRAY = '#757575';
const LIGHT_GRAY = '#bdbdbd';
const BLACK = '#212121';
const STAR = '#f9a825';

/** The signals of the icon of a set: what to draw for icon `index` of `count`. */
type Draw = (ctx: CanvasRenderingContext2D, cx: number, cy: number, r: number) => void;

function circle(
  ctx: CanvasRenderingContext2D,
  cx: number,
  cy: number,
  r: number,
  fill: string,
): void {
  ctx.fillStyle = fill;
  ctx.beginPath();
  ctx.arc(cx, cy, r, 0, Math.PI * 2);
  ctx.fill();
}

/** An arrow pointing at `angle` (radians, 0 is to the right). */
function arrow(
  ctx: CanvasRenderingContext2D,
  cx: number,
  cy: number,
  r: number,
  angle: number,
  fill: string,
): void {
  ctx.save();
  ctx.translate(cx, cy);
  ctx.rotate(angle);
  ctx.fillStyle = fill;
  ctx.beginPath();
  ctx.moveTo(r, 0);
  ctx.lineTo(0, -r * 0.9);
  ctx.lineTo(0, -r * 0.35);
  ctx.lineTo(-r, -r * 0.35);
  ctx.lineTo(-r, r * 0.35);
  ctx.lineTo(0, r * 0.35);
  ctx.lineTo(0, r * 0.9);
  ctx.closePath();
  ctx.fill();
  ctx.restore();
}

function triangle(
  ctx: CanvasRenderingContext2D,
  cx: number,
  cy: number,
  r: number,
  dir: -1 | 0 | 1,
  fill: string,
): void {
  ctx.fillStyle = fill;
  ctx.beginPath();
  if (dir === 0) {
    ctx.rect(cx - r, cy - r * 0.2, r * 2, r * 0.4);
  } else {
    const tip = cy - dir * r;
    const base = cy + dir * r * 0.8;
    ctx.moveTo(cx, tip);
    ctx.lineTo(cx + r, base);
    ctx.lineTo(cx - r, base);
    ctx.closePath();
  }
  ctx.fill();
}

function mark(
  ctx: CanvasRenderingContext2D,
  cx: number,
  cy: number,
  r: number,
  kind: 'x' | '!' | 'v',
  color: string,
): void {
  ctx.strokeStyle = color;
  ctx.lineWidth = Math.max(1.5, r * 0.28);
  ctx.lineCap = 'round';
  ctx.beginPath();
  if (kind === 'x') {
    ctx.moveTo(cx - r * 0.45, cy - r * 0.45);
    ctx.lineTo(cx + r * 0.45, cy + r * 0.45);
    ctx.moveTo(cx + r * 0.45, cy - r * 0.45);
    ctx.lineTo(cx - r * 0.45, cy + r * 0.45);
  } else if (kind === 'v') {
    ctx.moveTo(cx - r * 0.5, cy);
    ctx.lineTo(cx - r * 0.1, cy + r * 0.45);
    ctx.lineTo(cx + r * 0.55, cy - r * 0.45);
  } else {
    ctx.moveTo(cx, cy - r * 0.55);
    ctx.lineTo(cx, cy + r * 0.1);
    ctx.moveTo(cx, cy + r * 0.45);
    ctx.lineTo(cx, cy + r * 0.5);
  }
  ctx.stroke();
}

function star(
  ctx: CanvasRenderingContext2D,
  cx: number,
  cy: number,
  r: number,
  filled: number,
): void {
  const path = (): void => {
    ctx.beginPath();
    for (let i = 0; i < 10; i++) {
      const rad = i % 2 === 0 ? r : r * 0.45;
      const a = -Math.PI / 2 + (i * Math.PI) / 5;
      const x = cx + Math.cos(a) * rad;
      const y = cy + Math.sin(a) * rad;
      if (i === 0) ctx.moveTo(x, y);
      else ctx.lineTo(x, y);
    }
    ctx.closePath();
  };
  ctx.save();
  path();
  ctx.strokeStyle = STAR;
  ctx.lineWidth = 1;
  ctx.stroke();
  if (filled > 0) {
    ctx.clip();
    ctx.fillStyle = STAR;
    ctx.fillRect(cx - r, cy - r, r * 2 * filled, r * 2);
  }
  ctx.restore();
}

/** A pie of `fraction` of a circle (5Quarters) or of a box (5Boxes). */
function quarter(
  ctx: CanvasRenderingContext2D,
  cx: number,
  cy: number,
  r: number,
  fraction: number,
  box: boolean,
): void {
  ctx.strokeStyle = GRAY;
  ctx.lineWidth = 1;
  ctx.fillStyle = GRAY;
  if (box) {
    ctx.strokeRect(cx - r, cy - r, r * 2, r * 2);
    ctx.fillRect(cx - r, cy + r - r * 2 * fraction, r * 2, r * 2 * fraction);
    return;
  }
  ctx.beginPath();
  ctx.arc(cx, cy, r, 0, Math.PI * 2);
  ctx.stroke();
  if (fraction > 0) {
    ctx.beginPath();
    ctx.moveTo(cx, cy);
    ctx.arc(cx, cy, r, -Math.PI / 2, -Math.PI / 2 + Math.PI * 2 * fraction);
    ctx.closePath();
    ctx.fill();
  }
}

/** The bars of a signal meter (3 to 5 bars, `lit` of them filled). */
function bars(
  ctx: CanvasRenderingContext2D,
  cx: number,
  cy: number,
  r: number,
  count: number,
  lit: number,
): void {
  const w = (r * 2) / (count * 1.6);
  for (let i = 0; i < count; i++) {
    const h = r * 2 * ((i + 1) / count);
    const x = cx - r + i * w * 1.6;
    ctx.fillStyle = i < lit ? GRAY : LIGHT_GRAY;
    ctx.fillRect(x, cy + r - h, w, h);
  }
}

const COLORS3 = [RED, AMBER, GREEN];

/** How to draw icon `index` (0 is the lowest) of each set; the sets of a family share their shapes. */
function drawer(set: string, index: number): Draw | null {
  const count = Number(set[0]);
  if (!Number.isInteger(count) || count < 3 || count > 5 || index < 0 || index >= count)
    return null;
  const name = set.slice(1);
  const top = index === count - 1;
  switch (name) {
    case 'Arrows':
    case 'ArrowsGray': {
      // from down (the lowest) through the diagonals to up (the highest)
      const angles =
        count === 3 ? [90, 0, -90] : count === 4 ? [90, 45, -45, -90] : [90, 45, 0, -45, -90];
      const colors =
        count === 3
          ? COLORS3
          : count === 4
            ? [RED, AMBER, AMBER, GREEN]
            : [RED, AMBER, AMBER, AMBER, GREEN];
      const fill =
        name === 'ArrowsGray' ? (top || index === 0 ? GRAY : LIGHT_GRAY) : (colors[index] ?? GRAY);
      return (c, x, y, r) => arrow(c, x, y, r, ((angles[index] ?? 0) * Math.PI) / 180, fill);
    }
    case 'Triangles':
      return (c, x, y, r) =>
        triangle(c, x, y, r, index === 0 ? -1 : index === 1 ? 0 : 1, COLORS3[index] ?? GRAY);
    case 'TrafficLights1':
      return (c, x, y, r) => circle(c, x, y, r, COLORS3[index] ?? GRAY);
    case 'TrafficLights2':
      return (c, x, y, r) => {
        circle(c, x, y, r, BLACK);
        circle(c, x, y, r * 0.75, COLORS3[index] ?? GRAY);
      };
    case 'TrafficLights':
      return (c, x, y, r) => circle(c, x, y, r, [BLACK, RED, AMBER, GREEN][index] ?? GRAY);
    case 'RedToBlack':
      return (c, x, y, r) => circle(c, x, y, r, [BLACK, GRAY, '#e57373', RED][index] ?? GRAY);
    case 'Signs':
      return (c, x, y, r) =>
        index === 0
          ? triangle(c, x, y, r, 1, RED)
          : index === 1
            ? triangle(c, x, y, r, -1, AMBER)
            : circle(c, x, y, r, GREEN);
    case 'Symbols':
    case 'Symbols2': {
      const kind = (['x', '!', 'v'] as const)[index] ?? '!';
      return (c, x, y, r) => {
        if (name === 'Symbols') {
          circle(c, x, y, r, COLORS3[index] ?? GRAY);
          mark(c, x, y, r, kind, '#ffffff');
        } else mark(c, x, y, r, kind, COLORS3[index] ?? GRAY);
      };
    }
    case 'Flags':
      return (c, x, y, r) => {
        c.fillStyle = COLORS3[index] ?? GRAY;
        c.beginPath();
        c.moveTo(x - r * 0.6, y - r);
        c.lineTo(x + r, y - r * 0.4);
        c.lineTo(x - r * 0.6, y + r * 0.2);
        c.closePath();
        c.fill();
        c.fillRect(x - r * 0.75, y - r, r * 0.2, r * 2);
      };
    case 'Stars':
      return (c, x, y, r) => star(c, x, y, r, index / 2);
    case 'Rating':
      return (c, x, y, r) => bars(c, x, y, r, count, index + 1);
    case 'Quarters':
      return (c, x, y, r) => quarter(c, x, y, r, index / (count - 1), false);
    case 'Boxes':
      return (c, x, y, r) => quarter(c, x, y, r, index / (count - 1), true);
    default:
      return null;
  }
}

/** Draws icon `index` of `set` in the box (x, y, size x size); false when the set is not one of the format's. */
export function drawCfIcon(
  ctx: CanvasRenderingContext2D,
  set: string,
  index: number,
  x: number,
  y: number,
  size: number,
): boolean {
  const d = drawer(set, index);
  if (!d) return false;
  ctx.save();
  ctx.lineCap = 'butt';
  d(ctx, x + size / 2, y + size / 2, size / 2 - 1);
  ctx.restore();
  return true;
}
