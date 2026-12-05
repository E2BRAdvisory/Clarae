// The catalog of the functions the engine evaluates (SheetAPI.Functions): asked for once and kept,
// because it does not depend on the document. Insert Function lists it; the help on the arguments reads
// the signature of the function being typed.
import { api } from '../app/api';
import type { FuncInfo } from './signature';

let catalog: Promise<FuncInfo[]> | null = null;

export function loadFunctions(): Promise<FuncInfo[]> {
  catalog ??= Promise.resolve()
    .then(() => api.sheet.functions())
    .then((l) => (l ?? []) as FuncInfo[])
    .catch((e: unknown) => {
      catalog = null; // asked for again next time
      throw e;
    });
  return catalog;
}

/** For tests: forgets the catalog. */
export function resetFunctions(): void {
  catalog = null;
}

export const functionIndex = (list: readonly FuncInfo[]): ReadonlyMap<string, FuncInfo> =>
  new Map(list.map((f) => [f.name, f] as const));
