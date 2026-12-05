// The side panes of the document editor (ADR-0080): Styles (apply, create from the selection, update from
// the selection, edit) and Outline (the headings, a click goes there). Each one is a labelled region next
// to the page; the editor owns the data and the commands.
import { useTranslation } from 'react-i18next';
import { listedStyles, sampleLooks, type StyleDef } from './styles';
import type { OutlineItem } from './outline';

export function PaneFrame({
  title,
  testId,
  onClose,
  children,
}: {
  title: string;
  testId: string;
  onClose: () => void;
  children: React.ReactNode;
}) {
  const { t } = useTranslation();
  return (
    <aside
      className="td-pane"
      aria-label={title}
      data-testid={testId}
      onKeyDown={(e) => {
        if (e.key === 'Escape') {
          e.stopPropagation();
          onClose();
        }
      }}
    >
      <header className="td-pane-head">
        <h3>{title}</h3>
        <button
          type="button"
          aria-label={t('office.textdoc.pane.close')}
          title={t('office.textdoc.pane.close')}
          onClick={onClose}
        >
          ×
        </button>
      </header>
      {children}
    </aside>
  );
}

export function StylesPane({
  styles,
  current,
  disabled,
  onApply,
  onCreate,
  onUpdate,
  onEdit,
  onClose,
}: {
  styles: readonly StyleDef[];
  /** The id of the style of the paragraph at the cursor. */
  current: string;
  /** The document cannot be changed: styles are listed, not applied. */
  disabled: boolean;
  onApply: (style: StyleDef) => void;
  onCreate: () => void;
  onUpdate: (style: StyleDef) => void;
  onEdit: (style: StyleDef) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const listed = listedStyles(styles);
  const active = listed.find((s) => s.id === current && s.kind === 'paragraph');
  return (
    <PaneFrame
      title={t('office.textdoc.pane.styles')}
      testId="textdoc-styles-pane"
      onClose={onClose}
    >
      <div className="td-pane-actions">
        <button type="button" disabled={disabled} onClick={onCreate}>
          {t('office.textdoc.pane.styleCreate')}
        </button>
        <button
          type="button"
          disabled={disabled || !active}
          onClick={() => active && onUpdate(active)}
        >
          {t('office.textdoc.pane.styleUpdate')}
        </button>
        <button
          type="button"
          disabled={disabled || !active}
          onClick={() => active && onEdit(active)}
        >
          {t('office.textdoc.pane.styleEdit')}
        </button>
      </div>
      <ul className="td-pane-list">
        {listed.map((s) => (
          <li key={s.id}>
            <button
              type="button"
              className="td-style-item"
              aria-current={s.id === current && s.kind === 'paragraph' ? 'true' : undefined}
              disabled={disabled}
              title={t(`office.textdoc.pane.kind.${s.kind}`)}
              onClick={() => onApply(s)}
            >
              <span
                className="td-style-sample"
                ref={(el) => {
                  if (el) Object.assign(el.style, sampleLooks(s));
                }}
              >
                {s.name}
              </span>
              <span className="muted td-style-kind">{t(`office.textdoc.pane.kind.${s.kind}`)}</span>
            </button>
            {!disabled && (
              <button
                type="button"
                className="td-style-edit"
                aria-label={t('office.textdoc.pane.editStyle', { name: s.name })}
                title={t('office.textdoc.pane.editStyle', { name: s.name })}
                onClick={() => onEdit(s)}
              >
                …
              </button>
            )}
          </li>
        ))}
      </ul>
    </PaneFrame>
  );
}

export function OutlinePane({
  items,
  onGo,
  onClose,
}: {
  items: readonly OutlineItem[];
  onGo: (item: OutlineItem) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  return (
    <PaneFrame
      title={t('office.textdoc.pane.outline')}
      testId="textdoc-outline-pane"
      onClose={onClose}
    >
      {items.length === 0 ? (
        <p className="muted td-pane-empty">{t('office.textdoc.pane.outlineEmpty')}</p>
      ) : (
        <ul className="td-pane-list">
          {items.map((it, i) => (
            <li key={i}>
              <button
                type="button"
                className={`td-outline-item td-outline-l${it.level}`}
                onClick={() => onGo(it)}
              >
                {it.text || t('office.textdoc.pane.untitled')}
              </button>
            </li>
          ))}
        </ul>
      )}
    </PaneFrame>
  );
}
