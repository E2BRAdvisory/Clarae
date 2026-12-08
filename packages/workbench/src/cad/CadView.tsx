// The technical drawing editor (ADR-0078), lazy-loaded by NoteView: a DXF on a canvas, with the tools
// of a command line (draw, modify and measure: see commandParser.ts), object snap with its markers and
// Tab to cycle, ortho and polar tracking, grid, grips, layers, selection and editable properties. The
// engine lives in Go (api.cad); the canvas is painted by a Viewport outside React (viewport.ts); the
// tools are pure state machines (tools.ts). This component wires them to the pointer, the keyboard and
// the document (useCadSession). The drawing is optimistic during a gesture: the rubber band is drawn here
// and one command goes to the engine on release (ADR-0074 section 7).
import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type PointerEvent as RPointerEvent,
} from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../app/api';
import type { CadModel } from '../app/api';
import { displayPath } from '../embeds/media';
import { registerOffice } from '../office/controller';
import { ContextMenu, type MenuItem } from '../ui/ContextMenu';
import { DocumentBanners } from '../office/ui/DocumentBanners';
import { OfficeToolbar, ToolButton, ToolSeparator } from '../office/ui/OfficeToolbar';
import { registerExporter } from '../office/exporters';
import {
  dragSpec,
  constrainedIds,
  constraintMarks,
  entitiesOf,
  referencedIds,
  resolveRefs,
  type EntityInfo,
} from './constraints';
import { ConstraintsPanel } from './ConstraintsPanel';
import { LayoutStage, sheetCoords, type StageHandle, type ViewChange } from './LayoutStage';
import { LayoutTabs } from './LayoutTabs';
import { PlotDialog } from './PlotDialog';
import { ViewportPanel } from './ViewportPanel';
import {
  newLayoutName,
  pageSetupOp,
  plotRequest,
  ratioOf,
  settingsOf,
  sheetsOf,
  DEFAULT_PLOT,
  type PlotSettings,
} from './layout';
import type { ConstrainRequest, ConstraintToolName } from './toolsConstraint';
import { Icon } from '../shell/icons';
import { CadIcon, type CadIconName } from './CadIcon';
import { infoOf, useSync } from '../state/sync';
import { dialog } from '../ui/dialogs';
import { errorCodeOf, errorMessage } from '../util/errors';
import './cad.css';
import { BlocksPalette, type InsertRequest } from './BlocksPalette';
import { CadPanels, type FocusRequest } from './CadPanels';
import { HatchPanel, type HatchValues } from './HatchPanel';
import { cadExporter, printPlot } from './exporter';
import { CommandLine, type LogLine } from './CommandLine';
import { parseCommand, parseInput } from './commandParser';
import { registerCad, READ_ONLY_TOOLS, type CadViewAction } from './controller';
import { orthoPoint, polarPoint, formatNum, POLAR_STEPS, type Pt, type View } from './geometry';
import { gripAt, gripPreview, GRIP_LIMIT, GRIP_PX, type GripSet, type HotGrip } from './grips';
import { matchProps } from './toolsArrange';
import { measureLines } from './measureText';
import { DEFAULT_SNAP_MODES, SnapMenu, SNAP_MODES, type SnapMode } from './SnapMenu';
import {
  anchorOf,
  begin,
  DEFAULT_MEMORY,
  expects,
  feed,
  nameOf,
  previewOf,
  promptOf,
  type BlockRef,
  type CommandAction,
  type ConstructRequest,
  type Input,
  type MeasureRequest,
  type Memory,
  type OpSpec,
  type Result,
  type Shape,
  type ToolName,
  type ToolState,
} from './tools';
import { constructRequest } from './toolsDraw';
import { useCadSession, type CadSession, type Session } from './useCadSession';
import { Viewport } from './viewport';

/** Aperture of a click (picking) and of the object snap, in pixels. */
const PICK_PX = 6;
const SNAP_PX = 12;
const DRAG_PX = 4;
const MAX_LOG = 80;
const DESCRIBE_MAX = 300;

/** The tools of the toolbar in groups, with the alias that starts them at the command line. */
const TOOLBAR: { group: string; tools: { tool: ToolName & CadIconName; alias: string }[] }[] = [
  {
    group: 'draw',
    tools: [
      { tool: 'line', alias: 'L' },
      { tool: 'pline', alias: 'PL' },
      { tool: 'circle', alias: 'C' },
      { tool: 'arc', alias: 'A' },
      { tool: 'rect', alias: 'REC' },
      { tool: 'ellipse', alias: 'EL' },
      { tool: 'polygon', alias: 'POL' },
      { tool: 'spline', alias: 'SPL' },
      { tool: 'point', alias: 'PO' },
      { tool: 'xline', alias: 'XL' },
      { tool: 'ray', alias: 'RAY' },
      { tool: 'text', alias: 'T' },
      { tool: 'mtext', alias: 'MT' },
      { tool: 'hatch', alias: 'H' },
    ],
  },
  {
    group: 'dimension',
    tools: [
      { tool: 'dimlinear', alias: 'DLI' },
      { tool: 'dimaligned', alias: 'DAL' },
      { tool: 'dimangular', alias: 'DAN' },
      { tool: 'dimradius', alias: 'DRA' },
      { tool: 'dimdiameter', alias: 'DDI' },
      { tool: 'dimordinate', alias: 'DOR' },
    ],
  },
  {
    group: 'block',
    tools: [
      { tool: 'block', alias: 'B' },
      { tool: 'insert', alias: 'I' },
    ],
  },
  {
    group: 'modify',
    tools: [
      { tool: 'move', alias: 'M' },
      { tool: 'copy', alias: 'CO' },
      { tool: 'rotate', alias: 'RO' },
      { tool: 'scale', alias: 'SC' },
      { tool: 'mirror', alias: 'MI' },
      { tool: 'stretch', alias: 'S' },
      { tool: 'trim', alias: 'TR' },
      { tool: 'extend', alias: 'EX' },
      { tool: 'fillet', alias: 'F' },
      { tool: 'chamfer', alias: 'CHA' },
      { tool: 'offset', alias: 'O' },
      { tool: 'break', alias: 'BR' },
      { tool: 'join', alias: 'J' },
      { tool: 'explode', alias: 'X' },
      { tool: 'arrayrect', alias: 'AR' },
      { tool: 'arraypolar', alias: 'ARRAYPOLAR' },
      { tool: 'draworder', alias: 'DR' },
      { tool: 'matchprop', alias: 'MA' },
      { tool: 'erase', alias: 'E' },
    ],
  },
  {
    group: 'measure',
    tools: [
      { tool: 'dist', alias: 'DI' },
      { tool: 'area', alias: 'AA' },
      { tool: 'list', alias: 'LI' },
      { tool: 'id', alias: 'ID' },
    ],
  },
];

/** What the snap knows about the point under the cursor: the nearest one and the others, for Tab. */
interface SnapState {
  x: number;
  y: number;
  kind: string;
  candidates: { x: number; y: number; kind: string }[];
  index: number;
  /** Chosen with Tab: the next click takes it as it is. */
  tabbed: boolean;
}

const GRIP_DRAG_PX = 4;
const NO_LAYOUTS: CadModel.LayoutInfo[] = [];
const NO_PAPERS: CadModel.PaperSize[] = [];
const NO_GRIPS: never[] = [];
const HOVER_REFS = 3;
/** The shape of a circle or arc of the engine (degrees, as in the add op) for the rubber band. */
function shapeOf(s: { type: string; pts: number[] }): Shape | null {
  const [x = 0, y = 0, r = 0, a0 = 0, a1 = 0] = s.pts;
  if (s.type === 'circle') return { kind: 'circle', c: { x, y }, r };
  if (s.type === 'arc') return { kind: 'arc', c: { x, y }, r, a0, a1 };
  return null;
}

const modKey = (e: { ctrlKey: boolean; metaKey: boolean }): boolean => e.ctrlKey || e.metaKey;

/**
 * The op of a grip put down at a point: the solver takes the point of a constrained entity (it holds it there
 * when the constraints allow it, else pulls it back to the nearest place that satisfies them), the others
 * move with setGeometry.
 */
function gripMoveOps(g: HotGrip, at: Pt, constrained: ReadonlySet<string>): object[] {
  const spec = constrained.has(g.id) ? dragSpec(g) : null;
  if (spec) return [{ op: 'solve', drag: { ...spec, x: at.x, y: at.y } }];
  return [{ op: 'setGeometry', ids: [g.id], index: g.index, pts: [at.x, at.y] }];
}

export function CadView({ vaultId, path }: { vaultId: string; path: string }) {
  const { t } = useTranslation();
  const cs = useCadSession(vaultId, path);
  const view = useRef<View | null>(null);
  if (cs.doc.status === 'loading') return <div className="note-loading muted">…</div>;
  if (cs.doc.status === 'error')
    return (
      <div className="note-error" role="alert">
        {cs.doc.error}
      </div>
    );
  if (cs.error && !cs.session)
    return (
      <div className="note-error" role="alert">
        {t('office.cad.openError', { error: cs.error })}
      </div>
    );
  if (!cs.session) return <div className="note-loading muted">{t('office.loading')}</div>;
  return (
    <CadEditor
      key={cs.session.id}
      vaultId={vaultId}
      path={path}
      cs={cs}
      session={cs.session}
      memo={view}
    />
  );
}

interface EditorProps {
  vaultId: string;
  path: string;
  cs: CadSession;
  session: Session;
  /** The view survives a reload of the drawing from disk. */
  memo: { current: View | null };
}

