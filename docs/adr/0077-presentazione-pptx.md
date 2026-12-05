# ADR-0077 — Presentazione su file PPTX

|                       |                                                                                                                                                                                                                                                                                                        |
| --------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **Stato**             | proposta (2026-12-03)                                                                                                                                                                                                                                                                                  |
| **Data**              | 2026-12-03                                                                                                                                                                                                                                                                                             |
| **Riferimenti spec**  | [ADR-0074](0074-suite-documenti.md) (suite documenti); A-01 (§0.3), §2.2.1, §3.4.5; D-04 (nessuna perdita silenziosa); [ADR-0027](0027-slides-note.md) e [ADR-0048](0048-presentazioni-marp-slideshow-ribbon-pptx.md) (presentazione a schermo intero nella stessa finestra); A-03 (una sola finestra) |
| **Devia dallo spec?** | sì, come ADR-0074 (riga nuova di §2.2.1). Serve l'aggiornamento di `Specifications.md` da parte dell'owner.                                                                                                                                                                                            |
| **Superfici**         | desktop e workbench web (conversione Go in `clarae-office.wasm` sul web); voce `decks.edit`, oggi `missing`                                                                                                                                                                                            |

**Aggiornamento 2026-12-05 (ADR-0081, ADR-0086, ADR-0087, proposte).** Nell'ondata 3 tre voci escono dal perimetro «opaco o sola lettura»: i grafici delle slide si disegnano e si modificano nei dati, con workbook incorporato ([ADR-0081](0081-grafici-e-sparkline.md)); i video e i suoni incorporati si riproducono e si inseriscono ([ADR-0086](0086-media-nelle-presentazioni.md)); il master e i layout si modificano nella vista «Schema diapositiva» ([ADR-0087](0087-master-e-layout-modificabili.md)). Master e layout con costrutti che la patch non sa riscrivere restano in sola lettura; i media collegati a un indirizzo restano forme opache. SmartArt resta fuori.

## Contesto

La presentazione è la terza funzione di slide di Clarae, dopo le slide delle note (ADR-0027) e le presentazioni Marp (ADR-0048). A differenza delle altre due è un **editor visuale** su file PPTX. ADR-0074 tiene il modello nel frontend e vieta la presenter window separata del documento di analisi (A-03).

## Decisione

1. **Modello** (`packages/workbench/src/deck/model.ts`).
   - **Struttura.** Presentazione con dimensione delle slide; master e layout con i segnaposto ereditati (posizione, testo, stile); slide con sfondo, forme e note del relatore.
   - **Forme della v1:**
     - casella di testo e segnaposto con paragrafi e run (stessi mark del documento, ADR-0076), elenchi, allineamento, adattamento;
     - forme preset (`rect`, `roundRect`, `ellipse`, `triangle`, `line` e `straightConnector1`, frecce di base) con riempimento pieno, contorno e testo;
     - immagini (con ritaglio in lettura);
     - tabelle semplici;
     - gruppi.
   - **Trasformazioni.** Posizione, dimensione, rotazione e capovolgimento in EMU.
   - **Elementi opachi.** Ciò che non si modella resta come elemento opaco e si rende come riquadro segnaposto: grafici, SmartArt, media, forme preset non supportate, `mc:AlternateContent`. Si può spostare e ridimensionare.
2. **Conversione** (`OfficeAPI`, `internal/office/pptx`).
   - **Operazioni.** `OpenPptx(bytes) → {deck, sola lettura e motivo, token}` e `SavePptx(token, deck) → bytes`.
   - **Passthrough.** Le parti delle slide non modificate si ricopiano byte per byte, comprese transizioni e animazioni (`p:transition`, `p:timing`). Lo stesso per master, layout, temi e media. Una slide nuova nasce da un layout del file.
3. **Comandi e undo.**
   - **Stack.** `CommandStack` TS (`packages/workbench/src/deck/history.ts`) con `execute`, `undo`, etichetta e `mergeKey`. I comandi con la stessa chiave entro 400 ms si fondono, così un trascinamento è un solo passo.
   - **Comandi del registro:** `deck:undo` e `deck:redo`, aggiunta, duplicazione, riordino ed eliminazione delle slide, z-order, allineamento e distribuzione.
4. **Interfaccia** (`packages/workbench/src/deck/`).
   - **Struttura.** Miniature a sinistra (trascinabili), stage al centro, note in basso.
   - **Stage.** Maniglie di spostamento, ridimensionamento e rotazione; guide di allineamento e snap ai bordi e ai centri; modifica del testo in posto.
   - **Ribbon.** Nuova slide (dai layout), forme, immagine, tabella, testo, disponi.
   - **Resa.** Font dal sistema con ripiego dichiarato. Solo token per l'interfaccia; i colori delle forme sono contenuto del file.
5. **Presentare.**
   - **Schermo intero nella finestra principale**, con lo stesso meccanismo delle slide e di Marp (la slide si adatta con una trasformazione).
   - **Vista relatore sullo stesso schermo:** slide corrente, successiva, note, tempo e numero.
   - **Tastiera:** frecce, spazio, Esc, numero + Invio.
   - **Transizioni e animazioni** non si eseguono nella v1 (le slide cambiano senza effetti), ma restano nel file.
   - **PDF** con la pipeline di stampa, una slide per pagina, `@page` dalla dimensione delle slide.
6. **Sola lettura protettiva.** Presentazione protetta o firmata, e PPT e ODP (non `.pptx`).
7. **Test.**
   - **Round-trip** PPTX → modello → PPTX su un corpus in `shared/conformance/office/pptx/`.
   - **Test dell'ereditarietà** dei segnaposto.
   - **vitest** dello stack di comandi (fusione, undo e redo).
   - **e2e** di modifica, salvataggio, presentazione e stampa.
   - **Fuzz** sull'apertura dell'archivio.

## Alternative considerate

- **Presenter view in una seconda finestra o su un secondo monitor.** Scartata per A-03 (ADR-0074). Si riconsidera solo con un ADR che cambi A-03.
- **Modello in Go con protocollo delta.** Scartata: lo stato è piccolo e legato all'interazione visiva, quindi un giro dal core a ogni gesto non porta niente.
- **Riusare `pptxgenjs`** (già usato per l'export di Marp). Scartata per la scrittura: genera pacchetti nuovi e non conserva le parti di un file esistente.

## Conseguenze

- Le presentazioni prodotte in Office si aprono, si modificano nel testo e nella disposizione, e conservano grafici, SmartArt, transizioni e animazioni che la v1 non tocca.
- La resa non è identica a PowerPoint (font, adattamento del testo, effetti).
- **Da fare dopo la v1:** transizioni e animazioni in presentazione, grafici modificabili, presenter view su un secondo schermo (richiede di cambiare A-03).
