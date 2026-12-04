// The technical drawing editor (ADR-0078), lazy-loaded by NoteView: a DXF on a canvas, with the tools
// of a command line (LINE, PLINE, CIRCLE, ARC, RECT, TEXT, MOVE, COPY, ROTATE, SCALE, ERASE, OFFSET,
// UNDO, REDO, ZOOM E), object snap, ortho, grid, layers, selection and properties. The engine lives
// in Go (api.cad); the canvas is painted by a Viewport outside React (viewport.ts); the tools are
// pure state machines (tools.ts). This component wires them to the pointer, the keyboard and the
// document (useCadSession).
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
import { downloadVaultFile, openExternally } from '../app/openFile';
import { displayPath } from '../embeds/media';
import { registerExporter } from '../office/exporters';
import { useCan } from '../platform';
import { Icon } from '../shell/icons';
import { infoOf, useSync } from '../state/sync';
import { dialog } from '../ui/dialogs';
import { errorMessage } from '../util/errors';
import './cad.css';
import { CadPanels } from './CadPanels';
import { cadExporter } from './exporter';
import { CommandLine, type LogLine } from './CommandLine';
import { parseCommand, parseInput } from './commandParser';
import { orthoPoint, formatNum, type Pt, type View } from './geometry';
import {
  anchorOf,
  begin,
  expects,
  feed,
  previewOf,
  promptOf,
  type CommandAction,
  type Input,
  type OpSpec,
  type Result,
  type ToolName,
  type ToolState,
} from './tools';
import { useCadSession, type CadSession, type Session } from './useCadSession';
import { Viewport } from './viewport';

/** Aperture of a click (picking) and of the object snap, in pixels. */
const PICK_PX = 6;
const SNAP_PX = 12;
const DRAG_PX = 4;
const MAX_LOG = 80;
const DESCRIBE_MAX = 300;

const SNAP_MODES = ['endpoint', 'midpoint', 'center', 'intersection'] as const;
type SnapMode = (typeof SNAP_MODES)[number];

/** The tools of the toolbar, with the alias that starts them at the command line. */
const TOOLBAR: { tool: ToolName; alias: string }[] = [
  { tool: 'line', alias: 'L' },
  { tool: 'pline', alias: 'PL' },
  { tool: 'circle', alias: 'C' },
  { tool: 'arc', alias: 'A' },
  { tool: 'rect', alias: 'REC' },
  { tool: 'text', alias: 'T' },
  { tool: 'move', alias: 'M' },
  { tool: 'copy', alias: 'CO' },
  { tool: 'rotate', alias: 'RO' },
  { tool: 'scale', alias: 'SC' },
  { tool: 'erase', alias: 'E' },
  { tool: 'offset', alias: 'O' },
];

