// The bar of the tab of a managed kanban (ADR-0072, M34): view, result counter, sort, group,
// search and "+ New". The priority tabs and the "sort rules are active" note stay in the body of the
// board (KanbanView), under this bar: they belong to the cards, not to the file.
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../app/api';
import { displayName } from '../../embeds/media';
import { Icon } from '../../shell/icons';
import { dialog } from '../../ui/dialogs';
import { newTask } from '../commands';
import type { BaseState } from '../useBase';
import { registerBaseToolbar } from './bus';
import { GroupMenu, SearchField, SortMenu, ViewMenu, type Guard, type ViewStep } from './controls';
import { FilterMenu } from './FilterMenu';
import { filePropKey, propertyOptions, shownProperties, usedProperties } from './model';
import { PropertiesMenu } from './PropertiesMenu';

interface Props {
  vaultId: string;
  path: string;
  state: BaseState;
  readOnly: boolean;
  /** Shows or hides the YAML editor of the file. */
  yamlOpen: boolean;
  onYaml: () => void;
}

/**
 * The frontmatter keys of the vault, for the property lists. They are asked again when the number of
 * rows changes (the index is built asynchronously, so the first answer may be short).
 */
function usePropertyKeys(vaultId: string, rows: number): string[] {
  // Keyed by vault: the keys of another vault are never offered while its own arrive.
  const [known, setKnown] = useState<{ vaultId: string; keys: string[] }>({ vaultId, keys: [] });
  useEffect(() => {
    let live = true;
    void api.properties
      .keys(vaultId)
      .then((k) => live && setKnown({ vaultId, keys: k.map((x) => x.key) }))
      .catch(() => undefined);
    return () => {
      live = false;
    };
  }, [vaultId, rows]);
  return known.vaultId === vaultId ? known.keys : [];
}

/** The kinds of the properties of the vault (`.clarae/types.json`), null until they are known. */
function usePropertySchema(vaultId: string): Record<string, string> | null {
  const [known, setKnown] = useState<{ vaultId: string; kinds: Record<string, string> } | null>(
    null,
  );
  useEffect(() => {
    let live = true;
    void api.properties
      .schema(vaultId)
      .then((kinds) => live && setKnown({ vaultId, kinds }))
      // Without the kinds every property is text: the filters still work.
      .catch(() => live && setKnown({ vaultId, kinds: {} }));
    return () => {
      live = false;
    };
  }, [vaultId]);
  return known && known.vaultId === vaultId ? known.kinds : null;
}

export function KanbanToolbar({ vaultId, path, state, readOnly, yamlOpen, onYaml }: Props) {
  const { t } = useTranslation();
  const { info, result } = state;
  const view = info?.views[state.viewIndex];
  const keys = usePropertyKeys(vaultId, result?.rows.length ?? 0);
  const schema = usePropertySchema(vaultId);
  const [viewOpen, setViewOpen] = useState(false);
  const [viewStep, setViewStep] = useState<ViewStep>({ k: 'list' });
  const [searchFocus, setSearchFocus] = useState(0);
  const busy = useRef(false);

  const guard: Guard = useCallback(async (fn) => {
    if (busy.current) return;
    busy.current = true;
    try {
      await fn();
    } finally {
      busy.current = false;
    }
  }, []);

  const label = useCallback(
    (id: string): string => {
      const k = filePropKey(id);
      return k ? t(`bases.toolbar.fileProp.${k}`, { defaultValue: id }) : id;
    },
    [t],
  );
  const options = useMemo(
    () =>
      info
        ? propertyOptions(
            info,
            keys,
            ['status', ...(view ? [...usedProperties(view), ...shownProperties(view)] : [])],
            label,
          )
        : [],
    [info, keys, view, label],
  );

  const writable = !readOnly && info !== null && !info.parseError;
  const create = useCallback(async () => {
    if (!info) return;
    try {
      await newTask({ vaultId, basePath: path, views: info.views, viewIndex: state.viewIndex });
      state.reload();
    } catch (e) {
      await dialog.error(e);
    }
  }, [info, vaultId, path, state]);

  // The command registry reaches this bar through the bus while it is mounted.
  const live = useRef({ create, writable, info });
  useEffect(() => {
    live.current = { create, writable, info };
  });
  useEffect(() => {
    // A command opens its panel or field a moment after it runs: the palette that ran it gives the
    // focus back to where it was once it is gone, and that would close what was opened in the same
    // instant.
    let timer: ReturnType<typeof setTimeout> | undefined;
    const later = (fn: () => void): void => {
      clearTimeout(timer);
      timer = setTimeout(fn, 0);
    };
    const off = registerBaseToolbar(vaultId, path, {
      newTask: () => void live.current.create(),
      focusSearch: () => later(() => setSearchFocus((n) => n + 1)),
      addView: () => {
        if (!live.current.writable) return;
        later(() => {
          setViewStep({ k: 'add' });
          setViewOpen(true);
        });
      },
      canWrite: () => live.current.writable,
    });
    return () => {
      clearTimeout(timer);
      off();
    };
  }, [vaultId, path]);

  return (
    <div className="base-toolbar bt" role="toolbar" aria-label={t('bases.toolbar.label')}>
      <strong className="base-title">{displayName(path)}</strong>
      {info && view && (
        <ViewMenu
          state={state}
          info={info}
          readOnly={!writable}
          guard={guard}
          open={viewOpen}
          onOpenChange={(open) => {
            if (open) setViewStep({ k: 'list' });
            setViewOpen(open);
          }}
          step={viewStep}
          setStep={setViewStep}
        />
      )}
      {result && (
        <span className="bt-count muted" role="status">
          {t('bases.toolbar.results', { count: result.rows.length })}
        </span>
      )}
      {info && view?.supported && (
        <>
          <SortMenu
            state={state}
            view={view}
            options={options}
            label={label}
            readOnly={!writable}
            guard={guard}
          />
          <GroupMenu
            state={state}
            view={view}
            options={options}
            label={label}
            readOnly={!writable}
            guard={guard}
          />
          <FilterMenu
            vaultId={vaultId}
            path={path}
            state={state}
            info={info}
            view={view}
            options={options}
            label={label}
            schema={schema}
            readOnly={!writable}
            guard={guard}
          />
          <PropertiesMenu
            state={state}
            view={view}
            options={options}
            label={label}
            columns={result?.columns}
            readOnly={!writable}
            guard={guard}
          />
        </>
      )}
      <SearchField
        key={`${vaultId}:${path}`}
        setQuery={state.setQuery}
        focusRequest={searchFocus}
      />
      {/* After the search: the field grows into this space, so the controls around it stay put
          (a click on one of them while the field folds would otherwise land on empty ground). */}
      <span className="bt-spacer" />
      <button type="button" className="bt-new" disabled={!writable} onClick={() => void create()}>
        <Icon name="plus" size={16} />
        {t('bases.toolbar.newTask')}
      </button>
      <button
        type="button"
        className="base-yaml-btn bt-yaml"
        aria-pressed={yamlOpen}
        onClick={onYaml}
      >
        {t('bases.editYaml')}
      </button>
    </div>
  );
}
