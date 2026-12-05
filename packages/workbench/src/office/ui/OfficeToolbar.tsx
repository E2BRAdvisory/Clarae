// The toolbar parts the four office editors share (ADR-0074): a labelled toolbar, groups, separators,
// buttons (a pressed state for the ones that toggle) and selects. Only the markup and the behaviour
// are here: each editor passes its own class so its stylesheet (tokens only) keeps drawing it.
import {
  createContext,
  useContext,
  useEffect,
  useId,
  useRef,
  useState,
  type MouseEvent,
  type ReactNode,
} from 'react';
import './officeUi.css';

const cx = (...parts: (string | false | undefined)[]): string => parts.filter(Boolean).join(' ');

export function OfficeToolbar({
  label,
  className,
  children,
}: {
  /** The accessible name of the toolbar (translated). */
  label: string;
  className?: string;
  children: ReactNode;
}) {
  return (
    <div className={cx('office-toolbar', className)} role="toolbar" aria-label={label}>
      {children}
    </div>
  );
}

export function ToolGroup({
  className,
  label,
  children,
}: {
  className?: string;
  /** Names the group for assistive technology (a role="group" is added). */
  label?: string;
  children: ReactNode;
}) {
  return (
    <span
      className={cx('office-tool-group', className)}
      {...(label !== undefined ? { role: 'group', 'aria-label': label } : {})}
    >
      {children}
    </span>
  );
}

export function ToolSeparator({ className }: { className?: string }) {
  return <span className={cx('office-tool-sep', className)} aria-hidden="true" />;
}

const keepFocus = (e: MouseEvent): void => e.preventDefault();

export function ToolButton({
  label,
  title,
  onClick,
  disabled,
  pressed,
  className,
  keepSelection = true,
  testId,
  children,
}: {
  /** The accessible name (translated); also the tooltip unless `title` says more (a hotkey). */
  label: string;
  title?: string;
  onClick: () => void;
  disabled?: boolean;
  /** Present for the buttons that toggle: it becomes aria-pressed. */
  pressed?: boolean;
  className?: string;
  /**
   * A press does not take the focus (mousedown is cancelled), so the selection of the editor under
   * the toolbar survives it. A button whose click must first let the field that has the focus commit
   * (the cell being edited) turns this off.
   */
  keepSelection?: boolean;
  testId?: string;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      className={cx('office-tool', className)}
      aria-label={label}
      title={title ?? label}
      {...(pressed !== undefined ? { 'aria-pressed': pressed } : {})}
      {...(testId !== undefined ? { 'data-testid': testId } : {})}
      disabled={disabled}
      {...(keepSelection ? { onMouseDown: keepFocus } : {})}
      onClick={onClick}
    >
      {children}
    </button>
  );
}

export function ToolSelect({
  label,
  value,
  onChange,
  disabled,
  className,
  children,
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  disabled?: boolean;
  className?: string;
  /** The <option> elements. */
  children: ReactNode;
}) {
  return (
    <select
      className={cx('office-tool-select', className)}
      aria-label={label}
      value={value}
      disabled={disabled}
      onChange={(e) => onChange(e.target.value)}
    >
      {children}
    </select>
  );
}

/**
 * A colour button: the native colour picker, committed once when it closes (the "change" event), so
 * that dragging in it is not an undo step per pixel. `value` is "#rrggbb".
 */
export function ColorInput({
  label,
  value,
  onCommit,
  disabled,
  className,
  testId,
}: {
  label: string;
  value: string;
  onCommit: (hex: string) => void;
  disabled?: boolean;
  className?: string;
  testId?: string;
}) {
  const ref = useRef<HTMLInputElement>(null);
  const commit = useRef(onCommit);
  useEffect(() => {
    commit.current = onCommit;
  });
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const on = (): void => commit.current(el.value);
    el.addEventListener('change', on);
    return () => el.removeEventListener('change', on);
  }, []);
  // the input is uncontrolled while the picker is open; the value of the document follows after it
  useEffect(() => {
    if (ref.current) ref.current.value = value;
  }, [value]);
  return (
    <input
      ref={ref}
      type="color"
      className={cx('office-color', className)}
      aria-label={label}
      title={label}
      defaultValue={value}
      disabled={disabled}
      {...(testId !== undefined ? { 'data-testid': testId } : {})}
    />
  );
}

const PopoverClose = createContext<() => void>(() => undefined);

/** For the content of a ToolPopover: closes the panel and gives the focus back to its button. */
export const usePopoverClose = (): (() => void) => useContext(PopoverClose);

/**
 * A button that opens a small panel under it (borders, more options): Escape or a press outside closes
 * it, and the focus goes back to the button. The content closes it with usePopoverClose().
 */
export function ToolPopover({
  label,
  disabled,
  className,
  testId,
  button,
  panel,
}: {
  label: string;
  disabled?: boolean;
  className?: string;
  testId?: string;
  /** What the button shows. */
  button: ReactNode;
  panel: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const root = useRef<HTMLSpanElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const id = useId();
  useEffect(() => {
    if (!open) return;
    const away = (e: Event): void => {
      if (root.current && !root.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('mousedown', away);
    return () => document.removeEventListener('mousedown', away);
  }, [open]);
  const close = (): void => {
    setOpen(false);
    trigger.current?.focus();
  };
  return (
    <span
      ref={root}
      className="office-popover"
      onKeyDown={(e) => {
        if (e.key === 'Escape' && open) {
          e.preventDefault();
          e.stopPropagation();
          close();
        }
      }}
    >
      <button
        ref={trigger}
        type="button"
        className={cx('office-tool', className)}
        aria-label={label}
        title={label}
        aria-haspopup="true"
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        disabled={disabled}
        {...(testId !== undefined ? { 'data-testid': testId } : {})}
        onClick={() => setOpen((o) => !o)}
      >
        {button}
      </button>
      {open && (
        <div id={id} className="office-popover-panel" role="group" aria-label={label}>
          <PopoverClose.Provider value={close}>{panel}</PopoverClose.Provider>
        </div>
      )}
    </span>
  );
}
