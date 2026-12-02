// The controls of the toolbar of a kanban tab: view, sort, group and search (ADR-0072, M34).
import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Icon, type IconName } from '../../shell/icons';
import type { BaseInfo, BaseViewInfo, SortSpec, ViewType } from '../types';
import type { BaseState } from '../useBase';
import { SearchableList } from './SearchableList';
import { ToolbarPopover, usePopoverClose } from './ToolbarPopover';
import {
  LAYOUTS,
  addSortRule,
  isLayout,
  removeSortRule,
  setSortDirection,
  setSortProperty,
  viewAfterRemoval,
  type PropertyOption,
} from './model';

export const LAYOUT_ICON: Record<ViewType, IconName> = {
  table: 'table',
  cards: 'grid',
  list: 'list',
  kanban: 'kanban',
};

const layoutIcon = (type: string): IconName => (isLayout(type) ? LAYOUT_ICON[type] : 'table');

/** Runs one edit at a time: a second one while the first is written would carry a stale hash. */
export type Guard = (fn: () => Promise<unknown>) => Promise<void>;

/**
 * Runs an edit as soon as none is in progress, instead of dropping it like a bare guard does: what the
 * user did while the last write was reloading is not lost. Gives up after a few seconds.
 */
export async function whenFree<T>(guard: Guard, fn: () => Promise<T>): Promise<T | undefined> {
  let result: T | undefined;
  let ran = false;
  for (let i = 0; i < 100 && !ran; i++) {
    await guard(async () => {
      ran = true;
      result = await fn();
    });
    // The base that was just written is shown again before the next edit reads it.
    if (!ran) await new Promise((r) => setTimeout(r, 30));
  }
  return result;
}

export type ViewStep = { k: 'list' } | { k: 'config'; index: number } | { k: 'add' };

interface ViewMenuProps {
  state: BaseState;
  info: BaseInfo;
  readOnly: boolean;
  guard: Guard;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  step: ViewStep;
  setStep: (s: ViewStep) => void;
}

/** The views of the file, the panel of one of them (name, layout) and "add a view". */
export function ViewMenu(props: ViewMenuProps) {
  const { t } = useTranslation();
  const { state, info, open, onOpenChange } = props;
  const current = info.views[state.viewIndex];
  return (
    <ToolbarPopover
      label={t('bases.toolbar.view')}
      className="bt-view"
      open={open}
      onOpenChange={onOpenChange}
      trigger={
        <>
          <Icon name={layoutIcon(current?.type ?? 'table')} size={16} />
          <span className="bt-btn-text">{current?.name ?? t('bases.toolbar.view')}</span>
          <Icon name="chevronDown" size={16} />
        </>
      }
    >
      <ViewPanel {...props} />
    </ToolbarPopover>
  );
}

function ViewPanel({ state, info, readOnly, guard, step, setStep }: ViewMenuProps) {
  const { t } = useTranslation();
  const close = usePopoverClose();
  const layoutName = (type: string): string =>
    isLayout(type) ? t(`bases.toolbar.layout_${type}`) : type;
  const configured = step.k === 'config' ? info.views[step.index] : undefined;
  if (step.k === 'add')
    return (
      <div className="bt-step">
        <StepHead title={t('bases.toolbar.addView')} onBack={() => setStep({ k: 'list' })} />
        <SearchableList
          label={t('bases.toolbar.layout')}
          items={LAYOUTS.map((l) => ({ id: l, label: layoutName(l) }))}
          onCancel={() => setStep({ k: 'list' })}
          onPick={(it) =>
            void whenFree(guard, async () => {
              const ok = await state.patchBase(
                { addView: { type: it.id, name: it.label } },
                info.views.length,
              );
              if (ok) close();
              else setStep({ k: 'list' });
            })
          }
        />
      </div>
    );
  if (step.k === 'config' && configured)
    return (
      <ViewConfig
        key={`${step.index}:${configured.name}`}
        state={state}
        info={info}
        view={configured}
        index={step.index}
        readOnly={readOnly}
        guard={guard}
        layoutName={layoutName}
        onBack={() => setStep({ k: 'list' })}
      />
    );
  return (
    <div className="bt-step">
      <ul className="bt-views" aria-label={t('bases.toolbar.views')}>
        {info.views.map((v, i) => (
          <li key={i} className="bt-view-row">
            <button
              type="button"
              className="bt-view-pick"
              aria-current={i === state.viewIndex ? 'true' : undefined}
              onClick={() => {
                state.selectView(i);
                close();
              }}
            >
              <Icon name={layoutIcon(v.type)} size={16} />
              <span className="bt-btn-text">{v.name}</span>
              {i === state.viewIndex && <Icon name="check" size={16} />}
            </button>
            <button
              type="button"
              className="bt-icon-btn"
              aria-label={t('bases.toolbar.configureView', { name: v.name })}
              title={t('bases.toolbar.configureView', { name: v.name })}
              onClick={() => setStep({ k: 'config', index: i })}
            >
              <Icon name="chevronRight" size={16} />
            </button>
          </li>
        ))}
      </ul>
      <button
        type="button"
        className="bt-add"
        disabled={readOnly}
        onClick={() => setStep({ k: 'add' })}
      >
        <Icon name="plus" size={16} />
        {t('bases.toolbar.addView')}
      </button>
    </div>
  );
}

