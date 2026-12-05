// The dialog that writes the note of a cell (ADR-0080, second wave).
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { SheetDialog } from './SheetDialogs';

/** The longest text of a note, in characters (the engine's limit). */
const MAX_NOTE = 32_767;

export function NoteDialog({
  cellLabel,
  author,
  initial,
  onApply,
  onClose,
}: {
  cellLabel: string;
  /** Who the note is signed by. */
  author: string;
  initial: string;
  onApply: (text: string) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [text, setText] = useState(initial);
  return (
    <SheetDialog
      title={
        initial === ''
          ? t('office.sheet.notes.newTitle', { cell: cellLabel })
          : t('office.sheet.notes.editTitle', { cell: cellLabel })
      }
      onClose={onClose}
      onSubmit={() => onApply(text)}
      okDisabled={text.trim() === ''}
      testId="sheet-note-dialog"
    >
      <p className="muted">{t('office.sheet.notes.author', { author })}</p>
      <textarea
        autoFocus
        rows={6}
        className="sheet-note-text"
        aria-label={t('office.sheet.notes.text')}
        maxLength={MAX_NOTE}
        value={text}
        onChange={(e) => setText(e.target.value)}
      />
    </SheetDialog>
  );
}
