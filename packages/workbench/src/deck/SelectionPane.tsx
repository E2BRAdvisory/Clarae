// The selection pane (ADR-0080): the shapes of the slide in front as a list, the topmost first. Picking
// selects (Shift or Ctrl adds), the eye hides or shows a shape in the slide, the arrows move it in the
// z-order, and a shape can be renamed (F2 or the button): the names are the ones the file keeps.
import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useStore } from 'zustand';
import type { DeckActions } from './actions';
import type { Shape } from './model';
import type { DeckStore } from './store';

function Row({
  shape,
  index,
  count,
  selected,
  disabled,
  ds,
  actions,
}: {
  shape: Shape;
  /** Position in the z-order (0 is the back). */
  index: number;
  count: number;
  selected: boolean;
  disabled: boolean;
  ds: DeckStore;
  actions: DeckActions;
}) {
  const { t } = useTranslation();
  const [renaming, setRenaming] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const label = shape.name ?? t(`office.deck.kind.${shape.kind}`, { defaultValue: shape.kind });
  const select = (e: { shiftKey: boolean; ctrlKey: boolean; metaKey: boolean }): void => {
    const cur = ds.store.getState().selection;
    if (e.shiftKey || e.ctrlKey || e.metaKey)
      ds.select(cur.includes(shape.id) ? cur.filter((x) => x !== shape.id) : [...cur, shape.id]);
    else ds.select([shape.id]);
  };
  const done = (save: boolean): void => {
    if (save && input.current) actions.renameShape(shape.id, input.current.value);
    setRenaming(false);
  };
  return (
    <li className={`pp-sp-row${selected ? ' selected' : ''}${shape.hidden ? ' off' : ''}`}>
      {renaming ? (
        <input
          ref={input}
          autoFocus
          className="pp-sp-name-input"
          aria-label={t('office.deck.pane.rename')}
          defaultValue={shape.name ?? ''}
          placeholder={label}
          onBlur={() => done(true)}
          onKeyDown={(e) => {
            e.stopPropagation();
            if (e.key === 'Enter') done(true);
            else if (e.key === 'Escape') done(false);
          }}
        />
      ) : (
        <button
          type="button"
          className="pp-sp-name"
          aria-pressed={selected}
          onClick={select}
          onDoubleClick={() => !disabled && setRenaming(true)}
          onKeyDown={(e) => {
            if (e.key === 'F2' && !disabled) {
              e.preventDefault();
              setRenaming(true);
            }
          }}
        >
          {label}
        </button>
      )}
      <button
        type="button"
        className="pp-small"
        disabled={disabled}
        aria-pressed={!!shape.hidden}
        aria-label={shape.hidden ? t('office.deck.pane.show') : t('office.deck.pane.hide')}
        title={shape.hidden ? t('office.deck.pane.show') : t('office.deck.pane.hide')}
        onClick={() => actions.toggleShapeHidden(shape.id)}
      >
        {shape.hidden ? '◌' : '●'}
      </button>
      <button
        type="button"
        className="pp-small"
        disabled={disabled || index >= count - 1}
        aria-label={t('office.deck.forward')}
        title={t('office.deck.forward')}
        onClick={() => actions.moveShapeTo(shape.id, index + 1)}
      >
        ↑
      </button>
      <button
        type="button"
        className="pp-small"
        disabled={disabled || index <= 0}
        aria-label={t('office.deck.backward')}
        title={t('office.deck.backward')}
        onClick={() => actions.moveShapeTo(shape.id, index - 1)}
      >
        ↓
      </button>
    </li>
  );
}

export function SelectionPane({
  ds,
  actions,
  readOnly,
}: {
  ds: DeckStore;
  actions: DeckActions;
  readOnly: boolean;
}) {
  const { t } = useTranslation();
  const deck = useStore(ds.store, (s) => s.deck);
  const slideId = useStore(ds.store, (s) => s.slideId);
  const selection = useStore(ds.store, (s) => s.selection);
  const shapes = deck.slides.find((s) => s.id === slideId)?.shapes ?? [];
  return (
    <div
      className="pp-pane"
      role="region"
      aria-label={t('office.deck.selectionPane')}
      data-testid="deck-selection-pane"
    >
      <h2 className="pp-pane-title">{t('office.deck.selectionPane')}</h2>
      {shapes.length === 0 ? (
        <p className="pp-hint">{t('office.deck.pane.noShapes')}</p>
      ) : (
        <ul className="pp-sp" aria-label={t('office.deck.selectionPane')}>
          {shapes
            .map((s, i) => ({ s, i }))
            .reverse()
            .map(({ s, i }) => (
              <Row
                key={s.id}
                shape={s}
                index={i}
                count={shapes.length}
                selected={selection.includes(s.id)}
                disabled={readOnly}
                ds={ds}
                actions={actions}
              />
            ))}
        </ul>
      )}
    </div>
  );
}