function CadEditor({ vaultId, path, cs, session, memo }: EditorProps) {
  const { t } = useTranslation();
  const vaultReadOnly = useSync((s) => infoOf(s, vaultId).readOnly);
  const sid = session.id;
  const info = session.info;
  const fromBytes = session.fromBytes;
  const readOnly = vaultReadOnly || info.readOnly || fromBytes;

  const stage = useRef<HTMLDivElement>(null);
  const holder = useRef<HTMLDivElement>(null);
  const baseRef = useRef<HTMLCanvasElement>(null);
  const overRef = useRef<HTMLCanvasElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const coordRef = useRef<HTMLSpanElement>(null);
  const zoomRef = useRef<HTMLSpanElement>(null);
  const vp = useRef<Viewport | null>(null);

  const [tool, setToolState] = useState<ToolState | null>(null);
  const toolRef = useRef<ToolState | null>(null);
  const [selection, setSelectionState] = useState<string[]>([]);
  const selRef = useRef<string[]>([]);
  const [described, setDescribed] = useState<CadModel.EntityInfo[]>([]);
  const [lines, setLines] = useState<LogLine[]>([]);
  const lineId = useRef(0);
  const [can, setCan] = useState({ undo: false, redo: false });
  const [truncated, setTruncated] = useState(false);
  const [layersOpen, setLayersOpen] = useState(true);
  const [propsOpen, setPropsOpen] = useState(true);
  const [ortho, setOrtho] = useState(false);
  const [polar, setPolar] = useState(false);
  const [polarStep, setPolarStep] = useState<number>(45);
  const [grid, setGrid] = useState(true);
  const [osnap, setOsnap] = useState(true);
  const [modes, setModes] = useState<Record<SnapMode, boolean>>(DEFAULT_SNAP_MODES);
  const flags = useRef({ ortho, polar, polarStep, osnap, modes });
  useEffect(() => {
    flags.current = { ortho, polar, polarStep, osnap, modes };
  });
  const memory = useRef<Memory>(DEFAULT_MEMORY);
  /** What the next hatches take (the panel of HATCH edits it; the tool reads it from the memory). */
  const [hatch, setHatchValues] = useState<HatchValues>({
    pattern: DEFAULT_MEMORY.hatchPattern,
    scale: DEFAULT_MEMORY.hatchScale,
    angle: DEFAULT_MEMORY.hatchAngle,
  });
  const [blocksOpen, setBlocksOpen] = useState(false);
  /** The scale and the rotation the palette starts its fields from: what the last insert used. */
  const [insertParams, setInsertParams] = useState({
    scale: DEFAULT_MEMORY.insertScale,
    rotation: DEFAULT_MEMORY.insertRotation,
  });
  const [focusReq, setFocusReq] = useState<FocusRequest | null>(null);
  // the layouts (ADR-0084): the tab shown ('' is the model), the answer of the engine for it, the viewport
  // selected and the one entered, the plot dialog and what it remembers of the model's settings
  const [layoutName, setLayoutName] = useState('');
  const layoutRef = useRef('');
  const [layoutRes, setLayoutRes] = useState<CadModel.LayoutResult | null>(null);
  const [layoutRev, setLayoutRev] = useState(0);
  const [vpSel, setVpSel] = useState('');
  const vpSelRef = useRef('');
  const [vpActive, setVpActive] = useState('');
  const vpActiveRef = useRef('');
  /** What the callbacks above need from those defined further down (a call, not a dependency). */
  const later = useRef<{
    constrain: (r: ConstrainRequest) => void;
    plotWindow: (w: { a: Pt; b: Pt } | null) => void;
    deleteViewport: () => void;
  }>({ constrain: () => undefined, plotWindow: () => undefined, deleteViewport: () => undefined });
  const [focusScale, setFocusScale] = useState(0);
  const stageHandle = useRef<StageHandle | null>(null);
  const [plot, setPlot] = useState<{ settings: PlotSettings; error: string; busy: boolean } | null>(
    null,
  );
  const plotMemory = useRef<PlotSettings>(DEFAULT_PLOT);
  /** Where the plot dialog goes back to after a window was drawn on the model: the layout it came from. */
  const plotReturn = useRef<string | null>(null);
  /** The tool that draws the window has been seen running: when it goes without a window, the return is dropped. */
  const plotToolSeen = useRef(false);
  const openPlotRef = useRef<() => void>(() => undefined);
  const infoRef = useRef(info);
  useEffect(() => {
    infoRef.current = info;
  });
  // the constraints (ADR-0085): the answer of the engine, the panel, the signs on the drawing and the infos
  // of the entities they sit on
  const [cons, setCons] = useState<CadModel.ConstraintsResult | null>(null);
  const consRef = useRef<CadModel.ConstraintsResult | null>(null);
  const [consOpen, setConsOpen] = useState(false);
  const [showMarks, setShowMarks] = useState(true);
  const [consPicked, setConsPicked] = useState('');
  const consPickedRef = useRef('');
  const [consError, setConsError] = useState('');
  const [markInfos, setMarkInfos] = useState<ReadonlyMap<string, EntityInfo>>(new Map());
  const constrained = useRef<Set<string>>(new Set());
  /** The blocks of the drawing, for the tools (INSERT, BLOCK) that run between renders. */
  const blocksRef = useRef<BlockRef[]>([]);
  useEffect(() => {
    blocksRef.current = info.blocks ?? [];
  });
  const [gripsRev, setGripsRev] = useState(0);
  const gripSetsRef = useRef<GripSet[]>([]);
  /** The grip being dragged, or made hot by a click (the next click puts it down). */
  const hot = useRef<HotGrip | null>(null);
  const [menu, setMenu] = useState<{ x: number; y: number; items: MenuItem[] } | null>(null);
  const [editing, setEditing] = useState<{
    id: string;
    text: string;
    multiline: boolean;
    x: number;
    y: number;
    w: number;
  } | null>(null);
  const [layerError, setLayerError] = useState('');
  /** The solutions of the engine for the circle or arc being built, for the rubber band. */
  const constructShapes = useRef<Shape[]>([]);
  /** The lines the cursor passed over, for the parallel snap. */
  const hovered = useRef<string[]>([]);
  const gripPaint = useRef<{
    sets: GripSet[] | null;
    hotKey: string;
    list: { x: number; y: number; hot?: boolean; locked?: boolean }[];
  }>({ sets: null, hotKey: '', list: [] });
  const last = useRef<ToolName | null>(null);
  const cursor = useRef<Pt | null>(null);
  /** The last point given: the origin of "@dx,dy" when the tool holds none. */
  const lastPt = useRef<Pt | null>(null);
  const snap = useRef<SnapState | null>(null);
  const space = useRef(false);
  const press = useRef<{
    sx: number;
    sy: number;
    lx: number;
    ly: number;
    shift: boolean;
    pan: boolean;
    box: boolean;
    /** Pressed on a grip: a drag moves it, a click makes it hot. */
    grip: HotGrip | null;
    moved: boolean;
  } | null>(null);
  const queue = useRef<Promise<unknown>>(Promise.resolve());
  const readOnlyRef = useRef(readOnly);
  useEffect(() => {
    readOnlyRef.current = readOnly;
  });
  useEffect(() => {
    layoutRef.current = layoutName;
    vpSelRef.current = vpSel;
    vpActiveRef.current = vpActive;
    consPickedRef.current = consPicked;
  });

  const say = useCallback((kind: LogLine['kind'], text: string, copy?: string) => {
    setLines((l) => [
      ...l.slice(-(MAX_LOG - 1)),
      { id: ++lineId.current, kind, text, ...(copy !== undefined ? { copy } : {}) },
    ]);
  }, []);

  // ---- viewport ----
  useEffect(() => {
    const base = baseRef.current;
    const over = overRef.current;
    // the canvas is sized to the area it fills, not to the whole editor (toolbar, panels and the line
    // are around it): otherwise the drawing is scaled and the pointer picks somewhere else
    const box = holder.current;
    if (!base || !over || !box) return;
    const v = new Viewport(base, over, {
      query: (q) => api.cad.queryViewport(sid, q),
      onView: (nv) => {
        memo.current = nv;
        if (zoomRef.current) zoomRef.current.textContent = formatNum(nv.ppu * 100) + '%';
      },
      onData: () => setTruncated(v.scene.truncated),
      onError: (e) => say('error', errorMessage(e)),
    });
    vp.current = v;
    v.gridOn = grid;
    const measure = (): void => {
      const r = box.getBoundingClientRect();
      const first = v.size.w === 0;
      // no layout (jsdom, a hidden tab): a default size, so the engine is still asked
      const w = r.width || (typeof ResizeObserver === 'undefined' ? 640 : 0);
      const h = r.height || (typeof ResizeObserver === 'undefined' ? 480 : 0);
      v.resize(w, h, window.devicePixelRatio || 1);
      if (first && w > 0) {
        v.scene.extents = info.extents;
        if (memo.current) v.setView(memo.current);
        else v.fit();
        void v.queryNow();
      }
    };
    measure();
    const ro = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(measure);
    ro?.observe(box);
    const onWheel = (e: WheelEvent): void => {
      e.preventDefault();
      const r = over.getBoundingClientRect();
      const unit = e.deltaMode === 1 ? 0.05 : 0.0015;
      const f = Math.min(2, Math.max(0.5, Math.exp(-e.deltaY * unit)));
      v.zoom(e.clientX - r.left, e.clientY - r.top, f);
    };
    over.addEventListener('wheel', onWheel, { passive: false });
    return () => {
      over.removeEventListener('wheel', onWheel);
      ro?.disconnect();
      v.dispose();
      vp.current = null;
    };
    // the session and the canvas are fixed for this editor; the grid flag is applied by its own effect
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sid]);

  useEffect(() => {
    vp.current?.setGrid(grid);
  }, [grid]);

  // ---- overlay: selection, rubber band, snap marker, grips ----
  /** The point a click would give: the snap, else the cursor held to the ortho or polar direction. */
  const constrain = useCallback((raw: Pt): Pt => {
    const tl = toolRef.current;
    const a = tl ? anchorOf(tl) : hot.current;
    if (!a) return raw;
    if (flags.current.ortho) return orthoPoint(a, raw);
    if (flags.current.polar) return polarPoint(a, raw, flags.current.polarStep);
    return raw;
  }, []);

  const refreshOverlay = useCallback(() => {
    const v = vp.current;
    if (!v) return;
    const tl = toolRef.current;
    const raw = cursor.current;
    // on a sheet the rubber band is painted by the stage, in millimetres of paper
    if (layoutRef.current) {
      stageHandle.current?.setPreview(tl && raw && expects(tl).point ? previewOf(tl, raw) : []);
      return;
    }
    const label = (k: string): string => t(`office.cad.snapKind.${k}`);
    const sn = snap.current;
    const marker = sn ? { x: sn.x, y: sn.y, kind: sn.kind, label: label(sn.kind) } : null;
    if (tl && raw && expects(tl).point) {
      const p = sn ? { x: sn.x, y: sn.y } : constrain(raw);
      v.overlay.preview = [...previewOf(tl, p), ...constructShapes.current];
      v.overlay.snap = marker;
    } else if (tl && raw) {
      v.overlay.preview = previewOf(tl, raw);
      v.overlay.snap = null;
    } else if (hot.current && raw) {
      const p = sn ? { x: sn.x, y: sn.y } : constrain(raw);
      const set = gripSetsRef.current.find((s) => s.id === hot.current?.id);
      v.overlay.preview = gripPreview(set, hot.current, p);
      v.overlay.snap = marker;
    } else {
      v.overlay.preview = [];
      v.overlay.snap = null;
    }
    // the grips are rebuilt only when the engine sent new ones or the hot one changed, not at every move
    const h = hot.current;
    const hotKey = h ? h.id + '\0' + h.index : '';
    const gp = gripPaint.current;
    if (gp.sets !== gripSetsRef.current || gp.hotKey !== hotKey) {
      gripPaint.current = {
        sets: gripSetsRef.current,
        hotKey,
        list: gripSetsRef.current.flatMap((s) =>
          s.grips.map((g) => ({
            x: g.x,
            y: g.y,
            locked: !s.editable,
            hot: !!h && h.id === s.id && h.index === g.index,
          })),
        ),
      };
    }
    v.overlay.grips = tl ? NO_GRIPS : gripPaint.current.list;
    v.invalidateOverlay();
  }, [constrain, t]);

  const setTool = useCallback(
    (s: ToolState | null) => {
      toolRef.current = s;
      setToolState(s);
      snap.current = null;
      constructShapes.current = [];
      hovered.current = [];
      hot.current = null;
      refreshOverlay();
    },
    [refreshOverlay],
  );

  const setSelection = useCallback((ids: string[]) => {
    selRef.current = ids;
    hot.current = null;
    setSelectionState(ids);
  }, []);

  // the grips of the selection, asked of the engine again after every edit (the points moved)
  useEffect(() => {
    if (!selection.length || selection.length > GRIP_LIMIT || tool) {
      gripSetsRef.current = [];
      refreshOverlay();
      return;
    }
    let live = true;
    void api.cad
      .grips(sid, selection)
      .then((r) => {
        if (!live) return;
        gripSetsRef.current = r;
        refreshOverlay();
      })
      .catch((e) => {
        if (!live) return;
        gripSetsRef.current = [];
        refreshOverlay();
        // a spline with too many points has no grips: said in words, not as "the file is too large"
        if (errorCodeOf(e) === 'too-large') say('info', t('office.cad.gripsTooLarge'));
        else say('error', errorMessage(e));
      });
    return () => {
      live = false;
    };
  }, [selection, tool, gripsRev, sid, say, refreshOverlay, t]);

  // what is selected is described by the engine, for the panel and to show what cannot be edited
  useEffect(() => {
    if (!selection.length) return;
    let live = true;
    void api.cad
      .describe(sid, selection.slice(0, DESCRIBE_MAX))
      .then((r) => live && setDescribed(r))
      .catch((e) => live && say('error', errorMessage(e)));
    return () => {
      live = false;
    };
    // asked again after every edit: a property that was just set is what the panel shows
  }, [selection, sid, say, gripsRev]);
  // what an answer describes may no longer be selected: show only what is
  const infos = useMemo(() => {
    const sel = new Set(selection);
    return described.filter((i) => sel.has(i.id));
  }, [described, selection]);

  useEffect(() => {
    const v = vp.current;
    if (!v) return;
    const locked = new Set(infos.filter((i) => !i.editable).map((i) => i.id));
    v.overlay = {
      ...v.overlay,
      selected: new Set(selection.filter((id) => !locked.has(id))),
      locked,
    };
    v.invalidateOverlay();
  }, [selection, infos]);

  // ---- running ops ----
  /** The blocks and the dimension styles are in the summary: read it again when an edit changed them. */
  const refreshInfo = useCallback(() => {
    void api.cad
      .info(sid)
      .then((i) =>
        cs.setInfo((old) => ({
          ...old,
          blocks: i.blocks ?? [],
          dimStyles: i.dimStyles ?? [],
          dimStyle: i.dimStyle ?? '',
          layouts: i.layouts ?? [],
          paperSizes: i.paperSizes ?? old.paperSizes ?? [],
        })),
      )
      .catch((e) => say('error', errorMessage(e)));
    // cs.setInfo is stable (useCallback in the hook)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sid, say, cs.setInfo]);

  /** The constraints of the engine, again. A failure keeps the list there is: it is a query, not a command. */
  const refreshConstraints = useCallback(() => {
    void (async () => {
      try {
        const r = await api.cad.constraints(sid);
        consRef.current = r;
        constrained.current = constrainedIds(r.constraints);
        setCons(r);
      } catch {
        // an older core has no constraints: the panel stays empty
      }
    })();
  }, [sid]);
  /** The next patch that adds a viewport is the one MVIEW asked for: it gets selected. */
  const addedViewport = useRef(false);

  const afterPatch = useCallback(
    (patch: CadModel.Patch) => {
      const v = vp.current;
      v?.scene.patch(patch);
      v?.invalidate();
      if (patch.layers && patch.layers.length) {
        const layers = patch.layers;
        cs.setInfo((i) => ({
          ...i,
          layers,
          currentLayer: layers.find((l) => l.current)?.name ?? i.currentLayer,
        }));
      }
      // the draw order changed: what the viewport holds is in the old order, ask for it again
      if (patch.reordered) {
        v?.scene.clear();
        void v?.queryNow();
      }
      if (patch.blocks || patch.layouts) refreshInfo();
      // a layout shows the model through its viewports: whatever changed, the sheet is asked for again
      if (layoutRef.current) setLayoutRev((n) => n + 1);
      if (
        patch.constraints ||
        patch.removedConstraints?.length ||
        consRef.current?.constraints.length
      )
        refreshConstraints();
      if (patch.removedConstraints?.length)
        say(
          'info',
          t('office.cad.constraints.removed', { count: patch.removedConstraints.length }),
        );
      if (patch.layouts && patch.added?.length && addedViewport.current) {
        addedViewport.current = false;
        setVpSel(patch.added[0] ?? '');
      }
      setCan({ undo: patch.canUndo, redo: patch.canRedo });
      setTruncated(!!v?.scene.truncated);
      setGripsRev((n) => n + 1);
      if (patch.deleted.length) {
        const gone = new Set(patch.deleted);
        const keep = selRef.current.filter((id) => !gone.has(id));
        if (keep.length !== selRef.current.length) setSelection(keep);
      }
      if (patch.skipped && patch.skipped.length)
        say('info', t('office.cad.skipped', { count: patch.skipped.length }));
      if (patch.purged && patch.purged.length)
        say(
          'info',
          t('office.cad.purged', { count: patch.purged.length, names: patch.purged.join(', ') }),
        );
    },
    // cs.setInfo is stable (useCallback in the hook)
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [say, t, setSelection, cs.setInfo, refreshInfo, refreshConstraints],
  );

  /**
   * Runs ops one after the other, so clicks in quick succession keep their order. `ops` may be a
   * function that works them out (a snapped point, say): it runs in the queue, so the job takes its
   * place when it is asked for and a command typed right after it cannot overtake it.
   */
  const runOps = useCallback(
    (
      ops: object[] | (() => Promise<object[]>),
      after?: () => void,
      onError?: (e: unknown) => void,
    ): Promise<void> => {
      const job = queue.current.then(async () => {
        try {
          afterPatch(await cs.apply(typeof ops === 'function' ? await ops() : ops));
          after?.();
        } catch (e) {
          if (onError) onError(e);
          // the engine's "too-large" is "the file is too large" everywhere else: here it is the array
          else if (
            errorCodeOf(e) === 'too-large' &&
            Array.isArray(ops) &&
            ops.some((o) => (o as OpSpec).op === 'array')
          )
            say('error', t('office.cad.error.arrayTooLarge'));
          else say('error', errorMessage(e));
        }
      });
      queue.current = job;
      return job;
    },
    [afterPatch, cs, say, t],
  );

  // What the export commands (cad:export-svg, cad:export-pdf) act on while this tab is in front.
  useEffect(
    () =>
      registerExporter(
        cadExporter({
          vaultId,
          path,
          sid,
          settled: () => queue.current,
          openPlot: () => openPlotRef.current(),
          png: () => {
            const v = vp.current;
            if (!v) throw new Error('png-unavailable: the drawing is not shown');
            return v.exportPNG();
          },
        }),
      ),
    [vaultId, path, sid],
  );

  const history = useCallback(
    (which: 'undo' | 'redo') => {
      const job = queue.current.then(async () => {
        try {
          afterPatch(await (which === 'undo' ? cs.undo() : cs.redo()));
        } catch (e) {
          say('error', errorMessage(e));
        }
      });
      queue.current = job;
      return job;
    },
    [afterPatch, cs, say],
  );

  // What the generic commands (office:undo, office:redo: Ctrl+Z, Ctrl+Y, the palette) act on while this
  // tab is in front. A tool in progress is cancelled by an undo, as it always was; the keys are the
  // registry's (the command line opts in to them with data-office-undo, see CommandLine).
  const canRef = useRef(can);
  useEffect(() => {
    canRef.current = can;
  });
  useEffect(
    () =>
      registerOffice({
        kind: 'cad',
        path,
        readOnly: () => readOnlyRef.current,
        // a tool in progress can be cancelled by an undo even when there is no step to undo
        canUndo: () => canRef.current.undo || toolRef.current !== null,
        canRedo: () => canRef.current.redo,
        undo: () => {
          if (toolRef.current) setTool(null);
          void history('undo');
        },
        redo: () => void history('redo'),
      }),
    [path, history, setTool],
  );

  /** Opens the editor of the text of the object `id` (a TEXT or MTEXT), where it is on the canvas. */
  const openTextEditor = useCallback(
    async (id: string) => {
      const v = vp.current;
      if (!v || readOnlyRef.current) return;
      try {
        const [i] = await api.cad.describe(sid, [id]);
        if (!i || !i.editable || (i.type !== 'TEXT' && i.type !== 'MTEXT')) return;
        const b = i.bounds;
        const at = b.valid
          ? v.toScreen({ x: b.minX, y: b.maxY })
          : v.toScreen(cursor.current ?? { x: 0, y: 0 });
        const w = b.valid ? (b.maxX - b.minX) * v.view.ppu : 0;
        setEditing({
          id,
          text: i.text ?? '',
          multiline: i.type === 'MTEXT',
          x: Math.max(0, at.x),
          y: Math.max(0, at.y),
          w: Math.max(160, w + 24),
        });
      } catch (e) {
        say('error', errorMessage(e));
      }
    },
    [sid, say],
  );

  /** TEXT and MTEXT of the selection: the one that is selected alone and can be edited. */
  const editSelectedText = useCallback(() => {
    const only = selRef.current.length === 1 ? selRef.current[0] : undefined;
    if (only) void openTextEditor(only);
  }, [openTextEditor]);

  const commitText = useCallback(
    (id: string, text: string, original: string) => {
      setEditing(null);
      stage.current?.focus();
      if (text !== original) void runOps([{ op: 'setText', ids: [id], text }]);
    },
    [runOps],
  );

  const runAction = useCallback(
    (a: CommandAction) => {
      if (a === 'zoomExtents')
        return layoutRef.current ? stageHandle.current?.fit() : void vp.current?.fit();
      if (a === 'zoomPrevious') {
        if (layoutRef.current) return;
        if (!vp.current?.previous()) say('info', t('office.cad.noPreviousView'));
        return;
      }
      if (readOnlyRef.current) return say('error', t('office.cad.error.readOnly'));
      if (a === 'editText') return editSelectedText();
      void history(a);
    },
    [editSelectedText, history, say, t],
  );

  const feedToolRef = useRef<(input: Input) => void>(() => undefined);

  /** A circle or arc the engine constructs: the nearest solution is added. */
  const runConstruct = useCallback(
    async (req: ConstructRequest) => {
      try {
        const res = await api.cad.construct(sid, req);
        const shape = res.shapes?.[0];
        if (!shape) return say('error', t('office.cad.error.noSolution'));
        await runOps([{ op: 'add', type: shape.type, pts: shape.pts }]);
      } catch (e) {
        say('error', errorMessage(e));
      }
    },
    [runOps, say, sid, t],
  );

  /** A measurement: DIST, AREA, LIST and ID print their answer on the line, with a copy button. */
  const runMeasure = useCallback(
    async (req: MeasureRequest) => {
      try {
        // measure what the edits already asked for show, not the drawing before them
        await queue.current;
        const res = await api.cad.measure(sid, req);
        for (const l of measureLines(t, res)) say('info', l.text, l.copy);
      } catch (e) {
        say('error', errorMessage(e));
      }
    },
    [say, sid, t],
  );

  /** The objects of a crossing window (STRETCH): found by the engine, fed back to the tool. */
  const runCrossing = useCallback(
    async (a: Pt, b: Pt) => {
      try {
        const ids = await api.cad.selectBox(
          sid,
          Math.min(a.x, b.x),
          Math.min(a.y, b.y),
          Math.max(a.x, b.x),
          Math.max(a.y, b.y),
          true,
        );
        feedToolRef.current({ kind: 'ids', ids });
      } catch (e) {
        say('error', errorMessage(e));
        setTool(null);
      }
    },
    [say, setTool, sid],
  );

  /** MATCHPROP: the properties of the source object, from the engine, fed back to the tool. */
  const runDescribe = useCallback(
    async (id: string) => {
      try {
        await queue.current;
        const [i] = await api.cad.describe(sid, [id]);
        if (!i) {
          say('error', t('office.cad.error.noObject'));
          return setTool(null);
        }
        feedToolRef.current({ kind: 'props', props: matchProps(i) });
      } catch (e) {
        say('error', errorMessage(e));
        setTool(null);
      }
    },
    [say, setTool, sid, t],
  );

  const applyResult = useCallback(
    (res: Result) => {
      if (res.error) say('error', t(`office.cad.error.${res.error}`));
      if (res.remember) memory.current = { ...memory.current, ...res.remember };
      if (res.clearSelection) setSelection([]);
      setTool(res.state);
      if (res.ops) {
        // MVIEW does not know the layout it was started on
        const ops = res.ops.map((o) =>
          o.op === 'addViewport' ? { ...o, layout: layoutRef.current } : o,
        );
        if (ops.some((o) => o.op === 'addViewport')) addedViewport.current = true;
        void runOps(ops);
      }
      if (res.constrain) later.current.constrain(res.constrain);
      if (res.plotWindow !== undefined) later.current.plotWindow(res.plotWindow);
      if (res.action) runAction(res.action);
      if (res.construct) void runConstruct(res.construct);
      if (res.measure) void runMeasure(res.measure);
      if (res.crossing) void runCrossing(res.crossing.a, res.crossing.b);
      if (res.describe) void runDescribe(res.describe);
      if (res.zoomWindow) {
        const { a, b } = res.zoomWindow;
        vp.current?.zoomToBox({
          minX: Math.min(a.x, b.x),
          minY: Math.min(a.y, b.y),
          maxX: Math.max(a.x, b.x),
          maxY: Math.max(a.y, b.y),
        });
      }
    },
    [
      runAction,
      runConstruct,
      runCrossing,
      runDescribe,
      runMeasure,
      runOps,
      say,
      setSelection,
      setTool,
      t,
    ],
  );

  const feedTool = useCallback(
    (input: Input) => {
      const tl = toolRef.current;
      if (input.kind === 'point') lastPt.current = input.p;
      if (tl)
        applyResult(
          feed(tl, input, {
            selection: selRef.current,
            memory: memory.current,
            blocks: blocksRef.current,
          }),
        );
    },
    [applyResult],
  );
  useEffect(() => {
    feedToolRef.current = feedTool;
  }, [feedTool]);

  const startTool = useCallback(
    (name: ToolName, option?: string) => {
      if (readOnlyRef.current && !READ_ONLY_TOOLS.has(name))
        return say('error', t('office.cad.error.readOnly'));
      // the sheet has one tool (MVIEW); the model has the others, and MVIEW has nothing to do there
      if (name === 'mview' && !layoutRef.current)
        return say('error', t('office.cad.error.notInLayout'));
      if (layoutRef.current && name !== 'mview' && name !== 'plotwindow')
        return say('error', t('office.cad.error.inLayout'));
      last.current = name;
      applyResult(begin(name, selRef.current, memory.current));
      if (option) feedToolRef.current({ kind: 'option', key: option });
    },
    [applyResult, say, t],
  );

  const cancel = useCallback(() => {
    if (layoutRef.current) {
      // on a sheet: the tool, then the viewport entered, then the one selected
      if (toolRef.current) setTool(null);
      else if (vpActiveRef.current) setVpActive('');
      else if (vpSelRef.current) setVpSel('');
      return;
    }
    if (press.current?.grip) press.current = null;
    if (hot.current) {
      hot.current = null;
      refreshOverlay();
    } else if (toolRef.current) setTool(null);
    else if (selRef.current.length) setSelection([]);
  }, [refreshOverlay, setSelection, setTool]);

  const eraseSelection = useCallback(() => {
    if (layoutRef.current) return later.current.deleteViewport();
    if (readOnlyRef.current || !selRef.current.length || toolRef.current) return;
    void runOps([{ op: 'erase', ids: selRef.current } satisfies OpSpec]);
  }, [runOps]);

  // ---- points, picks, snap ----
  const activeModes = (): SnapMode[] => SNAP_MODES.filter((m) => flags.current.modes[m]);

  /** Asks the engine for the snap at a point, with the start of the line being drawn and the lines hovered. */
  const snapQuery = useCallback(
    async (raw: Pt): Promise<CadModel.SnapResult | null> => {
      const v = vp.current;
      const m = activeModes();
      if (!flags.current.osnap || !m.length || !v) return null;
      const tl = toolRef.current;
      const from = tl ? anchorOf(tl) : hot.current;
      return api.cad.snapWith(sid, {
        x: raw.x,
        y: raw.y,
        aperture: SNAP_PX / v.view.ppu,
        modes: m,
        ...(from ? { fromX: from.x, fromY: from.y } : {}),
        ...(from && m.includes('parallel') && hovered.current.length
          ? { refIds: hovered.current }
          : {}),
      });
    },
    [sid],
  );

  const resolvePoint = useCallback(
    async (raw: Pt): Promise<Pt> => {
      // a candidate chosen with Tab is the point, as long as the cursor has not moved
      const tabbed = snap.current;
      if (tabbed?.tabbed) return { x: tabbed.x, y: tabbed.y };
      let p = constrain(raw);
      try {
        const r = await snapQuery(raw);
        if (r?.found) p = { x: r.x, y: r.y };
      } catch (e) {
        say('error', errorMessage(e));
      }
      return p;
    },
    [constrain, say, snapQuery],
  );

  const snapBusy = useRef(false);
  const snapWant = useRef<Pt | null>(null);
  const requestSnap = useCallback(
    (raw: Pt) => {
      snapWant.current = raw;
      if (snapBusy.current) return;
      snapBusy.current = true;
      void (async () => {
        try {
          while (snapWant.current) {
            const w = snapWant.current;
            snapWant.current = null;
            const v = vp.current;
            if (!flags.current.osnap || !activeModes().length || !v) {
              snap.current = null;
              refreshOverlay();
              continue;
            }
            try {
              // the parallel snap needs the lines the cursor passed over
              const from = toolRef.current ? anchorOf(toolRef.current) : hot.current;
              if (from && flags.current.modes.parallel) {
                const hits = await api.cad.pick(sid, w.x, w.y, (PICK_PX * 2) / v.view.ppu);
                const id = hits?.[0]?.id;
                if (id && !hovered.current.includes(id))
                  hovered.current = [id, ...hovered.current].slice(0, HOVER_REFS);
              }
              const r = await snapQuery(w);
              // a newer position is already waiting: this answer is out of date
              if (snapWant.current) continue;
              snap.current = r?.found
                ? {
                    x: r.x,
                    y: r.y,
                    kind: r.kind ?? 'endpoint',
                    candidates: (r.candidates?.length ? r.candidates : [r]).map((c) => ({
                      x: c.x,
                      y: c.y,
                      kind: c.kind ?? 'endpoint',
                    })),
                    index: 0,
                    tabbed: false,
                  }
                : null;
            } catch {
              snap.current = null;
            }
            refreshOverlay();
          }
        } finally {
          snapBusy.current = false;
        }
      })();
    },
    [sid, refreshOverlay, snapQuery],
  );

  /** Tab: the next of the snaps within the aperture. False when there is no other. */
  const cycleSnap = useCallback((): boolean => {
    const s = snap.current;
    if (!s || s.candidates.length < 2) return false;
    const index = (s.index + 1) % s.candidates.length;
    const c = s.candidates[index];
    if (!c) return false;
    snap.current = { ...s, ...c, index, tabbed: true };
    refreshOverlay();
    return true;
  }, [refreshOverlay]);

  // the solutions of a circle or arc being constructed follow the cursor (asked of the engine, newest wins)
  const constructBusy = useRef(false);
  const constructWant = useRef<Pt | null>(null);
  const requestConstruct = useCallback(
    (raw: Pt) => {
      constructWant.current = raw;
      if (constructBusy.current) return;
      constructBusy.current = true;
      void (async () => {
        try {
          while (constructWant.current) {
            const w = constructWant.current;
            constructWant.current = null;
            const tl = toolRef.current;
            const at = snap.current ?? constrain(w);
            const req = tl?.tool === 'construct' ? constructRequest(tl, at) : null;
            if (!req) {
              constructShapes.current = [];
              refreshOverlay();
              continue;
            }
            try {
              const res = await api.cad.construct(sid, req);
              if (constructWant.current) continue;
              constructShapes.current = (res.shapes ?? [])
                .map(shapeOf)
                .filter((s): s is Shape => s !== null);
            } catch {
              constructShapes.current = [];
            }
            refreshOverlay();
          }
        } finally {
          constructBusy.current = false;
        }
      })();
    },
    [constrain, refreshOverlay, sid],
  );

  const pickOne = useCallback(
    async (w: Pt): Promise<string | null> => {
      const v = vp.current;
      if (!v) return null;
      try {
        const hits = await api.cad.pick(sid, w.x, w.y, PICK_PX / v.view.ppu);
        return hits?.[0]?.id ?? null;
      } catch (e) {
        say('error', errorMessage(e));
        return null;
      }
    },
    [sid, say],
  );

  const choose = useCallback(
    (ids: string[], additive: boolean, remove = false) => {
      const cur = selRef.current;
      if (remove) return setSelection(cur.filter((x) => !ids.includes(x)));
      setSelection(additive ? [...new Set([...cur, ...ids])] : ids);
    },
    [setSelection],
  );

  const click = useCallback(
    async (px: number, py: number, shift: boolean) => {
      const v = vp.current;
      if (!v) return;
      const w = v.toWorld(px, py);
      const tl = toolRef.current;
      if (tl) {
        const ex = expects(tl);
        if (ex.point) return feedTool({ kind: 'point', p: await resolvePoint(w) });
        if (ex.object) {
          const id = await pickOne(w);
          return id
            ? feedTool({ kind: 'object', id, p: w })
            : say('error', t('office.cad.error.noObject'));
        }
        if (ex.objects) {
          const id = await pickOne(w);
          if (id) choose([id], true, shift && selRef.current.includes(id));
          return;
        }
        return void inputRef.current?.focus();
      }
      // a hot grip is put down where the click is
      const g = hot.current;
      if (g) {
        hot.current = null;
        refreshOverlay();
        return void runOps(async () => gripMoveOps(g, await resolvePoint(w), constrained.current));
      }
      const id = await pickOne(w);
      if (!id) return shift ? undefined : setSelection([]);
      if (shift) choose([id], true, selRef.current.includes(id));
      else setSelection([id]);
    },
    [choose, feedTool, pickOne, refreshOverlay, resolvePoint, runOps, say, setSelection, t],
  );

  const finishBox = useCallback(
    async (a: Pt, b: Pt, crossing: boolean, shift: boolean) => {
      try {
        const ids = await api.cad.selectBox(
          sid,
          Math.min(a.x, b.x),
          Math.min(a.y, b.y),
          Math.max(a.x, b.x),
          Math.max(a.y, b.y),
          crossing,
        );
        choose(ids, shift || !!toolRef.current);
      } catch (e) {
        say('error', errorMessage(e));
      }
    },
    [choose, sid, say],
  );

  // ---- pointer ----
  const local = (e: { clientX: number; clientY: number }): Pt => {
    const r = overRef.current?.getBoundingClientRect();
    return { x: e.clientX - (r?.left ?? 0), y: e.clientY - (r?.top ?? 0) };
  };

  const onPointerDown = (e: RPointerEvent<HTMLCanvasElement>): void => {
    if (e.button !== 0 && e.button !== 1) return;
    stage.current?.focus();
    e.currentTarget.setPointerCapture?.(e.pointerId);
    const p = local(e);
    const pan = e.button === 1 || space.current;
    if (pan) e.preventDefault();
    // pressed on a grip of the selection: a drag moves it, a click makes it hot
    const v = vp.current;
    const grip =
      !pan && v && !toolRef.current && !readOnlyRef.current
        ? gripAt(gripSetsRef.current, v.toWorld(p.x, p.y), GRIP_PX / v.view.ppu)
        : null;
    press.current = {
      sx: p.x,
      sy: p.y,
      lx: p.x,
      ly: p.y,
      shift: e.shiftKey,
      pan,
      box: false,
      grip,
      moved: false,
    };
    if (grip) {
      hot.current = grip;
      refreshOverlay();
    }
  };

  const onPointerMove = (e: RPointerEvent<HTMLCanvasElement>): void => {
    const v = vp.current;
    if (!v) return;
    const p = local(e);
    const w = v.toWorld(p.x, p.y);
    cursor.current = w;
    if (coordRef.current) coordRef.current.textContent = formatNum(w.x) + ', ' + formatNum(w.y);
    const pr = press.current;
    if (pr) {
      if (pr.pan) {
        v.pan(p.x - pr.lx, p.y - pr.ly);
        pr.lx = p.x;
        pr.ly = p.y;
        return;
      }
      const tl = toolRef.current;
      if (pr.grip) {
        if (Math.hypot(p.x - pr.sx, p.y - pr.sy) > GRIP_DRAG_PX) pr.moved = true;
        requestSnap(w);
        refreshOverlay();
        return;
      }
      const boxOk = !tl || !!expects(tl).objects;
      if (!pr.box && boxOk && Math.hypot(p.x - pr.sx, p.y - pr.sy) > DRAG_PX) pr.box = true;
      if (pr.box) {
        v.overlay.box = { a: v.toWorld(pr.sx, pr.sy), b: w, crossing: p.x < pr.sx };
        v.invalidateOverlay();
        return;
      }
    }
    const tl = toolRef.current;
    if ((tl && expects(tl).point) || hot.current) requestSnap(w);
    if (tl?.tool === 'construct') requestConstruct(w);
    refreshOverlay();
  };

  const onPointerUp = (e: RPointerEvent<HTMLCanvasElement>): void => {
    const pr = press.current;
    press.current = null;
    e.currentTarget.releasePointerCapture?.(e.pointerId);
    const v = vp.current;
    if (!pr || pr.pan || !v) return;
    const p = local(e);
    if (pr.grip) {
      // released after a drag: the grip goes where the pointer is; a click leaves it hot
      const g = pr.grip;
      if (pr.moved) {
        hot.current = null;
        refreshOverlay();
        const w = v.toWorld(p.x, p.y);
        // the point is resolved inside the queue, so a command typed right after the release (LI,
        // say) runs after the move, never before it
        void runOps(async () => gripMoveOps(g, await resolvePoint(w), constrained.current));
      }
      return;
    }
    if (pr.box) {
      v.overlay.box = null;
      v.invalidateOverlay();
      void finishBox(v.toWorld(pr.sx, pr.sy), v.toWorld(p.x, p.y), p.x < pr.sx, pr.shift);
    } else {
      void click(p.x, p.y, pr.shift);
    }
  };

  const onPointerLeave = (): void => {
    cursor.current = null;
    snap.current = null;
    refreshOverlay();
  };

  /**
   * A double click on an object: the text of a TEXT or MTEXT opens its editor; an insert with attributes, a
   * dimension and a hatch are selected and their section of the properties takes the focus.
   */
  const openEntity = useCallback(
    async (id: string) => {
      try {
        const [i] = await api.cad.describe(sid, [id]);
        if (!i || !i.editable) return;
        if (i.type === 'TEXT' || i.type === 'MTEXT') return await openTextEditor(id);
        const kind: FocusRequest['kind'] | null =
          i.attributes && i.attributes.length > 0
            ? 'attrs'
            : i.dim
              ? 'dimText'
              : i.hatch
                ? 'hatch'
                : null;
        if (!kind) return;
        setSelection([id]);
        setPropsOpen(true);
        setFocusReq({ kind });
      } catch (e) {
        say('error', errorMessage(e));
      }
    },
    [openTextEditor, say, setSelection, sid],
  );

  const onDoubleClick = (e: React.MouseEvent<HTMLCanvasElement>): void => {
    const v = vp.current;
    if (!v || toolRef.current || readOnlyRef.current) return;
    const p = local(e);
    void (async () => {
      const id = await pickOne(v.toWorld(p.x, p.y));
      if (id) await openEntity(id);
    })();
  };

  // ---- command line ----
  const prompt = useMemo(() => (tool ? promptOf(tool) : null), [tool]);
  const promptText = useMemo(() => {
    if (!prompt) return t('office.cad.prompt.idle');
    return t(`office.cad.prompt.${prompt.key}`, { count: selection.length, ...prompt.params });
  }, [prompt, selection.length, t]);
  /** The options of the step as the line shows them: translated, with the letter that picks each. */
  const lineOptions = useMemo(
    () =>
      (prompt?.options ?? []).map((o) => ({
        key: o.key,
        label: t(`office.cad.option.${o.key}`),
        short: o.short ?? o.key.charAt(0).toUpperCase(),
      })),
    [prompt, t],
  );
  const optionLabels = useMemo(
    () => Object.fromEntries(lineOptions.map((o) => [o.key, o.label])),
    [lineOptions],
  );

  const pickOption = useCallback(
    (key: string) => {
      const o = lineOptions.find((x) => x.key === key);
      say('cmd', promptText + ' ' + (o?.label ?? key));
      feedTool({ kind: 'option', key });
    },
    [feedTool, lineOptions, promptText, say],
  );

  const submit = useCallback(
    (text: string) => {
      const tl = toolRef.current;
      say('cmd', (tl ? promptText + ' ' : '') + text);
      if (tl) {
        const input = parseInput(tl, text, anchorOf(tl) ?? lastPt.current, optionLabels);
        if (!input) return say('error', t('office.cad.error.input'));
        return feedTool(input);
      }
      if (!text.trim()) return last.current ? startTool(last.current) : undefined;
      const parsed = parseCommand(text);
      if (!parsed) return;
      if (parsed.kind === 'unknown')
        return say('error', t('office.cad.error.unknownCommand', { word: parsed.word }));
      if (parsed.kind === 'action') return runAction(parsed.action);
      startTool(parsed.tool, parsed.option);
    },
    [feedTool, optionLabels, promptText, runAction, say, startTool, t],
  );

  // ---- keyboard ----
  // ortho and polar tracking exclude each other, as in the CAD programs
  const toggleOrtho = (): void => {
    setOrtho((v) => !v);
    setPolar(false);
  };
  const togglePolar = (): void => {
    setPolar((v) => !v);
    setOrtho(false);
  };

  const onKeyDown = (e: React.KeyboardEvent<HTMLDivElement>): void => {
    const inInput = e.target === inputRef.current;
    const key = e.key;
    if (key === 'Escape') {
      e.preventDefault();
      cancel();
      return;
    }
    if (key === 'F3' || key === 'F7' || key === 'F8' || key === 'F10') {
      e.preventDefault();
      if (key === 'F3') setOsnap((v) => !v);
      else if (key === 'F7') setGrid((v) => !v);
      else if (key === 'F8') toggleOrtho();
      else togglePolar();
      return;
    }
    // the keys below belong to the drawing only when it has the focus: on a button or a list they
    // keep their own meaning (Space and Enter activate, Delete edits)
    if (inInput || (e.target !== e.currentTarget && e.target !== overRef.current)) return;
    if (key === 'Tab' && cycleSnap()) {
      e.preventDefault();
      return;
    }
    if (key === ' ') {
      e.preventDefault();
      space.current = true;
      return;
    }
    if (key === 'Delete' || key === 'Backspace') {
      e.preventDefault();
      if (toolRef.current) return;
      return eraseSelection();
    }
    if (key === 'Enter') {
      e.preventDefault();
      if (toolRef.current) feedTool({ kind: 'enter' });
      else if (last.current) startTool(last.current);
      return;
    }
    // typing anywhere goes to the command line, as in a CAD program
    if (key.length === 1 && !modKey(e) && !e.altKey) inputRef.current?.focus();
  };

  const onKeyUp = (e: React.KeyboardEvent<HTMLDivElement>): void => {
    if (e.key === ' ') space.current = false;
  };

  // ---- panels ----
  /** One layer op. The engine's refusals (a layer in use, the current one, a protected one) are shown in the panel. */
  const layerOp = useCallback(
    (layer: Record<string, unknown>): Promise<void> => {
      setLayerError('');
      // in the queue of the edits, so it keeps its place among them and Ctrl+Z undoes the last one
      return runOps(
        [{ op: 'layer', layer }],
        () => {
          // a layer shown, hidden or frozen changes what the viewport holds: ask the engine again
          vp.current?.scene.clear();
          void vp.current?.queryNow();
        },
        (e) => setLayerError(errorMessage(e)),
      );
    },
    [runOps],
  );

  const setProps = useCallback(
    (props: Record<string, unknown>) => {
      const ids = infos.filter((i) => i.editable).map((i) => i.id);
      if (ids.length) void runOps([{ op: 'setProps', ids, props }]);
    },
    [infos, runOps],
  );
  const moveToLayer = (name: string): void => setProps({ layer: name });

  const changeHatch = useCallback((v: HatchValues) => {
    memory.current = {
      ...memory.current,
      hatchPattern: v.pattern,
      hatchScale: v.scale,
      hatchAngle: v.angle,
    };
    setHatchValues(v);
  }, []);

  /** The editable objects of the selection that are of a kind (a hatch, a dimension, an insert). */
  const selectedOf = useCallback(
    (has: (i: CadModel.EntityInfo) => boolean): string[] =>
      infos.filter((i) => i.editable && has(i)).map((i) => i.id),
    [infos],
  );

  const setHatchOfSelection = useCallback(
    (v: HatchValues) => {
      const ids = selectedOf((i) => !!i.hatch);
      if (!ids.length) return;
      void runOps([
        {
          op: 'setHatch',
          ids,
          pattern: v.pattern,
          // a solid fill has no lines to space or turn
          ...(v.pattern === 'SOLID' ? {} : { patternScale: v.scale, patternAngle: v.angle }),
        } satisfies OpSpec,
      ]);
    },
    [runOps, selectedOf],
  );

  const setDimTextOfSelection = useCallback(
    (text: string) => {
      const ids = selectedOf((i) => !!i.dim);
      if (ids.length) void runOps([{ op: 'setDimText', ids, text } satisfies OpSpec]);
    },
    [runOps, selectedOf],
  );

  /** The style of the selected dimensions; it is the current style too, as the engine does with ids. */
  const setDimStyleOfSelection = useCallback(
    (name: string) => {
      const ids = selectedOf((i) => !!i.dim);
      if (ids.length) void runOps([{ op: 'setDimStyle', name, ids } satisfies OpSpec], refreshInfo);
    },
    [refreshInfo, runOps, selectedOf],
  );

  const setCurrentDimStyle = useCallback(
    (name: string) => void runOps([{ op: 'setDimStyle', name } satisfies OpSpec], refreshInfo),
    [refreshInfo, runOps],
  );

  const setAttributeOfSelection = useCallback(
    (tag: string, value: string) => {
      const ids = selectedOf((i) => !!i.attributes?.length);
      if (ids.length)
        void runOps([{ op: 'setAttribute', ids, name: tag, text: value } satisfies OpSpec]);
    },
    [runOps, selectedOf],
  );

  const focusDone = useCallback(() => setFocusReq(null), []);

  /** The palette's Insert: INSERT starts with the block named and the scale and rotation of the fields. */
  const insertFromPalette = useCallback(
    (req: InsertRequest) => {
      if (readOnlyRef.current) return say('error', t('office.cad.error.readOnly'));
      memory.current = {
        ...memory.current,
        insertName: req.name,
        insertScale: req.scale,
        insertRotation: req.rotation,
      };
      setInsertParams({ scale: req.scale, rotation: req.rotation });
      startTool('insert');
      feedToolRef.current({ kind: 'text', text: req.name });
      stage.current?.focus();
    },
    [say, startTool, t],
  );

  // ---- layouts, viewports and the plot (ADR-0084) ----
  const layouts = info.layouts ?? NO_LAYOUTS;
  const papers = info.paperSizes ?? NO_PAPERS;
  const sheets = useMemo(() => sheetsOf(layouts), [layouts]);
  const layoutInfo = sheets.find((l) => l.name === layoutName) ?? null;
  const inLayout = layoutInfo !== null;
  // the sheet shown went away (deleted, renamed elsewhere, an undo): back to the model
  useEffect(() => {
    if (layoutName && !sheets.some((l) => l.name === layoutName)) {
      setLayoutName('');
      setVpSel('');
      setVpActive('');
    }
  }, [layoutName, sheets]);
  const vpInfo = layoutRes?.viewports.find((v) => v.id === vpSel) ?? null;
  const vpInfoRef = useRef(vpInfo);
  useEffect(() => {
    vpInfoRef.current = vpInfo;
  });

  /** Reads the layouts again and shows the one named ('' is the model) once the tabs know it. */
  const adoptLayout = useCallback(
    async (name: string) => {
      try {
        const i = await api.cad.info(sid);
        cs.setInfo((old) => ({
          ...old,
          layouts: i.layouts ?? [],
          paperSizes: i.paperSizes ?? old.paperSizes ?? [],
        }));
        setLayoutName(name);
        setVpSel('');
        setVpActive('');
      } catch (e) {
        say('error', errorMessage(e));
      }
    },
    // cs.setInfo is stable (useCallback in the hook)
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [sid, say, cs.setInfo],
  );

  const pickLayout = useCallback(
    (name: string) => {
      if (name === layoutRef.current) return;
      setTool(null);
      setVpSel('');
      setVpActive('');
      setLayoutName(name);
      if (!name) vp.current?.invalidate();
    },
    [setTool],
  );

  const addLayout = useCallback(() => {
    if (readOnlyRef.current) return say('error', t('office.cad.error.readOnly'));
    const cur = infoRef.current;
    const name = newLayoutName((cur.layouts ?? []).map((l) => l.name));
    const paper = (cur.paperSizes ?? []).some((p) => p.name === 'A3') ? 'A3' : 'A4';
    void runOps(
      [{ op: 'addLayout', name, paper: { name: paper }, rotation: 0 }],
      () => void adoptLayout(name),
    );
  }, [adoptLayout, runOps, say, t]);

  const renameLayout = useCallback(
    async (name: string) => {
      if (readOnlyRef.current || !name) return;
      const next = (
        await dialog.prompt(t('office.cad.layout.renameTitle'), name, t('office.cad.layout.name'))
      )?.trim();
      if (!next || next === name) return;
      const wasShown = layoutRef.current === name;
      void runOps(
        [{ op: 'renameLayout', layout: name, newName: next }],
        () => void adoptLayout(wasShown ? next : layoutRef.current),
      );
    },
    [adoptLayout, runOps, t],
  );

  const copyLayout = useCallback(
    async (name: string) => {
      if (readOnlyRef.current || !name) return;
      const taken = (infoRef.current.layouts ?? []).map((l) => l.name);
      const next = (
        await dialog.prompt(
          t('office.cad.layout.copyTitle'),
          newLayoutName(taken, name + ' '),
          t('office.cad.layout.name'),
        )
      )?.trim();
      if (!next) return;
      void runOps(
        [{ op: 'copyLayout', layout: name, newName: next }],
        () => void adoptLayout(next),
      );
    },
    [adoptLayout, runOps, t],
  );

  const deleteLayout = useCallback(
    async (name: string) => {
      if (readOnlyRef.current || !name) return;
      const ok = await dialog.confirm(
        t('office.cad.layout.deleteTitle', { name }),
        t('office.cad.layout.deleteMessage'),
        true,
        t('office.cad.layout.delete'),
      );
      if (!ok) return;
      void runOps(
        [{ op: 'deleteLayout', layout: name }],
        () => void adoptLayout(layoutRef.current === name ? '' : layoutRef.current),
      );
    },
    [adoptLayout, runOps, t],
  );

  const tabMenu = useCallback(
    (name: string, at: { x: number; y: number }) => {
      const ro = readOnlyRef.current;
      const onlyOne = (infoRef.current.layouts ?? []).filter((l) => !l.model).length <= 1;
      const implicit = !!(infoRef.current.layouts ?? []).find((l) => l.name === name)?.implicit;
      const items: MenuItem[] = [
        { label: t('office.cad.layout.new'), disabled: ro, onSelect: addLayout },
      ];
      if (name) {
        items.push(
          {
            label: t('office.cad.layout.rename'),
            disabled: ro || implicit,
            onSelect: () => void renameLayout(name),
          },
          {
            label: t('office.cad.layout.copy'),
            disabled: ro || implicit,
            onSelect: () => void copyLayout(name),
          },
          {
            label: t('office.cad.layout.delete'),
            disabled: ro || implicit || onlyOne,
            danger: true,
            onSelect: () => void deleteLayout(name),
          },
        );
      }
      items.push({
        label: t('office.cad.plot.menu'),
        separator: true,
        onSelect: () => {
          pickLayout(name);
          openPlotFor(name);
        },
      });
      setMenu({ ...at, items });
    },
    [addLayout, copyLayout, deleteLayout, pickLayout, renameLayout, t],
  );

  /** One setViewport op on the viewport selected. */
  const setViewport = useCallback(
    (patch: Record<string, unknown>) => {
      const id = vpSelRef.current;
      if (!id || readOnlyRef.current) return;
      void runOps([{ op: 'setViewport', ids: [id], ...patch }]);
    },
    [runOps],
  );

  const deleteViewportSelected = useCallback(() => {
    const id = vpSelRef.current;
    if (!id || readOnlyRef.current) return;
    setVpSel('');
    setVpActive('');
    void runOps([{ op: 'deleteViewport', ids: [id] }]);
  }, [runOps]);

  const freezeInViewport = useCallback(
    (name: string, freeze: boolean) => setViewport(freeze ? { freeze: [name] } : { thaw: [name] }),
    [setViewport],
  );

  /** The view of an entered viewport was panned or zoomed: one op with the new scale and centre. */
  const changeViewportView = useCallback(
    (c: ViewChange) => {
      const v = layoutRes?.viewports.find((x) => x.id === c.id);
      if (!v || readOnlyRef.current) return;
      const scale = ratioOf(v.scale * c.k);
      const patch: Record<string, unknown> = {};
      if (c.k !== 1 && scale) patch.scale = { num: scale.num, den: scale.den };
      if (c.dx !== 0 || c.dy !== 0) {
        const s = v.scale * c.k;
        patch.center = [(v.center[0] ?? 0) - c.dx / s, (v.center[1] ?? 0) - c.dy / s];
      }
      if (Object.keys(patch).length)
        void runOps([{ op: 'setViewport', ids: [c.id], ...patch }], undefined, (e) => {
          say('error', errorMessage(e));
          setLayoutRev((n) => n + 1);
        });
      else setLayoutRev((n) => n + 1);
    },
    [layoutRes, runOps, say],
  );

  const onLayoutPoint = useCallback(
    (p: Pt) => {
      const tl = toolRef.current;
      if (tl && expects(tl).point) feedTool({ kind: 'point', p });
    },
    [feedTool],
  );
  const onLayoutCursor = useCallback(
    (p: Pt | null) => {
      cursor.current = p;
      if (p && coordRef.current) coordRef.current.textContent = sheetCoords(p);
      refreshOverlay();
    },
    [refreshOverlay],
  );

  /** Opens the plot dialog for the layout named ('' is the model): its page setup, or what was last plotted. */
  function openPlotFor(name: string): void {
    const l = (infoRef.current.layouts ?? []).find((x) => x.name === name && !x.model);
    const settings = l ? settingsOf(l, infoRef.current.paperSizes ?? []) : plotMemory.current;
    setPlot({ settings, error: '', busy: false });
  }
  const openPlot = useCallback(() => openPlotFor(layoutRef.current), []);
  useEffect(() => {
    openPlotRef.current = openPlot;
  }, [openPlot]);

  /** The text of a failed plot or page setup: the codes the engine gives for them, then the general ones. */
  const plotError = useCallback(
    (e: unknown): string =>
      errorCodeOf(e) === 'too-large' ? t('office.cad.plot.tooLarge') : errorMessage(e),
    [t],
  );

  const applyPageSetup = useCallback(
    async (s: PlotSettings): Promise<boolean> => {
      const name = layoutRef.current;
      if (!name) return false;
      setPlot((p) => p && { ...p, busy: true, error: '' });
      let ok = false;
      await runOps(
        [pageSetupOp(s, name)],
        () => {
          ok = true;
        },
        (e) => setPlot((p) => p && { ...p, busy: false, error: plotError(e) }),
      );
      if (ok) setPlot((p) => p && { ...p, busy: false });
      return ok;
    },
    [plotError, runOps],
  );

  const doPlot = useCallback(
    async (s: PlotSettings) => {
      const name = layoutRef.current;
      const l = (infoRef.current.layouts ?? []).find((x) => x.name === name && !x.model);
      // a layout is plotted as its page setup says: what the dialog changed is kept first
      if (l && !readOnlyRef.current) {
        const before = JSON.stringify(
          pageSetupOp(settingsOf(l, infoRef.current.paperSizes ?? []), name),
        );
        if (before !== JSON.stringify(pageSetupOp(s, name)) && !(await applyPageSetup(s))) return;
      }
      setPlot((p) => p && { ...p, busy: true, error: '' });
      try {
        await queue.current; // the edits asked for before are in the drawing
        const fromLayout = !!l && s.area === 'layout';
        const area = s.area === 'view' ? 'display' : s.area;
        const req = plotRequest(
          { ...s, source: fromLayout ? 'layout' : 'model', area: fromLayout ? 'layout' : area },
          name,
        );
        const svg = await api.cad.plot(sid, req);
        if (!l) plotMemory.current = s;
        await printPlot(svg);
        setPlot(null);
        stage.current?.focus();
      } catch (e) {
        setPlot((p) => p && { ...p, busy: false, error: plotError(e) });
      }
    },
    [applyPageSetup, plotError, sid],
  );

  const pickPlotWindow = useCallback(
    (s: PlotSettings) => {
      plotMemory.current = s;
      plotReturn.current = layoutRef.current;
      setPlot(null);
      // the window is in drawing units: it is drawn on the model
      if (layoutRef.current) pickLayout('');
      startTool('plotwindow');
    },
    [pickLayout, startTool],
  );

  const finishPlotWindow = useCallback(
    (w: { a: Pt; b: Pt } | null) => {
      const back = plotReturn.current;
      plotReturn.current = null;
      if (back === null) return;
      if (back) pickLayout(back);
      // the dialog comes back as it was left, with the window drawn (none when the tool was cancelled)
      const base = plotMemory.current;
      setPlot({
        settings: w
          ? {
              ...base,
              area: 'window',
              window: [
                Math.min(w.a.x, w.b.x),
                Math.min(w.a.y, w.b.y),
                Math.max(w.a.x, w.b.x),
                Math.max(w.a.y, w.b.y),
              ],
            }
          : base,
        error: '',
        busy: false,
      });
    },
    [pickLayout],
  );

  // ---- constraints (ADR-0085) ----
  /** A constraint tool is over: the objects are found, the parts made out of them, and the op is sent. */
  const runConstrain = useCallback(
    async (req: ConstrainRequest) => {
      setConsError('');
      // in the queue of the edits, like a grip: the objects are found and the parts worked out when its turn
      // comes, so what was drawn just before is there; a refusal before the op is an error like the engine's
      await runOps(
        async () => {
          const v = vp.current;
          const tol = v ? (PICK_PX * 3) / v.view.ppu : 1;
          const picks: { id: string; p: Pt }[] = [];
          for (const pk of req.picks) {
            let id = pk.id;
            if (!id) {
              const hits = await api.cad.pick(sid, pk.p.x, pk.p.y, tol);
              id = hits?.[0]?.id;
            }
            if (!id) throw new Error(t('office.cad.error.noObject'));
            picks.push({ id, p: pk.p });
          }
          const found = await api.cad.describe(sid, [...new Set(picks.map((x) => x.id))]);
          const r = resolveRefs(req.type, picks, new Map(found.map((i) => [i.id, i])), tol);
          if (r.error !== undefined) throw new Error(t(`office.cad.error.${r.error}`));
          return [
            {
              op: 'addConstraint',
              type: req.type,
              refs: r.refs,
              ...(req.value !== undefined ? { value: req.value } : {}),
              ...(req.reference ? { reference: true } : {}),
            },
          ];
        },
        undefined,
        // the engine's reason (a conflict names the constraints involved) in words, in the line and the panel
        (e) => {
          const m = errorMessage(e);
          say('error', m);
          setConsError(m);
        },
      );
    },
    [runOps, say, sid, t],
  );

  const setConstraintValue = useCallback(
    (id: string, value: number) => {
      setConsError('');
      void runOps([{ op: 'setConstraint', ids: [id], value }], undefined, (e) =>
        setConsError(errorMessage(e)),
      );
    },
    [runOps],
  );
  const deleteConstraint = useCallback(
    (id: string) => {
      if (!id || readOnlyRef.current) return;
      setConsError('');
      setConsPicked((p) => (p === id ? '' : p));
      void runOps([{ op: 'deleteConstraint', ids: [id] }]);
    },
    [runOps],
  );
  const pickConstraint = useCallback(
    (id: string) => {
      setConsPicked(id);
      const c = consRef.current?.constraints.find((x) => x.id === id);
      if (c && !layoutRef.current) setSelection(entitiesOf(c));
    },
    [setSelection],
  );

  useEffect(() => {
    later.current = {
      constrain: (r) => void runConstrain(r),
      plotWindow: finishPlotWindow,
      deleteViewport: deleteViewportSelected,
    };
  }, [runConstrain, finishPlotWindow, deleteViewportSelected]);

  // the window tool was interrupted (Esc, another command): the dialog does not wait for it any more
  useEffect(() => {
    if (tool?.tool === 'plotwindow') plotToolSeen.current = true;
    else if (plotToolSeen.current) {
      plotToolSeen.current = false;
      plotReturn.current = null;
    }
  }, [tool]);

  // the constraints are read when the drawing opens (a file may bring them)
  useEffect(() => {
    refreshConstraints();
  }, [refreshConstraints]);

  // the signs of the constraints sit on the entities they tie: described again after every edit
  useEffect(() => {
    const list = cons?.constraints ?? [];
    if (!showMarks || !list.length) {
      setMarkInfos((m) => (m.size ? new Map() : m));
      return;
    }
    let live = true;
    void (async () => {
      try {
        const found = await api.cad.describe(sid, referencedIds(list));
        if (live) setMarkInfos(new Map(found.map((i) => [i.id, i])));
      } catch {
        if (live) setMarkInfos(new Map());
      }
    })();
    return () => {
      live = false;
    };
  }, [cons, showMarks, sid, gripsRev]);
  useEffect(() => {
    const v = vp.current;
    if (!v) return;
    v.overlay = {
      ...v.overlay,
      marks: showMarks && cons ? constraintMarks(cons.constraints, markInfos) : [],
    };
    v.invalidateOverlay();
  }, [cons, markInfos, showMarks]);

  const startConstraintTool = useCallback(
    (name: ConstraintToolName) =>
      toolRef.current?.tool === name ? setTool(null) : startTool(name),
    [setTool, startTool],
  );

  // What the registry's drawing commands (cad:line, cad:trim, cad:zoom-previous...) act on while this tab
  // is in front.
  useEffect(
    () =>
      registerCad({
        path,
        readOnly: () => readOnlyRef.current,
        canTool: (n) => {
          // the sheet has MVIEW, the model has the other tools (a window of the plot is drawn on the model)
          if (n === 'mview') return !!layoutRef.current && !readOnlyRef.current;
          if (layoutRef.current && n !== 'plotwindow') return false;
          return !readOnlyRef.current || READ_ONLY_TOOLS.has(n);
        },
        canAction: (a: CadViewAction) => {
          if (
            a === 'zoom-window' ||
            a === 'zoom-extents' ||
            a === 'zoom-previous' ||
            a === 'blocks' ||
            a === 'plot' ||
            a === 'constraints-show'
          )
            return true;
          if (readOnlyRef.current) return false;
          if (a === 'layout-new') return true;
          if (a === 'layout-rename' || a === 'layout-copy')
            return (
              !!layoutRef.current &&
              !infoRef.current.layouts?.find((l) => l.name === layoutRef.current)?.implicit
            );
          if (a === 'layout-delete')
            return (
              !!layoutRef.current &&
              (infoRef.current.layouts ?? []).filter((l) => !l.model).length > 1 &&
              !infoRef.current.layouts?.find((l) => l.name === layoutRef.current)?.implicit
            );
          if (a === 'viewport-scale' || a === 'viewport-freeze')
            return !!layoutRef.current && !!vpSelRef.current;
          if (a === 'constraint-delete') return !!consPickedRef.current;
          if (a === 'repeat') return last.current !== null;
          if (a === 'draworder-front' || a === 'draworder-back') return selRef.current.length > 0;
          return selRef.current.length === 1;
        },
        startTool: (n) => startTool(n),
        run: (a) => {
          if (a === 'zoom-extents') runAction('zoomExtents');
          else if (a === 'zoom-previous') runAction('zoomPrevious');
          else if (a === 'zoom-window') startTool('zoom', 'window');
          else if (a === 'edit-text') editSelectedText();
          else if (a === 'blocks') setBlocksOpen((o) => !o);
          else if (a === 'plot') openPlot();
          else if (a === 'layout-new') addLayout();
          else if (a === 'layout-rename') void renameLayout(layoutRef.current);
          else if (a === 'layout-copy') void copyLayout(layoutRef.current);
          else if (a === 'layout-delete') void deleteLayout(layoutRef.current);
          else if (a === 'viewport-scale') setFocusScale((n) => n + 1);
          else if (a === 'viewport-freeze') {
            const cur = infoRef.current.currentLayer;
            const frozen = vpInfoRef.current?.frozen ?? [];
            freezeInViewport(cur, !frozen.some((n) => n.toLowerCase() === cur.toLowerCase()));
          } else if (a === 'constraints-show') setShowMarks((v) => !v);
          else if (a === 'constraint-delete') deleteConstraint(consPickedRef.current);
          else if (a === 'draworder-front') startTool('draworder', 'front');
          else if (a === 'draworder-back') startTool('draworder', 'back');
          else if (last.current) startTool(last.current);
        },
      }),
    [
      path,
      startTool,
      runAction,
      editSelectedText,
      openPlot,
      addLayout,
      renameLayout,
      copyLayout,
      deleteLayout,
      freezeInViewport,
      deleteConstraint,
    ],
  );

  /** The menu of the right button: repeat, undo, Enter and Esc while a tool runs, what applies to the selection. */
  const menuItems = (): MenuItem[] => {
    const sel = selRef.current.length > 0;
    const ro = readOnlyRef.current;
    const items: MenuItem[] = [];
    if (toolRef.current) {
      items.push({
        label: t('office.cad.menu.enter'),
        onSelect: () => feedTool({ kind: 'enter' }),
      });
      items.push({ label: t('office.cad.menu.cancel'), onSelect: () => setTool(null) });
    }
    const lastTool = last.current;
    items.push({
      label: lastTool
        ? t('office.cad.menu.repeat', { tool: t(`office.cad.tool.${lastTool}`) })
        : t('office.cad.menu.repeatNone'),
      disabled: !lastTool || ro,
      separator: items.length > 0,
      onSelect: () => lastTool && startTool(lastTool),
    });
    items.push({
      label: t('office.cad.undo'),
      disabled: ro || !can.undo,
      onSelect: () => runAction('undo'),
    });
    items.push({
      label: t('office.cad.redo'),
      disabled: ro || !can.redo,
      onSelect: () => runAction('redo'),
    });
    if (sel) {
      const act = (n: ToolName) => () => startTool(n);
      items.push({
        label: t('office.cad.tool.copy'),
        disabled: ro,
        separator: true,
        onSelect: act('copy'),
      });
      items.push({ label: t('office.cad.tool.move'), disabled: ro, onSelect: act('move') });
      items.push({ label: t('office.cad.tool.rotate'), disabled: ro, onSelect: act('rotate') });
      items.push({
        label: t('office.cad.tool.erase'),
        disabled: ro,
        danger: true,
        onSelect: act('erase'),
      });
      // the draw order and the properties of one object copied onto others
      const order = (label: string, option: string, separator = false) =>
        items.push({
          label: t(`office.cad.menu.${label}`),
          disabled: ro,
          separator,
          onSelect: () => startTool('draworder', option),
        });
      order('bringFront', 'front', true);
      order('sendBack', 'back');
      order('bringAbove', 'above');
      order('sendBelow', 'below');
      items.push({
        label: t('office.cad.tool.matchprop'),
        disabled: ro,
        onSelect: act('matchprop'),
      });
      items.push({
        label: t('office.cad.properties'),
        separator: true,
        onSelect: () => setPropsOpen(true),
      });
    }
    items.push({
      label: t('office.cad.zoomExtents'),
      separator: true,
      onSelect: () => runAction('zoomExtents'),
    });
    items.push({ label: t('office.cad.zoomPrevious'), onSelect: () => runAction('zoomPrevious') });
    return items;
  };

  const keepBoth = async (): Promise<void> => {
    try {
      const copy = await cs.keepBoth();
      if (copy) await dialog.alert(t('editor.keptBothTitle'), t('editor.keptBoth', { path: copy }));
    } catch (e) {
      say('error', errorMessage(e));
    }
  };

  const reasonCode = info.reasonCode || (fromBytes ? 'encoding' : '');
  const readOnlyReason = vaultReadOnly
    ? t('office.cad.readOnlyVault')
    : t(`office.cad.reason.${reasonCode || 'other'}`, { defaultValue: info.reason ?? '' });
  const saveLabel = t(`office.save.${cs.save}`);
  const toolActive = (n: ToolName): boolean => !!tool && nameOf(tool) === n;
  const unsupported = readOnly;
  const modelExt = vp.current?.scene.extents ?? info.extents;
  const modelCenter = modelExt.valid
    ? { x: (modelExt.minX + modelExt.maxX) / 2, y: (modelExt.minY + modelExt.maxY) / 2 }
    : null;
  const dimStyles = info.dimStyles ?? [];
  // the patterns of the engine; an engine that lists none (an older core) leaves the one in use
  const hatchPatterns = info.hatchPatterns?.length ? info.hatchPatterns : [hatch.pattern];

  return (
    <div
      className="note-view cad-view"
      ref={stage}
      tabIndex={0}
      role="application"
      aria-label={t('office.cad.canvasLabel')}
      onKeyDown={onKeyDown}
      onKeyUp={onKeyUp}
      data-testid="cad-view"
    >
      <div className="note-header">
        <span className="path" title={path}>
          {displayPath(path)}
        </span>
        <span className={'save-state ' + cs.save} aria-live="polite">
          {saveLabel}
        </span>
      </div>
      <DocumentBanners
        path={path}
        banners={[
          cs.doc.save === 'conflict' && {
            kind: 'conflict',
            text: t('office.cad.conflict'),
            onReload: () => void cs.reload(),
            onOverwrite: () => void cs.overwrite(),
            ...(!cs.doc.rejected ? { onKeepBoth: () => void keepBoth() } : {}),
          },
          readOnly && {
            kind: 'status',
            text: t('office.cad.readOnly', { reason: readOnlyReason }),
            testId: 'cad-readonly',
            openOutside: true,
          },
          truncated && { kind: 'status', text: t('office.cad.truncated'), testId: 'cad-truncated' },
          // what the engine warns of: AutoCAD's own constraints are kept and not applied (ADR-0085)
          ...(info.warnings ?? []).map((w) => ({
            kind: 'status' as const,
            text: t(`office.cad.warning.${w}`, { defaultValue: w }),
            testId: 'cad-warning-' + w,
          })),
          cs.error && { kind: 'error', text: cs.error },
        ]}
      />
      <OfficeToolbar className="cad-toolbar" label={t('office.cad.toolbar')}>
        {TOOLBAR.map(({ group, tools }) => (
          <span
            key={group}
            className="cad-group"
            role="group"
            aria-label={t(`office.cad.group.${group}`)}
          >
            {tools.map(({ tool: n, alias }) => (
              <ToolButton
                key={n}
                className={'cad-icon-btn' + (toolActive(n) ? ' active' : '')}
                keepSelection={false}
                label={t(`office.cad.tool.${n}`)}
                title={`${t(`office.cad.tool.${n}`)} (${alias})`}
                pressed={toolActive(n)}
                disabled={unsupported && !READ_ONLY_TOOLS.has(n)}
                onClick={() => (toolActive(n) ? setTool(null) : startTool(n))}
              >
                <CadIcon name={n} />
              </ToolButton>
            ))}
            {group === 'dimension' && dimStyles.length > 0 && (
              <select
                className="cad-dim-style"
                aria-label={t('office.cad.dimStyleCurrent')}
                title={t('office.cad.dimStyleCurrent')}
                value={info.dimStyle ?? ''}
                disabled={readOnly}
                onChange={(e) => setCurrentDimStyle(e.target.value)}
              >
                {dimStyles.map((s) => (
                  <option key={s.name} value={s.name}>
                    {s.name}
                  </option>
                ))}
              </select>
            )}
            <ToolSeparator className="cad-sep" />
          </span>
        ))}
        <ToolButton
          className="cad-icon-btn"
          keepSelection={false}
          label={t('office.cad.undo')}
          title={t('office.cad.undo') + ' (Ctrl+Z)'}
          disabled={readOnly || !can.undo}
          onClick={() => runAction('undo')}
        >
          <Icon name="undo" size={16} />
        </ToolButton>
        <ToolButton
          className="cad-icon-btn"
          keepSelection={false}
          label={t('office.cad.redo')}
          title={t('office.cad.redo') + ' (Ctrl+Y)'}
          disabled={readOnly || !can.redo}
          onClick={() => runAction('redo')}
        >
          <Icon name="redo" size={16} />
        </ToolButton>
        <ToolButton
          className="cad-icon-btn"
          keepSelection={false}
          label={t('office.cad.zoomExtents')}
          title={t('office.cad.zoomExtents') + ' (ZOOM E)'}
          onClick={() => runAction('zoomExtents')}
        >
          <Icon name="fit" size={16} />
        </ToolButton>
        <ToolButton
          className="cad-icon-btn"
          keepSelection={false}
          label={t('office.cad.zoomWindow')}
          title={t('office.cad.zoomWindow') + ' (ZOOM W)'}
          onClick={() => startTool('zoom', 'window')}
        >
          <CadIcon name="zoomWindow" />
        </ToolButton>
        <ToolButton
          className="cad-icon-btn"
          keepSelection={false}
          label={t('office.cad.zoomPrevious')}
          title={t('office.cad.zoomPrevious') + ' (ZOOM P)'}
          onClick={() => runAction('zoomPrevious')}
        >
          <CadIcon name="zoomPrevious" />
        </ToolButton>
        <ToolSeparator className="cad-sep" />
        <ToolButton
          className="cad-icon-btn"
          keepSelection={false}
          label={t('office.cad.layers')}
          pressed={layersOpen}
          onClick={() => setLayersOpen((v) => !v)}
        >
          <Icon name="list" size={16} />
        </ToolButton>
        <ToolButton
          className="cad-icon-btn"
          keepSelection={false}
          label={t('office.cad.properties')}
          pressed={propsOpen}
          onClick={() => setPropsOpen((v) => !v)}
        >
          <Icon name="properties" size={16} />
        </ToolButton>
        <ToolButton
          className="cad-icon-btn"
          keepSelection={false}
          label={t('office.cad.blocksPanel')}
          title={t('office.cad.blocksPanel') + ' (Ctrl+Alt+B)'}
          pressed={blocksOpen}
          onClick={() => setBlocksOpen((v) => !v)}
        >
          <Icon name="cube" size={16} />
        </ToolButton>
        <ToolButton
          className="cad-icon-btn"
          keepSelection={false}
          label={t('office.cad.constraints.title')}
          pressed={consOpen}
          onClick={() => setConsOpen((v) => !v)}
        >
          <Icon name="link" size={16} />
        </ToolButton>
        <ToolSeparator className="cad-sep" />
        {inLayout && (
          <ToolButton
            className={'cad-icon-btn' + (toolActive('mview') ? ' active' : '')}
            keepSelection={false}
            label={t('office.cad.tool.mview')}
            title={`${t('office.cad.tool.mview')} (MV)`}
            pressed={toolActive('mview')}
            disabled={readOnly}
            onClick={() => (toolActive('mview') ? setTool(null) : startTool('mview'))}
          >
            <CadIcon name="mview" />
          </ToolButton>
        )}
        <ToolButton
          className="cad-icon-btn"
          keepSelection={false}
          label={t('office.cad.plot.open')}
          title={t('office.cad.plot.open') + ' (Ctrl+Alt+P)'}
          onClick={openPlot}
        >
          <Icon name="print" size={16} />
        </ToolButton>
      </OfficeToolbar>
      <div className="cad-main">
        <div className="cad-canvas" ref={holder}>
          <canvas ref={baseRef} className="cad-base" aria-hidden="true" />
          <canvas
            ref={overRef}
            className={'cad-over' + (tool ? ' drawing' : '')}
            role="img"
            aria-label={t('office.cad.canvasLabel')}
            onPointerDown={onPointerDown}
            onPointerMove={onPointerMove}
            onPointerUp={onPointerUp}
            onPointerCancel={onPointerUp}
            onPointerLeave={onPointerLeave}
            onMouseDown={(e) => {
              // the middle button pans: no browser autoscroll
              if (e.button === 1) e.preventDefault();
            }}
            onDoubleClick={onDoubleClick}
            onContextMenu={(e) => {
              e.preventDefault();
              setMenu({ x: e.clientX, y: e.clientY, items: menuItems() });
            }}
          />
          {inLayout && layoutInfo && (
            <LayoutStage
              key={layoutInfo.name}
              sid={sid}
              layout={layoutInfo}
              rev={layoutRev}
              readOnly={readOnly}
              selected={vpSel}
              active={vpActive}
              wantsPoint={!!tool && expects(tool).point === true}
              handle={stageHandle}
              spaceRef={space}
              onFocusRequest={() => stage.current?.focus()}
              onResult={setLayoutRes}
              onSelect={(id) => {
                setVpSel(id);
                if (id !== vpActive) setVpActive('');
              }}
              onActivate={(id) => {
                setVpSel(id);
                setVpActive(id);
              }}
              onPoint={onLayoutPoint}
              onCursor={onLayoutCursor}
              onViewChange={changeViewportView}
              onError={(e) => {
                // a layout that has just gone (an undo): the tabs are being read again
                if (errorCodeOf(e) !== 'layout-not-found') say('error', errorMessage(e));
              }}
            />
          )}
          {editing && (
            <TextEdit
              key={editing.id}
              {...editing}
              label={t('office.cad.editText')}
              hint={t(
                editing.multiline ? 'office.cad.editTextHintMulti' : 'office.cad.editTextHint',
              )}
              onCommit={(text) => commitText(editing.id, text, editing.text)}
              onCancel={() => {
                setEditing(null);
                stage.current?.focus();
              }}
            />
          )}
        </div>
        {(layersOpen ||
          propsOpen ||
          blocksOpen ||
          consOpen ||
          (inLayout && !!vpInfo) ||
          tool?.tool === 'hatch') && (
          <div className="cad-side">
            {inLayout && vpInfo && (
              <ViewportPanel
                key={vpInfo.id}
                vp={vpInfo}
                readOnly={readOnly}
                modelCenter={modelCenter}
                focusScale={focusScale}
                onSet={setViewport}
                onDelete={deleteViewportSelected}
              />
            )}
            {consOpen && (
              <ConstraintsPanel
                result={cons}
                readOnly={readOnly}
                picked={consPicked}
                showMarks={showMarks}
                error={consError}
                activeTool={tool?.tool ?? ''}
                onPick={pickConstraint}
                onDelete={deleteConstraint}
                onValue={setConstraintValue}
                onToggleMarks={() => setShowMarks((v) => !v)}
                onTool={startConstraintTool}
              />
            )}
            {tool?.tool === 'hatch' && (
              <HatchPanel
                values={hatch}
                patterns={hatchPatterns}
                readOnly={readOnly}
                onChange={changeHatch}
              />
            )}
            {blocksOpen && (
              <BlocksPalette
                blocks={info.blocks ?? []}
                readOnly={readOnly}
                defaults={insertParams}
                onInsert={insertFromPalette}
              />
            )}
            <CadPanels
              layersOpen={layersOpen}
              propsOpen={propsOpen && !inLayout}
              viewport={
                inLayout && vpInfo
                  ? {
                      id: vpInfo.id,
                      number: vpInfo.number,
                      frozen: vpInfo.frozen ?? [],
                      locked: !!vpInfo.locked,
                    }
                  : null
              }
              onViewportFreeze={freezeInViewport}
              layers={info.layers}
              linetypes={info.linetypes}
              readOnly={readOnly}
              error={layerError}
              total={selection.length}
              infos={infos}
              onOp={(l) => void layerOp(l)}
              onSetProps={setProps}
              onEditText={editSelectedText}
              onMoveToLayer={moveToLayer}
              hatchPatterns={hatchPatterns}
              dimStyles={dimStyles}
              onSetHatch={setHatchOfSelection}
              onSetDimText={setDimTextOfSelection}
              onSetDimStyle={setDimStyleOfSelection}
              onSetAttribute={setAttributeOfSelection}
              focus={focusReq}
              onFocused={focusDone}
            />
          </div>
        )}
      </div>
      <LayoutTabs
        layouts={layouts}
        active={layoutName}
        readOnly={readOnly}
        onPick={pickLayout}
        onAdd={addLayout}
        onMenu={tabMenu}
      />
      {plot && (
        <PlotDialog
          key={plot.settings.window?.join(',') ?? 'plot'}
          layout={layoutInfo}
          viewports={layoutRes?.viewports ?? []}
          papers={papers}
          initial={plot.settings}
          readOnly={readOnly}
          error={plot.error}
          busy={plot.busy}
          onPlot={(s) => void doPlot(s)}
          onApply={(s) => void applyPageSetup(s).then((ok) => ok && setPlot(null))}
          onPickWindow={pickPlotWindow}
          onClose={() => {
            setPlot(null);
            stage.current?.focus();
          }}
        />
      )}
      {menu && (
        <ContextMenu x={menu.x} y={menu.y} items={menu.items} onClose={() => setMenu(null)} />
      )}
      <CommandLine
        prompt={promptText}
        options={lineOptions}
        lines={lines}
        inputRef={inputRef}
        disabled={false}
        completing={!tool}
        onSubmit={submit}
        onOption={pickOption}
      />
      <div className="cad-status" role="group" aria-label={t('office.cad.statusBar')}>
        <span className="cad-coords" title={t('office.cad.coordinates')}>
          <span ref={coordRef}>0, 0</span>
        </span>
        <span className="cad-zoom" title={t('office.cad.zoom')}>
          <span ref={zoomRef}>100%</span>
        </span>
        <Toggle
          on={osnap}
          label={t('office.cad.osnap')}
          hint="F3"
          onClick={() => setOsnap((v) => !v)}
        />
        <SnapMenu
          modes={modes}
          disabled={!osnap}
          onToggle={(m) => setModes((s) => ({ ...s, [m]: !s[m] }))}
          onAll={(on) =>
            setModes(
              () => Object.fromEntries(SNAP_MODES.map((m) => [m, on])) as Record<SnapMode, boolean>,
            )
          }
        />
        <Toggle
          on={grid}
          label={t('office.cad.grid')}
          hint="F7"
          onClick={() => setGrid((v) => !v)}
        />
        <Toggle on={ortho} label={t('office.cad.ortho')} hint="F8" onClick={toggleOrtho} />
        <Toggle on={polar} label={t('office.cad.polar')} hint="F10" onClick={togglePolar} />
        <select
          className="cad-polar-step"
          aria-label={t('office.cad.polarStep')}
          value={polarStep}
          disabled={!polar}
          onChange={(e) => setPolarStep(Number(e.target.value))}
        >
          {POLAR_STEPS.map((d) => (
            <option key={d} value={d}>
              {d}°
            </option>
          ))}
        </select>
      </div>
    </div>
  );
}

function Toggle({
  on,
  label,
  hint,
  small,
  disabled,
  onClick,
}: {
  on: boolean;
  label: string;
  hint?: string;
  small?: boolean;
  disabled?: boolean;
  onClick: () => void;
}) {
  return (
    <button
      className={'cad-toggle' + (small ? ' small' : '')}
      aria-pressed={on}
      disabled={disabled}
      title={hint ? label + ' (' + hint + ')' : label}
      onClick={onClick}
    >
      {label}
    </button>
  );
}

/** The editor of the text of a TEXT or MTEXT, over the canvas where the text is. */
function TextEdit({
  text,
  multiline,
  x,
  y,
  w,
  label,
  hint,
  onCommit,
  onCancel,
}: {
  text: string;
  multiline: boolean;
  x: number;
  y: number;
  w: number;
  label: string;
  hint: string;
  onCommit: (text: string) => void;
  onCancel: () => void;
}) {
  const [value, setValue] = useState(text);
  const closed = useRef(false);
  const finish = (commit: boolean): void => {
    if (closed.current) return;
    closed.current = true;
    if (commit) onCommit(value);
    else onCancel();
  };
  return (
    <textarea
      className="cad-text-edit"
      autoFocus
      aria-label={label}
      title={hint}
      rows={multiline ? 4 : 1}
      value={value}
      spellCheck={false}
      ref={(el) => {
        // a position and a width in pixels go through the DOM style object, as the swatches do
        if (el) {
          el.style.left = x + 'px';
          el.style.top = y + 'px';
          el.style.width = w + 'px';
        }
      }}
      onChange={(e) => setValue(e.target.value)}
      onBlur={() => finish(true)}
      onKeyDown={(e) => {
        e.stopPropagation();
        if (e.key === 'Escape') {
          e.preventDefault();
          finish(false);
        } else if (e.key === 'Enter' && (!multiline || e.ctrlKey || e.metaKey)) {
          e.preventDefault();
          finish(true);
        }
      }}
    />
  );
}
