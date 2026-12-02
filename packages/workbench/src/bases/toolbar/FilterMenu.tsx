// The Filter panel of the toolbar of a kanban tab (ADR-0072, M34): a query builder in two sections,
// "All views" (the filters of the file: setBaseFilters) and "This view" (setFilters). The system
// filters of a managed kanban are shown locked. The rows live in filterModel.ts; here is only what is
// shown and when it is written: after a quiet moment for what is typed, at once for the rest.
import { useCallback, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../app/api';
import { Icon } from '../../shell/icons';
import { errorMessage } from '../../util/errors';
import type { BaseColumn, BaseInfo, BaseViewInfo, FilterSpec } from '../types';
import type { BaseState } from '../useBase';
import { whenFree, type Guard } from './controls';
import { ToolbarPopover } from './ToolbarPopover';
import type { PropertyOption } from './model';
import {
  addChild,
  condToExpr,
  newCond,
  newGroup,
  operatorsFor,
  parseFilter,
  propType,
  replaceNode,
  rootSpec,
  specFromYaml,
  specKey,
  takesValue,
  toggleCode,
  userPart,
  withCode,
  withOperator,
  withProp,
  withValue,
  type Cond,
  type Conj,
  type FilterNode,
  type Group,
  type Operator,
  type Typer,
} from './filterModel';

/** Quiet time after the last keystroke in a value before the filters are written. */
export const FILTER_DEBOUNCE_MS = 500;

interface Source {
  base: FilterSpec | null | undefined;
  views: (FilterSpec | null | undefined)[];
}

/** The filters as the file holds them (the core reports them only as short texts). Null: not readable. */
async function readSource(content: string): Promise<Source | null> {
  try {
    // yaml is loaded with the panel, not with the app (bundle budget, ADR-0020)
    const { parse } = await import('yaml');
    const doc = parse(content) as { filters?: unknown; views?: { filters?: unknown }[] } | null;
    const views = Array.isArray(doc?.views) ? doc.views : [];
    return {
      base: specFromYaml(doc?.filters),
      views: views.map((v) => specFromYaml((v as { filters?: unknown } | null)?.filters)),
    };
  } catch {
    return null;
  }
}

/** The file read again when its hash changes (the user's own writes and those from outside). */
function useSource(vaultId: string, path: string, hash: string): Source | 'loading' | 'failed' {
  const [src, setSrc] = useState<{ key: string; source: Source | 'failed' } | null>(null);
  useEffect(() => {
    let live = true;
    void api.vault
      .readNote(vaultId, path)
      .then(async (n) => {
        const source = (await readSource(n.content)) ?? 'failed';
        if (live) setSrc({ key: vaultId + path, source });
      })
      .catch(() => live && setSrc({ key: vaultId + path, source: 'failed' }));
    return () => {
      live = false;
    };
  }, [vaultId, path, hash]);
  // Another base never shows the filters of the last one while its own are read.
  return src && src.key === vaultId + path ? src.source : 'loading';
}

interface MenuProps {
  vaultId: string;
  path: string;
  state: BaseState;
  info: BaseInfo;
  view: BaseViewInfo;
  options: PropertyOption[];
  label: (id: string) => string;
  /** The kinds of the properties of the vault (null while they are asked). */
  schema: Record<string, string> | null;
  readOnly: boolean;
  guard: Guard;
}

/** What the badge counts: the conditions of the user in the file and in the view. */
export function filterCount(info: BaseInfo, view: BaseViewInfo): number {
  return view.filters.length + Math.max(0, view.baseFilters.length - info.systemFilters.length);
}

export function FilterMenu(props: MenuProps) {
  const { vaultId, path, state, info, view, guard } = props;
  const { t } = useTranslation();
  const live = useRef(state);
  useEffect(() => {
    live.current = state;
  });
  const [error, setError] = useState('');
  const viewIndex = state.viewIndex;

  // A write of the panel waits for the one in progress (another control, an earlier edit): each carries
  // the hash the last one left, so none is refused as stale.
  const serial = useCallback(
    async (fn: () => Promise<boolean>): Promise<boolean> => (await whenFree(guard, fn)) ?? false,
    [guard],
  );

  const send = useCallback(
    (run: (expected: string) => Promise<{ hash: string }>): Promise<boolean> =>
      serial(async () => {
        try {
          const res = await run(live.current.hash());
          live.current.track(res.hash);
          setError('');
          await live.current.refresh();
          return true;
        } catch (e) {
          setError(errorMessage(e));
          await live.current.refresh();
          return false;
        }
      }),
    [serial],
  );

  const writeBase = useCallback(
    (spec: FilterSpec) =>
      send((h) => api.bases.updateBase(vaultId, path, { setBaseFilters: spec }, h)),
    [send, vaultId, path],
  );
  const writeView = useCallback(
    (spec: FilterSpec) =>
      send((h) => api.bases.updateView(vaultId, path, viewIndex, { setFilters: spec }, h)),
    [send, vaultId, path, viewIndex],
  );

  const n = filterCount(info, view);
  const detail = useId();
  return (
    <ToolbarPopover
      label={t('bases.toolbar.filter.title')}
      className="bt-filter"
      describedBy={n > 0 ? detail : undefined}
      onOpenChange={() => setError('')}
      trigger={
        <>
          <Icon name="filter" size={16} />
          <span className="bt-btn-text">{t('bases.toolbar.filter.title')}</span>
          {n > 0 && (
            <span className="bt-badge" id={detail}>
              {n}
            </span>
          )}
        </>
      }
    >
      <FilterPanel
        key={viewIndex}
        {...props}
        columns={state.result?.columns ?? []}
        writeBase={writeBase}
        writeView={writeView}
        error={error}
      />
    </ToolbarPopover>
  );
}

interface PanelProps extends MenuProps {
  columns: BaseColumn[];
  writeBase: (spec: FilterSpec) => Promise<boolean>;
  writeView: (spec: FilterSpec) => Promise<boolean>;
  error: string;
}

function FilterPanel({
  vaultId,
  path,
  state,
  info,
  options,
  schema,
  columns,
  readOnly,
  writeBase,
  writeView,
  error,
}: PanelProps) {
  const { t } = useTranslation();
  const source = useSource(vaultId, path, info.hash);
  const viewIndex = state.viewIndex;
  const typeOf: Typer = useCallback((p) => propType(p, schema ?? {}, columns), [schema, columns]);
  const props: PropertyOption[] = [
    { id: 'file', label: t('bases.toolbar.filter.entityFile') },
    ...options,
  ];
  if (schema === null || source === 'loading')
    return <p className="bt-note muted">{t('bases.toolbar.filter.loading')}</p>;
  if (source === 'failed')
    return <p className="bt-note muted">{t('bases.toolbar.filter.unreadable')}</p>;
  return (
    <div className="bt-step bt-filters">
      <FilterSection
        key="base"
        title={t('bases.toolbar.filter.allViews')}
        spec={source.base}
        skip={info.managed ? info.systemFilters.length : 0}
        locked={info.managed ? info.systemFilters : []}
        readOnly={readOnly}
        typeOf={typeOf}
        props={props}
        write={writeBase}
      />
      <FilterSection
        key="view"
        title={t('bases.toolbar.filter.thisView')}
        spec={source.views[viewIndex]}
        skip={0}
        locked={[]}
        readOnly={readOnly}
        typeOf={typeOf}
        props={props}
        write={writeView}
      />
      {error && (
        <p className="bt-filter-error" role="alert">
          {error}
        </p>
      )}
    </div>
  );
}

interface SectionProps {
  title: string;
  /** The filters in the file; null when they have a shape the builder cannot show. */
  spec: FilterSpec | null | undefined;
  /** How many leading conditions belong to the core (the system filters). */
  skip: number;
  locked: readonly string[];
  readOnly: boolean;
  typeOf: Typer;
  props: PropertyOption[];
  write: (spec: FilterSpec) => Promise<boolean>;
}

function FilterSection(p: SectionProps) {
  const { t } = useTranslation();
  return (
    <section className="bt-fsec" aria-label={p.title}>
      <h4 className="bt-fhead">{p.title}</h4>
      {p.locked.length > 0 && (
        <ul className="bt-flocked" aria-label={t('bases.toolbar.filter.systemFilters')}>
          {p.locked.map((text) => (
            <li
              key={text}
              className="bt-frow locked"
              aria-disabled="true"
              title={t('bases.toolbar.filter.locked')}
            >
              <Icon name="lock" size={16} />
              <code className="bt-fcode">{text}</code>
            </li>
          ))}
        </ul>
      )}
      {p.spec === null ? (
        <p className="bt-note muted">{t('bases.toolbar.filter.unreadable')}</p>
      ) : (
        <FilterTree {...p} spec={p.spec} />
      )}
    </section>
  );
}

/** What the editing of one tree needs from its section. */
interface Ctx {
  typeOf: Typer;
  props: PropertyOption[];
  readOnly: boolean;
  /** Changes the tree; the write follows after delay ms. */
  edit: (fn: (root: Group) => Group, delay: number) => void;
  /** Writes what is pending now. */
  flush: () => void;
}

function FilterTree({
  spec,
  skip,
  readOnly,
  typeOf,
  props,
  write,
}: SectionProps & { spec: FilterSpec | undefined }) {
  const user = userPart(spec, skip);
  const [draft, setDraft] = useState<Group>(() => parseFilter(user, typeOf));
  const draftRef = useRef(draft);
  // What the file holds, as the builder would write it: the draft is written only when it differs.
  const written = useRef(specKey(draft));
  const pending = useRef(false);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const latest = useRef({ write, typeOf });
  useEffect(() => {
    latest.current = { write, typeOf };
  });

  const flush = useCallback(() => {
    clearTimeout(timer.current);
    timer.current = undefined;
    if (!pending.current) return;
    const root = draftRef.current;
    const key = specKey(root);
    if (key === written.current) {
      pending.current = false;
      return;
    }
    void latest.current.write(rootSpec(root)).then((ok) => {
      if (ok) written.current = key;
      // A later edit has its own write; only the last one ends the wait.
      if (draftRef.current === root) pending.current = false;
    });
  }, []);

  const edit = useCallback(
    (fn: (root: Group) => Group, delay: number) => {
      const next = fn(draftRef.current);
      draftRef.current = next;
      setDraft(next);
      pending.current = true;
      clearTimeout(timer.current);
      timer.current = setTimeout(flush, delay);
    },
    [flush],
  );

  // The file changed (another device, the YAML editor): the rows follow it, unless the user has edits
  // that are not written yet.
  const userKey = JSON.stringify(user ?? null);
  useEffect(() => {
    if (pending.current) return;
    const fromFile = parseFilter(user, latest.current.typeOf);
    const key = specKey(fromFile);
    written.current = key;
    if (key !== specKey(draftRef.current)) {
      draftRef.current = fromFile;
      setDraft(fromFile);
    }
    // user is read through userKey: a new object with the same content is not a change.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [userKey]);

  // Closing the panel writes what is typed and not written yet.
  useEffect(() => () => flush(), [flush]);

  const ctx: Ctx = { typeOf, props, readOnly, edit, flush };
  return <GroupEditor group={draft} nested={false} ctx={ctx} />;
}

const CONJ: readonly Conj[] = ['and', 'or', 'not'];

function GroupEditor({ group, nested, ctx }: { group: Group; nested: boolean; ctx: Ctx }) {
  const { t } = useTranslation();
  return (
    <div
      className={nested ? 'bt-fgroup nested' : 'bt-fgroup'}
      role="group"
      aria-label={t('bases.toolbar.filter.group')}
    >
      <div className="bt-frow head">
        <select
          className="bt-select"
          aria-label={t('bases.toolbar.filter.conjunction')}
          value={group.op}
          disabled={ctx.readOnly}
          onChange={(e) =>
            ctx.edit(
              (root) => replaceNode(root, group.id, { ...group, op: e.target.value as Conj }),
              0,
            )
          }
        >
          {CONJ.map((c) => (
            <option key={c} value={c}>
              {t('bases.toolbar.filter.conj_' + c)}
            </option>
          ))}
        </select>
        {nested && (
          <button
            type="button"
            className="bt-icon-btn"
            aria-label={t('bases.toolbar.filter.removeGroup')}
            title={t('bases.toolbar.filter.removeGroup')}
            disabled={ctx.readOnly}
            onClick={() => ctx.edit((root) => replaceNode(root, group.id, null), 0)}
          >
            <Icon name="close" size={16} />
          </button>
        )}
      </div>
      {group.children.map((c) =>
        c.kind === 'group' ? (
          <GroupEditor key={c.id} group={c} nested ctx={ctx} />
        ) : (
          <Row key={c.id} node={c} ctx={ctx} />
        ),
      )}
      <div className="bt-frow">
        <button
          type="button"
          className="bt-add"
          disabled={ctx.readOnly}
          onClick={() => ctx.edit((root) => addChild(root, group.id, newCond()), 0)}
        >
          <Icon name="plus" size={16} />
          {t('bases.toolbar.filter.addFilter')}
        </button>
        <button
          type="button"
          className="bt-add"
          disabled={ctx.readOnly}
          onClick={() => ctx.edit((root) => addChild(root, group.id, newGroup()), 0)}
        >
          <Icon name="plus" size={16} />
          {t('bases.toolbar.filter.addGroup')}
        </button>
      </div>
    </div>
  );
}

/** Delay of the write of a value being typed; the other edits are written at once. */
const TYPING = FILTER_DEBOUNCE_MS;

function Row({ node, ctx }: { node: Exclude<FilterNode, Group>; ctx: Ctx }) {
  const { t } = useTranslation();
  const set = (next: Cond | typeof node, delay: number): void =>
    ctx.edit((root) => replaceNode(root, node.id, next), delay);
  const toggle = (
    <button
      type="button"
      className="bt-icon-btn"
      aria-pressed={node.kind === 'code'}
      aria-label={t(
        node.kind === 'code' ? 'bases.toolbar.filter.asRow' : 'bases.toolbar.filter.asCode',
      )}
      title={t(node.kind === 'code' ? 'bases.toolbar.filter.asRow' : 'bases.toolbar.filter.asCode')}
      disabled={ctx.readOnly}
      onClick={() => set(toggleCode(node, ctx.typeOf), 0)}
    >
      <Icon name="code" size={16} />
    </button>
  );
  const remove = (
    <button
      type="button"
      className="bt-icon-btn"
      aria-label={t('bases.toolbar.filter.removeRow')}
      title={t('bases.toolbar.filter.removeRow')}
      disabled={ctx.readOnly}
      onClick={() => ctx.edit((root) => replaceNode(root, node.id, null), 0)}
    >
      <Icon name="close" size={16} />
    </button>
  );
  const enter = (e: React.KeyboardEvent): void => {
    if (e.key !== 'Enter') return;
    e.preventDefault();
    ctx.flush();
  };

  if (node.kind === 'code')
    return (
      <div className="bt-frow">
        <input
          type="text"
          className="bt-input bt-fcode"
          aria-label={t('bases.toolbar.filter.expression')}
          placeholder={t('bases.toolbar.filter.noValue')}
          value={node.src}
          spellCheck={false}
          autoComplete="off"
          disabled={ctx.readOnly}
          onChange={(e) => set(withCode(node, e.target.value), TYPING)}
          onKeyDown={enter}
        />
        {toggle}
        {remove}
      </div>
    );

  const c = node;
  const ops = operatorsFor(c.ptype);
  const opList: readonly Operator[] = ops.includes(c.op) ? ops : [c.op, ...ops];
  const known = ctx.props.some((o) => o.id === c.prop);
  const props = known ? ctx.props : [...ctx.props, { id: c.prop, label: c.prop }];
  const invalid = takesValue(c.op) && c.value.trim() !== '' && condToExpr(c) === null;
  return (
    <div className="bt-frow">
      <select
        className="bt-select"
        aria-label={t('bases.toolbar.filter.property')}
        value={c.prop}
        disabled={ctx.readOnly}
        onChange={(e) => set(withProp(c, e.target.value, ctx.typeOf(e.target.value)), 0)}
      >
        {props.map((o) => (
          <option key={o.id} value={o.id}>
            {o.label}
          </option>
        ))}
      </select>
      <select
        className="bt-select"
        aria-label={t('bases.toolbar.filter.operator')}
        value={c.op}
        disabled={ctx.readOnly}
        onChange={(e) => set(withOperator(c, e.target.value as Operator), 0)}
      >
        {opList.map((o) => (
          <option key={o} value={o}>
            {t('bases.toolbar.filter.op.' + o)}
          </option>
        ))}
      </select>
      {takesValue(c.op) &&
        (c.ptype === 'checkbox' ? (
          <select
            className="bt-select"
            aria-label={t('bases.toolbar.filter.value')}
            value={c.value}
            disabled={ctx.readOnly}
            onChange={(e) => set(withValue(c, e.target.value), 0)}
          >
            <option value="" disabled>
              {t('bases.toolbar.filter.noValue')}
            </option>
            <option value="true">{t('bases.toolbar.filter.true')}</option>
            <option value="false">{t('bases.toolbar.filter.false')}</option>
          </select>
        ) : (
          <input
            type={c.ptype === 'date' ? 'date' : 'text'}
            inputMode={c.ptype === 'number' ? 'decimal' : undefined}
            className="bt-input bt-fvalue"
            aria-label={t('bases.toolbar.filter.value')}
            aria-invalid={invalid || undefined}
            title={invalid ? t('bases.toolbar.filter.badValue') : undefined}
            placeholder={t('bases.toolbar.filter.noValue')}
            value={c.value}
            spellCheck={false}
            autoComplete="off"
            disabled={ctx.readOnly}
            onChange={(e) => set(withValue(c, e.target.value), TYPING)}
            onKeyDown={enter}
          />
        ))}
      {toggle}
      {remove}
    </div>
  );
}
