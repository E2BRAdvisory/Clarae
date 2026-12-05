// Draws a slide: background, the layout's and master's shapes, then the slide's own, in the slide's
// own units (1 px = 9525 EMU) scaled as a whole. Used by the stage, the thumbnails and the
// presentation, so what is edited is what is shown. Shapes the model does not edit are drawn as
// placeholders and kept as they are.
import {
  lazy,
  memo,
  Suspense,
  useId,
  useSyncExternalStore,
  type CSSProperties,
  type ReactNode,
} from 'react';
import { useTranslation } from 'react-i18next';
import { CAP_CSS, alphaOf, colorCss, fillCss, svgGradient, type SvgGradient } from './fill';
import { presetPath } from './geometry';
import { presetGeometry } from './presets';
import { Icon } from '../shell/icons';
import type { MediaCache } from './media';
import { MediaPlayer } from './MediaPlayer';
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
  type Line,
  type Paragraph,
  type Shape,
  type Slide,
  type TextBody,
  type TextLevel,
  type Theme,
} from './model';

/** The charts are a chunk of their own (the drawing, the layout, the model): loaded when a slide has one. */
export const loadChartNode = () => import('./ChartNode');
const ChartNode = lazy(loadChartNode);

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

/** A slide shown for real (the presentation): its media play; `autoStart` is true once the slide is in place. */
export interface LiveShow {
  autoStart: boolean;
}

interface Ctx {
  /** Set while presenting: video and sound play; else they are drawn as their poster. */
  live: LiveShow | undefined;
  theme: Theme;
  media: MediaCache;
  owner: string;
  slideNo: number;
  prompts: boolean;
  editingId: number | null;
  /** With `editingId` a table: the cell whose text the editor shows (its own text is hidden meanwhile). */
  editingCell: { r: number; c: number } | null;
  opaqueLabel: (label: string) => string;
  promptText: string;
  /** The shapes of the slide itself are the ones that can be picked. */
  pickable: boolean;
}

const paper = (theme: Theme): string => colorHex(theme, { scheme: 'bg1' }, FALLBACK_PAPER);
const ink = (theme: Theme): string => colorHex(theme, { scheme: 'tx1' }, FALLBACK_INK);

function hasText(body: TextBody | undefined): boolean {
  return !!body?.paragraphs.some((p) => paragraphText(p) !== '' || p.runs.some((r) => r.field));
}

const MARKER_SIZE: Record<string, number> = { sm: 4, med: 6, lg: 9 };

/** The end of a line: a triangle, an arrow, a diamond, an oval... in a box 6 wide, pointing right. */
function Marker({
  id,
  type,
  color,
  opacity,
  w,
  len,
}: {
  id: string;
  type: string;
  color: string;
  opacity: number;
  w: string | undefined;
  len: string | undefined;
}) {
  const mw = MARKER_SIZE[w ?? 'med'] ?? 6;
  const ml = MARKER_SIZE[len ?? 'med'] ?? 6;
  const round = type === 'oval' || type === 'diamond';
  const shape =
    type === 'oval' ? (
      <circle cx="3" cy="3" r="3" fill={color} />
    ) : type === 'diamond' ? (
      <path d="M0 3L3 0L6 3L3 6Z" fill={color} />
    ) : type === 'arrow' ? (
      <path d="M0 0L6 3L0 6" fill="none" stroke={color} strokeWidth="1" />
    ) : type === 'stealth' ? (
      <path d="M0 0L6 3L0 6L1.5 3Z" fill={color} />
    ) : (
      <path d="M0 0L6 3L0 6Z" fill={color} />
    );
  return (
    <marker
      id={id}
      viewBox="0 0 6 6"
      markerWidth={ml}
      markerHeight={mw}
      refX={round ? 3 : 5}
      refY="3"
      orient="auto-start-reverse"
      markerUnits="strokeWidth"
      opacity={opacity}
    >
      {shape}
    </marker>
  );
}

