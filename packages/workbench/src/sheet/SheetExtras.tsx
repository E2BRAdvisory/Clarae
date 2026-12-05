// The second wave of the spreadsheet's interface (ADR-0080): defined names, data validation, conditional
// formatting and notes. The view hands this hook what it owns (the session, the selection, the cache, the
// way to send commands) and gets back the functions the actions call (actions.ts), the state the painter
// and the overlays read, and the dialogs and overlays to render. The engine holds every rule; this keeps
// only what is on screen: the list of names and notes, the circled cells, the dialog that is open.
import i18next from 'i18next';
import {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react';
import { api, type SheetModel } from '../app/api';
import { authorName, ensureAuthor } from '../office/author';
import { dialog } from '../ui/dialogs';
import { addRuleOp, deleteRuleOp, type CfRule, type QuickKind } from './cf';
import { CfQuickDialog, CfRulesDialog } from './CfDialogs';
import type { CellCache } from './cache';
import { NamesDialog } from './NamesDialog';
import { NoteDialog } from './NoteDialog';
import {
  absRef,
  nameForRect,
  resolveName,
  suggestName,
  defineNameOp,
  type NameInfo,
} from './names';
import { deleteNoteOp, noteMap, saveNoteOp, showNoteOp, type NoteInfo } from './notes';
import { cellKey, parseRange, refOf, selRect, type Rect, type Sel } from './model';
import { CellArrow, CellList, InputMessage, NoteCards, type Box } from './SheetOverlays';
import { ValidationDialog } from './ValidationDialog';
import {
  clearValidationOp,
  inputPrompt,
  setValidationOp,
  type ValidationDraft,
} from './validation';

const NO_CIRCLES: readonly { r: number; c: number }[] = [];
const NO_NOTES: NoteInfo[] = [];

type Op = SheetModel.Op;
type Patch = SheetModel.Patch;

export interface ExtrasCtx {
  sid: string;
  readOnly: boolean;
  /** The active sheet and the document version (bumped by every change, an undo included). */
  active: string;
  rev: number;
  cache: CellCache;
  names: readonly NameInfo[];
  sheets: readonly SheetModel.SheetInfo[];
  sel: Sel;
  selRef: { readonly current: Sel };
  activeRef: { readonly current: string };
  /** The cell in front, as the formula bar read it. */
  detail: SheetModel.CellDetail | null;
  editing: boolean;
  /** The cell in front is in a list validation that shows its arrow (RenderCell.dropdown). */
  cellDropdown: boolean;
  /** The screen rectangle of a range, null when it is not in view. */
  boxOf: (r: Rect) => Box | null;
  run: (ops: Op[]) => Promise<Patch | null>;
  /** Sends the commands as one step; the engine's refusal as text, null when it went through. */
  tryRun: (ops: Op[]) => Promise<string | null>;
  select: (s: Sel) => void;
  activate: (name: string) => Promise<void>;
  focusGrid: () => void;
  fail: (e: unknown) => void;
  /** The dialog opens: the field being typed in keeps its edit, the grid keeps its keys. */
  hold: (on: boolean) => void;
}

type Dlg =
  | { kind: 'names'; startNew: boolean }
  | { kind: 'validation' }
  | { kind: 'cf-rules' }
  | { kind: 'cf-quick'; quick: QuickKind }
  | { kind: 'note'; r: number; c: number; initial: string };

interface Listed {
  sheet: string;
  items: string[];
  truncated: boolean;
  r: number;
  c: number;
}

/** Asks the engine without letting a missing binding or a failure out: the lists are a nicety. */
const soft = <T,>(f: () => Promise<T>, fallback: T): Promise<T> =>
  Promise.resolve()
    .then(f)
    .catch(() => fallback);

export function useSheetExtras(ctx: ExtrasCtx) {
  const { sid, active, rev, cache } = ctx;
  const [dlg, setDlg] = useState<Dlg | null>(null);
  // the notes read for a sheet: the list of another sheet is not this one's
  const [noteState, setNoteState] = useState<{ sheet: string; list: NoteInfo[] }>({
    sheet: '',
    list: [],
  });
  const notes = useMemo(
    () => (noteState.sheet === active ? noteState.list : NO_NOTES),
    [noteState, active],
  );
  const [hover, setHover] = useState<{ r: number; c: number } | null>(null);
  // the sheet whose invalid data is circled (null: none); the circles leave with the sheet
  const [circleSheet, setCircleSheet] = useState<string | null>(null);
  const circlesOn = circleSheet === active;
  const [circleList, setCircleList] = useState<{ r: number; c: number }[]>([]);
  const circles = circlesOn ? circleList : NO_CIRCLES;
  const [list, setList] = useState<Listed | null>(null);
  const noteEpoch = useRef(0);
  const [noteTick, setNoteTick] = useState(0);
  const seenTick = useRef(0);
  const tipId = useId();
  const msgId = useId();
  const c = useRef(ctx);
  useLayoutEffect(() => {
    c.current = ctx;
  });

  // ---- notes: the list of the sheet, read when it opens and again when notes may have changed ----
  useEffect(() => {
    let live = true;
    // the engine marks the cells that have a note: the texts are read when the sheet opens, after a note
    // command, and while the document has notes (a paste, an undo or an edit may change them)
    const any = [...cache.cells.values()].some((x) => x.note);
    if (noteState.sheet === active && !any && noteTick === seenTick.current) return;
    seenTick.current = noteTick;
    void soft(() => api.sheet.notes(sid, active), [] as NoteInfo[]).then((l) => {
      if (live) setNoteState({ sheet: active, list: l ?? [] });
    });
    return () => {
      live = false;
    };
    // the cache and the state read are not watched: the document version (rev) says when to look again
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sid, active, rev, noteTick]);

  // ---- circles: they follow the document while they are on ----
  useEffect(() => {
    if (!circlesOn) return;
    let live = true;
    void soft(
      () => api.sheet.invalidCells(sid, active, null as unknown as SheetModel.Range),
      [],
    ).then((l) => live && setCircleList(l ?? []));
    return () => {
      live = false;
    };
  }, [circlesOn, sid, active, rev]);

  const notesByCell = useMemo(() => noteMap(notes), [notes]);
  const noteAt = (r: number, col: number): NoteInfo | undefined => notesByCell.get(cellKey(r, col));

  const closeDialog = useCallback((): void => {
    setDlg(null);
    c.current.hold(false);
    c.current.focusGrid();
  }, []);
  const open = (d: Dlg): void => {
    c.current.hold(true);
    setDlg(d);
  };

  /** The selection, from the handlers (the ref is current) and, below, from the render (the state). */
  const rectOfSel = (): Rect => selRect(c.current.selRef.current);

  // ---- names ----
  const defineFromSelection = async (): Promise<void> => {
    if (c.current.readOnly) return;
    const r = rectOfSel();
    const sheet = c.current.activeRef.current;
    // the cell above or to the left names what is below or to the right, as a header does
    const head =
      r.c1 === r.c2 && r.r1 === r.r2
        ? ''
        : (c.current.cache.cells.get(cellKey(r.r1, Math.max(0, r.c1 - 1)))?.t ?? '');
    const typed = await dialog.prompt(
      i18next.t('office.sheet.names.defineTitle'),
      suggestName(head),
      i18next.t('office.sheet.names.name'),
    );
    if (typed === null) return;
    const name = typed.trim();
    const exists = c.current.names.some(
      (n) => n.name.toLowerCase() === name.toLowerCase() && !n.scope,
    );
    if (exists) {
      const ok = await dialog.confirm(
        i18next.t('office.sheet.names.defineTitle'),
        i18next.t('office.sheet.names.replaceConfirm', { name }),
      );
      if (!ok) return;
    }
    const e = await c.current.tryRun([
      defineNameOp({ name, scope: '', formula: absRef(sheet, r), comment: '' }, exists),
    ]);
    if (e) await dialog.alert(i18next.t('office.sheet.names.defineTitle'), e);
  };

  /** The reference box: a cell or a range or a name; the message of what is wrong, '' when it went there. */
  const goto = async (text: string): Promise<string> => {
    const t = text.trim();
    if (t === '') return '';
    const rect = parseRange(t);
    if (rect) {
      c.current.select({ ar: rect.r1, ac: rect.c1, fr: rect.r2, fc: rect.c2 });
      return '';
    }
    const to = resolveName(c.current.names, c.current.activeRef.current, t);
    if (to === 'unknown') return i18next.t('office.sheet.names.unknown', { name: t });
    if (to === 'not-range') return i18next.t('office.sheet.names.notRange', { name: t });
    if (to.sheet !== c.current.activeRef.current) await c.current.activate(to.sheet);
    c.current.select({ ar: to.rect.r1, ac: to.rect.c1, fr: to.rect.r2, fc: to.rect.c2 });
    return '';
  };

  // ---- validation ----
  const applyValidation = async (d: ValidationDraft): Promise<void> => {
    const sheet = c.current.activeRef.current;
    closeDialog();
    const e = await c.current.tryRun([setValidationOp(sheet, rectOfSel(), d)]);
    if (e) c.current.fail(e);
  };
  const clearValidation = async (): Promise<void> => {
    const sheet = c.current.activeRef.current;
    closeDialog();
    const e = await c.current.tryRun([clearValidationOp(sheet, rectOfSel())]);
    if (e) c.current.fail(e);
  };

  const openList = async (): Promise<void> => {
    const { ar, ac } = c.current.selRef.current;
    if (c.current.readOnly || !c.current.cellDropdown) return;
    try {
      const l = await api.sheet.validationList(sid, c.current.activeRef.current, ar, ac);
      setList({
        sheet: c.current.activeRef.current,
        items: l.items ?? [],
        truncated: !!l.truncated,
        r: ar,
        c: ac,
      });
    } catch (e) {
      c.current.fail(e);
    }
  };
  const pickFromList = async (value: string): Promise<void> => {
    const l = list;
    setList(null);
    c.current.focusGrid();
    if (!l) return;
    await c.current.run([
      { op: 'setCell', sheet: c.current.activeRef.current, row: l.r, col: l.c, value },
    ]);
  };

  // ---- conditional formatting ----
  const addRule = async (rule: CfRule): Promise<void> => {
    const sheet = c.current.activeRef.current;
    closeDialog();
    await c.current.run([addRuleOp(sheet, rectOfSel(), rule)]);
  };

  const clearRules = async (): Promise<void> => {
    const sheet = c.current.activeRef.current;
    const r = rectOfSel();
    try {
      const set = await api.sheet.cfRules(sid, sheet, r);
      // the ids are positions: delete from the last so each one is still where it was
      const ids = (set.rules ?? []).map((x) => x.id).sort((a, b) => b - a);
      if (ids.length === 0) return;
      await c.current.run(ids.map((id) => deleteRuleOp(sheet, id)));
    } catch (e) {
      c.current.fail(e);
    }
  };

  // ---- notes ----
  const noteEdit = (): void => {
    if (c.current.readOnly) return;
    const { ar, ac } = c.current.selRef.current;
    const info = noteAt(ar, ac);
    if (info?.thread) return;
    open({ kind: 'note', r: ar, c: ac, initial: info?.note?.text ?? '' });
  };
  const saveNote = async (r: number, col: number, text: string, exists: boolean): Promise<void> => {
    closeDialog();
    const author = (await ensureAuthor()) ?? '';
    const p = await c.current.run([
      saveNoteOp(c.current.activeRef.current, r, col, text, author, exists),
    ]);
    if (p) {
      noteEpoch.current += 1;
      setNoteTick(noteEpoch.current);
    }
  };
  const runNote = async (op: Op): Promise<void> => {
    const p = await c.current.run([op]);
    if (p) {
      noteEpoch.current += 1;
      setNoteTick(noteEpoch.current);
    }
  };
  const noteDelete = async (): Promise<void> => {
    const { ar, ac } = c.current.selRef.current;
    if (c.current.readOnly || !noteAt(ar, ac)?.note) return;
    await runNote(deleteNoteOp(c.current.activeRef.current, ar, ac));
  };
  const noteToggle = async (): Promise<void> => {
    const { ar, ac } = c.current.selRef.current;
    const info = noteAt(ar, ac);
    if (c.current.readOnly || !info?.note) return;
    await runNote(showNoteOp(c.current.activeRef.current, ar, ac, !info.note.visible));
  };

  /** Circles the cells that break their rule; says so when there are none. */
  const circleInvalid = async (): Promise<void> => {
    try {
      const l = await api.sheet.invalidCells(
        sid,
        c.current.activeRef.current,
        null as unknown as SheetModel.Range,
      );
      if (!l || l.length === 0) {
        setCircleSheet(null);
        setCircleList([]);
        await dialog.alert(
          i18next.t('commands.sheet_circle_invalid'),
          i18next.t('office.sheet.validation.noneInvalid'),
        );
        return;
      }
      setCircleList(l);
      setCircleSheet(c.current.activeRef.current);
    } catch (e) {
      c.current.fail(e);
    }
  };

  const ui = {
    openNames: (startNew = false): void => open({ kind: 'names', startNew }),
    defineNameFromSelection: (): void => void defineFromSelection(),
    openValidation: (): void => open({ kind: 'validation' }),
    circleInvalid: (): void => void circleInvalid(),
    clearCircles: (): void => {
      setCircleSheet(null);
      setCircleList([]);
    },
    openCfRules: (): void => open({ kind: 'cf-rules' }),
    openCfQuick: (quick: QuickKind): void => open({ kind: 'cf-quick', quick }),
    clearRules: (): void => void clearRules(),
    noteEdit,
    noteDelete: (): void => void noteDelete(),
    noteToggle: (): void => void noteToggle(),
    openList: (): void => void openList(),
  };

  /** What the actions ask to know whether they apply now. */
  const state = {
    hasCircles: (): boolean => circlesOn,
    noteHere: (): 'none' | 'note' | 'thread' => {
      const { ar, ac } = c.current.selRef.current;
      const i = noteAt(ar, ac);
      return i?.thread ? 'thread' : i?.note ? 'note' : 'none';
    },
    hasList: (): boolean => c.current.cellDropdown,
  };

  // ---- what is drawn over the grid ----
  const sel = ctx.sel;
  const here = ctx.boxOf({ r1: sel.ar, c1: sel.ac, r2: sel.ar, c2: sel.ac });
  const prompt = ctx.editing ? null : inputPrompt(ctx.detail?.validation);
  const listed =
    list && list.sheet === active && list.r === sel.ar && list.c === sel.ac ? list : null;
  const hovered = hover ? (noteAt(hover.r, hover.c) ?? null) : (noteAt(sel.ar, sel.ac) ?? null);
  const cellBox = (r: number, col: number): Box | null =>
    ctx.boxOf({ r1: r, c1: col, r2: r, c2: col });
  const visibleNotes = notes.filter((n) => n.note?.visible && !n.thread);
  // as in a spreadsheet, the arrow is the one of the cell in front: the engine says which cells have a list
  const arrow = !ctx.editing && !ctx.readOnly && here && ctx.cellDropdown;
  const tooltipFor = hovered ? tipId : undefined;

  const overlays: ReactNode = (
    <>
      <NoteCards visible={visibleNotes} hovered={hovered} boxOf={cellBox} tooltipId={tipId} />
      {prompt && here && !listed && (
        <InputMessage title={prompt.title} message={prompt.message} box={here} id={msgId} />
      )}
      {arrow && here && !listed && (
        <CellArrow
          box={here}
          label={i18next.t('office.sheet.validation.openList')}
          expanded={false}
          onOpen={() => void openList()}
        />
      )}
      {listed && here && (
        <CellList
          box={here}
          items={listed.items}
          truncated={listed.truncated}
          current={ctx.cache.text(listed.r, listed.c)}
          label={i18next.t('office.sheet.validation.list')}
          onPick={(v) => void pickFromList(v)}
          onClose={() => {
            setList(null);
            c.current.focusGrid();
          }}
        />
      )}
    </>
  );

  const dialogs: ReactNode = (
    <>
      {dlg?.kind === 'names' && (
        <NamesDialog
          names={ctx.names}
          sheets={ctx.sheets.filter((s) => !s.veryHidden).map((s) => s.name)}
          active={active}
          selectionRef={absRef(active, selRect(ctx.sel))}
          readOnly={ctx.readOnly}
          startNew={dlg.startNew}
          tryRun={ctx.tryRun}
          onGoto={(n) => {
            closeDialog();
            void goto(n.name);
          }}
          onClose={closeDialog}
        />
      )}
      {dlg?.kind === 'validation' && (
        <ValidationDialog
          initial={ctx.detail?.validation}
          rangeLabel={rangeLabel(selRect(ctx.sel))}
          hasRule={!!ctx.detail?.validation}
          onApply={(d) => void applyValidation(d)}
          onClear={() => void clearValidation()}
          onClose={closeDialog}
        />
      )}
      {dlg?.kind === 'cf-rules' && (
        <CfRulesDialog
          sid={sid}
          sheet={active}
          selection={selRect(ctx.sel)}
          readOnly={ctx.readOnly}
          version={rev}
          tryRun={ctx.tryRun}
          onClose={closeDialog}
        />
      )}
      {dlg?.kind === 'cf-quick' && (
        <CfQuickDialog kind={dlg.quick} onApply={(r) => void addRule(r)} onClose={closeDialog} />
      )}
      {dlg?.kind === 'note' && (
        <NoteDialog
          cellLabel={refOf(dlg.r, dlg.c)}
          // the name that signs it; asked for when the note is saved if the user has none yet
          author={authorName() || i18next.t('office.sheet.notes.authorYou')}
          initial={dlg.initial}
          onApply={(text) => void saveNote(dlg.r, dlg.c, text, !!noteAt(dlg.r, dlg.c)?.note)}
          onClose={closeDialog}
        />
      )}
    </>
  );

  return {
    ui,
    state,
    circles,
    notes,
    goto,
    nameFor: (r: Rect): string | null => nameForRect(ctx.names, active, r),
    setHover: (cell: { r: number; c: number } | null): void =>
      setHover((h) => (h?.r === cell?.r && h?.c === cell?.c ? h : cell)),
    describedBy: prompt ? msgId : tooltipFor,
    overlays,
    dialogs,
  };
}

const rangeLabel = (r: Rect): string =>
  r.r1 === r.r2 && r.c1 === r.c2 ? refOf(r.r1, r.c1) : refOf(r.r1, r.c1) + ':' + refOf(r.r2, r.c2);
