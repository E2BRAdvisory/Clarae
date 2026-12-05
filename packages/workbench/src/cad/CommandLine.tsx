// The command line at the bottom of the drawing editor: the log of what was typed and answered, the
// prompt of the active tool with its options in square brackets (clickable, or typed by name or letter),
// and the input. Up and down walk through what was typed before; Tab completes a command name, and the
// names that match what is typed are offered below the line.
import { useEffect, useRef, useState, type RefObject } from 'react';
import { useTranslation } from 'react-i18next';
import { completeCommand } from './commandParser';

export interface LogLine {
  id: number;
  kind: 'cmd' | 'error' | 'info';
  text: string;
  /** The text a "Copy" button puts on the clipboard (the answer of a measurement). */
  copy?: string;
}

export interface LineOption {
  key: string;
  label: string;
  short: string;
}

interface Props {
  prompt: string;
  options?: LineOption[];
  lines: LogLine[];
  inputRef: RefObject<HTMLInputElement | null>;
  disabled?: boolean;
  /** Completion applies at the idle prompt only: a tool takes numbers, points and options. */
  completing?: boolean;
  onSubmit: (text: string) => void;
  onOption?: (key: string) => void;
}

export function CommandLine({
  prompt,
  options = [],
  lines,
  inputRef,
  disabled,
  completing = true,
  onSubmit,
  onOption,
}: Props) {
  const { t } = useTranslation();
  const [value, setValue] = useState('');
  const past = useRef<string[]>([]);
  const at = useRef(-1);
  const log = useRef<HTMLDivElement>(null);
  const [copied, setCopied] = useState(0);
  const names = completing ? completeCommand(value) : [];

  // the newest line stays in view
  useEffect(() => {
    const el = log.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [lines]);

  const submit = (): void => {
    const text = value;
    if (text.trim()) past.current = [text, ...past.current.slice(0, 99)];
    at.current = -1;
    setValue('');
    onSubmit(text);
  };

  const copy = (line: LogLine): void => {
    void navigator.clipboard?.writeText(line.copy ?? line.text).then(
      () => setCopied(line.id),
      () => undefined,
    );
  };

  return (
    <div className="cad-cmdline">
      <div
        className="cad-log"
        ref={log}
        role="log"
        aria-live="polite"
        aria-label={t('office.cad.history')}
      >
        {lines.map((l) => (
          <div key={l.id} className={`cad-log-line ${l.kind}`}>
            <span>{l.text}</span>
            {l.copy !== undefined && (
              <button
                className="cad-small-btn"
                aria-label={t('office.cad.copyResult')}
                title={t('office.cad.copyResult')}
                onClick={() => copy(l)}
              >
                {copied === l.id ? t('office.cad.copied') : t('office.cad.copy')}
              </button>
            )}
          </div>
        ))}
      </div>
      {names.length > 0 && (
        <ul className="cad-suggest" aria-label={t('office.cad.suggestions')}>
          {names.map((n) => (
            <li key={n}>
              <button
                className="cad-small-btn"
                tabIndex={-1}
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => {
                  setValue(n);
                  inputRef.current?.focus();
                }}
              >
                {n}
              </button>
            </li>
          ))}
        </ul>
      )}
      <div className="cad-input-row">
        <label className="cad-prompt" htmlFor="cad-command-input">
          {prompt}
        </label>
        {options.length > 0 && (
          <span className="cad-options" role="group" aria-label={t('office.cad.options')}>
            [
            {options.map((o, i) => (
              <span key={o.key}>
                {i > 0 && ' / '}
                <button
                  className="cad-option"
                  tabIndex={-1}
                  title={t('office.cad.optionHint', { short: o.short })}
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => {
                    onOption?.(o.key);
                    inputRef.current?.focus();
                  }}
                >
                  {o.label} ({o.short})
                </button>
              </span>
            ))}
            ]
          </span>
        )}
        <input
          id="cad-command-input"
          ref={inputRef}
          className="cad-input"
          data-office-undo=""
          value={value}
          disabled={disabled}
          spellCheck={false}
          autoComplete="off"
          aria-label={t('office.cad.commandLine')}
          placeholder={t('office.cad.commandPlaceholder')}
          onChange={(e) => setValue(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault();
              e.stopPropagation(); // the view's own Enter (repeat, confirm) is this submit
              submit();
            } else if (e.key === 'Tab' && names.length > 0) {
              // complete to the first name (the common start of all of them first)
              e.preventDefault();
              setValue(names[0] ?? value);
            } else if (e.key === 'ArrowUp' || e.key === 'ArrowDown') {
              e.preventDefault();
              const n = Math.min(
                past.current.length - 1,
                Math.max(-1, at.current + (e.key === 'ArrowUp' ? 1 : -1)),
              );
              at.current = n;
              setValue(n < 0 ? '' : (past.current[n] ?? ''));
            }
          }}
        />
      </div>
    </div>
  );
}
