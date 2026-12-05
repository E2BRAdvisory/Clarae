// Files & links settings added in M6: where new notes and attachments go, confirmation before
// trashing, and whether embedded searches list their own note. Rows honour the keys an
// administrator locked, like the other settings.
import { useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { editorKeyOf, isLocked, useManaged } from '../state/managed';
import { useSettings, type EditorSettings } from '../state/settings';
import type { AttachmentLocation, NoteLocation } from './locations';
import { Icon } from '../shell/icons';
import { parseRules } from '../sidebar/hiddenRules';

function Row({
  field,
  label,
  id,
  className,
  children,
}: {
  field: keyof EditorSettings;
  label: string;
  id: string;
  /** Extra class of the row, for a layout of its own. */
  className?: string;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  const key = editorKeyOf(field);
  const locked = useManaged((m) => (key ? isLocked(m.locked, `editor.${key}`) : false));
  return (
    <div className={`row${className ? ` ${className}` : ''}${locked ? ' managed' : ''}`}>
      <label htmlFor={id}>{label}</label>
      <fieldset className="row-controls" disabled={locked}>
        {children}
      </fieldset>
      {locked && (
        <span className="muted small managed-note">
          <Icon name="lock" size={14} /> {t('settings.managedByAdmin')}
        </span>
      )}
    </div>
  );
}

function Check({ field, label }: { field: 'confirmDelete' | 'queryIncludeHost'; label: string }) {
  const value = useSettings((s) => s.editor[field]);
  const setEditor = useSettings((s) => s.setEditor);
  return (
    <Row field={field} label={label} id={field}>
      <input
        id={field}
        type="checkbox"
        checked={value}
        onChange={(e) => setEditor({ [field]: e.target.checked })}
      />
    </Row>
  );
}

export function FilesExtra() {
  const { t } = useTranslation();
  const editor = useSettings((s) => s.editor);
  const setEditor = useSettings((s) => s.setEditor);
  return (
    <>
      <Row field="newNoteLocation" label={t('settings.newNoteLocation')} id="newNoteLocation">
        <select
          id="newNoteLocation"
          value={editor.newNoteLocation}
          onChange={(e) => setEditor({ newNoteLocation: e.target.value as NoteLocation })}
        >
          <option value="folder">{t('settings.locationFolder')}</option>
          <option value="current">{t('settings.locationCurrent')}</option>
        </select>
      </Row>
      <Row
        field="attachmentLocation"
        label={t('settings.attachmentLocation')}
        id="attachmentLocation"
      >
        <select
          id="attachmentLocation"
          value={editor.attachmentLocation}
          onChange={(e) => setEditor({ attachmentLocation: e.target.value as AttachmentLocation })}
        >
          <option value="folder">{t('settings.locationFolder')}</option>
          <option value="current">{t('settings.locationCurrent')}</option>
          <option value="subfolder">{t('settings.attachmentSubfolder')}</option>
        </select>
      </Row>
      <Check field="confirmDelete" label={t('settings.confirmDelete')} />
      <Check field="queryIncludeHost" label={t('settings.queryIncludeHost')} />
      <HiddenFolders />
    </>
  );
}

/**
 * The folders the explorer hides, one rule a line. The text is kept as typed while the field has the
 * focus (a new empty line must survive); blank lines are dropped when it loses it.
 */
function HiddenFolders() {
  const { t } = useTranslation();
  const stored = useSettings((s) => s.editor.hiddenFolders);
  const setEditor = useSettings((s) => s.setEditor);
  // What is being typed; null while the field is not being edited, and then the stored rules show.
  const [draft, setDraft] = useState<string | null>(null);
  const text = draft ?? stored.join('\n');
  const { invalid } = parseRules(text.split('\n'));
  return (
    <Row
      field="hiddenFolders"
      label={t('settings.hiddenFolders')}
      id="hiddenFolders"
      className="hidden-folders-row"
    >
      <textarea
        id="hiddenFolders"
        rows={4}
        spellCheck={false}
        value={text}
        placeholder={'_Library\nstartsWith::_\nendsWith::Excalidraw'}
        aria-describedby="hiddenFoldersHelp"
        onFocus={() => setDraft(stored.join('\n'))}
        onChange={(e) => {
          setDraft(e.target.value);
          setEditor({ hiddenFolders: e.target.value.split('\n') });
        }}
        onBlur={() => {
          setDraft(null);
          setEditor({
            hiddenFolders: text
              .split('\n')
              .map((l) => l.trim())
              .filter(Boolean),
          });
        }}
      />
      <span id="hiddenFoldersHelp" className="muted small">
        {t('settings.hiddenFoldersHelp')}
      </span>
      {invalid.length > 0 && (
        <span className="small hidden-folders-invalid" role="status">
          {t('settings.hiddenFoldersInvalid', { lines: invalid.join(', ') })}
        </span>
      )}
    </Row>
  );
}