/** The head of a step of a panel: back, and what the step is about. */
export function StepHead({ title, onBack }: { title: string; onBack: () => void }) {
  const { t } = useTranslation();
  return (
    <div className="bt-step-head">
      <button
        type="button"
        className="bt-icon-btn"
        aria-label={t('bases.toolbar.back')}
        title={t('bases.toolbar.back')}
        onClick={onBack}
      >
        <Icon name="back" size={16} />
      </button>
      <strong>{title}</strong>
    </div>
  );
}

interface ViewConfigProps {
  state: BaseState;
  info: BaseInfo;
  view: BaseViewInfo;
  index: number;
  readOnly: boolean;
  guard: Guard;
  layoutName: (type: string) => string;
  onBack: () => void;
}

/** "Configure view": the name and the layout of one view, plus duplicate and remove. */
function ViewConfig({
  state,
  info,
  view,
  index,
  readOnly,
  guard,
  layoutName,
  onBack,
}: ViewConfigProps) {
  const { t } = useTranslation();
  const [name, setName] = useState(view.name);
  const commit = (): void => {
    const next = name.trim();
    if (readOnly || !next || next === view.name) {
      setName(view.name);
      return;
    }
    void whenFree(guard, () => state.patchView({ renameView: next }, index));
  };
  return (
    <div className="bt-step">
      <StepHead title={t('bases.toolbar.configure')} onBack={onBack} />
      <label className="bt-field">
        <span>{t('bases.toolbar.viewName')}</span>
        <input
          type="text"
          className="bt-input"
          value={name}
          disabled={readOnly}
          data-autofocus
          onChange={(e) => setName(e.target.value)}
          onBlur={commit}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault();
              commit();
            }
          }}
        />
      </label>
      <div className="bt-field" role="radiogroup" aria-label={t('bases.toolbar.layout')}>
        <span>{t('bases.toolbar.layout')}</span>
        <div className="bt-segmented">
          {LAYOUTS.map((l) => (
            <button
              key={l}
              type="button"
              role="radio"
              aria-checked={view.type === l}
              className="bt-seg"
              disabled={readOnly}
              onClick={() => {
                if (view.type !== l)
                  void whenFree(guard, () => state.patchView({ setType: l }, index));
              }}
            >
              <Icon name={LAYOUT_ICON[l]} size={16} />
              {layoutName(l)}
            </button>
          ))}
        </div>
      </div>
      <div className="bt-row">
        <button
          type="button"
          className="bt-add"
          disabled={readOnly}
          onClick={() =>
            void whenFree(guard, async () => {
              await state.patchBase({ duplicateView: index }, index + 1);
              onBack();
            })
          }
        >
          {t('bases.toolbar.duplicateView')}
        </button>
        <button
          type="button"
          className="bt-add danger"
          disabled={readOnly || info.views.length < 2}
          onClick={() =>
            void whenFree(guard, async () => {
              const next = viewAfterRemoval(state.viewIndex, index, info.views.length);
              if (await state.patchBase({ removeView: index }, next)) onBack();
            })
          }
        >
          <Icon name="delete" size={16} />
          {t('bases.toolbar.removeView')}
        </button>
      </div>
    </div>
  );
}

