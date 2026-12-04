// The command line at the bottom of the drawing editor: the log of what was typed and answered, the
// prompt of the active tool and the input. Up and down walk through what was typed before.
import { useEffect, useRef, useState, type RefObject } from 'react';
import { useTranslation } from 'react-i18next';

export interface LogLine {
  id: number;
  kind: 'cmd' | 'error' | 'info';
  text: string;
}

interface Props {
  prompt: string;
  lines: LogLine[];
  inputRef: RefObject<HTMLInputElement | null>;
  disabled?: boolean;
  onSubmit: (text: string) => void;
}

export function CommandLine({ prompt, lines, inputRef, disabled, onSubmit }: Props) {
  const { t } = useTranslation();
  const [value, setValue] = useState('');
  const past = useRef<string[]>([]);
  const at = useRef(-1);
  const log = useRef<HTMLDivElement>(null);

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
            {l.text}
          </div>
        ))}
      </div>
      <label className="cad-input-row">
        <span className="cad-prompt">{prompt}</span>
        <input
          ref={inputRef}
          className="cad-input"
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
      </label>
    </div>
  );
}