const modKey = (e: { ctrlKey: boolean; metaKey: boolean }): boolean => e.ctrlKey || e.metaKey;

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
  const desktop = useCan('openWithSystemApp');
  const vaultReadOnly = useSync((s) => infoOf(s, vaultId).readOnly);
  const sid = session.id;
  const info = session.info;
  const fromBytes = session.fromBytes;
  const readOnly = vaultReadOnly || info.readOnly || fromBytes;

  const stage = useRef<HTMLDivElement>(null);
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
  const [grid, setGrid] = useState(true);
  const [osnap, setOsnap] = useState(true);
  const [modes, setModes] = useState<Record<SnapMode, boolean>>({
    endpoint: true,
    midpoint: true,
    center: true,
    intersection: true,
  });
  const flags = useRef({ ortho, osnap, modes });
  useEffect(() => {
    flags.current = { ortho, osnap, modes };
  });
  const last = useRef<ToolName | null>(null);
  const cursor = useRef<Pt | null>(null);
  /** The last point given: the origin of "@dx,dy" when the tool holds none. */
  const lastPt = useRef<Pt | null>(null);
  const snap = useRef<{ x: number; y: number; kind: string } | null>(null);
  const space = useRef(false);
  const press = useRef<{
    sx: number;
    sy: number;
    lx: number;
    ly: number;
    shift: boolean;
    pan: boolean;
    box: boolean;
  } | null>(null);
  const queue = useRef<Promise<unknown>>(Promise.resolve());
  const readOnlyRef = useRef(readOnly);
  useEffect(() => {
    readOnlyRef.current = readOnly;
  });

  const say = useCallback((kind: LogLine['kind'], text: string) => {
    setLines((l) => [...l.slice(-(MAX_LOG - 1)), { id: ++lineId.current, kind, text }]);
  }, []);

  // ---- viewport ----
  useEffect(() => {
    const base = baseRef.current;
    const over = overRef.current;
    const box = stage.current;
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

  // ---- overlay: selection, rubber band, snap marker ----
  const refreshOverlay = useCallback(() => {
    const v = vp.current;
    if (!v) return;
    const tl = toolRef.current;
    const raw = cursor.current;
    if (tl && raw && expects(tl).point) {
      const a = anchorOf(tl);
      const p = snap.current ?? (flags.current.ortho && a ? orthoPoint(a, raw) : raw);
      v.overlay.preview = previewOf(tl, p);
      v.overlay.snap = snap.current;
    } else if (tl && raw) {
      v.overlay.preview = previewOf(tl, raw);
      v.overlay.snap = null;
    } else {
      v.overlay.preview = [];
      v.overlay.snap = null;
    }
    v.invalidateOverlay();
  }, []);

  const setTool = useCallback(
    (s: ToolState | null) => {
      toolRef.current = s;
      setToolState(s);
      snap.current = null;
      refreshOverlay();
    },
    [refreshOverlay],
  );

  const setSelection = useCallback((ids: string[]) => {
    selRef.current = ids;
    setSelectionState(ids);
  }, []);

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
  }, [selection, sid, say]);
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
      setCan({ undo: patch.canUndo, redo: patch.canRedo });
      setTruncated(!!v?.scene.truncated);
      if (patch.deleted.length) {
        const gone = new Set(patch.deleted);
        const keep = selRef.current.filter((id) => !gone.has(id));
        if (keep.length !== selRef.current.length) setSelection(keep);
      }
      if (patch.skipped && patch.skipped.length)
        say('info', t('office.cad.skipped', { count: patch.skipped.length }));
    },
    // cs.setInfo is stable (useCallback in the hook)
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [say, t, setSelection, cs.setInfo],
  );

  /** Runs ops one after the other, so clicks in quick succession keep their order. */
  const runOps = useCallback(
    (ops: object[], after?: () => void): Promise<void> => {
      const job = queue.current.then(async () => {
        try {
          afterPatch(await cs.apply(ops));
          after?.();
        } catch (e) {
          say('error', errorMessage(e));
        }
      });
      queue.current = job;
      return job;
    },
    [afterPatch, cs, say],
  );

  // What the export commands (cad:export-svg, cad:export-pdf) act on while this tab is in front.
  useEffect(
    () => registerExporter(cadExporter({ vaultId, path, sid, settled: () => queue.current })),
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

  const runAction = useCallback(
    (a: CommandAction) => {
      if (a === 'zoomExtents') return void vp.current?.fit();
      if (readOnlyRef.current) return say('error', t('office.cad.error.readOnly'));
      void history(a);
    },
    [history, say, t],
  );

  const applyResult = useCallback(
    (res: Result) => {
      if (res.error) say('error', t(`office.cad.error.${res.error}`));
      setTool(res.state);
      if (res.ops) void runOps(res.ops);
      if (res.action) runAction(res.action);
    },
    [runAction, runOps, say, setTool, t],
  );

  const feedTool = useCallback(
    (input: Input) => {
      const tl = toolRef.current;
      if (input.kind === 'point') lastPt.current = input.p;
      if (tl) applyResult(feed(tl, input, { selection: selRef.current }));
    },
    [applyResult],
  );

  const startTool = useCallback(
    (name: ToolName) => {
      if (readOnlyRef.current && name !== 'zoom')
        return say('error', t('office.cad.error.readOnly'));
      last.current = name;
      applyResult(begin(name, selRef.current));
    },
    [applyResult, say, t],
  );

  const cancel = useCallback(() => {
    if (toolRef.current) setTool(null);
    else if (selRef.current.length) setSelection([]);
  }, [setSelection, setTool]);

  const eraseSelection = useCallback(() => {
    if (readOnlyRef.current || !selRef.current.length || toolRef.current) return;
    void runOps([{ op: 'erase', ids: selRef.current } satisfies OpSpec]);
  }, [runOps]);

  // ---- points, picks, snap ----
  const activeModes = (): SnapMode[] => SNAP_MODES.filter((m) => flags.current.modes[m]);

  const resolvePoint = useCallback(
    async (raw: Pt): Promise<Pt> => {
      const tl = toolRef.current;
      const a = tl ? anchorOf(tl) : null;
      let p = flags.current.ortho && a ? orthoPoint(a, raw) : raw;
      const modesNow = activeModes();
      const v = vp.current;
      if (flags.current.osnap && modesNow.length && v) {
        try {
          const r = await api.cad.snap(sid, raw.x, raw.y, modesNow, SNAP_PX / v.view.ppu);
          if (r.found) p = { x: r.x, y: r.y };
        } catch (e) {
          say('error', errorMessage(e));
        }
      }
      return p;
    },
    [sid, say],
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
            const m = activeModes();
            const v = vp.current;
            if (!flags.current.osnap || !m.length || !v) {
              snap.current = null;
              refreshOverlay();
              continue;
            }
            try {
              const r = await api.cad.snap(sid, w.x, w.y, m, SNAP_PX / v.view.ppu);
              // a newer position is already waiting: this answer is out of date
              if (snapWant.current) continue;
              snap.current = r.found ? { x: r.x, y: r.y, kind: r.kind ?? 'endpoint' } : null;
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
    [sid, refreshOverlay],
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
            ? feedTool({ kind: 'object', id })
            : say('error', t('office.cad.error.noObject'));
        }
        if (ex.objects) {
          const id = await pickOne(w);
          if (id) choose([id], true, shift && selRef.current.includes(id));
          return;
        }
        return void inputRef.current?.focus();
      }
      const id = await pickOne(w);
      if (!id) return shift ? undefined : setSelection([]);
      if (shift) choose([id], true, selRef.current.includes(id));
      else setSelection([id]);
    },
    [choose, feedTool, pickOne, resolvePoint, say, setSelection, t],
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
    press.current = { sx: p.x, sy: p.y, lx: p.x, ly: p.y, shift: e.shiftKey, pan, box: false };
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
      const boxOk = !tl || !!expects(tl).objects;
      if (!pr.box && boxOk && Math.hypot(p.x - pr.sx, p.y - pr.sy) > DRAG_PX) pr.box = true;
      if (pr.box) {
        v.overlay.box = { a: v.toWorld(pr.sx, pr.sy), b: w, crossing: p.x < pr.sx };
        v.invalidateOverlay();
        return;
      }
    }
    const tl = toolRef.current;
    if (tl && expects(tl).point) requestSnap(w);
    refreshOverlay();
  };

  const onPointerUp = (e: RPointerEvent<HTMLCanvasElement>): void => {
    const pr = press.current;
    press.current = null;
    e.currentTarget.releasePointerCapture?.(e.pointerId);
    const v = vp.current;
    if (!pr || pr.pan || !v) return;
    const p = local(e);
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

  // ---- command line ----
  const promptText = useMemo(() => {
    if (!tool) return t('office.cad.prompt.idle');
    const p = promptOf(tool);
    return t(`office.cad.prompt.${p.key}`, { count: selection.length, ...p.params });
  }, [tool, selection.length, t]);

  const submit = useCallback(
    (text: string) => {
      const tl = toolRef.current;
      say('cmd', (tl ? promptText + ' ' : '') + text);
      if (tl) {
        const input = parseInput(tl, text, anchorOf(tl) ?? lastPt.current);
        if (!input) return say('error', t('office.cad.error.input'));
        return feedTool(input);
      }
      if (!text.trim()) return last.current ? startTool(last.current) : undefined;
      const parsed = parseCommand(text);
      if (!parsed) return;
      if (parsed.kind === 'unknown')
        return say('error', t('office.cad.error.unknownCommand', { word: parsed.word }));
      if (parsed.kind === 'action') return runAction(parsed.action);
      startTool(parsed.tool);
    },
    [feedTool, promptText, runAction, say, startTool, t],
  );

  // ---- keyboard ----
  const onKeyDown = (e: React.KeyboardEvent<HTMLDivElement>): void => {
    const inInput = e.target === inputRef.current;
    const key = e.key;
    if (modKey(e) && !e.altKey && key.toLowerCase() === 'z') {
      e.preventDefault();
      if (toolRef.current) setTool(null);
      if (!readOnlyRef.current) void history(e.shiftKey ? 'redo' : 'undo');
      return;
    }
    if (modKey(e) && !e.altKey && key.toLowerCase() === 'y') {
      e.preventDefault();
      if (!readOnlyRef.current) void history('redo');
      return;
    }
    if (key === 'Escape') {
      e.preventDefault();
      cancel();
      return;
    }
    if (key === 'F3' || key === 'F7' || key === 'F8') {
      e.preventDefault();
      if (key === 'F3') setOsnap((v) => !v);
      else if (key === 'F7') setGrid((v) => !v);
      else setOrtho((v) => !v);
      return;
    }
    // the keys below belong to the drawing only when it has the focus: on a button or a list they
    // keep their own meaning (Space and Enter activate, Delete edits)
    if (inInput || (e.target !== e.currentTarget && e.target !== overRef.current)) return;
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
  const layerOp = useCallback(
    async (layer: Record<string, unknown>) => {
      await runOps([{ op: 'layer', layer }], () => {
        // a layer shown or hidden changes what the viewport holds: ask the engine again
        vp.current?.scene.clear();
        void vp.current?.queryNow();
      });
    },
    [runOps],
  );

  const moveToLayer = (name: string): void => {
    const ids = infos.filter((i) => i.editable).map((i) => i.id);
    if (ids.length) void runOps([{ op: 'setProps', ids, props: { layer: name } }]);
  };

  const openOutside = (): void => void (desktop ? openExternally(path) : downloadVaultFile(path));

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
  const toolActive = (n: ToolName): boolean => tool?.tool === n;
  const unsupported = readOnly;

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
      {cs.doc.save === 'conflict' && (
        <div className="banner" role="alert">
          <span>{t('office.cad.conflict')}</span>
          <button onClick={() => void cs.reload()}>{t('editor.reload')}</button>
          <button onClick={() => void cs.overwrite()}>{t('editor.overwrite')}</button>
          {!cs.doc.rejected && (
            <button onClick={() => void keepBoth()}>{t('editor.keepBoth')}</button>
          )}
        </div>
      )}
      {readOnly && (
        <div className="banner" role="status" data-testid="cad-readonly">
          <span>{t('office.cad.readOnly', { reason: readOnlyReason })}</span>
          <button onClick={openOutside}>
            {desktop ? t('openFile.openWithApp') : t('openFile.download')}
          </button>
        </div>
      )}
      {truncated && (
        <div className="banner" role="status" data-testid="cad-truncated">
          {t('office.cad.truncated')}
        </div>
      )}
      {cs.error && (
        <div className="banner" role="alert">
          {cs.error}
        </div>
      )}
      <div className="cad-toolbar" role="toolbar" aria-label={t('office.cad.toolbar')}>
        {TOOLBAR.map(({ tool: n, alias }) => (
          <button
            key={n}
            className={'cad-tool' + (toolActive(n) ? ' active' : '')}
            aria-pressed={toolActive(n)}
            title={`${t(`office.cad.tool.${n}`)} (${alias})`}
            disabled={unsupported}
            onClick={() => (toolActive(n) ? setTool(null) : startTool(n))}
          >
            {t(`office.cad.tool.${n}`)}
          </button>
        ))}
        <span className="cad-sep" />
        <button
          className="cad-icon-btn"
          title={t('office.cad.undo') + ' (Ctrl+Z)'}
          aria-label={t('office.cad.undo')}
          disabled={readOnly || !can.undo}
          onClick={() => runAction('undo')}
        >
          <Icon name="undo" size={16} />
        </button>
        <button
          className="cad-icon-btn"
          title={t('office.cad.redo') + ' (Ctrl+Y)'}
          aria-label={t('office.cad.redo')}
          disabled={readOnly || !can.redo}
          onClick={() => runAction('redo')}
        >
          <Icon name="redo" size={16} />
        </button>
        <button
          className="cad-icon-btn"
          title={t('office.cad.zoomExtents') + ' (ZOOM E)'}
          aria-label={t('office.cad.zoomExtents')}
          onClick={() => runAction('zoomExtents')}
        >
          <Icon name="fit" size={16} />
        </button>
        <span className="cad-sep" />
        <button
          className="cad-icon-btn"
          aria-pressed={layersOpen}
          title={t('office.cad.layers')}
          aria-label={t('office.cad.layers')}
          onClick={() => setLayersOpen((v) => !v)}
        >
          <Icon name="list" size={16} />
        </button>
        <button
          className="cad-icon-btn"
          aria-pressed={propsOpen}
          title={t('office.cad.properties')}
          aria-label={t('office.cad.properties')}
          onClick={() => setPropsOpen((v) => !v)}
        >
          <Icon name="properties" size={16} />
        </button>
      </div>
      <div className="cad-main">
        <div className="cad-canvas">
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
            onContextMenu={(e) => e.preventDefault()}
          />
        </div>
        {(layersOpen || propsOpen) && (
          <div className="cad-side">
            <CadPanels
              layersOpen={layersOpen}
              propsOpen={propsOpen}
              layers={info.layers}
              readOnly={readOnly}
              total={selection.length}
              infos={infos}
              onVisible={(name, visible) => void layerOp({ action: 'visible', name, visible })}
              onLocked={(name, locked) => void layerOp({ action: 'lock', name, locked })}
              onCurrent={(name) => void layerOp({ action: 'current', name })}
              onMoveToLayer={moveToLayer}
            />
          </div>
        )}
      </div>
      <CommandLine
        prompt={promptText}
        lines={lines}
        inputRef={inputRef}
        disabled={false}
        onSubmit={submit}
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
        {SNAP_MODES.map((m) => (
          <Toggle
            key={m}
            on={modes[m]}
            small
            disabled={!osnap}
            label={t(`office.cad.snapMode.${m}`)}
            onClick={() => setModes((s) => ({ ...s, [m]: !s[m] }))}
          />
        ))}
        <Toggle
          on={grid}
          label={t('office.cad.grid')}
          hint="F7"
          onClick={() => setGrid((v) => !v)}
        />
        <Toggle
          on={ortho}
          label={t('office.cad.ortho')}
          hint="F8"
          onClick={() => setOrtho((v) => !v)}
        />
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
