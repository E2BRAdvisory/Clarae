// A field that filters a list of options as you type, and the list under it: the combobox pattern
// (the focus stays in the field, arrows move the active option, Enter picks it).
import { useEffect, useId, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { filterItems, type ListItem } from './model';

interface Props<T extends ListItem> {
  items: readonly T[];
  onPick: (item: T) => void;
  /** The option marked as current. */
  selectedId?: string | undefined;
  /** The accessible name of the field and the list. */
  label: string;
  /** Escape in the field (the panel decides: back one step, or close). */
  onCancel?: (() => void) | undefined;
  /** What an option shows next to its label. */
  hint?: ((item: T) => string | undefined) | undefined;
}

export function SearchableList<T extends ListItem>({
  items,
  onPick,
  selectedId,
  label,
  onCancel,
  hint,
}: Props<T>) {
  const { t } = useTranslation();
  const [typed, setTyped] = useState('');
  const [active, setActive] = useState(0);
  const listId = useId();
  const list = useRef<HTMLUListElement>(null);
  const field = useRef<HTMLInputElement>(null);
  const shown = useMemo(() => filterItems(items, typed), [items, typed]);
  const at = Math.min(active, Math.max(0, shown.length - 1));
  const activeId = shown[at] ? `${listId}-${at}` : undefined;

  // The field takes the focus when the list appears (a step of a panel, or the panel itself).
  useEffect(() => {
    field.current?.focus();
  }, []);

  useEffect(() => {
    // Keeps the active option in sight (not every environment can scroll).
    list.current?.children[at]?.scrollIntoView?.({ block: 'nearest' });
  }, [at]);

  return (
    <div className="bt-search-list">
      <input
        ref={field}
        type="text"
        role="combobox"
        className="bt-input"
        aria-label={label}
        aria-expanded="true"
        aria-controls={listId}
        aria-autocomplete="list"
        aria-activedescendant={activeId}
        placeholder={t('bases.toolbar.typeToSearch')}
        value={typed}
        data-autofocus
        autoComplete="off"
        spellCheck={false}
        onChange={(e) => {
          setTyped(e.target.value);
          setActive(0);
        }}
        onKeyDown={(e) => {
          if (e.key === 'ArrowDown' && shown.length) {
            e.preventDefault();
            setActive((at + 1) % shown.length);
          } else if (e.key === 'ArrowUp' && shown.length) {
            e.preventDefault();
            setActive((at - 1 + shown.length) % shown.length);
          } else if (e.key === 'Enter') {
            e.preventDefault();
            const it = shown[at];
            if (it) onPick(it);
          } else if (e.key === 'Escape' && onCancel) {
            e.preventDefault();
            e.stopPropagation();
            onCancel();
          }
        }}
      />
      <ul className="bt-options" role="listbox" id={listId} aria-label={label} ref={list}>
        {shown.map((it, i) => (
          <li
            key={it.id}
            id={`${listId}-${i}`}
            role="option"
            aria-selected={it.id === selectedId}
            className={`bt-option${i === at ? ' active' : ''}`}
            // The press must not take the focus from the field before the click lands.
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => onPick(it)}
            onMouseMove={() => setActive(i)}
          >
            <span className="bt-option-label">{it.label}</span>
            {hint?.(it) && <span className="bt-option-hint muted">{hint(it)}</span>}
          </li>
        ))}
        {shown.length === 0 && (
          <li className="bt-empty muted" role="presentation">
            {t('bases.toolbar.noMatches')}
          </li>
        )}
      </ul>
    </div>
  );
}
