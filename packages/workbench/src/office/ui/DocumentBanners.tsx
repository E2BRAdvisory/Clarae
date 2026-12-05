// The banners over an office document (ADR-0074): the file changed on disk (reload, overwrite, keep
// both), the file or the vault is read-only (with "open with the app" or "download"), and the errors.
// Each editor lists the ones that apply, in the order they are shown; falsy entries are skipped.
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { downloadVaultFile, openExternally } from '../../app/openFile';
import { useCan } from '../../platform';

export type BannerSpec =
  | {
      kind: 'conflict';
      text: string;
      onReload: () => void;
      onOverwrite: () => void;
      /** Absent when a copy cannot be kept (the file was rejected). */
      onKeepBoth?: () => void;
    }
  | {
      /** 'error' is announced at once (role="alert"), 'status' politely. */
      kind: 'error' | 'status';
      text: ReactNode;
      className?: string;
      testId?: string;
      /** Buttons after the text (undo, reload...). */
      actions?: ReactNode;
      /** Adds "open with the default app" (desktop) or "download" (web). */
      openOutside?: boolean;
    };

export function DocumentBanners({
  path,
  banners,
}: {
  /** The vault path of the file, for "open with the app". */
  path: string;
  banners: readonly (BannerSpec | false | null | undefined | '')[];
}) {
  const { t } = useTranslation();
  const desktop = useCan('openWithSystemApp');
  return (
    <>
      {banners.map((b, i) => {
        if (!b) return null;
        if (b.kind === 'conflict')
          return (
            <div className="banner" role="alert" key={i}>
              <span>{b.text}</span>
              <button onClick={b.onReload}>{t('editor.reload')}</button>
              <button onClick={b.onOverwrite}>{t('editor.overwrite')}</button>
              {b.onKeepBoth && <button onClick={b.onKeepBoth}>{t('editor.keepBoth')}</button>}
            </div>
          );
        const rich = b.actions !== undefined || b.openOutside === true;
        return (
          <div
            className={b.className ? 'banner ' + b.className : 'banner'}
            role={b.kind === 'error' ? 'alert' : 'status'}
            {...(b.testId !== undefined ? { 'data-testid': b.testId } : {})}
            key={i}
          >
            {rich ? <span>{b.text}</span> : b.text}
            {b.actions}
            {b.openOutside && (
              <button
                onClick={() => void (desktop ? openExternally(path) : downloadVaultFile(path))}
              >
                {desktop ? t('openFile.openWithApp') : t('openFile.download')}
              </button>
            )}
          </div>
        );
      })}
    </>
  );
}
