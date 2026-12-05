// The find and replace bar of the office editors (ADR-0074): the query and its options, the count of
// matches, previous and next, and replacing one or all. It talks to the OfficeFind its editor
// registered (office/controller.ts); the editor draws the matches. Not wired to an editor yet.
import { useEffect, useRef, useState, type KeyboardEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { errorMessage } from '../../util/errors';
import './officeUi.css';
import type { FindQuery, FindResult, OfficeFind } from '../types';

export function FindBar({
  find,
  onClose,
  readOnly = false,
  initialText = '',
  focusReplace = false,
  wholeWordLabel,
}: {
  find: OfficeFind;
  onClose: () => void;
  /** The document cannot be changed: the replace row is not offered. */
  readOnly?: boolean;
  initialText?: string;
  /** The replace field has the focus first (office:replace) instead of the search field. */
  focusReplace?: boolean;
  /** Says what "whole word" means for this editor (a sheet matches the entire cell). */
  wholeWordLabel?: string;
}) {
  const { t } = useTranslation();
  const [query, setQuery] = useState<FindQuery>({
    text: initialText,
    matchCase: false,
    wholeWord: false,
    regex: false,
  });
  const [replacement, setReplacement] = useState('');
  const [answer, setResult] = useState<FindResult | null>(null);
  const [problem, setProblem] = useState('');
  const input = useRef<HTMLInputElement>(null);
  const replaceInput = useRef<HTMLInputElement>(null);
  const seq = useRef(0);

  useEffect(() => {
    if (focusReplace && replaceInput.current) replaceInput.current.focus();
    else {
      input.current?.focus();
      input.current?.select();
    }
    // only when the bar opens
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // The search follows the query; an answer that comes after a newer question is dropped.
  useEffect(() => {
    const mine = ++seq.current;
    // nothing to ask for an empty query: what is shown is derived from it below
    if (query.text === '') return;
    find.search(query).then(
      (r) => {
        if (seq.current !== mine) return;
        setResult(r);
        setProblem('');
      },
      (e: unknown) => {
        if (seq.current !== mine) return;
        setResult(null);
        setProblem(query.regex ? t('office.find.invalid') : errorMessage(e));
      },
    );
  }, [find, query, t]);

  const replace = (all: boolean): void => {
    void find.replace(replacement, all).then(
      () => find.search(query).then(setResult, () => setResult(null)),
      (e: unknown) => setProblem(errorMessage(e)),
    );
  };

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>): void => {
    if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      onClose();
    } else if (e.key === 'Enter' && e.target === input.current) {
      e.preventDefault();
      const r = e.shiftKey ? find.prev() : find.next();
      if (r) setResult(r);
    }
  };

  const option = (key: 'matchCase' | 'wholeWord' | 'regex') => (
    <button
      type="button"
      className="office-find-toggle"
      aria-pressed={query[key]}
      title={key === 'wholeWord' && wholeWordLabel ? wholeWordLabel : t(`office.find.${key}`)}
      aria-label={key === 'wholeWord' && wholeWordLabel ? wholeWordLabel : t(`office.find.${key}`)}
      onClick={() => setQuery((q) => ({ ...q, [key]: !q[key] }))}
    >
      {key === 'matchCase' ? 'Aa' : key === 'wholeWord' ? 'ab' : '.*'}
    </button>
  );

  // an empty query shows nothing, whatever the last answer was
  const empty = query.text === '';
  const result = empty ? null : answer;
  const status = empty
    ? ''
    : problem !== ''
      ? problem
      : result === null
        ? ''
        : result.count === 0
          ? t('office.find.none')
          : result.current >= 0
            ? t('office.find.position', { n: result.current + 1, total: result.count })
            : t('office.find.matches', { count: result.count });

  return (
    <div
      className="office-find"
      role="search"
      aria-label={t('office.find.label')}
      onKeyDown={onKeyDown}
    >
      <input
        ref={input}
        className="office-find-input"
        aria-label={t('office.find.search')}
        placeholder={t('office.find.search')}
        spellCheck={false}
        value={query.text}
        onChange={(e) => setQuery((q) => ({ ...q, text: e.target.value }))}
      />
      {option('matchCase')}
      {option('wholeWord')}
      {option('regex')}
      <span className="office-find-status" role="status" aria-live="polite">
        {status}
      </span>
      <button
        type="button"
        aria-label={t('office.find.previous')}
        title={t('office.find.previous')}
        disabled={!result || result.count === 0}
        onClick={() => {
          const r = find.prev();
          if (r) setResult(r);
        }}
      >
        ↑
      </button>
      <button
        type="button"
        aria-label={t('office.find.next')}
        title={t('office.find.next')}
        disabled={!result || result.count === 0}
        onClick={() => {
          const r = find.next();
          if (r) setResult(r);
        }}
      >
        ↓
      </button>
      {!readOnly && (
        <>
          <input
            ref={replaceInput}
            className="office-find-input"
            aria-label={t('office.find.replaceWith')}
            placeholder={t('office.find.replaceWith')}
            spellCheck={false}
            value={replacement}
            onChange={(e) => setReplacement(e.target.value)}
          />
          <button
            type="button"
            disabled={!result || result.count === 0}
            onClick={() => replace(false)}
          >
            {t('office.find.replaceOne')}
          </button>
          <button
            type="button"
            disabled={!result || result.count === 0}
            onClick={() => replace(true)}
          >
            {t('office.find.replaceAll')}
          </button>
        </>
      )}
      <button
        type="button"
        aria-label={t('office.find.close')}
        title={t('office.find.close')}
        onClick={onClose}
      >
        ×
      </button>
    </div>
  );
}