function Geometry({ shape, ctx, w, h }: { shape: Shape; ctx: Ctx; w: number; h: number }) {
  const markers = useId().replace(/:/g, '');
  const geom = shape.geom ?? 'rect';
  const lineGeom = isLineGeom(geom);
  const { theme } = ctx;
  const accent = colorHex(theme, { scheme: 'accent1' }, '#4472C4');
  const gen = presetGeometry(geom, w, h, shape.adj);
  const paths = gen?.paths ?? [{ d: presetPath(geom, w, h), fill: true, stroke: true }];
  const f = lineGeom ? undefined : shape.fill;
  let fill: string;
  let fillOpacity: number | undefined;
  let grad: SvgGradient | null = null;
  if (lineGeom || f?.type === 'none') fill = 'none';
  else if (!f) fill = shape.kind === 'shape' ? accent : 'none';
  else if (f.type === 'solid') {
    fill = colorHex(theme, f.color, accent);
    if (alphaOf(f.color) < 1) fillOpacity = alphaOf(f.color);
  } else if (f.type === 'gradient' && f.gradient) {
    grad = svgGradient(theme, f.gradient);
    fill = `url(#${markers}-g)`;
  } else {
    fill = 'currentColor'; // a picture or pattern fill: kept, drawn as a tint
    fillOpacity = 0.2;
  }
  const ln = shape.line;
  const openPath = lineGeom || paths.every((p) => !p.fill);
  const stroke =
    ln?.none === true
      ? 'none'
      : ln
        ? colorHex(theme, ln.color, ink(theme))
        : openPath
          ? ink(theme)
          : 'none';
  const strokeOpacity = ln?.color && alphaOf(ln.color) < 1 ? alphaOf(ln.color) : undefined;
  const sw = ln?.width ? Math.max(px(ln.width), 0.5) : 1.33;
  const dash = ln?.dash ? DASH[ln.dash]?.map((n) => n * sw).join(' ') : undefined;
  const t = xfrmOf(shape);
  const flip = [
    t?.flipH ? `translate(${w} 0) scale(-1 1)` : '',
    t?.flipV ? `translate(0 ${h}) scale(1 -1)` : '',
  ]
    .join(' ')
    .trim();
  const arrow = (end: string | undefined): boolean => !!end && end !== 'none';
  if (fill === 'none' && stroke === 'none') return null;
  const ends = openPath && stroke !== 'none';
  return (
    <svg className="pp-geom" width={w} height={h} viewBox={`0 0 ${w} ${h}`} overflow="visible">
      <defs>
        {grad &&
          (grad.kind === 'linear' ? (
            <linearGradient id={`${markers}-g`} x1={grad.x1} y1={grad.y1} x2={grad.x2} y2={grad.y2}>
              {grad.stops.map((s, i) => (
                <stop key={i} offset={s.offset} stopColor={s.color} stopOpacity={s.opacity} />
              ))}
            </linearGradient>
          ) : (
            <radialGradient id={`${markers}-g`} cx="0.5" cy="0.5" r="0.5">
              {grad.stops.map((s, i) => (
                <stop key={i} offset={s.offset} stopColor={s.color} stopOpacity={s.opacity} />
              ))}
            </radialGradient>
          ))}
        {ends && arrow(ln?.head) && (
          <Marker
            id={`${markers}-h`}
            type={ln!.head!}
            color={stroke}
            opacity={strokeOpacity ?? 1}
            w={ln?.headW}
            len={ln?.headLen}
          />
        )}
        {ends && arrow(ln?.tail) && (
          <Marker
            id={`${markers}-t`}
            type={ln!.tail!}
            color={stroke}
            opacity={strokeOpacity ?? 1}
            w={ln?.tailW}
            len={ln?.tailLen}
          />
        )}
      </defs>
      <g transform={flip || undefined} color={ink(theme)}>
        {lineGeom && <path d={paths[0]!.d} fill="none" stroke="transparent" strokeWidth={14} />}
        {paths.map((p, i) => (
          <path
            key={i}
            d={p.d}
            fill={p.fill ? fill : 'none'}
            fillOpacity={p.fill ? fillOpacity : undefined}
            stroke={p.stroke ? stroke : 'none'}
            strokeOpacity={p.stroke ? strokeOpacity : undefined}
            strokeWidth={stroke === 'none' || !p.stroke ? undefined : sw}
            strokeDasharray={dash}
            strokeLinecap={ln?.cap ? CAP_CSS[ln.cap] : undefined}
            strokeLinejoin={ln?.join === 'round' || ln?.join === 'bevel' ? ln.join : undefined}
            markerStart={ends && !p.fill && arrow(ln?.head) ? `url(#${markers}-h)` : undefined}
            markerEnd={ends && !p.fill && arrow(ln?.tail) ? `url(#${markers}-t)` : undefined}
          />
        ))}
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
  const sizePx = (first.size / 100) * PT_PX;
  // a spacing is a multiple of the line (of 1.2 times the size, as the lines are drawn) or points
  const lineSpacing = p.lineSpacing ?? lvl.lineSpacing;
  const gap = (s: Paragraph['spaceBefore']): number =>
    s?.pts !== undefined
      ? (s.pts / 100) * PT_PX
      : s?.pct !== undefined
        ? (s.pct / 100000) * sizePx * 1.2
        : 0;
  const lineHeight =
    lineSpacing?.pts !== undefined
      ? `${(lineSpacing.pts / 100) * PT_PX}px`
      : ((lineSpacing?.pct ?? 100000) / 100000) * 1.2;
  const style: CSSProperties = {
    margin: 0,
    marginTop: gap(p.spaceBefore ?? lvl.spaceBefore) || undefined,
    marginBottom: gap(p.spaceAfter ?? lvl.spaceAfter) || undefined,
    paddingLeft: px(marL + (bullet && marL === 0 && indent < 0 ? -indent : 0)),
    textIndent: px(indent),
    textAlign: ALIGN[p.align ?? lvl.align ?? 'l'],
    lineHeight,
    minHeight: typeof lineHeight === 'string' ? lineHeight : `${sizePx * lineHeight}px`,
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

/** A video or sound: its poster (an icon without one), with a play mark while editing; it plays when `live`. */
function MediaNode({ shape, ctx }: { shape: Shape; ctx: Ctx }) {
  const { t } = useTranslation();
  const info = shape.media;
  if (!info) return null;
  if (ctx.live)
    return (
      <MediaPlayer
        shape={shape}
        owner={ctx.owner}
        media={ctx.media}
        variant="show"
        autoStart={ctx.live.autoStart}
      />
    );
  const poster = ctx.media.posterFor(ctx.owner, shape);
  const label =
    info.alt || info.name || t(`office.deck.media.${info.kind === 'audio' ? 'audio' : 'video'}`);
  return (
    <div className={`pp-mp pp-mp-static pp-mp-${info.kind}`} role="img" aria-label={label}>
      {poster ? (
        <img src={poster} alt="" draggable={false} />
      ) : (
        <div className="pp-mp-face">
          <Icon name="media" size={32} />
        </div>
      )}
      {ctx.prompts && (
        <span className="pp-mp-glyph" aria-hidden="true">
          <Icon name="play" size={22} />
        </span>
      )}
    </div>
  );
}

const BORDER_STYLE: Record<string, string> = {
  dash: 'dashed',
  sysDash: 'dashed',
  lgDash: 'dashed',
  dot: 'dotted',
  sysDot: 'dotted',
  dashDot: 'dashed',
  lgDashDot: 'dashed',
};

/** The CSS of one side of a cell: the line the file gives it, or the thin ink line a table starts with. */
function sideCss(ctx: Ctx, line: Line | undefined, fallback: string): string {
  if (!line) return fallback;
  if (line.none) return 'none';
  const wpx = line.width ? Math.max(px(line.width), 0.5) : 1;
  return `${wpx}px ${BORDER_STYLE[line.dash ?? ''] ?? 'solid'} ${colorCss(ctx.theme, line.color, ink(ctx.theme))}`;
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
                  data-r={ri}
                  data-c={ci}
                  colSpan={c.gridSpan}
                  rowSpan={c.rowSpan}
                  style={{
                    borderTop: sideCss(ctx, c.borders?.t, line),
                    borderBottom: sideCss(ctx, c.borders?.b, line),
                    borderLeft: sideCss(ctx, c.borders?.l, line),
                    borderRight: sideCss(ctx, c.borders?.r, line),
                    background: c.fill ? fillCss(ctx.theme, c.fill, 'transparent') : undefined,
                    padding: '4px 8px',
                    verticalAlign: 'top',
                  }}
                >
                  <div
                    style={
                      ctx.editingId === shape.id &&
                      ctx.editingCell?.r === ri &&
                      ctx.editingCell.c === ci
                        ? { visibility: 'hidden' }
                        : undefined
                    }
                  >
                    <Paras body={c.text} ctx={ctx} noLevels />
                  </div>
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
    case 'media':
      body = <MediaNode shape={shape} ctx={ctx} />;
      break;
    case 'chart':
      body = (
        <Suspense fallback={<div className="pp-missing" />}>
          {shape.chart && <ChartNode chart={shape.chart} theme={ctx.theme} width={w} height={h} />}
        </Suspense>
      );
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
      data-sid={top ? shape.id : undefined}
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
  editingCell?: { r: number; c: number } | null;
  /** The presentation: media play (see LiveShow). */
  live?: LiveShow;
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
  editingCell = null,
  live,
  children,
}: SlideRenderProps) {
  const { t } = useTranslation();
  useSyncExternalStore(media.subscribe, media.getVersion); // redraw when an image arrives
  const found = layoutOf(deck, slide.layoutId);
  const base: Omit<Ctx, 'owner' | 'pickable'> = {
    live,
    theme: deck.theme,
    media,
    slideNo: index + 1,
    prompts,
    editingId,
    editingCell,
    opaqueLabel: (label) => t('office.deck.opaque', { label: label || '?' }),
    promptText: t('office.deck.prompt'),
  };
  const bg = fillCss(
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
          background: bg,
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
    a.editingCell === b.editingCell &&
    a.live === b.live &&
    a.children === b.children,
);
