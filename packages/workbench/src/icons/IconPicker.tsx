// The icon picker of a file or folder (context menu › "Change icon…", ADR-0071). Fetched the first
// time it opens (lazyView in App.tsx), with the catalog of the set it shows.
import { useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { create } from 'zustand';
import { Dialog } from '@clarae/ui';
import { displayPath } from '../embeds/media';
import { loadCatalog, useCatalogs } from './catalog';
import { ShapeSvg, CustomIcon } from './CustomIcon';
import { ICON_SETS, iconId, parseIconId, type IconSet } from './model';
import { useIconPicker, useIcons } from './store';
import './icons.css';

/** At most this many icons are drawn at once: a search narrows the rest. */
export const MAX_SHOWN = 240;
const COLUMNS = 10;
const RECENT_MAX = 20;

/** The icons chosen in this session, most recent first. */
const useRecent = create<{ ids: string[]; add: (id: string) => void }>((set) => ({
  ids: [],
  add: (id) => set((s) => ({ ids: [id, ...s.ids.filter((x) => x !== id)].slice(0, RECENT_MAX) })),
}));

/** Lower-case words of an icon name: "RocketLaunch" and "rocket-launch" both match "rocket launch". */
const words = (name: string): string =>
  name
    .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
    .replace(/[-_]/g, ' ')
    .toLowerCase();

/** The names that contain every word of the query, the ones that start with it first. */
export function searchNames(names: readonly string[], query: string): string[] {
  const terms = query.toLowerCase().split(/\s+/).filter(Boolean);
  if (terms.length === 0) return [...names];
  const hits = names.filter((n) => {
    const w = words(n);
    const flat = w.replace(/ /g, '');
    return terms.every((t) => w.includes(t) || flat.includes(t));
  });
  const first = terms[0]!;
  return hits.sort((a, b) => {
    const pa = words(a).startsWith(first) ? 0 : 1;
    const pb = words(b).startsWith(first) ? 0 : 1;
    return pa - pb || a.localeCompare(b);
  });
}

export function IconPicker() {
  const { t } = useTranslation();
  const target = useIconPicker((s) => s.target) ?? '';
  const close = useIconPicker((s) => s.close);
  const current = useIcons((s) => (Object.hasOwn(s.map, target) ? s.map[target] : undefined));
  const recent = useRecent((s) => s.ids);
  const [set, setSet] = useState<IconSet>((current && parseIconId(current)?.set) || 'mui');
  const [query, setQuery] = useState('');
  const [focus, setFocus] = useState(0);
  const catalog = useCatalogs((s) => s.loaded[set]);
  const [failed, setFailed] = useState(false);
  const grid = useRef<HTMLDivElement>(null);

  useEffect(() => {
    let alive = true;
    loadCatalog(set).then(
      () => alive && setFailed(false),
      () => alive && setFailed(true),
    );
    return () => {
      alive = false;
    };
  }, [set]);

  const matches = useMemo(
    () => (catalog ? searchNames(catalog.names, query) : []),
    [catalog, query],
  );
  const shown = matches.slice(0, MAX_SHOWN);

  const choose = (name: string): void => {
    const id = iconId(set, name);
    useIcons.getState().set(target, id);
    useRecent.getState().add(id);
    close();
  };
  const remove = (): void => {
    useIcons.getState().set(target, null);
    close();
  };

  const moveFocus = (to: number): void => {
    const i = Math.max(0, Math.min(shown.length - 1, to));
    setFocus(i);
    grid.current?.querySelectorAll<HTMLButtonElement>('button')[i]?.focus();
  };
  const onGridKey = (e: React.KeyboardEvent): void => {
    const step: Record<string, number> = {
      ArrowRight: 1,
      ArrowLeft: -1,
      ArrowDown: COLUMNS,
      ArrowUp: -COLUMNS,
    };
    if (e.key in step) {
      e.preventDefault();
      moveFocus(focus + step[e.key]!);
    } else if (e.key === 'Home') {
      e.preventDefault();
      moveFocus(0);
    } else if (e.key === 'End') {
      e.preventDefault();
      moveFocus(shown.length - 1);
    }
  };

  const setLabel: Record<IconSet, string> = {
    mui: t('icons.setMui'),
    'fa-solid': t('icons.setFaSolid'),
    'fa-regular': t('icons.setFaRegular'),
  };

  return (
    <Dialog
      title={t('icons.pickerTitle', { name: displayPath(target) })}
      onClose={close}
      closeOnBackdrop
      classNames={{ backdrop: 'modal-backdrop', dialog: 'modal dialog icon-picker' }}
      actions={
        <>
          {current && (
            <button type="button" onClick={remove}>
              {t('icons.remove')}
            </button>
          )}
          <button type="button" onClick={close}>
            {t('common.cancel')}
          </button>
        </>
      }
    >
      <input
        type="search"
        className="icon-picker__search"
        aria-label={t('icons.search')}
        placeholder={t('icons.search')}
        value={query}
        autoFocus
        onChange={(e) => {
          setQuery(e.target.value);
          setFocus(0);
        }}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && shown[0]) {
            e.preventDefault();
            choose(shown[0]);
          } else if (e.key === 'ArrowDown' && shown.length) {
            e.preventDefault();
            moveFocus(0);
          }
        }}
      />
      <div className="icon-picker__sets" role="radiogroup" aria-label={t('icons.set')}>
        {ICON_SETS.map((s) => (
          <button
            key={s}
            type="button"
            role="radio"
            aria-checked={s === set}
            className={s === set ? 'active' : ''}
            onClick={() => {
              setSet(s);
              setFocus(0);
            }}
          >
            {setLabel[s]}
          </button>
        ))}
      </div>
      {recent.length > 0 && !query && (
        <div className="icon-picker__recent" aria-label={t('icons.recent')} role="group">
          {recent.map((id) => (
            <button
              key={id}
              type="button"
              title={id}
              aria-label={id}
              onClick={() => {
                useIcons.getState().set(target, id);
                useRecent.getState().add(id);
                close();
              }}
            >
              <CustomIcon id={id} size={20} fallback={<span className="icon-picker__blank" />} />
            </button>
          ))}
        </div>
      )}
      <div
        ref={grid}
        className="icon-picker__grid"
        role="group"
        aria-label={setLabel[set]}
        onKeyDown={onGridKey}
      >
        {shown.map((name, i) => {
          const shape = catalog?.get(name);
          const id = iconId(set, name);
          return (
            <button
              key={name}
              type="button"
              title={name}
              aria-label={name}
              aria-pressed={id === current}
              tabIndex={i === focus ? 0 : -1}
              onFocus={() => setFocus(i)}
              onClick={() => choose(name)}
            >
              {shape && <ShapeSvg shape={shape} size={20} />}
            </button>
          );
        })}
      </div>
      <p className="muted small icon-picker__status" role="status">
        {failed
          ? t('icons.loadFailed')
          : !catalog
            ? t('icons.loading')
            : matches.length > MAX_SHOWN
              ? t('icons.narrow', { shown: MAX_SHOWN, count: matches.length })
              : t('icons.count', { count: matches.length })}
      </p>
    </Dialog>
  );
}
