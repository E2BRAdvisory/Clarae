import { useEffect, useRef, useState } from 'react';

interface Props {
  /** What goes to the clipboard. */
  text: string;
  label: string;
  /** Shown for a moment after the copy. */
  copiedLabel: string;
  /** The accessible name, when the label alone does not say what is copied. */
  ariaLabel?: string;
  className?: string;
}

/** How long the button says it copied. */
export const COPIED_MS = 2000;

/** A button that puts text on the clipboard and says so. A blocked clipboard leaves the text selectable. */
export function CopyButton({ text, label, copiedLabel, ariaLabel, className }: Props) {
  const [copied, setCopied] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);

  const copy = async (): Promise<void> => {
    try {
      await navigator.clipboard.writeText(text);
    } catch {
      return; // clipboard unavailable: the text is on screen anyway
    }
    setCopied(true);
    clearTimeout(timer.current);
    timer.current = setTimeout(() => setCopied(false), COPIED_MS);
  };

  return (
    <button
      type="button"
      className={className}
      aria-label={ariaLabel ? (copied ? `${ariaLabel} (${copiedLabel})` : ariaLabel) : undefined}
      onClick={() => void copy()}
    >
      {copied ? copiedLabel : label}
    </button>
  );
}