interface SortMenuProps {
  state: BaseState;
  view: BaseViewInfo;
  options: PropertyOption[];
  label: (id: string) => string;
  readOnly: boolean;
  guard: Guard;
}

/** The sort rules of the view: property and direction per rule, from the first to the last. */
export function SortMenu({ state, view, options, label, readOnly, guard }: SortMenuProps) {
  const { t } = useTranslation();
  // Which property is being chosen: the one of a rule, or the new rule's.
  const [pick, setPick] = useState<number | 'new' | null>(null);
  const rules = view.sort;
  const detail = useId();
  const write = (next: SortSpec[]): Promise<void> =>
    whenFree(guard, () => state.patchView({ sort: next })).then(() => undefined);
  return (
    <ToolbarPopover
      label={t('bases.toolbar.sort')}
      className="bt-sort"
      describedBy={rules.length > 0 ? detail : undefined}
      onOpenChange={() => setPick(null)}
      trigger={
        <>
          <Icon name="sortUp" size={16} />
          <span className="bt-btn-text">{t('bases.toolbar.sort')}</span>
          {rules.length > 0 && (
            <span className="bt-badge" id={detail}>
              {rules.length}
            </span>
          )}
        </>
      }
    >
      {pick !== null ? (
        <div className="bt-step">
          <StepHead title={t('bases.toolbar.property')} onBack={() => setPick(null)} />
          <SearchableList
            label={t('bases.toolbar.property')}
            items={options}
            selectedId={typeof pick === 'number' ? rules[pick]?.property : undefined}
            onCancel={() => setPick(null)}
            onPick={(it) => {
              const next =
                pick === 'new' ? addSortRule(rules, it.id) : setSortProperty(rules, pick, it.id);
              setPick(null);
              void write(next);
            }}
          />
        </div>
      ) : (
        <div className="bt-step">
          {rules.length === 0 && <p className="bt-note muted">{t('bases.toolbar.sortNone')}</p>}
          {rules.map((r, i) => (
            <div className="bt-rule" key={`${r.property}:${i}`}>
              <button
                type="button"
                className="bt-chip"
                disabled={readOnly}
                aria-label={`${t('bases.toolbar.property')}: ${label(r.property)}`}
                onClick={() => setPick(i)}
              >
                {label(r.property)}
              </button>
              <select
                className="bt-select"
                aria-label={t('bases.toolbar.direction')}
                value={r.direction}
                disabled={readOnly}
                onChange={(e) =>
                  void write(setSortDirection(rules, i, e.target.value as SortSpec['direction']))
                }
              >
                <option value="ASC">{t('bases.toolbar.asc')}</option>
                <option value="DESC">{t('bases.toolbar.desc')}</option>
              </select>
              <button
                type="button"
                className="bt-icon-btn"
                aria-label={t('bases.toolbar.removeRule', { name: label(r.property) })}
                title={t('bases.toolbar.removeRule', { name: label(r.property) })}
                disabled={readOnly}
                onClick={() => void write(removeSortRule(rules, i))}
              >
                <Icon name="delete" size={16} />
              </button>
            </div>
          ))}
          <button
            type="button"
            className="bt-add"
            disabled={readOnly}
            onClick={() => setPick('new')}
          >
            <Icon name="plus" size={16} />
            {t('bases.toolbar.sortAdd')}
          </button>
        </div>
      )}
    </ToolbarPopover>
  );
}

