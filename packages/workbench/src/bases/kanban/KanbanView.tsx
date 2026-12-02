// The kanban view of a base (ADR-0072): one column per value of the group property, one card per note.
// Moving a card writes the note's frontmatter (status and date of the change, or position) in one
// hash-guarded write; a note changed meanwhile is not overwritten.
import { useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useAppStore } from '../../state/store';
import { DRAG_CARD } from '../../util/dragTypes';
import type { BaseState } from '../useBase';
import type { BaseResult } from '../types';
import { KanbanCard } from './KanbanCard';
import {
  buildBoard,
  moveProps,
  positionAt,
  writableGroup,
  type Card,
  type Lane,
  type Priority,
} from './model';
import './kanban.css';

const PRIORITY_FILTERS: readonly Priority[] = ['high', 'medium', 'low'];
/** The React key of the column of the notes without a value. */
const NO_STATUS_KEY = '__no-status__';

/** Where a dragged card would land: a column and the index before which it goes. */
interface DropAt {
  lane: string | null;
  index: number;
}

export function KanbanView({ state, readOnly }: { state: BaseState; readOnly: boolean }) {
  const { t } = useTranslation();
  const res = state.result as BaseResult;
  const opts = res.kanban!;
  // "Now" is taken with each result, so the ages and due dates follow every refresh.
  // With sort rules in the view the engine's order stands, so the cards cannot be placed by hand.
  const sorted = (state.info?.views[state.viewIndex]?.sort.length ?? 0) > 0;
  const { now, lanes } = useMemo(() => {
    const at = new Date();
    return { now: at, lanes: buildBoard(res, at, sorted) };
  }, [res, sorted]);
  const [filter, setFilter] = useState<ReadonlySet<Priority>>(new Set());
  const [drop, setDrop] = useState<DropAt | null>(null);
  const dragged = useRef<{ card: Card; lane: string | null } | null>(null);
  const groupBy = res.groupBy ?? 'status';

  const visible = (c: Card): boolean =>
    filter.size === 0 || (c.priority !== null && filter.has(c.priority));

  const open = (c: Card): void => useAppStore.getState().openNote(c.path, { newTab: true });

  const move = (card: Card, from: string | null, to: Lane, index: number): void => {
    const others = to.cards.filter((c) => c.path !== card.path);
    const changedLane = from !== to.key;
    // A lane of a file property (folder, extension…) or of a formula cannot be written to a note.
    if (changedLane && !writableGroup(res.groupBy)) return;
    // Dropped where it already was: nothing to write.
    const oldIndex = to.cards.findIndex((c) => c.path === card.path);
    if (!changedLane && (sorted || oldIndex === index || oldIndex + 1 === index)) return;
    const at = !changedLane && oldIndex >= 0 && oldIndex < index ? index - 1 : index;
    const position = opts.order && !sorted ? positionAt(others, Math.min(at, others.length)) : null;
    const props = moveProps(opts, groupBy, to.key, changedLane, position, new Date());
    if (Object.keys(props).length) void state.setProps(card.path, card.hash, props);
  };

  const laneIndexAt = (laneEl: HTMLElement, y: number): number => {
    const cards = [...laneEl.querySelectorAll<HTMLElement>('.kanban-card')];
    const i = cards.findIndex((el) => {
      const r = el.getBoundingClientRect();
      return y < r.top + r.height / 2;
    });
    return i < 0 ? cards.length : i;
  };

  return (
    <div className="kanban">
      <div className="kanban-toolbar" role="group" aria-label={t('bases.kanban.filter')}>
        <button type="button" aria-pressed={filter.size === 0} onClick={() => setFilter(new Set())}>
          {t('bases.kanban.all')}
        </button>
        {PRIORITY_FILTERS.map((p) => (
          <button
            key={p}
            type="button"
            className={`p-${p}`}
            aria-pressed={filter.has(p)}
            onClick={() =>
              setFilter((f) => {
                const next = new Set(f);
                if (next.has(p)) next.delete(p);
                else next.add(p);
                return next;
              })
            }
          >
            {t(`bases.kanban.priority_${p}`)}
          </button>
        ))}
        {sorted && (
          <span className="kanban-toolbar__note muted small" role="note">
            {t('bases.kanban.sortedNote')}
          </span>
        )}
      </div>
      <div className="kanban-board">
        {lanes.map((lane, li) => {
          const title = lane.key ?? t('bases.kanban.noStatus');
          const cards = lane.cards.filter(visible);
          const dropHere = drop !== null && drop.lane === lane.key;
          return (
            <section
              key={lane.key ?? NO_STATUS_KEY}
              className={`kanban-lane${dropHere ? ' drop' : ''}${lane.done ? ' done' : ''}`}
              aria-label={title}
            >
              <header className="kanban-lane__head">
                <span className="kanban-lane__title">{title}</span>
                <span className="kanban-lane__count">{cards.length}</span>
              </header>
              <div
                className="kanban-lane__cards"
                role="list"
                aria-label={title}
                onDragOver={(e) => {
                  if (readOnly || !e.dataTransfer.types.includes(DRAG_CARD)) return;
                  e.preventDefault();
                  e.dataTransfer.dropEffect = 'move';
                  // No insertion mark while the sort rules decide the order inside the column.
                  const index = sorted ? -1 : laneIndexAt(e.currentTarget, e.clientY);
                  setDrop((d) =>
                    d && d.lane === lane.key && d.index === index ? d : { lane: lane.key, index },
                  );
                }}
                onDragLeave={(e) => {
                  if (e.relatedTarget instanceof Node && e.currentTarget.contains(e.relatedTarget))
                    return;
                  setDrop(null);
                }}
                onDrop={(e) => {
                  e.preventDefault();
                  const d = dragged.current;
                  const index = laneIndexAt(e.currentTarget, e.clientY);
                  setDrop(null);
                  dragged.current = null;
                  if (!d) return;
                  // The index counts the visible cards: map it onto the lane's full list.
                  const before = cards[index];
                  const full = before ? lane.cards.indexOf(before) : lane.cards.length;
                  move(d.card, d.lane, lane, full);
                }}
              >
                {cards.map((card, i) => (
                  <div key={card.path} className="kanban-slot">
                    {dropHere && drop.index === i && (
                      <div className="kanban-insert" aria-hidden="true" />
                    )}
                    <KanbanCard
                      card={card}
                      now={now}
                      warnDays={opts.dueWarnDays}
                      readOnly={readOnly}
                      onOpen={() => open(card)}
                      onPriority={(next) =>
                        void state.setProps(card.path, card.hash, {
                          [opts.priority.replace(/^note\./, '')]: next,
                        })
                      }
                      onProgress={(value) =>
                        state.setProps(card.path, card.hash, {
                          [opts.progress.replace(/^note\./, '')]: value,
                        })
                      }
                      onKeyMove={(delta) => {
                        const target = lanes[li + delta];
                        if (target) move(card, lane.key, target, 0);
                      }}
                      dragProps={{
                        onDragStart: (e) => {
                          dragged.current = { card, lane: lane.key };
                          e.dataTransfer.setData(DRAG_CARD, card.path);
                          e.dataTransfer.effectAllowed = 'move';
                        },
                        onDragEnd: () => {
                          dragged.current = null;
                          setDrop(null);
                        },
                      }}
                    />
                  </div>
                ))}
                {dropHere && drop.index >= cards.length && (
                  <div className="kanban-insert" aria-hidden="true" />
                )}
                {lane.hidden > 0 && (
                  <p className="kanban-lane__hidden muted small">
                    {t('bases.kanban.hiddenDone', {
                      count: lane.hidden,
                      days: opts.doneCutoffDays,
                    })}
                  </p>
                )}
              </div>
            </section>
          );
        })}
      </div>
    </div>
  );
}
