// The comments pane the editors share (ADR-0074, ADR-0080 wave 2): the threads of a document, a reply, resolve
// and reopen, delete, and a click that goes to the anchor of the comment. The editor owns the comments and
// their anchors; this only draws them and reports what the user asked for. Tokens only (officeUi.css).
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import './officeUi.css';
import type { OfficeComment } from '../types';

export interface CommentsPaneProps {
  /** The comments to show, in order; replies follow their `parentId`. */
  comments: readonly OfficeComment[];
  /** The thread the document's cursor is in, or the one last chosen. */
  activeId: string | null;
  /** The document cannot be changed: threads are read, not answered. */
  readOnly: boolean;
  /** A new comment is being written (the editor has the range it will be anchored to). */
  composing: boolean;
  onCompose: () => void;
  onCancelCompose: () => void;
  onSubmitNew: (text: string) => void;
  onReply: (parentId: string, text: string) => void;
  onToggleDone: (id: string) => void;
  onDelete: (id: string) => void;
  /** Goes to the anchor of a comment. */
  onGo: (id: string) => void;
  onClose: () => void;
  /** Whether there is something to comment on now (a selection, a shape...). */
  canCompose: boolean;
  testId?: string;
}

/** The threads: each comment without a parent, with the replies of the list that name it. */
export function threadsOf(
  list: readonly OfficeComment[],
): { root: OfficeComment; replies: OfficeComment[] }[] {
  const roots = list.filter((c) => !c.parentId);
  return roots.map((root) => ({ root, replies: list.filter((c) => c.parentId === root.id) }));
}

function When({ iso }: { iso: string | undefined }) {
  const { i18n } = useTranslation();
  if (!iso) return null;
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return null;
  return (
    <time className="office-comment-date muted" dateTime={iso}>
      {d.toLocaleString(i18n.language, { dateStyle: 'medium', timeStyle: 'short' })}
    </time>
  );
}

/** A text box that submits with Ctrl/Cmd+Enter and cancels with Escape. */
function Composer({
  label,
  submit,
  onSubmit,
  onCancel,
}: {
  label: string;
  submit: string;
  onSubmit: (text: string) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const [text, setText] = useState('');
  const box = useRef<HTMLTextAreaElement>(null);
  useEffect(() => box.current?.focus(), []);
  const send = (): void => {
    if (text.trim() !== '') onSubmit(text.trim());
  };
  return (
    <div className="office-comment-composer">
      <textarea
        ref={box}
        aria-label={label}
        rows={3}
        value={text}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Escape') {
            e.preventDefault();
            e.stopPropagation();
            onCancel();
          } else if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
            e.preventDefault();
            send();
          }
        }}
      />
      <div className="office-comment-composer-actions">
        <button type="button" disabled={text.trim() === ''} onClick={send}>
          {submit}
        </button>
        <button type="button" onClick={onCancel}>
          {t('office.comments.cancel')}
        </button>
      </div>
    </div>
  );
}

function Entry({ c, reply }: { c: OfficeComment; reply?: boolean }) {
  return (
    <div className={reply ? 'office-comment office-comment-reply' : 'office-comment'}>
      <div className="office-comment-head">
        <strong className="office-comment-author">{c.author}</strong>
        <When iso={c.date} />
      </div>
      <p className="office-comment-text">{c.text}</p>
    </div>
  );
}

export function CommentsPane(p: CommentsPaneProps) {
  const { t } = useTranslation();
  const [replying, setReplying] = useState<string | null>(null);
  const threads = threadsOf(p.comments);
  const testId = p.testId ?? 'office-comments-pane';
  return (
    <aside
      className="office-pane"
      aria-label={t('office.comments.title')}
      data-testid={testId}
      onKeyDown={(e) => {
        if (e.key === 'Escape') {
          e.stopPropagation();
          p.onClose();
        }
      }}
    >
      <header className="office-pane-head">
        <h3>{t('office.comments.title')}</h3>
        <button
          type="button"
          aria-label={t('office.comments.close')}
          title={t('office.comments.close')}
          onClick={p.onClose}
        >
          ×
        </button>
      </header>
      {!p.readOnly && (
        <div className="office-pane-actions">
          <button
            type="button"
            data-testid={testId + '-new'}
            disabled={!p.canCompose || p.composing}
            onClick={p.onCompose}
          >
            {t('office.comments.new')}
          </button>
        </div>
      )}
      {p.composing && (
        <Composer
          label={t('office.comments.newLabel')}
          submit={t('office.comments.add')}
          onSubmit={p.onSubmitNew}
          onCancel={p.onCancelCompose}
        />
      )}
      {threads.length === 0 && !p.composing ? (
        <p className="muted office-pane-empty">{t('office.comments.empty')}</p>
      ) : (
        <ul className="office-pane-list" aria-label={t('office.comments.threads')}>
          {threads.map(({ root, replies }) => (
            <li
              key={root.id}
              className={'office-thread' + (root.done ? ' office-thread-done' : '')}
              aria-current={p.activeId === root.id ? 'true' : undefined}
              data-testid="office-comment-thread"
            >
              <button
                type="button"
                className="office-thread-go"
                aria-label={t('office.comments.go', { author: root.author })}
                onClick={() => p.onGo(root.id)}
              >
                <Entry c={root} />
              </button>
              {replies.map((r) => (
                <div key={r.id} className="office-comment-row">
                  <Entry c={r} reply />
                  {!p.readOnly && (
                    <button
                      type="button"
                      className="office-comment-remove"
                      aria-label={t('office.comments.deleteReply', { author: r.author })}
                      title={t('office.comments.deleteReply', { author: r.author })}
                      onClick={() => p.onDelete(r.id)}
                    >
                      ×
                    </button>
                  )}
                </div>
              ))}
              {root.done && (
                <p className="office-comment-done muted">{t('office.comments.resolved')}</p>
              )}
              {!p.readOnly && (
                <div className="office-thread-actions">
                  <button type="button" onClick={() => setReplying(root.id)}>
                    {t('office.comments.reply')}
                  </button>
                  <button type="button" onClick={() => p.onToggleDone(root.id)}>
                    {root.done ? t('office.comments.reopen') : t('office.comments.resolve')}
                  </button>
                  <button type="button" onClick={() => p.onDelete(root.id)}>
                    {t('office.comments.delete')}
                  </button>
                </div>
              )}
              {replying === root.id && (
                <Composer
                  label={t('office.comments.replyLabel')}
                  submit={t('office.comments.send')}
                  onSubmit={(text) => {
                    setReplying(null);
                    p.onReply(root.id, text);
                  }}
                  onCancel={() => setReplying(null)}
                />
              )}
            </li>
          ))}
        </ul>
      )}
    </aside>
  );
}
