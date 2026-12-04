// The speaker notes of the current slide (plain paragraphs, shown in the presenter view too).
import { useTranslation } from 'react-i18next';
import { useStore } from 'zustand';
import { setNotes } from './model';
import type { DeckStore } from './store';

export function NotesPanel({ ds, readOnly }: { ds: DeckStore; readOnly: boolean }) {
  const { t } = useTranslation();
  const slideId = useStore(ds.store, (s) => s.slideId);
  const notes = useStore(ds.store, (s) => s.deck.slides.find((x) => x.id === s.slideId)?.notes);
  return (
    <div className="pp-notes">
      <label className="pp-notes-label" htmlFor="pp-notes-text">
        {t('office.deck.notes')}
      </label>
      <textarea
        id="pp-notes-text"
        value={(notes ?? []).join('\n')}
        readOnly={readOnly}
        placeholder={t('office.deck.notesPlaceholder')}
        onChange={(e) => {
          const v = e.target.value;
          ds.edit('notes', (d) => setNotes(d, slideId, v), { mergeKey: `notes:${slideId}` });
        }}
      />
    </div>
  );
}
