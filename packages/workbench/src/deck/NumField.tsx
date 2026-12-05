// A number the pane edits: typed freely, committed when it is left or Enter is pressed (so typing "12.5"
// is one undo step, not three), and put back to the value of the model when the entry is not a number.
import { useId, useState } from 'react';

export function NumField({
  label,
  value,
  onCommit,
  disabled = false,
  step = 1,
  min,
  max,
  suffix,
  decimals = 2,
  testId,
}: {
  label: string;
  value: number;
  onCommit: (v: number) => void;
  disabled?: boolean;
  step?: number;
  min?: number;
  max?: number;
  /** The unit shown after the box ("cm", "%"): part of the accessible label too. */
  suffix?: string;
  decimals?: number;
  testId?: string;
}) {
  const id = useId();
  const shown = String(Math.round(value * 10 ** decimals) / 10 ** decimals);
  // what is being typed, with the value of the model it started from: a change of the model drops it
  const [typing, setTyping] = useState<{ base: string; text: string } | null>(null);
  const draft = typing && typing.base === shown ? typing.text : null;
  const setDraft = (text: string | null): void =>
    setTyping(text === null ? null : { base: shown, text });
  const commit = (): void => {
    if (draft === null) return;
    const n = Number(draft.replace(',', '.'));
    setDraft(null);
    if (!Number.isFinite(n) || draft.trim() === '') return;
    const v = Math.min(Math.max(n, min ?? -Infinity), max ?? Infinity);
    if (v !== value) onCommit(v);
  };
  return (
    <label className="pp-num" htmlFor={id}>
      <span className="pp-num-label">{label}</span>
      <input
        id={id}
        type="number"
        inputMode="decimal"
        className="pp-num-input"
        value={draft ?? shown}
        step={step}
        {...(min !== undefined ? { min } : {})}
        {...(max !== undefined ? { max } : {})}
        disabled={disabled}
        {...(testId ? { 'data-testid': testId } : {})}
        aria-label={suffix ? `${label} (${suffix})` : label}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={commit}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault();
            commit();
          } else if (e.key === 'Escape' && draft !== null) {
            e.preventDefault();
            e.stopPropagation();
            setDraft(null);
          }
        }}
      />
      {suffix && <span className="pp-num-suffix">{suffix}</span>}
    </label>
  );
}
