// A button of the toolbar that opens a small panel under it. The panel is not modal (the board stays
// usable): Escape closes it and the focus goes back to the button; a press outside it, or the focus
// leaving it, closes it without taking the focus. When it opens the focus moves to its first field.
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useId,
  useRef,
  useState,
  type ReactNode,
} from 'react';

type Close = (restoreFocus?: boolean) => void;

const CloseContext = createContext<Close>(() => undefined);

/** Closes the panel the caller is in; the focus goes back to the button unless `restoreFocus` is false. */
export function usePopoverClose(): Close {
  return useContext(CloseContext);
}

interface Props {
  /** The accessible name of the button and of the panel. */
  label: string;
  /** The visible content of the button. */
  trigger: ReactNode;
  children: ReactNode;
  disabled?: boolean;
  /** Controlled open state (the commands open a panel from outside). */
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  className?: string;
  /** Tooltip of the button. */
  title?: string;
  /** Id of the visible detail in the trigger (a badge, the grouping property): the button's description. */
  describedBy?: string | undefined;
}

const FOCUSABLE = 'input, select, textarea, button:not(:disabled), [tabindex]:not([tabindex="-1"])';

export function ToolbarPopover({
  label,
  trigger,
  children,
  disabled,
  open: controlled,
  onOpenChange,
  className,
  title,
  describedBy,
}: Props) {
  const [inner, setInner] = useState(false);
  const open = controlled ?? inner;
  const id = useId();
  const root = useRef<HTMLDivElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const change = useRef(onOpenChange);
  useEffect(() => {
    change.current = onOpenChange;
  });

  const set = useCallback((next: boolean) => {
    setInner(next);
    change.current?.(next);
  }, []);

  const buttonId = `${id}-button`;
  const close = useCallback(
    (restoreFocus = true) => {
      set(false);
      if (restoreFocus) document.getElementById(buttonId)?.focus();
    },
    [set, buttonId],
  );

  // Dismissal: Escape (unless a field inside took it), a press outside.
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent): void => {
      if (e.key === 'Escape' && !e.defaultPrevented) close();
    };
    const onPress = (e: MouseEvent): void => {
      if (!root.current?.contains(e.target as Node)) set(false);
    };
    window.addEventListener('keydown', onKey);
    document.addEventListener('mousedown', onPress);
    return () => {
      window.removeEventListener('keydown', onKey);
      document.removeEventListener('mousedown', onPress);
    };
  }, [open, close, set]);

  // The focus moves into the panel when it opens (a field that asks for it, else the first one).
  useEffect(() => {
    if (!open) return;
    const el = panel.current;
    if (!el || el.contains(document.activeElement)) return;
    (
      el.querySelector<HTMLElement>('[data-autofocus]') ?? el.querySelector<HTMLElement>(FOCUSABLE)
    )?.focus();
  }, [open]);

  return (
    <div
      className={`bt-pop${className ? ' ' + className : ''}`}
      ref={root}
      onBlur={(e) => {
        // Focus left both the button and the panel (not to the page body: a click on the panel's
        // own text must not close it).
        const to = e.relatedTarget;
        if (open && to instanceof Node && !root.current?.contains(to)) set(false);
      }}
    >
      <button
        id={buttonId}
        type="button"
        className="bt-btn"
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        aria-label={label}
        aria-describedby={describedBy}
        title={title ?? label}
        disabled={disabled}
        onClick={() => set(!open)}
      >
        {trigger}
      </button>
      {open && (
        <div className="bt-panel" id={id} role="dialog" aria-label={label} ref={panel}>
          <CloseContext.Provider value={close}>{children}</CloseContext.Provider>
        </div>
      )}
    </div>
  );
}
