// Pure helpers of the toolbar of a kanban tab: the properties a sort or a group can use, the sort
// rules as a list to edit, and the search of a list of options. No React, no backend.
import type { BaseColumn, BaseInfo, BaseViewInfo, SortSpec, ViewPatch, ViewType } from '../types';
import { availableColumns, sameProp, toggleColumn } from '../model';

export const LAYOUTS: readonly ViewType[] = ['table', 'cards', 'list', 'kanban'];

/** Whether the core knows this layout (a view of another type shows as unsupported). */
export function isLayout(type: string): type is ViewType {
  return (LAYOUTS as readonly string[]).includes(type);
}

export interface PropertyOption {
  id: string;
  /** What the list shows: the translated name of a file property, else the id. */
  label: string;
}

/** The i18n key of a property of the file (`file.mtime` -> `mtime`), or null for any other. */
export function filePropKey(id: string): string | null {
  const m = /^file\.(\w+)$/.exec(id);
  return m ? (m[1] ?? null) : null;
}

/**
 * The properties a sort or a group can use: those of the file, the formulas of the base, the
 * frontmatter keys the vault knows, and `extra` (the status a kanban groups by, the keys a view
 * sorts on) so that what the view already uses is always in the list.
 */
export function propertyOptions(
  info: BaseInfo,
  keys: readonly string[],
  extra: readonly string[],
  label: (id: string) => string,
): PropertyOption[] {
  const out = availableColumns(info, keys).map((c) => ({ id: c.id, label: label(c.id) }));
  for (const id of extra)
    if (id && !out.some((o) => sameProp(o.id, id))) out.push({ id, label: label(id) });
  return out;
}

/** The properties the sort rules and the group of a view already name. */
export function usedProperties(view: BaseViewInfo): string[] {
  return [...view.sort.map((s) => s.property), ...(view.groupBy ? [view.groupBy.property] : [])];
}

export interface ListItem {
  id: string;
  label: string;
}

/** The items matching what was typed: a label or an id containing it, those starting with it first. */
export function filterItems<T extends ListItem>(items: readonly T[], typed: string): T[] {
  const q = typed.trim().toLowerCase();
  if (!q) return [...items];
  const starts: T[] = [];
  const contains: T[] = [];
  for (const it of items) {
    const label = it.label.toLowerCase();
    const id = it.id.toLowerCase();
    if (label.startsWith(q) || id.startsWith(q)) starts.push(it);
    else if (label.includes(q) || id.includes(q)) contains.push(it);
  }
  return [...starts, ...contains];
}

/** The rules with one more, ascending (a property already sorted on is not added twice). */
export function addSortRule(rules: readonly SortSpec[], property: string): SortSpec[] {
  if (rules.some((r) => sameProp(r.property, property))) return [...rules];
  return [...rules, { property, direction: 'ASC' }];
}

/** The rule at index i on another property (that property loses its other rule, if it had one). */
export function setSortProperty(
  rules: readonly SortSpec[],
  i: number,
  property: string,
): SortSpec[] {
  return rules
    .map((r, at) => (at === i ? { ...r, property } : r))
    .filter((r, at) => at === i || !sameProp(r.property, property));
}

export function setSortDirection(
  rules: readonly SortSpec[],
  i: number,
  direction: SortSpec['direction'],
): SortSpec[] {
  return rules.map((r, at) => (at === i ? { ...r, direction } : r));
}

export function removeSortRule(rules: readonly SortSpec[], i: number): SortSpec[] {
  return rules.filter((_, at) => at !== i);
}

/** The view shown after the view at `removed` is gone (`current` is the one shown before). */
export function viewAfterRemoval(current: number, removed: number, count: number): number {
  const left = count - 1;
  const next = removed < current ? current - 1 : current;
  return Math.max(0, Math.min(next, left - 1));
}

// --- Properties shown (the Properties panel) -------------------------------------------------

/**
 * The properties every card of a kanban shows, whatever the user chooses: the title, the group, and the
 * fields the board is made of. They are listed as shown and cannot be hidden.
 */
export function kanbanFixed(view: BaseViewInfo): string[] {
  const k = view.kanban;
  return [
    'file.name',
    'file.heading',
    view.groupBy?.property ?? 'status',
    ...(k ? [k.priority, k.due, k.statusChanged, k.order, k.progress] : []),
  ].filter(Boolean);
}

/** Whether the property is one a kanban card always shows. */
export const isFixed = (view: BaseViewInfo, id: string): boolean =>
  view.type === 'kanban' && kanbanFixed(view).some((f) => sameProp(f, id));

/**
 * The properties a view shows. A table, cards or list: its `order` (a view without one shows the
 * name). A kanban: the fixed ones, then its `kanban.meta` (the chips of the card): the core builds a
 * kanban from its options and never reads `order`, so `meta` is the list the Properties panel edits.
 */
export function shownProperties(view: BaseViewInfo): string[] {
  if (view.type === 'kanban') return [...kanbanFixed(view), ...(view.kanban?.meta ?? [])];
  return view.order.length ? view.order : ['file.name'];
}

/** The patch that shows or hides a property of the view; null for one that cannot be hidden. */
export function toggleShown(view: BaseViewInfo, id: string): ViewPatch | null {
  if (isFixed(view, id)) return null;
  if (view.type === 'kanban' && view.kanban) {
    const meta = view.kanban.meta;
    const next = meta.some((m) => sameProp(m, id))
      ? meta.filter((m) => !sameProp(m, id))
      : [...meta, id];
    return { kanban: { ...view.kanban, meta: next } };
  }
  return { order: toggleColumn(shownProperties(view), id) };
}

/** The patch that adds a property to the view (it is shown after the others); null when already shown. */
export function addShown(view: BaseViewInfo, id: string): ViewPatch | null {
  if (shownProperties(view).some((s) => sameProp(s, id))) return null;
  return toggleShown(view, id);
}

/** A name a new frontmatter property can have: letters, digits, "_" and "-", no spaces. */
export const isPropertyName = (s: string): boolean => /^[\p{L}_][\p{L}\p{N}_-]*$/u.test(s);

/**
 * The name the view shows for a property, when the user gave it one: a column whose name is not what the
 * property is called by default (its id, or the translated name of a file property).
 */
export function customName(
  columns: readonly BaseColumn[] | undefined,
  id: string,
  defaults: readonly string[],
): string {
  const c = columns?.find((x) => sameProp(x.id, id));
  return c && !defaults.includes(c.name) ? c.name : '';
}
