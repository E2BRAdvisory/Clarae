// A card of the kanban view (ADR-0072): the priority chevron (top left, a click cycles it), the title (the
// first H1 of the note; a click on the card opens it in a new tab), the aging ring (top right), the due
// badge, the meta chips and the progress slider with the pill of the estimate. No body of the note.
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  aging,
  ageOf,
  dayOf,
  estimateOf,
  isoDay,
  nextPriority,
  type Card,
  type Priority,
} from './model';

/** Quiet time after the last key press on the slider before the progress is written. */
export const PROGRESS_WRITE_MS = 400;

function Chevron({ priority }: { priority: Priority | null }) {
  // One chevron for medium and low, two for high; a dashed one when there is no priority.
  const up = (y: number) => `M3 ${y + 5} L8 ${y} L13 ${y + 5}`;
  return (
    <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true" focusable="false">
      {priority === 'high' ? (
        <>
          <path d={up(3)} />
          <path d={up(8)} />
        </>
      ) : (
        <path d={up(5)} strokeDasharray={priority ? undefined : '2 2'} />
      )}
    </svg>
  );
}

function AgingRing({ days, estimated }: { days: number; estimated: boolean }) {
  const { t } = useTranslation();
  const { fraction, level } = aging(days);
  const r = 7;
  const c = 2 * Math.PI * r;
  const label = t(estimated ? 'bases.kanban.ageEstimated' : 'bases.kanban.age', { count: days });
  return (
    <span className={`kanban-ring level-${level}${estimated ? ' estimated' : ''}`} title={label}>
      <svg viewBox="0 0 18 18" width="18" height="18" role="img" aria-label={label}>
        <circle className="track" cx="9" cy="9" r={r} />
        <circle
          className="arc"
          cx="9"
          cy="9"
          r={r}
          strokeDasharray={`${Math.max(fraction * c, 1.5)} ${c}`}
          transform="rotate(-90 9 9)"
        />
      </svg>
      <span className="kanban-ring__caption">{t('bases.kanban.inStatus', { count: days })}</span>
    </span>
  );
}

function ProgressFooter({
  card,
  now,
  warnDays,
  readOnly,
  onProgress,
  onSliding,
}: {
  card: Card;
  now: Date;
  warnDays: number;
  readOnly: boolean;
  /** Writes the progress; resolves false when the write failed. */
  onProgress: (value: number) => Promise<boolean>;
  onSliding: (sliding: boolean) => void;
}) {
  const { t } = useTranslation();
  const [value, setValue] = useState(card.progress);
  const latest = useRef(value);
  const pointer = useRef(false);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const stored = useRef(card.progress);

  // A reload (or the rollback of a failed write) puts the stored value back.
  useEffect(() => {
    stored.current = card.progress;
    if (!pointer.current && timer.current === undefined) {
      latest.current = card.progress;
      setValue(card.progress);
    }
  }, [card.progress, card.hash]);
  useEffect(() => () => clearTimeout(timer.current), []);

  const commit = (): void => {
    clearTimeout(timer.current);
    timer.current = undefined;
    const next = latest.current;
    if (next === stored.current) return;
    void onProgress(next).then((ok) => {
      if (!ok) {
        latest.current = stored.current;
        setValue(stored.current);
      }
    });
  };

  const est = estimateOf({ ...card, progress: value }, now, warnDays);
  const label =
    est.risk === 'done'
      ? t('bases.kanban.pillDone')
      : est.daysToDue === null
        ? null
        : est.daysToDue < 0
          ? t('bases.kanban.pillOverdue', { count: -est.daysToDue })
          : est.daysToDue === 0
            ? t('bases.kanban.dueToday')
            : t('bases.kanban.pillDueIn', { count: est.daysToDue });
  const stop = (e: React.SyntheticEvent): void => e.stopPropagation();
  return (
    <div className={`kanban-progress risk-${est.risk}`} onClick={stop} onKeyDown={stop}>
      <input
        type="range"
        className="kanban-slider"
        min={0}
        max={100}
        step={5}
        value={value}
        disabled={readOnly}
        aria-label={t('bases.kanban.progressLabel', { title: card.title })}
        aria-valuetext={`${value}%`}
        draggable={false}
        onDragStart={(e) => {
          e.preventDefault();
          e.stopPropagation();
        }}
        onPointerDown={() => {
          pointer.current = true;
          onSliding(true);
        }}
        onPointerUp={() => {
          pointer.current = false;
          onSliding(false);
          commit();
        }}
        onPointerCancel={() => {
          pointer.current = false;
          onSliding(false);
          commit();
        }}
        onChange={(e) => {
          const next = Number(e.target.value);
          latest.current = next;
          setValue(next);
          // By the pointer the write waits for the release; by the keys, for a quiet moment.
          if (!pointer.current) {
            clearTimeout(timer.current);
            timer.current = setTimeout(commit, PROGRESS_WRITE_MS);
          }
        }}
        onBlur={() => {
          if (timer.current !== undefined) commit();
        }}
      />
      <span className="kanban-progress__value">{value}%</span>
      {label && <span className="kanban-pill">{label}</span>}
    </div>
  );
}

