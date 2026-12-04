// Draws a slide: background, the layout's and master's shapes, then the slide's own, in the slide's
// own units (1 px = 9525 EMU) scaled as a whole. Used by the stage, the thumbnails and the
// presentation, so what is edited is what is shown. Shapes the model does not edit are drawn as
// placeholders and kept as they are.
import { memo, useId, useSyncExternalStore, type CSSProperties, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { presetPath } from './geometry';
import type { MediaCache } from './media';
import {
  FALLBACK_INK,
  FALLBACK_PAPER,
  ROT_UNIT,
  colorHex,
  cssFont,
  isLineGeom,
  layoutOf,
  levelOf,
  paragraphText,
  px,
  resolveRun,
  xfrmOf,
  type Deck,
  type Fill,
  type Paragraph,
  type Shape,
  type Slide,
  type TextBody,
  type TextLevel,
  type Theme,
} from './model';

const PT_PX = 96 / 72;
const DASH: Record<string, number[]> = {
  dash: [4, 3],
  sysDash: [3, 1],
  dot: [1, 2],
  sysDot: [1, 1],
  dashDot: [4, 3, 1, 3],
  lgDash: [8, 3],
  lgDashDot: [8, 3, 1, 3],
};

interface Ctx {
  theme: Theme;
  media: MediaCache;
  owner: string;
  slideNo: number;
  prompts: boolean;
  editingId: number | null;
  opaqueLabel: (label: string) => string;
  promptText: string;
  /** The shapes of the slide itself are the ones that can be picked. */
  pickable: boolean;
}

const paper = (theme: Theme): string => colorHex(theme, { scheme: 'bg1' }, FALLBACK_PAPER);
const ink = (theme: Theme): string => colorHex(theme, { scheme: 'tx1' }, FALLBACK_INK);

function fillColor(theme: Theme, fill: Fill | undefined, fallback: string): string {
  if (!fill) return fallback;
  if (fill.type === 'none') return 'none';
  if (fill.type === 'solid') return colorHex(theme, fill.color, fallback);
  return 'currentColor'; // gradient, picture, pattern: kept, drawn as a tint
}

function hasText(body: TextBody | undefined): boolean {
  return !!body?.paragraphs.some((p) => paragraphText(p) !== '' || p.runs.some((r) => r.field));
}

function Geometry({ shape, ctx, w, h }: { shape: Shape; ctx: Ctx; w: number; h: number }) {
  const markers = useId().replace(/:/g, '');
  const geom = shape.geom ?? 'rect';
  const lineGeom = isLineGeom(geom);
  const { theme } = ctx;
  const accent = colorHex(theme, { scheme: 'accent1' }, '#4472C4');
  const fill = lineGeom
    ? 'none'
    : fillColor(theme, shape.fill, shape.kind === 'shape' ? accent : 'none');
  const ln = shape.line;
  const stroke =
    ln?.none === true
      ? 'none'
      : ln
        ? colorHex(theme, ln.color, ink(theme))
        : lineGeom
          ? ink(theme)
          : 'none';
  const sw = ln?.width ? Math.max(px(ln.width), 0.5) : 1.33;
  const dash = ln?.dash ? DASH[ln.dash]?.map((n) => n * sw).join(' ') : undefined;
  const t = xfrmOf(shape);
  const flip = [
    t?.flipH ? `translate(${w} 0) scale(-1 1)` : '',
    t?.flipV ? `translate(0 ${h}) scale(1 -1)` : '',
  ]
    .join(' ')
    .trim();
  const d = presetPath(geom, w, h);
  const arrow = (end: string | undefined): boolean => !!end && end !== 'none';
  if (fill === 'none' && stroke === 'none') return null;
  return (
    <svg className="pp-geom" width={w} height={h} viewBox={`0 0 ${w} ${h}`} overflow="visible">
      {lineGeom && (arrow(ln?.head) || arrow(ln?.tail)) && (
        <defs>
          <marker
            id={`${markers}-m`}
            markerWidth="6"
            markerHeight="6"
            refX="5"
            refY="3"
            orient="auto-start-reverse"
            markerUnits="strokeWidth"
          >
            <path d="M0 0L6 3L0 6Z" fill={stroke} />
          </marker>
        </defs>
      )}
      <g transform={flip || undefined} color={ink(theme)}>
        {lineGeom && <path d={d} fill="none" stroke="transparent" strokeWidth={14} />}
        <path
          d={d}
          fill={fill}
          fillOpacity={fill === 'currentColor' ? 0.2 : undefined}
          stroke={stroke}
          strokeWidth={stroke === 'none' ? undefined : sw}
          strokeDasharray={dash}
          markerStart={lineGeom && arrow(ln?.head) ? `url(#${markers}-m)` : undefined}
          markerEnd={lineGeom && arrow(ln?.tail) ? `url(#${markers}-m)` : undefined}
        />
      </g>
    </svg>
  );
}

const ALIGN: Record<string, CSSProperties['textAlign']> = {
  l: 'left',
  ctr: 'center',
  r: 'right',
  just: 'justify',
};

const ALPHA = 'abcdefghijklmnopqrstuvwxyz';
function autoNumber(scheme: string | undefined, n: number): string {
  const s = scheme ?? 'arabicPeriod';
  const alpha = (m: number): string => {
    let out = '';
    for (let k = m; k > 0; k = Math.floor((k - 1) / 26)) out = ALPHA[(k - 1) % 26]! + out;
    return out;
  };
  const num = s.startsWith('alphaUc')
    ? alpha(n).toUpperCase()
    : s.startsWith('alphaLc')
      ? alpha(n)
      : String(n);
  if (s.endsWith('ParenBoth')) return `(${num})`;
  if (s.endsWith('ParenR')) return `${num})`;
  return `${num}.`;
}

function Paras({
  body,
  shape,
  ctx,
  noLevels,
}: {
  body: TextBody;
  shape?: Shape;
  ctx: Ctx;
  noLevels?: boolean;
}) {
  const counters: number[] = [];
  return (
    <>
      {body.paragraphs.map((p, i) => {
        const level = Math.min(p.level ?? 0, 8);
        const lvl: TextLevel = noLevels ? {} : levelOf(shape, level);
        const bullet = p.bullet ?? lvl.bullet;
        counters.length = level + 1;
        let marker = '';
        if (bullet?.type === 'char') {
          marker = bullet.char ?? '•';
          counters[level] = 0;
        } else if (bullet?.type === 'auto') {
          counters[level] = (counters[level] ?? 0) + 1;
          marker = autoNumber(bullet.auto, counters[level]);
        } else counters[level] = 0;
        return <ParaView key={i} p={p} lvl={lvl} bullet={marker} ctx={ctx} />;
      })}
    </>
  );
}

function ParaView({
  p,
  lvl,
  bullet,
  ctx,
}: {
  p: Paragraph;
  lvl: TextLevel;
  bullet: string;
  ctx: Ctx;
}) {
  const first = resolveRun(ctx.theme, lvl, p.runs.find((r) => !r.break) ?? {});
  const marL = p.marL ?? lvl.marL ?? 0;
  const indent = p.indent ?? lvl.indent ?? (bullet ? -342900 : 0);
  const style: CSSProperties = {
    margin: 0,
    paddingLeft: px(marL + (bullet && marL === 0 && indent < 0 ? -indent : 0)),
    textIndent: px(indent),
    textAlign: ALIGN[p.align ?? lvl.align ?? 'l'],
    lineHeight: 1.2,
    minHeight: `${(first.size / 100) * PT_PX * 1.2}px`,
  };
  return (
    <p className="pp-para" style={style}>
      {bullet && (
        <span
          className="pp-bullet"
          style={{
            display: 'inline-block',
            width: indent < 0 ? px(-indent) : undefined,
            textIndent: 0,
            fontSize: (first.size / 100) * PT_PX,
            color: first.color,
            fontFamily: cssFont(first.font),
          }}
        >
          {bullet}
        </span>
      )}
      {p.runs.map((r, i) => {
        if (r.break) return <br key={i} />;
        const rs = resolveRun(ctx.theme, lvl, r);
        const text = r.field === 'slidenum' ? String(ctx.slideNo) : (r.text ?? '');
        return (
          <span
            key={i}
            style={{
              fontSize: (rs.size / 100) * PT_PX,
              fontWeight: rs.bold ? 700 : 400,
              fontStyle: rs.italic ? 'italic' : 'normal',
              textDecoration:
                [rs.underline ? 'underline' : '', rs.strike ? 'line-through' : '']
                  .join(' ')
                  .trim() || undefined,
              color: rs.color,
              fontFamily: cssFont(rs.font),
            }}
          >
            {text}
          </span>
        );
      })}
      {p.runs.length === 0 && <span>&#8203;</span>}
    </p>
  );
}

const ANCHOR: Record<string, CSSProperties['justifyContent']> = {
  t: 'flex-start',
  ctr: 'center',
  b: 'flex-end',
};

function TextBlock({
  shape,
  body,
  ctx,
  hide,
}: {
  shape: Shape;
  body: TextBody;
  ctx: Ctx;
  hide: boolean;
}) {
  const anchor = body.anchor ?? shape.derived?.anchor ?? 't';
  const empty = !hasText(body);
  const prompt = ctx.prompts && empty && shape.kind === 'placeholder';
  if (hide || (empty && !prompt)) return null;
  return (
    <div
      className="pp-text"
      style={{
        justifyContent: ANCHOR[anchor] ?? 'flex-start',
        whiteSpace: body.wrap === 'none' ? 'pre' : 'pre-wrap',
        overflowWrap: body.wrap === 'none' ? undefined : 'anywhere',
      }}
    >
      {prompt ? (
        <p className="pp-prompt">{ctx.promptText}</p>
      ) : (
        <Paras body={body} shape={shape} ctx={ctx} />
      )}
    </div>
  );
}

function PictureNode({ shape, ctx, w, h }: { shape: Shape; ctx: Ctx; w: number; h: number }) {
  const url = ctx.media.urlFor(ctx.owner, shape);
  const t = xfrmOf(shape);
  const c = shape.picture?.crop;
  if (!url) return <div className="pp-missing" />;
  const kw = (c ? 1 - (c.l + c.r) / 100000 : 1) || 1;
  const kh = (c ? 1 - (c.t + c.b) / 100000 : 1) || 1;
  const flip = [t?.flipH ? 'scaleX(-1)' : '', t?.flipV ? 'scaleY(-1)' : ''].join(' ').trim();
  return (
    <div className="pp-pic" style={{ transform: flip || undefined }}>
      <img
        src={url}
        alt={shape.picture?.alt ?? ''}
        draggable={false}
        style={{
          width: w / kw,
          height: h / kh,
          left: c ? -(c.l / 100000 / kw) * w : 0,
          top: c ? -(c.t / 100000 / kh) * h : 0,
        }}
      />
    </div>
  );
}

function TableNode({ shape, ctx }: { shape: Shape; ctx: Ctx }) {
  const tb = shape.table;
  if (!tb) return null;
  const line = `1px solid ${ink(ctx.theme)}`;
  return (
    <table className="pp-table" style={{ borderCollapse: 'collapse', tableLayout: 'fixed' }}>
      <colgroup>
        {tb.cols.map((c, i) => (
          <col key={i} style={{ width: px(c) }} />
        ))}
      </colgroup>
      <tbody>
        {tb.rows.map((r, ri) => (
          <tr key={ri} style={{ height: px(r.h) }}>
            {r.cells.map((c, ci) =>
              c.hMerge || c.vMerge ? null : (
                <td
                  key={ci}
                  colSpan={c.gridSpan}
                  rowSpan={c.rowSpan}
                  style={{ border: line, padding: '4px 8px', verticalAlign: 'top' }}
                >
                  <Paras body={c.text} ctx={ctx} noLevels />
                </td>
              ),
            )}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function ShapeNode({ shape, ctx, top }: { shape: Shape; ctx: Ctx; top: boolean }) {
  const t = xfrmOf(shape);
  if (!t || (shape.hidden && !ctx.prompts)) return null;
  const w = px(t.cx);
  const h = px(t.cy);
  const style: CSSProperties = {
    left: px(t.x),
    top: px(t.y),
    width: w,
    height: h,
    transform: t.rot ? `rotate(${t.rot / ROT_UNIT}deg)` : undefined,
    opacity: shape.hidden ? 0.35 : undefined,
  };
  const pick = top && ctx.pickable;
  const editing = ctx.editingId === shape.id;
  let body: ReactNode;
  switch (shape.kind) {
    case 'picture':
      body = <PictureNode shape={shape} ctx={ctx} w={w} h={h} />;
      break;
    case 'table':
      body = <TableNode shape={shape} ctx={ctx} />;
      break;
    case 'opaque':
      body = (
        <div
          className="pp-opaque"
          role="img"
          aria-label={ctx.opaqueLabel(shape.opaque?.label ?? '')}
        >
          {ctx.opaqueLabel(shape.opaque?.label ?? '')}
        </div>
      );
      break;
    case 'group': {
      const cw = t.chCx ? px(t.chCx) : w;
      const ch = t.chCy ? px(t.chCy) : h;
      body = (
        <div
          className="pp-group"
          style={{
            width: cw,
            height: ch,
            transform: `scale(${cw ? w / cw : 1}, ${ch ? h / ch : 1}) translate(${-px(t.chX ?? t.x)}px, ${-px(t.chY ?? t.y)}px)`,
          }}
        >
          {(shape.children ?? []).map((c) => (
            <ShapeNode key={c.id} shape={c} ctx={ctx} top={false} />
          ))}
        </div>
      );
      break;
    }
    default:
      body = (
        <>
          <Geometry shape={shape} ctx={ctx} w={w} h={h} />
          {shape.text && <TextBlock shape={shape} body={shape.text} ctx={ctx} hide={editing} />}
        </>
      );
  }
  return (
    <div
      className={`pp-shape pp-${shape.kind}`}
      style={style}
      data-shape-id={pick ? shape.id : undefined}
    >
      {body}
    </div>
  );
}

export interface SlideRenderProps {
  deck: Deck;
  slide: Slide;
  /** Position in the deck, for the slide number field. */
  index: number;
  media: MediaCache;
  /** CSS scale of the whole slide. */
  scale: number;
  /** Editing: placeholders show their prompt when empty, hidden shapes show faintly. */
  prompts?: boolean;
  /** Mark the slide's shapes so the stage can pick them. */
  pickable?: boolean;
  editingId?: number | null;
  /** Drawn on top, in slide units (selection, guides). */
  children?: ReactNode;
}

function SlideRenderImpl({
  deck,
  slide,
  index,
  media,
  scale,
  prompts = false,
  pickable = false,
  editingId = null,
  children,
}: SlideRenderProps) {
  const { t } = useTranslation();
  useSyncExternalStore(media.subscribe, media.getVersion); // redraw when an image arrives
  const found = layoutOf(deck, slide.layoutId);
  const base: Omit<Ctx, 'owner' | 'pickable'> = {
    theme: deck.theme,
    media,
    slideNo: index + 1,
    prompts,
    editingId,
    opaqueLabel: (label) => t('office.deck.opaque', { label: label || '?' }),
    promptText: t('office.deck.prompt'),
  };
  const bg = fillColor(
    deck.theme,
    slide.background ?? found?.layout.background ?? found?.master.background,
    paper(deck.theme),
  );
  const W = px(deck.slideW);
  const H = px(deck.slideH);
  const under = (shapes: Shape[] | undefined, owner: string): ReactNode =>
    (shapes ?? []).map((s) => (
      <ShapeNode
        key={`${owner}#${s.id}`}
        shape={s}
        ctx={{ ...base, owner, pickable: false }}
        top={false}
      />
    ));
  return (
    <div className="pp-frame" style={{ width: W * scale, height: H * scale }}>
      <div
        className="pp-slide"
        style={{
          width: W,
          height: H,
          transform: `scale(${scale})`,
          background: bg === 'none' || bg === 'currentColor' ? paper(deck.theme) : bg,
        }}
      >
        {found && found.layout.showMasterShapes && under(found.master.shapes, found.master.id)}
        {found && under(found.layout.shapes, found.layout.id)}
        {slide.shapes.map((s) => (
          <ShapeNode
            key={s.id}
            shape={s}
            ctx={{ ...base, owner: slide.duplicateOf ?? slide.id, pickable }}
            top
          />
        ))}
        {children}
      </div>
    </div>
  );
}

/** Memoised: a thumbnail redraws only when its slide, the layout or the theme changes. */
export const SlideRender = memo(
  SlideRenderImpl,
  (a, b) =>
    a.slide === b.slide &&
    a.deck.theme === b.deck.theme &&
    a.deck.masters === b.deck.masters &&
    a.deck.slideW === b.deck.slideW &&
    a.deck.slideH === b.deck.slideH &&
    a.index === b.index &&
    a.scale === b.scale &&
    a.media === b.media &&
    a.prompts === b.prompts &&
    a.pickable === b.pickable &&
    a.editingId === b.editingId &&
    a.children === b.children,
);
