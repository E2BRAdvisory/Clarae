// The Properties panel of the toolbar of a kanban tab (ADR-0072, M34): which properties the view
// shows (a checkbox each), the name it gives one of them (the ">" of each row) and "create", which adds a
// frontmatter property to the view. A table, cards or list shows what its "order" lists; a kanban shows
// the fixed fields of its cards and the "kanban.meta" chips: that list is what is edited (model.ts).
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Icon } from '../../shell/icons';
import type { BaseColumn, BaseViewInfo, ViewPatch } from '../types';
import type { BaseState } from '../useBase';
import { StepHead, whenFree, type Guard } from './controls';
import { ToolbarPopover } from './ToolbarPopover';
import {
  addShown,
  customName,
  filterItems,
  isFixed,
  isPropertyName,
  shownProperties,
  toggleShown,
  type PropertyOption,
} from './model';
import { sameProp } from '../model';

interface Props {
  state: BaseState;
  view: BaseViewInfo;
  options: PropertyOption[];
  label: (id: string) => string;
  columns: BaseColumn[] | undefined;
  readOnly: boolean;
  guard: Guard;
}

export function PropertiesMenu({ state, view, options, label, columns, readOnly, guard }: Props) {
  const { t } = useTranslation();
  const [step, setStep] = useState<{ k: 'list' } | { k: 'name'; id: string }>({ k: 'list' });
  const [typed, setTyped] = useState('');
  const shown = shownProperties(view);
  const isShown = (id: string): boolean => shown.some((s) => sameProp(s, id));

  // The patch is made when the edit runs, from the view as the last edit left it.
  const latest = useRef({ view, state });
  useEffect(() => {
    latest.current = { view, state };
  });
  const apply = (make: (v: BaseViewInfo) => ViewPatch | null): void => {
    if (readOnly) return;
    void whenFree(guard, async () => {
      const patch = make(latest.current.view);
      if (patch) await latest.current.state.patchView(patch);
    });
  };
  const name = typed.trim();
  const matches = filterItems(options, name);
  const exists = options.some(
    (o) =>
      o.id.toLowerCase() === name.toLowerCase() || o.label.toLowerCase() === name.toLowerCase(),
  );
  const creatable = name !== '' && !exists && isPropertyName(name);
  const create = (): void => {
    if (!creatable) return;
    apply((v) => addShown(v, name));
    setTyped('');
  };

  return (
    <ToolbarPopover
      label={t('bases.toolbar.properties')}
      className="bt-properties"
      onOpenChange={() => {
        setStep({ k: 'list' });
        setTyped('');
      }}
      trigger={
        <>
          <Icon name="properties" size={16} />
          <span className="bt-btn-text">{t('bases.toolbar.properties')}</span>
        </>
      }
    >
      {step.k === 'name' ? (
        <NameStep
          key={step.id}
          id={step.id}
          label={label}
          current={customName(columns, step.id, defaultNames(step.id, label))}
          readOnly={readOnly}
          onBack={() => setStep({ k: 'list' })}
          onSave={(displayName) =>
            void whenFree(guard, () =>
              latest.current.state.patchView({ setDisplayFor: step.id, displayName }),
            )
          }
        />
      ) : (
        <div className="bt-step">
          <input
            type="search"
            className="bt-input"
            aria-label={t('bases.toolbar.propertiesSearch')}
            placeholder={t('bases.toolbar.propertiesSearch')}
            value={typed}
            data-autofocus
            autoComplete="off"
            spellCheck={false}
            onChange={(e) => setTyped(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault();
                // Enter creates a name nothing matches; with matches it picks the first one (the
                // "Create" button creates a name that only looks like another).
                const first = matches[0];
                if (first) apply((v) => toggleShown(v, first.id));
                else create();
              } else if (e.key === 'Escape' && typed) {
                // The first Escape empties the field; the next one closes the panel.
                e.preventDefault();
                e.stopPropagation();
                setTyped('');
              }
            }}
          />
          <ul className="bt-props" aria-label={t('bases.toolbar.properties')}>
            {matches.map((o) => {
              const fixed = isFixed(view, o.id);
              return (
                <li key={o.id} className="bt-prop-row">
                  <label
                    className="bt-prop-check"
                    title={fixed ? t('bases.toolbar.propertyFixed') : undefined}
                  >
                    <input
                      type="checkbox"
                      checked={fixed || isShown(o.id)}
                      disabled={readOnly || fixed}
                      onChange={() => apply((v) => toggleShown(v, o.id))}
                    />
                    <span className="bt-option-label">{o.label}</span>
                  </label>
                  <button
                    type="button"
                    className="bt-icon-btn"
                    aria-label={t('bases.toolbar.propertyOptions', { name: o.label })}
                    title={t('bases.toolbar.propertyOptions', { name: o.label })}
                    onClick={() => setStep({ k: 'name', id: o.id })}
                  >
                    <Icon name="chevronRight" size={16} />
                  </button>
                </li>
              );
            })}
            {matches.length === 0 && !creatable && (
              <li className="bt-empty muted" role="presentation">
                {name !== '' && !isPropertyName(name)
                  ? t('bases.toolbar.propertyInvalid')
                  : t('bases.toolbar.noMatches')}
              </li>
            )}
          </ul>
          {creatable && (
            <button type="button" className="bt-add" disabled={readOnly} onClick={create}>
              <Icon name="plus" size={16} />
              {t('bases.toolbar.propertyCreate', { name })}
            </button>
          )}
        </div>
      )}
    </ToolbarPopover>
  );
}

/** What a property is called when nobody named it: its id, its short name and the translated one. */
function defaultNames(id: string, label: (id: string) => string): string[] {
  const short = id.replace(/^(file|note|formula)\./, '');
  return [id, short, short.charAt(0).toUpperCase() + short.slice(1), label(id)];
}

/** The name the view shows for a property: written when the field is left or Enter is pressed. */
function NameStep({
  id,
  label,
  current,
  readOnly,
  onBack,
  onSave,
}: {
  id: string;
  label: (id: string) => string;
  current: string;
  readOnly: boolean;
  onBack: () => void;
  onSave: (name: string) => void;
}) {
  const { t } = useTranslation();
  const [name, setName] = useState(current);
  // What the file holds for this property as far as this step knows: the name of its column when it is
  // shown, and what was written here since (a property that is not shown has no column to read).
  const saved = useRef(current);
  useEffect(() => {
    saved.current = current;
  }, [current]);
  const commit = (): void => {
    const next = name.trim();
    if (readOnly || next === saved.current) {
      setName(saved.current);
      return;
    }
    saved.current = next;
    setName(next);
    onSave(next);
  };
  return (
    <div className="bt-step">
      <StepHead title={label(id)} onBack={onBack} />
      <label className="bt-field">
        <span>{t('bases.toolbar.displayName')}</span>
        <input
          type="text"
          className="bt-input"
          value={name}
          placeholder={label(id)}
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
      <p className="bt-note muted">{t('bases.toolbar.displayNameHint')}</p>
    </div>
  );
}