export function KanbanCard({
  card,
  now,
  warnDays,
  readOnly,
  onOpen,
  onPriority,
  onKeyMove,
  onProgress,
  dragProps,
}: {
  card: Card;
  now: Date;
  warnDays: number;
  readOnly: boolean;
  onOpen: () => void;
  onPriority: (next: Priority | null) => void;
  /** Alt+Left / Alt+Right move the card to the previous or next column. */
  onKeyMove: (delta: -1 | 1) => void;
  /** The slider was released: writes the progress (0–100); resolves false on failure. */
  onProgress: (value: number) => Promise<boolean>;
  dragProps: React.HTMLAttributes<HTMLDivElement>;
}) {
  const { t } = useTranslation();
  const [sliding, setSliding] = useState(false);
  const age = ageOf(card, now);
  const dueDay = card.due ? dayOf(card.due) : null;
  const priorityName = card.priority
    ? t(`bases.kanban.priority_${card.priority}`)
    : t('bases.kanban.priority_none');
  return (
    <div
      className="kanban-card"
      role="listitem"
      tabIndex={0}
      data-path={card.path}
      aria-label={card.title}
      draggable={!readOnly && !sliding}
      onClick={onOpen}
      onKeyDown={(e) => {
        if (e.target !== e.currentTarget) return;
        if (e.key === 'Enter') {
          e.preventDefault();
          onOpen();
        } else if (e.altKey && (e.key === 'ArrowLeft' || e.key === 'ArrowRight') && !readOnly) {
          e.preventDefault();
          onKeyMove(e.key === 'ArrowLeft' ? -1 : 1);
        }
      }}
      {...dragProps}
    >
      <div className="kanban-card__top">
        <button
          type="button"
          className={`kanban-chevron p-${card.priority ?? 'none'}`}
          title={t('bases.kanban.priorityTitle', { value: priorityName })}
          aria-label={t('bases.kanban.priorityTitle', { value: priorityName })}
          disabled={readOnly}
          onClick={(e) => {
            e.stopPropagation();
            onPriority(nextPriority(card.priority));
          }}
          onKeyDown={(e) => e.stopPropagation()}
        >
          <Chevron priority={card.priority} />
        </button>
        <span className="kanban-card__title">{card.title}</span>
        {age && <AgingRing days={age.days} estimated={age.estimated} />}
      </div>
      {card.due && (
        <span className="kanban-badge">
          {t('bases.kanban.dueBadge', { date: dueDay ? isoDay(dueDay) : card.due })}
        </span>
      )}
      {card.meta.length > 0 && (
        <div className="kanban-card__meta">
          {card.meta.map((m) => (
            <span className="kanban-chip" key={m.key}>
              {m.label}: {m.value}
            </span>
          ))}
        </div>
      )}
      <ProgressFooter
        card={card}
        now={now}
        warnDays={warnDays}
        readOnly={readOnly}
        onProgress={onProgress}
        onSliding={setSliding}
      />
    </div>
  );
}
