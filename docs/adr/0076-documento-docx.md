# ADR-0076 — Documento su file DOCX

|                       |                                                                                                                                                                                                |
| --------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Stato**             | proposta (2026-12-03)                                                                                                                                                                          |
| **Data**              | 2026-12-03                                                                                                                                                                                     |
| **Riferimenti spec**  | [ADR-0074](0074-suite-documenti.md) (suite documenti); A-01 (§0.3), §2.2.1, §3.4.5; D-04 (nessuna perdita silenziosa); [ADR-0049](0049-editor-live-milkdown.md) (ProseMirror tramite Milkdown) |
| **Devia dallo spec?** | sì, come ADR-0074 (riga nuova di §2.2.1). Serve l'aggiornamento di `Specifications.md` da parte dell'owner.                                                                                    |
| **Superfici**         | desktop e workbench web (conversione Go in `clarae-office.wasm` sul web); voce `documents.edit`, oggi `missing`                                                                                |

**Aggiornamento 2026-12-05 (ADR-0083, proposta).** L'impaginazione «approssimata» della decisione sull'impaginazione è sostituita dall'impaginatore TypeScript con la mappa delle pagine ([ADR-0083](0083-impaginazione-reale-del-documento.md), M48): anteprima impaginata, PDF, sommario e campi di pagina leggono la stessa mappa; sezioni e «Imposta pagina» sono modificabili e un documento a colonne si modifica in una colonna (non è più in sola lettura per le colonne). Un motore di layout in Go resta scartato. Restano da fare le prove del taglio sulle tre WebView e la modifica delle intestazioni delle sezioni intermedie.

## Contesto

Fra i quattro editor di ADR-0074, il documento è il più legato all'interazione con il testo: cursore, selezione, IME, controllo ortografico della WebView. Per questo il modello vive nel frontend.

ProseMirror è già nel progetto con l'editor Live (Milkdown, ADR-0049): il modello a schema, le transazioni e la cronologia risolvono i problemi di `contentEditable` citati dal documento di analisi (§1.4.2).

## Decisione

1. **Modello.** Si usa uno schema ProseMirror proprio (`packages/workbench/src/textdoc/schema.ts`), distinto da quello del Markdown.
   - **Nodi:** paragrafo con stile e allineamento, titoli 1–6 (dagli stili `Heading`/`Titolo`), elenchi puntati e numerati con livelli (dalla numerazione `numbering.xml`), tabelle (celle unite in orizzontale e in verticale), immagini inline con dimensioni, interruzione di pagina, interruzione di riga, tabulazione.
   - **Mark:** grassetto, corsivo, sottolineato, barrato, apice e pedice, colore, evidenziazione, dimensione e famiglia del font, link.
   - **Riferimenti opachi.** Ogni nodo e mark porta un riferimento opaco agli XML che non si modellano: proprietà di run e paragrafo sconosciute, campi, segnalibri, `sdt`. In uscita si reinseriscono al loro posto.
2. **Conversione** (`OfficeAPI`, `internal/office/docx`).
   - **Operazioni.** `OpenDocx(bytes) → {doc (JSON ProseMirror), stili, sola lettura e motivo, token}` e `SaveDocx(token, doc) → bytes`.
   - **Il token** identifica il pacchetto originale nella sessione, così le parti non toccate si ricopiano byte per byte: intestazioni e piè di pagina, note, commenti, `settings.xml`, `theme`, `fontTable`, `customXml`, impostazioni di sezione e di pagina.
   - **Immagini.** Si rendono dai byte del pacchetto con URL `blob:` creati dal frontend, mai con richieste di rete.
3. **Interfaccia** (`packages/workbench/src/textdoc/`).
   - **Impaginazione.** Vista pagina con dimensioni e margini dalle impostazioni di sezione (A4 o Letter). La paginazione è **approssimata**: le pagine si calcolano dalla misura dei blocchi resi e un paragrafo non si spezza fra due pagine nella v1.
   - **Comandi.** Ribbon con stili di paragrafo (galleria dagli stili del file), formattazione del carattere, elenchi, tabelle, immagini dall'allegato del vault, link. Scorciatoie usuali.
   - **Cronologia.** Undo e redo di ProseMirror, esposti come comandi del registro.
   - **Stampa e PDF** con la pipeline di stampa (`export/`), `@page` dalla sezione.
   - **Esportazione in Markdown** (`.md` accanto al file) con `@clarae/markdown`: titoli, elenchi, tabelle semplici, link, immagini come allegati.
4. **Sola lettura protettiva.**
   - **Casi:**
     - revisioni attive (`w:ins`, `w:del`, `w:moveFrom/To` o `trackRevisions`), che si mostrano evidenziate;
     - commenti, che si mostrano nel margine senza modificarli;
     - documento protetto o firmato;
     - caselle di testo e forme con testo (`wps`), equazioni (`m:oMath`), sezioni a più colonne;
     - DOC e ODT (non `.docx`).
   - **Azioni.** «Apri con l'app di sistema» e «Salva una copia modificabile». La copia rimuove ciò che la v1 non sa riscrivere, con l'elenco di ciò che si perde mostrato prima di confermare.
5. **Test.**
   - **Round-trip.** DOCX → JSON → DOCX su un corpus in `shared/conformance/office/docx/`, con le parti non toccate identiche byte per byte.
   - **Snapshot** dello schema e delle conversioni.
   - **Fuzz** sull'apertura dell'archivio.
   - **e2e** di modifica, salvataggio e stampa.
   - **Prestazioni.** Battitura senza ritardi su 100 pagine.

## Alternative considerate

- **`contentEditable` grezzo con sincronizzazione manuale.** Scartata: perde cursore e composizione IME (documento di analisi §1.4.2).
- **Riusare Milkdown e lo schema Markdown.** Scartata: un DOCX non è Markdown. Stili, run e numerazioni richiedono uno schema proprio e il riuso perderebbe formattazione.
- **Impaginazione esatta (motore di layout proprio).** Scartata per la v1: costo molto alto. Si riconsidera dopo.

## Conseguenze

- **Fedeltà.** Ciò che si scrive in Clarae si apre in Office con gli stili del file. L'impaginazione resta indicativa: interruzioni di pagina e interlinea possono differire.
- **Revisioni e commenti** sono il caso più comune di sola lettura. Gestirli è il primo candidato dopo la v1.
- **Dipendenze.** Pacchetti `prosemirror-*` direttamente (già presenti come dipendenze transitive di Milkdown), a versione esatta, nel chunk lazy del documento.
