// The application hotkey listener of App (commandForEvent on window), for the tests of views whose keys
// are commands of the registry: a view test does not mount App, so it installs this one instead.
import { commandForEvent } from '../commands/registry';
import { useSettings } from '../state/settings';

/** Starts listening on window as App does; returns the way to stop. */
export function installHotkeys(): () => void {
  const onKey = (e: KeyboardEvent): void => {
    if (e.defaultPrevented || e.isComposing) return;
    const c = commandForEvent(e, useSettings.getState().hotkeys);
    if (!c) return;
    e.preventDefault();
    void c.run();
  };
  window.addEventListener('keydown', onKey);
  return () => window.removeEventListener('keydown', onKey);
}
