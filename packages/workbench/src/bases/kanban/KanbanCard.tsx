// A card of the kanban view (ADR-0072): the priority chevron (top left, a click cycles it), the title
// (a click on the card opens the note in a new tab), the meta chips, the aging ring and the due rail.
import { useTranslation } from 'react-i18next';
import { aging, ageOf, dueInfo, nextPriority, type Card, type Priority } from './model';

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
    </span>
  );
}

function DueRail({ due, now, warnDays }: { due: string; now: Date; warnDays: number }) {
  const { t } = useTranslation();
  const info = dueInfo(due, now, warnDays);
  if (!info) return null;
  const label =
    info.daysLeft < 0
      ? t('bases.kanban.overdue', { count: -info.daysLeft })
      : info.daysLeft === 0
        ? t('bases.kanban.dueToday')
        : t('bases.kanban.dueIn', { count: info.daysLeft });
  const pct = `${Math.round(info.position * 100)}%`;
  return (
    <div className={`kanban-due ${info.state}`} title={due}>
      <div className="rail" aria-hidden="true">
        <div className="fill" style={{ width: pct }} />
        <div className="marker" style={{ left: pct }} />
      </div>
      <span className="label">{label}</span>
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
  dragProps: React.HTMLAttributes<HTMLDivElement>;
}) {
  const { t } = useTranslation();
  const age = ageOf(card, now);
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
      draggable={!readOnly}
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
      {card.meta.length > 0 && (
        <div className="kanban-card__meta">
          {card.meta.map((m) => (
            <span className="kanban-chip" key={m.key}>
              {m.label}: {m.value}
            </span>
          ))}
        </div>
      )}
      {card.due && <DueRail due={card.due} now={now} warnDays={warnDays} />}
    </div>
  );
}