/** The property the rows are grouped by (the columns of a kanban), its direction, and removing it. */
export function GroupMenu({ state, view, options, label, readOnly, guard }: SortMenuProps) {
  const { t } = useTranslation();
  const [choosing, setChoosing] = useState(false);
  const group = view.groupBy;
  const detail = useId();
  const pickList = !group || choosing;
  return (
    <ToolbarPopover
      label={t('bases.toolbar.group')}
      className="bt-group"
      describedBy={group ? detail : undefined}
      onOpenChange={() => setChoosing(false)}
      trigger={
        <>
          <Icon name="group" size={16} />
          <span className="bt-btn-text">{t('bases.toolbar.group')}</span>
          {group && (
            <span className="bt-btn-sub muted" id={detail}>
              {label(group.property)}
            </span>
          )}
        </>
      }
    >
      {pickList ? (
        <div className="bt-step">
          {group && (
            <StepHead title={t('bases.toolbar.property')} onBack={() => setChoosing(false)} />
          )}
          <SearchableList
            label={t('bases.toolbar.property')}
            items={options}
            selectedId={group?.property}
            onCancel={group ? () => setChoosing(false) : undefined}
            onPick={(it) => {
              setChoosing(false);
              if (readOnly) return;
              void whenFree(guard, () =>
                state.patchView({
                  groupBy: { property: it.id, direction: group?.direction ?? 'ASC' },
                }),
              );
            }}
          />
        </div>
      ) : (
        <div className="bt-step">
          <div className="bt-rule">
            <button
              type="button"
              className="bt-chip"
              disabled={readOnly}
              aria-label={`${t('bases.toolbar.property')}: ${label(group.property)}`}
              onClick={() => setChoosing(true)}
            >
              {label(group.property)}
            </button>
            <select
              className="bt-select"
              aria-label={t('bases.toolbar.direction')}
              value={group.direction}
              disabled={readOnly}
              onChange={(e) =>
                void whenFree(guard, () =>
                  state.patchView({
                    groupBy: {
                      property: group.property,
                      direction: e.target.value as SortSpec['direction'],
                    },
                  }),
                )
              }
            >
              <option value="ASC">{t('bases.toolbar.asc')}</option>
              <option value="DESC">{t('bases.toolbar.desc')}</option>
            </select>
            <button
              type="button"
              className="bt-icon-btn"
              aria-label={t('bases.toolbar.removeGroup')}
              title={t('bases.toolbar.removeGroup')}
              disabled={readOnly}
              onClick={() => void whenFree(guard, () => state.patchView({ clearGroupBy: true }))}
            >
              <Icon name="delete" size={16} />
            </button>
          </div>
        </div>
      )}
    </ToolbarPopover>
  );
}

/** Quiet time after the last keystroke before the rows are searched. */
export const SEARCH_DEBOUNCE_MS = 200;

/**
 * The search field: a button that expands into a field. What is typed restricts the rows (a full-text
 * search in the core) after a quiet moment; Escape empties it, and a second one folds it.
 */
export function SearchField({
  setQuery,
  focusRequest,
}: {
  setQuery: (q: string) => void;
  /** Incremented by the command that asks for the field. */
  focusRequest: number;
}) {
  const { t } = useTranslation();
  const [text, setText] = useState('');
  const [open, setOpen] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const refocus = useRef(false);
  const send = useRef(setQuery);
  useEffect(() => {
    send.current = setQuery;
  });

  // The search follows the typing after a quiet moment; the timer is dropped with the field.
  useEffect(() => {
    const timer = setTimeout(() => send.current(text), SEARCH_DEBOUNCE_MS);
    return () => clearTimeout(timer);
  }, [text]);

  // Asked from a command (the counter went up): expand. The field takes the focus once it is there.
  const [seen, setSeen] = useState(focusRequest);
  if (focusRequest !== seen) {
    setSeen(focusRequest);
    setOpen(true);
  }
  useEffect(() => {
    if (open) input.current?.focus();
    else if (refocus.current) {
      refocus.current = false;
      button.current?.focus();
    }
  }, [open, focusRequest]);

  if (!open && !text)
    return (
      <button
        ref={button}
        type="button"
        className="bt-btn"
        aria-label={t('bases.toolbar.search')}
        title={t('bases.toolbar.search')}
        onClick={() => setOpen(true)}
      >
        <Icon name="search" size={16} />
      </button>
    );
  return (
    <div className="bt-search" role="search">
      <Icon name="search" size={16} />
      <input
        ref={input}
        type="search"
        className="bt-search-input"
        aria-label={t('bases.toolbar.search')}
        placeholder={t('bases.toolbar.searchPlaceholder')}
        value={text}
        autoComplete="off"
        spellCheck={false}
        onChange={(e) => setText(e.target.value)}
        onBlur={() => {
          if (!text) setOpen(false);
        }}
        onKeyDown={(e) => {
          if (e.key !== 'Escape') return;
          e.preventDefault();
          e.stopPropagation();
          if (text) {
            setText('');
            send.current(''); // the empty search shows every row at once
          } else {
            refocus.current = true;
            setOpen(false);
          }
        }}
      />
    </div>
  );
}
