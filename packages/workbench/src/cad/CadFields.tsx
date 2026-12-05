// Small inputs the drawing panels share: a number committed when the field is left or on Enter, and a canvas
// that reads the theme again when the tokens change (light and dark) so a swatch drawn on it keeps its contrast.
import { useEffect, useRef, useState } from 'react';
import type { Theme } from './geometry';
import { readTheme } from './paint';

/**
 * A number typed in a field: committed on Enter and on leaving it, when it is a number the panel takes
 * (`accept`); otherwise the field goes back to the value it had. It follows the value from outside (an undo, the
 * selection changing) as long as it is not being typed in.
 */
export function NumberField({
  value,
  label,
  accept,
  disabled,
  step,
  onCommit,
  testId,
}: {
  value: number;
  label: string;
  accept: (n: number) => boolean;
  disabled?: boolean;
  step?: number;
  onCommit: (n: number) => void;
  testId?: string;
}) {
  const [text, setText] = useState(String(value));
  const [seen, setSeen] = useState(value);
  // the number sent and not yet answered: Enter and then leaving the field must not send it twice
  const [sent, setSent] = useState<number | null>(null);
  if (seen !== value) {
    setSeen(value);
    setText(String(value));
    setSent(null);
  }
  const commit = (): void => {
    const n = Number(text);
    if (text.trim() !== '' && Number.isFinite(n) && accept(n)) {
      if (n === value || sent === n) return;
      setSent(n);
      onCommit(n);
    } else setText(String(value));
  };
  return (
    <input
      type="number"
      className="cad-number"
      value={text}
      step={step ?? 'any'}
      disabled={disabled}
      aria-label={label}
      data-testid={testId}
      onChange={(e) => {
        setSent(null);
        setText(e.target.value);
      }}
      onBlur={commit}
      onKeyDown={(e) => {
        // the view and the command line listen to the keys of the editor: a number field keeps its own
        e.stopPropagation();
        if (e.key === 'Enter') commit();
        else if (e.key === 'Escape') {
          setSent(null);
          setText(String(value));
        }
      }}
    />
  );
}

/**
 * A text typed in a field: committed on Enter and on leaving it when it changed; Escape puts the old one back.
 * The text of a replaced dimension, the value of an attribute.
 */
export function TextField({
  value,
  label,
  placeholder,
  disabled,
  onCommit,
  testId,
}: {
  value: string;
  label: string;
  placeholder?: string;
  disabled?: boolean;
  onCommit: (text: string) => void;
  testId?: string;
}) {
  const [text, setText] = useState(value);
  const [seen, setSeen] = useState(value);
  // what was sent and not yet answered: Enter and then leaving the field must not send it twice
  const [sent, setSent] = useState<string | null>(null);
  if (seen !== value) {
    setSeen(value);
    setText(value);
    setSent(null);
  }
  const commit = (): void => {
    if (text === value || sent === text) return;
    setSent(text);
    onCommit(text);
  };
  return (
    <input
      className="cad-text-field"
      value={text}
      spellCheck={false}
      disabled={disabled}
      aria-label={label}
      data-testid={testId}
      {...(placeholder !== undefined ? { placeholder } : {})}
      onChange={(e) => {
        setSent(null);
        setText(e.target.value);
      }}
      onBlur={commit}
      onKeyDown={(e) => {
        e.stopPropagation();
        if (e.key === 'Enter') commit();
        else if (e.key === 'Escape') {
          setSent(null);
          setText(value);
        }
      }}
    />
  );
}

/** The size in CSS pixels of the swatches (the CSS gives the canvas the same). */
export const SWATCH_PX = 44;

/**
 * A square canvas painted by `draw` with the colors of the theme. It is painted again when the value of the
 * draw changes (its dependencies) and when the theme does. Nothing is drawn where the canvas has no 2D context.
 */
export function Swatch({
  draw,
  deps,
  label,
}: {
  draw: (ctx: CanvasRenderingContext2D, theme: Theme, size: number) => void;
  deps: readonly unknown[];
  label?: string;
}) {
  const ref = useRef<HTMLCanvasElement>(null);
  const [themeRev, setThemeRev] = useState(0);
  useEffect(() => {
    if (typeof MutationObserver === 'undefined') return;
    const mo = new MutationObserver(() => setThemeRev((n) => n + 1));
    mo.observe(document.documentElement, { attributes: true });
    return () => mo.disconnect();
  }, []);
  useEffect(() => {
    const canvas = ref.current;
    const ctx = canvas?.getContext('2d');
    if (!canvas || !ctx) return;
    const dpr = window.devicePixelRatio || 1;
    canvas.width = Math.round(SWATCH_PX * dpr);
    canvas.height = Math.round(SWATCH_PX * dpr);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, SWATCH_PX, SWATCH_PX);
    draw(ctx, readTheme(canvas), SWATCH_PX);
    // draw is a closure over the same values as deps
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, themeRev]);
  return (
    <canvas
      ref={ref}
      className="cad-swatch"
      width={SWATCH_PX}
      height={SWATCH_PX}
      {...(label ? { role: 'img', 'aria-label': label } : { 'aria-hidden': true })}
    />
  );
}
