// The YAML editor of a .base file (the "Edit YAML" button): CodeMirror with YAML colours, and in a
// managed kanban the marker and the system filters locked (the lines the core reports). It saves with
// BasesAPI.WriteSource, guarded by the hash of the text it was opened on; when the core had to put back
// what the editor locks, it says so and shows the file as it was written. It serves every base: for one
// that is not a managed kanban nothing is locked and the text is written as it is.
import { useCallback, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../app/api';
import { YamlEditor } from '../editor/source/YamlEditor';
import { errorMessage } from '../util/errors';
import type { LineRange } from './types';

interface Props {
  vaultId: string;
  path: string;
  readOnly: boolean;
  /** The editor was left (saved, or cancelled). */
  onClose: () => void;
  /** The file was written and the editor stays (the core restored lines): the base is read again. */
  onSaved: () => void;
}

interface Loaded {
  text: string;
  hash: string;
  locked: LineRange[];
  /** Changes with each text, so that the editor starts again on it. */
  version: number;
}

export function BaseYaml({ vaultId, path, readOnly, onClose, onSaved }: Props) {
  const { t } = useTranslation();
  const [loaded, setLoaded] = useState<Loaded | null>(null);
  const [error, setError] = useState('');
  const [restored, setRestored] = useState(false);
  const [saving, setSaving] = useState(false);
  const text = useRef<() => string>(() => '');
  const version = useRef(0);

  const load = useCallback(async (): Promise<void> => {
    try {
      // The lines to lock are those of the text as the core reads it: asked first, and checked against the
      // hash of the text that is shown (a file that changed in between is asked again).
      let locked: LineRange[] = [];
      let note = await api.vault.readNote(vaultId, path);
      for (let i = 0; i < 2; i++) {
        const info = await api.bases.load(vaultId, path).catch(() => null);
        note = await api.vault.readNote(vaultId, path);
        if (info && info.hash === note.hash) {
          locked = info.protectedLines;
          break;
        }
      }
      text.current = () => note.content;
      setLoaded({ text: note.content, hash: note.hash, locked, version: ++version.current });
    } catch (e) {
      setError(errorMessage(e));
    }
  }, [vaultId, path]);

  useEffect(() => {
    const timer = setTimeout(() => void load(), 0);
    return () => clearTimeout(timer);
  }, [load]);

  const save = async (): Promise<void> => {
    if (!loaded || saving || readOnly) return;
    setSaving(true);
    try {
      const res = await api.bases.writeSource(vaultId, path, text.current(), loaded.hash);
      setError('');
      if (res.restored) {
        setRestored(true);
        onSaved();
        await load();
      } else onClose();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="base-yaml">
      {loaded ? (
        <YamlEditor
          key={loaded.version}
          doc={loaded.text}
          locked={loaded.locked}
          readOnly={readOnly}
          label={t('bases.yaml')}
          onChange={(get) => {
            text.current = get;
            setRestored(false);
          }}
          onSave={() => void save()}
        />
      ) : (
        !error && <div className="muted pad">{t('bases.loading')}</div>
      )}
      {loaded && loaded.locked.length > 0 && (
        <p className="bt-note muted">{t('bases.yamlLocked')}</p>
      )}
      {restored && (
        <p className="bt-note" role="status">
          {t('bases.yamlRestored')}
        </p>
      )}
      {error && (
        <p className="bt-filter-error" role="alert">
          {error}
        </p>
      )}
      <div className="row-controls">
        <button type="button" disabled={!loaded || saving || readOnly} onClick={() => void save()}>
          {t('bases.saveYaml')}
        </button>
        {error && (
          <button type="button" onClick={() => void load().then(() => setError(''))}>
            {t('bases.yamlReload')}
          </button>
        )}
        <button type="button" onClick={onClose}>
          {t('common.cancel')}
        </button>
      </div>
    </div>
  );
}
