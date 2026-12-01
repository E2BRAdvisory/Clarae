# ADR-0072 — Vista Kanban delle basi

|                       |                                                                                                                                                                                                                |
| --------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Stato**             | proposta (2026-12-01)                                                                                                                                                                                          |
| **Data**              | 2026-12-01                                                                                                                                                                                                     |
| **Riferimenti spec**  | §2.2.1 («Bases»), [ADR-0014](0014-bases-details.md) (tipi di vista `table` e `cards`), D-01/V-02 (architettura chiusa), §3.4 (scritture con `expectedHash`)                                                    |
| **Devia dallo spec?** | sì: §2.2.1 e ADR-0014 ammettono solo le viste `table` e `cards`; si aggiungono il tipo `kanban` e il binding `BasesAPI.UpdateProperties` → richiede l'aggiornamento di `Specifications.md` da parte dell'owner |
| **Superfici**         | desktop e workbench web (stessa UI e stesso core Go, prove in `apps/desktop/frontend/e2e/kanban.spec.ts` su desktop-mock e sul core WebAssembly); console e cloud no                                           |

## Contesto

L'owner ha chiesto (2026-12-01) una funzione «Aggiungi Kanban» sul modello del plugin [action-kanban](https://github.com/spinechoarcanist/action-kanban) per Obsidian: una board di note con colonne di stato, trascinamento, filtri e aggiornamento del frontmatter, e una card con chevron della priorità cliccabile, apertura della nota in una nuova scheda, chip di metadati, anello dell'età e binario della scadenza.

Il plugin legge le note di una cartella fissa con `Type: Action` e tiene colonne e stati nelle impostazioni del plugin. Clarae ha già un motore che seleziona note per proprietà, filtri e raggruppamenti: le Bases (`.base`, ADR-0014), eseguite nel core Go e uguali su desktop e web.

## Decisione

1. **Un tipo di vista delle basi, non un formato nuovo.** `type: kanban` si aggiunge a `table` e `cards` (`bases.SupportedViewTypes`). Filtri, formule, `groupBy`, indice e sincronizzazione sono quelli delle basi; un `.base` può avere più viste, anche kanban. Le colonne sono i valori della proprietà di `groupBy` (default `status`), le card le note.
2. **Opzioni nella vista** (chiave `kanban`, default fra parentesi): `columns` (ordine delle colonne; i valori non elencati vengono dopo, le note senza valore in «Senza stato»), `priority` (`priority`: `high`/`medium`/`low`), `due` (`due`), `statusChanged` (`status_changed`), `order` (`order`), `meta` (chip), `dueWarnDays` (7), `doneColumns` e `doneCutoffDays` (3: le card delle colonne «fatte» più vecchie sono nascoste e contate). Opzioni mancanti o di tipo sbagliato prendono il default. Senza `sort`, le card di una colonna seguono `order` e poi il nome; le card senza `order` vengono dopo.
3. **Risultato**: per una vista kanban `Run` restituisce sempre le colonne `file.name`, la proprietà di gruppo, le proprietà delle opzioni, i `meta` e `file.mtime` (l'`order` della vista non conta), più `groupBy` e `kanban` nel `Result`.
4. **Scrittura**: `BasesAPI.UpdateProperties(vault, nota, proprietàJSON, expectedHash)` scrive più proprietà del frontmatter in **una sola** scrittura protetta dall'hash (`null` toglie la proprietà), con la stessa conversione di tipo di `PropertiesAPI.Update`. Spostare una card in un'altra colonna scrive lo stato, `status_changed` (la data di oggi) e la posizione; dentro una colonna solo la posizione (a metà fra le due vicine). Una nota cambiata nel frattempo non si sovrascrive: errore, e la board si ricarica.
5. **Card**: chevron in alto a sinistra (doppio rosso alta, singolo arancione media, singolo blu bassa, tratteggiato senza), un clic cicla alta → media → bassa → nessuna; clic sulla card (o Invio) apre la nota in una nuova scheda; chip `chiave: valore`; anello dei giorni da `status_changed` su una scala di 14 giorni, dal blu al rosso (tratteggiato quando conta dall'ultima modifica del file perché la data manca); binario della scadenza con marcatore, neutro fuori dalla finestra, ambra dentro, arancione a un giorno, rosso se scaduta. Filtro per priorità nella barra; Alt+←/→ sposta una card da tastiera. Colori solo da token `--kanban-*` (3:1 sulle superfici in entrambi i temi, `tokens.contrast.test.ts`).
6. **«Aggiungi Kanban»**: comando `bases:new-kanban` e voce del menu contestuale dell'albero; crea `Kanban.base` nella cartella con le note `.md` di quella cartella e le colonne `Todo`, `Doing`, `Done` (`BasesAPI.NewKanbanContent`). Le opzioni si cambiano dall'editor YAML della base (la patch `ViewPatch.kanban` le riscrive per intero).

## Alternative considerate

- **Un file `.kanban` con un formato proprio** — scartata (owner): duplica selezione, filtri e indice delle basi.
- **Una board unica configurata nelle impostazioni, come il plugin** — scartata (owner): niente board multiple né filtri per board.
- **Due scritture (stato, poi data)** — scartata: fra le due la nota cambia hash e la seconda fallirebbe o sovrascriverebbe una modifica altrui.

## Conseguenze

- Le chiavi `status`, `priority`, `status_changed` e `order` delle note selezionate vengono scritte dalla board: come nel plugin, chi le usa con un altro significato deve restringere i filtri della base o cambiare i nomi nelle opzioni.
- Una base con una vista kanban aperta da un'altra applicazione (Obsidian) mostra un tipo di vista sconosciuto; la chiave `kanban` resta nel file.
- Da fare: un editor delle opzioni nella UI (oggi YAML), il riordino delle colonne trascinandole, un'azione «Aggiungi vista Kanban» in una base esistente (`ViewPatch` non aggiunge viste).
- Da aggiornare nello spec (owner): §2.2.1 (vista Kanban, «Aggiungi Kanban»), il paragrafo sulle basi e C.4.
