// The tab of a spreadsheet, document, slide deck or technical drawing while its editor is not there
// yet (ADR-0074, S2): the file loads through the same documents the editors will use (bytes with a
// hash), so loading, errors and external changes are exercised, and the tab shows
// what it is and offers the system's application or a download. Nothing is edited, so nothing is
// written. Lazy: NoteView imports it with lazyView.
import { useTranslation } from 'react-i18next';
import { useBinaryDocument } from '../editor/useBinaryDocument';
import type { SaveState } from '../editor/useNoteDocument';
import { downloadVaultFile, openExternally } from '../app/openFile';
import { classify, displayName } from '../embeds/media';
import { useCan } from '../platform';
import { formatSize } from '../sidebar/noteStats';

interface CardProps {
  path: string;
  status: 'loading' | 'ready' | 'error';
  size: number;
  save: SaveState;
  error: string;
}

function Card({ path, status, size, save, error }: CardProps) {
  const { t } = useTranslation();
  const desktop = useCan('openWithSystemApp');
  const kind = classify(path);
  const label = t(`status.kind${kind[0]?.toUpperCase()}${kind.slice(1)}`);
  return (
    <div
      className="attachment-view external-file office-placeholder"
      data-testid="office-placeholder"
    >
      <h2 className="office-placeholder-name">{displayName(path)}</h2>
      {status === 'loading' && <p className="muted">{t('office.loading')}</p>}
      {status === 'error' && (
        <p role="alert" className="error">
          {error}
        </p>
      )}
      {status === 'ready' && (
        <dl className="office-placeholder-facts">
          <dt>{t('office.kind')}</dt>
          <dd>{label}</dd>
          <dt>{t('office.size')}</dt>
          <dd>{formatSize(size)}</dd>
          <dt>{t('office.saveState')}</dt>
          <dd>{t(`office.save.${save}`)}</dd>
        </dl>
      )}
      <p className="muted">{t('office.placeholder')}</p>
      <button
        className="primary"
        onClick={() => void (desktop ? openExternally(path) : downloadVaultFile(path))}
      >
        {desktop ? t('openFile.openWithApp') : t('openFile.download')}
      </button>
    </div>
  );
}

function BinaryCard({ vaultId, path }: { vaultId: string; path: string }) {
  const doc = useBinaryDocument(vaultId, path);
  return (
    <Card
      path={path}
      status={doc.status}
      size={doc.data.length}
      save={doc.save}
      error={doc.error}
    />
  );
}

/**
 * Every kind, the DXF text included, loads as bytes here: ReadBinary refuses a file over the binary
 * limit (ADR-0074 §12) instead of moving it whole over the bridge, and the size shown is the size on
 * disk whatever the text encoding. The DXF editor (S5) reads it as text with its own limit.
 */
export function OfficePlaceholderView({ vaultId, path }: { vaultId: string; path: string }) {
  return <BinaryCard vaultId={vaultId} path={path} />;
}
