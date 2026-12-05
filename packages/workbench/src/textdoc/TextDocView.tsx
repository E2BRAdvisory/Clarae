// The document editor (ADR-0076): a .docx opened in a tab. The Go engine owns the file format (it
// turns the package into the JSON of schema.md and back); this view is a ProseMirror page editor on
// that JSON. Saving goes through useBinaryDocument like every binary: each edit marks the document
// dirty with a lazy serializer, so SaveDocx runs once after a pause in typing, never per key.
import './textdoc.css';
import { useCallback, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import { api, type OfficeModel } from '../app/api';
import { invalidateVault, uniqueName } from '../app/actions';
import { downloadVaultFile, openExternally } from '../app/openFile';
import { useBinaryDocument } from '../editor/useBinaryDocument';
import { displayPath, splitName } from '../embeds/media';
import { useCan } from '../platform';
import { infoOf, useSync } from '../state/sync';
import { dialog } from '../ui/dialogs';
import { encodeBase64 } from '../util/base64';
import { errorMessage } from '../util/errors';
import { DocumentBanners } from '../office/ui/DocumentBanners';
import { useAppStore } from '../state/store';
import { registerTextDoc } from './controller';
import { DocEditor } from './DocEditor';
import { parseDoc } from './editing';
import { DocSession, closeQuietly, type DocExtras } from './session';

interface Opened {
  session: DocSession;
  res: OfficeModel.DocxOpenResult;
  doc: PMNode;
}

export function TextDocView({ vaultId, path }: { vaultId: string; path: string }) {
  const { t } = useTranslation();
  const doc = useBinaryDocument(vaultId, path);
  const vaultReadOnly = useSync((s) => infoOf(s, vaultId).readOnly);
  const desktop = useCan('openWithSystemApp');
  const [opened, setOpened] = useState<Opened | null>(null);
  const [openError, setOpenError] = useState('');
  const unmounting = useRef(false);
  const bytes = useRef(doc.data);

  // before the effect that opens: the bytes of this render
  useEffect(() => {
    bytes.current = doc.data;
  });
  useEffect(() => {
    unmounting.current = false;
    return () => {
      unmounting.current = true;
    };
  }, []);

  // One engine session per version of the file on disk: a reload (external change, the user's
  // choice after a conflict) opens a new one, and the old one closes after its last save.
  const { status, version } = doc;
  useEffect(() => {
    if (status !== 'ready') return;
    let cancelled = false;
    let session: DocSession | null = null;
    void (async () => {
      let token = '';
      try {
        const res = await api.docx.openDocx(encodeBase64(bytes.current));
        token = res.token;
        const pm = parseDoc(res.doc);
        const s = new DocSession(token);
        if (cancelled) return void s.close(false);
        session = s;
        setOpenError('');
        setOpened({ session: s, res, doc: pm });
      } catch (e) {
        if (token) void closeQuietly(token);
        if (!cancelled) {
          setOpened(null);
          setOpenError(errorMessage(e));
        }
      }
    })();
    return () => {
      cancelled = true;
      setOpened(null);
      // The tab going away with edits not saved: the session must outlive the pipeline's last flush.
      if (session) void session.close(unmounting.current);
    };
  }, [status, version]);

  const { markDirty, flush } = doc;
  const onDoc = useCallback(
    (pm: PMNode, extras: DocExtras) => {
      if (opened) markDirty(opened.session.serializer(pm, extras));
    },
    [opened, markDirty],
  );
  const onSave = useCallback(() => void flush(), [flush]);

  const engineReadOnly = opened?.res.readOnly ?? false;

  /**
   * "Save an editable copy" of a file that opened read-only (ADR-0076 §4): the engine returns the file without
   * what made it read-only and the codes of what the copy loses; after the user agrees, the copy is written next
   * to the original under a name that is free, and opened in a new tab.
   */
  const editableCopy = useCallback(async (): Promise<void> => {
    const vault = useAppStore.getState().vault;
    if (!opened || !vault) return;
    try {
      const copy = await api.docx.editableCopy(opened.session.token);
      const lost = copy.lost ?? [];
      if (lost.length > 0) {
        const list = lost
          .map((code) => '• ' + t(`office.textdoc.lost.${code}`, { defaultValue: code }))
          .join('\n');
        const ok = await dialog.confirm(
          t('office.textdoc.copy.title'),
          t('office.textdoc.copy.lost', { list }),
          false,
          t('office.textdoc.copy.confirm'),
        );
        if (!ok) return;
      }
      const tree = await api.vault.listTree(vault.id);
      const { stem, ext } = splitName(path);
      const dir = path.includes('/') ? path.slice(0, path.lastIndexOf('/')) : '';
      const target = uniqueName(tree, dir, stem + t('office.textdoc.copy.suffix'), ext || '.docx');
      // created only, no expected hash: the core refuses to overwrite a file
      await api.vault.writeBinary(vault.id, target, copy.data, '');
      invalidateVault(vault.id);
      useAppStore.getState().openNote(target, { newTab: true });
    } catch (e) {
      await dialog.error(e);
    }
  }, [opened, path, t]);

  // The command "Save an editable copy" (textdoc:editable-copy) while this tab is in front.
  const copyRef = useRef({ can: false, run: editableCopy });
  useEffect(() => {
    copyRef.current = { can: engineReadOnly && !vaultReadOnly, run: editableCopy };
  });
  useEffect(
    () =>
      registerTextDoc({
        path,
        can: (a) => a === 'editable-copy' && copyRef.current.can,
        run: (a) => {
          if (a === 'editable-copy') void copyRef.current.run();
        },
      }),
    [path],
  );

  const openSystem = (): void => void (desktop ? openExternally(path) : downloadVaultFile(path));
  const keepBoth = async (): Promise<void> => {
    try {
      const copy = await doc.keepBoth();
      if (copy)
        await dialog.alert(
          t('office.textdoc.keptBothTitle'),
          t('office.textdoc.keptBoth', { path: copy }),
        );
    } catch (e) {
      await dialog.error(e);
    }
  };

  if (doc.status === 'loading') return <div className="note-loading muted">…</div>;
  if (doc.status === 'error')
    return (
      <div className="note-error" role="alert">
        {doc.error}
      </div>
    );

  const locked = vaultReadOnly || engineReadOnly;
  const reasons = [
    ...(engineReadOnly
      ? (opened?.res.reasons?.length ? opened.res.reasons : [opened?.res.reason ?? '']).map((r) =>
          t(`office.textdoc.reason.${r}`, { defaultValue: r }),
        )
      : []),
    ...(vaultReadOnly ? [t('office.textdoc.vaultReadOnly')] : []),
  ];

  return (
    <div className="note-view textdoc-view">
      <div className="note-header">
        <span className="path" title={path}>
          {displayPath(path)}
        </span>
        <span className={'save-state ' + doc.save} aria-live="polite">
          {t(`office.save.${doc.save}`)}
        </span>
      </div>
      <DocumentBanners
        path={path}
        banners={[
          doc.save === 'conflict' && {
            kind: 'conflict',
            text: t('editor.conflict'),
            onReload: () => void doc.reload(),
            onOverwrite: () => void doc.overwrite(),
            onKeepBoth: () => void keepBoth(),
          },
          doc.save === 'error' && doc.error !== '' && { kind: 'error', text: doc.error },
          locked && {
            kind: 'status',
            text: t('office.textdoc.readOnly', { reasons: reasons.join('; ') }),
            testId: 'textdoc-readonly',
            openOutside: true,
            ...(engineReadOnly && !vaultReadOnly
              ? {
                  actions: (
                    <button data-testid="textdoc-editable-copy" onClick={() => void editableCopy()}>
                      {t('office.textdoc.copy.action')}
                    </button>
                  ),
                }
              : {}),
          },
        ]}
      />
      {openError !== '' && (
        <div className="note-error" role="alert">
          <p>{openError}</p>
          <button onClick={openSystem}>
            {desktop ? t('openFile.openWithApp') : t('openFile.download')}
          </button>
        </div>
      )}
      {openError === '' && !opened && <div className="note-loading muted">…</div>}
      {opened && (
        <DocEditor
          key={opened.session.token}
          vaultId={vaultId}
          path={path}
          session={opened.session}
          res={opened.res}
          initial={opened.doc}
          locked={locked}
          onDoc={onDoc}
          onSave={onSave}
        />
      )}
    </div>
  );
}
