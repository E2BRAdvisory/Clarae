// The tabs under the drawing (ADR-0084): Model and one per layout, in the order of the file. The menu of a tab
// (right button, or the menu key) adds, renames, copies and deletes layouts; "+" adds one. The tabs are a
// tablist with the arrow keys; what a tab does is the editor's (it runs the ops and shows the refusals).
import { useRef, type KeyboardEvent } from 'react';
import { useTranslation } from 'react-i18next';
import type { LayoutInfo } from './layout';

interface Props {
  layouts: readonly LayoutInfo[];
  /** The name of the layout shown, or '' for the model. */
  active: string;
  readOnly: boolean;
  onPick: (name: string) => void;
  onAdd: () => void;
  /** The context menu of a tab (client coordinates), for the layout named, or '' for the model. */
  onMenu: (name: string, at: { x: number; y: number }) => void;
}

export function LayoutTabs({ layouts, active, readOnly, onPick, onAdd, onMenu }: Props) {
  const { t } = useTranslation();
  const list = useRef<HTMLDivElement>(null);
  const sheets = layouts.filter((l) => !l.model);
  const names = ['', ...sheets.map((l) => l.name)];
  const move = (e: KeyboardEvent<HTMLButtonElement>, from: number): void => {
    if (e.key === 'ContextMenu' || (e.key === 'F10' && e.shiftKey)) {
      e.preventDefault();
      const r = e.currentTarget.getBoundingClientRect();
      onMenu(names[from] ?? '', { x: r.left, y: r.bottom });
      return;
    }
    const target: Record<string, number> = {
      ArrowRight: (from + 1) % names.length,
      ArrowLeft: (from + names.length - 1) % names.length,
      Home: 0,
      End: names.length - 1,
    };
    const to = target[e.key];
    if (to === undefined) return;
    e.preventDefault();
    e.stopPropagation();
    onPick(names[to] ?? '');
    const tabs = list.current?.querySelectorAll<HTMLButtonElement>('[role="tab"]');
    tabs?.[to]?.focus();
  };
  return (
    <div className="cad-tabs" data-testid="cad-layout-tabs">
      <div
        className="cad-tablist"
        role="tablist"
        aria-label={t('office.cad.layout.tabs')}
        ref={list}
      >
        {names.map((name, i) => (
          <button
            key={name || ':model'}
            role="tab"
            className={'cad-tab' + (name === active ? ' active' : '')}
            aria-selected={name === active}
            tabIndex={name === active ? 0 : -1}
            onClick={() => onPick(name)}
            onKeyDown={(e) => move(e, i)}
            onContextMenu={(e) => {
              e.preventDefault();
              onMenu(name, { x: e.clientX, y: e.clientY });
            }}
          >
            {name === '' ? t('office.cad.layout.model') : name}
          </button>
        ))}
      </div>
      <button
        className="cad-icon-btn cad-tab-add"
        disabled={readOnly}
        aria-label={t('office.cad.layout.new')}
        title={t('office.cad.layout.new')}
        onClick={onAdd}
      >
        +
      </button>
    </div>
  );
}
