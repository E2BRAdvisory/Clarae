// The card an embed of an office document shows (spreadsheet, document, slide deck, technical drawing):
// the icon of its kind, its name and the kind's label. It is not a preview: the file opens in a tab of
// its own (a button in the note) or, in an exported note, stays a static card. DOM calls only, no markup.
import { i18next } from '../i18n';
import { iconElement } from '../shell/icons';
import { classify, displayName, KIND_ICON, type EmbedKind } from './media';

/** The kinds that embed as a card. */
export const CARD_KINDS: ReadonlySet<EmbedKind> = new Set<EmbedKind>([
  'sheet',
  'textdoc',
  'deck',
  'cad',
]);

export const isCardKind = (path: string): boolean => CARD_KINDS.has(classify(path));

/**
 * Builds the card of `path`. `interactive` makes it a button (the caller wires the click); otherwise it
 * is a static span, as in an exported note.
 */
export function embedCard(path: string, interactive: boolean): HTMLElement {
  const kind = classify(path);
  const card = document.createElement(interactive ? 'button' : 'span');
  card.className = `embed-card embed-card-${kind}`;
  if (card instanceof HTMLButtonElement) card.type = 'button';
  const name = displayName(path);
  const label = i18next.t(`embeds.kind.${kind}`);
  if (interactive) card.title = i18next.t('embeds.openCard', { name });
  const text = document.createElement('span');
  text.className = 'embed-card-name';
  text.textContent = name;
  const sub = document.createElement('span');
  sub.className = 'embed-card-kind';
  sub.textContent = label;
  card.append(iconElement(KIND_ICON[kind], 20), text, sub);
  return card;
}
