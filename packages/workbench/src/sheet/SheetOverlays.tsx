// What floats over the grid of the spreadsheet (ADR-0080, second wave): the drop-down arrow of a cell with a
// list validation and its list, the message of a validation, and the notes (a tooltip, and the ones kept
// on view). They are HTML on top of the canvas, positioned from the screen rectangle of the cell, so they
// are read by assistive technology and take the theme's tokens.
import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { NoteInfo } from './notes';

export interface Box {
  x: number;
  y: number;
  w: number;
  h: number;
}

/** The text of a note or of a threaded comment, to show in a card. */
export function NoteBody({ info }: { info: NoteInfo }) {
  const { t } = useTranslation();
  return (
    <>
      {info.note && (
        <>
          <strong className="sheet-note-author">{info.note.author}</strong>
          <p className="sheet-note-body">{info.note.text}</p>
        </>
      )}
      {info.thread && (
        <div className="sheet-note-thread">
          <p className="muted">
            {info.thread.done ? t('office.sheet.notes.threadDone') : t('office.sheet.notes.thread')}
          </p>
          {info.thread.comments.map((c, i) => (
            <div key={i}>
              <strong className="sheet-note-author">{c.author ?? ''}</strong>
              <p className="sheet-note-body">{c.text}</p>
            </div>
          ))}
        </div>
      )}
    </>
  );
}

/** A card beside a cell: right of it, or left when there is no room. */
function place(box: Box): { left: number; top: number } {
  return { left: box.x + box.w + 4, top: box.y };
}

export function NoteCards({
  visible,
  hovered,
  boxOf,
  tooltipId,
}: {
  /** The notes kept on view. */
  visible: readonly NoteInfo[];
  /** The note under the pointer or in the active cell (shown unless it is already kept on view). */
  hovered: NoteInfo | null;
  boxOf: (r: number, c: number) => Box | null;
  tooltipId: string;
}) {
  const shown = visible.filter((n) => boxOf(n.r, n.c));
  const tip =
    hovered && !visible.some((n) => n.r === hovered.r && n.c === hovered.c) ? hovered : null;
  const tipBox = tip ? boxOf(tip.r, tip.c) : null;
  return (
    <>
      {shown.map((n) => {
        const b = boxOf(n.r, n.c);
        if (!b) return null;
        return (
          <div
            key={n.r + ',' + n.c}
            className="sheet-note-card visible"
            data-testid="sheet-note-visible"
            style={place(b)}
          >
            <NoteBody info={n} />
          </div>
        );
      })}
      {tip && tipBox && (
        <div
          id={tooltipId}
          role="tooltip"
          className="sheet-note-card"
          data-testid="sheet-note-tooltip"
          style={place(tipBox)}
        >
          <NoteBody info={tip} />
        </div>
      )}
    </>
  );
}

/** The message of a validation: under the cell in front. */
export function InputMessage({
  title,
  message,
  box,
  id,
}: {
  title: string;
  message: string;
  box: Box;
  id: string;
}) {
  return (
    <div
      id={id}
      role="tooltip"
      className="sheet-input-message"
      data-testid="sheet-input-message"
      style={{ left: box.x, top: box.y + box.h + 2 }}
    >
      {title !== '' && <strong>{title}</strong>}
      {message !== '' && <p>{message}</p>}
    </div>
  );
}

/** The arrow at the right edge of a cell whose rule is a list. */
export function CellArrow({
  box,
  label,
  expanded,
  onOpen,
}: {
  box: Box;
  label: string;
  expanded: boolean;
  onOpen: () => void;
}) {
  const size = Math.min(18, Math.max(12, box.h - 2));
  return (
    <button
      type="button"
      tabIndex={-1}
      className="sheet-cell-arrow"
      data-testid="sheet-cell-arrow"
      aria-label={label}
      aria-haspopup="listbox"
      aria-expanded={expanded}
      style={{
        left: box.x + box.w - size - 1,
        top: box.y + (box.h - size) / 2,
        width: size,
        height: size,
      }}
      // the grid keeps the focus: a press must not turn into a blur that commits something
      onMouseDown={(e) => e.preventDefault()}
      onClick={onOpen}
    >
      <span aria-hidden="true">▾</span>
    </button>
  );
}

/** The list of a validation, under the cell: arrows move, Enter picks, Escape closes. */
export function CellList({
  box,
  items,
  current,
  truncated,
  label,
  onPick,
  onClose,
}: {
  box: Box;
  items: readonly string[];
  /** The value the cell holds, to start on it. */
  current: string;
  truncated: boolean;
  label: string;
  onPick: (value: string) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [at, setAt] = useState(() => Math.max(0, items.indexOf(current)));
  const ref = useRef<HTMLUListElement>(null);
  const id = useId();
  useEffect(() => {
    ref.current?.focus();
  }, []);
  useEffect(() => {
    ref.current?.querySelector('[aria-selected="true"]')?.scrollIntoView?.({ block: 'nearest' });
  }, [at]);
  return (
    <ul
      ref={ref}
      role="listbox"
      tabIndex={0}
      aria-label={label}
      aria-activedescendant={items.length > 0 ? id + at : undefined}
      className="sheet-cell-list"
      data-testid="sheet-cell-list"
      style={{ left: box.x, top: box.y + box.h, minWidth: box.w }}
      onBlur={onClose}
      onKeyDown={(e) => {
        if (e.key === 'ArrowDown') {
          e.preventDefault();
          setAt((i) => Math.min(items.length - 1, i + 1));
        } else if (e.key === 'ArrowUp') {
          e.preventDefault();
          setAt((i) => Math.max(0, i - 1));
        } else if (e.key === 'Home') {
          e.preventDefault();
          setAt(0);
        } else if (e.key === 'End') {
          e.preventDefault();
          setAt(items.length - 1);
        } else if (e.key === 'Enter') {
          e.preventDefault();
          const v = items[at];
          if (v !== undefined) onPick(v);
        } else if (e.key === 'Escape' || e.key === 'Tab') {
          e.preventDefault();
          e.stopPropagation();
          onClose();
        }
      }}
    >
      {items.length === 0 && <li className="muted">{t('office.sheet.validation.noItems')}</li>}
      {items.map((v, i) => (
        <li
          key={i}
          id={id + i}
          role="option"
          aria-selected={i === at}
          className={i === at ? 'active' : undefined}
          onMouseDown={(e) => e.preventDefault()}
          onClick={() => onPick(v)}
          onMouseEnter={() => setAt(i)}
        >
          {v}
        </li>
      ))}
      {truncated && <li className="muted">{t('office.sheet.validation.truncated')}</li>}
    </ul>
  );
}
