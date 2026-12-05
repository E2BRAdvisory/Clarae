// The Revisions pane (ADR-0080, wave 2): every tracked change of the document with its author, a click to
// go there, accept and reject for each one and for all, the switch of "Track changes", and the choice of
// showing the markup or the final text. The editor owns the document and does the work.
import { useTranslation } from 'react-i18next';
import { PaneFrame } from './Panes';
import type { Revision } from './track';

export type Markup = 'all' | 'final';

function when(iso: string, lang: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime())
    ? ''
    : d.toLocaleString(lang, { dateStyle: 'medium', timeStyle: 'short' });
}

const snippet = (text: string): string => (text.length > 60 ? text.slice(0, 57) + '…' : text);

export function RevisionsPane({
  revisions,
  tracking,
  markup,
  disabled,
  onTracking,
  onMarkup,
  onGo,
  onResolve,
  onResolveAll,
  onStep,
  onClose,
}: {
  revisions: readonly Revision[];
  tracking: boolean;
  markup: Markup;
  /** The document cannot be changed: the changes are listed, not resolved. */
  disabled: boolean;
  onTracking: () => void;
  onMarkup: (m: Markup) => void;
  onGo: (r: Revision) => void;
  onResolve: (r: Revision, how: 'accept' | 'reject') => void;
  onResolveAll: (how: 'accept' | 'reject') => void;
  onStep: (dir: 1 | -1) => void;
  onClose: () => void;
}) {
  const { t, i18n } = useTranslation();
  return (
    <PaneFrame
      title={t('office.textdoc.review.pane')}
      testId="textdoc-revisions-pane"
      onClose={onClose}
    >
      <div className="td-pane-actions">
        <label className="td-check">
          <input type="checkbox" checked={tracking} disabled={disabled} onChange={onTracking} />
          {t('office.textdoc.review.track')}
        </label>
        <select
          aria-label={t('office.textdoc.review.markup')}
          value={markup}
          onChange={(e) => onMarkup(e.target.value as Markup)}
        >
          <option value="all">{t('office.textdoc.review.markupAll')}</option>
          <option value="final">{t('office.textdoc.review.markupFinal')}</option>
        </select>
      </div>
      <div className="td-pane-actions">
        <button type="button" disabled={revisions.length === 0} onClick={() => onStep(-1)}>
          {t('office.textdoc.review.prev')}
        </button>
        <button type="button" disabled={revisions.length === 0} onClick={() => onStep(1)}>
          {t('office.textdoc.review.next')}
        </button>
        <button
          type="button"
          data-testid="textdoc-accept-all"
          disabled={disabled || revisions.length === 0}
          onClick={() => onResolveAll('accept')}
        >
          {t('office.textdoc.review.acceptAll')}
        </button>
        <button
          type="button"
          data-testid="textdoc-reject-all"
          disabled={disabled || revisions.length === 0}
          onClick={() => onResolveAll('reject')}
        >
          {t('office.textdoc.review.rejectAll')}
        </button>
      </div>
      {revisions.length === 0 ? (
        <p className="muted td-pane-empty">{t('office.textdoc.review.empty')}</p>
      ) : (
        <ul className="td-pane-list" aria-label={t('office.textdoc.review.list')}>
          {revisions.map((r) => (
            <li key={r.key} className="td-revision" data-kind={r.kind}>
              <button type="button" className="td-revision-go" onClick={() => onGo(r)}>
                <span className="td-revision-kind">
                  {t(`office.textdoc.review.kind.${r.kind}`)}
                </span>
                <span className="td-revision-text">{snippet(r.text)}</span>
                <span className="muted td-revision-who">
                  {[r.author, when(r.date, i18n.language)].filter(Boolean).join(' · ')}
                </span>
              </button>
              {!disabled && (
                <span className="td-revision-actions">
                  <button
                    type="button"
                    aria-label={t('office.textdoc.review.acceptOne', { author: r.author })}
                    title={t('office.textdoc.review.accept')}
                    onClick={() => onResolve(r, 'accept')}
                  >
                    ✓
                  </button>
                  <button
                    type="button"
                    aria-label={t('office.textdoc.review.rejectOne', { author: r.author })}
                    title={t('office.textdoc.review.reject')}
                    onClick={() => onResolve(r, 'reject')}
                  >
                    ✗
                  </button>
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
    </PaneFrame>
  );
}
