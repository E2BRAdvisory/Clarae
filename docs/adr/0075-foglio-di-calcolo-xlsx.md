# ADR-0075 — Foglio di calcolo su file XLSX

|                       |                                                                                                                       |
| --------------------- | --------------------------------------------------------------------------------------------------------------------- |
| **Stato**             | proposta (2026-12-03)                                                                                                 |
| **Data**              | 2026-12-03                                                                                                            |
| **Riferimenti spec**  | [ADR-0074](0074-suite-documenti.md) (suite documenti); A-01 (§0.3), §2.2.1, §3.4.5; D-04 (nessuna perdita silenziosa) |
| **Devia dallo spec?** | sì, come ADR-0074 (riga nuova di §2.2.1). Serve l'aggiornamento di `Specifications.md` da parte dell'owner.           |
| **Superfici**         | desktop e workbench web (motore Go in `clarae-office.wasm` sul web); voce `sheets.edit`, oggi `missing`               |

**Aggiornamento 2026-12-05 (ADR-0081, ADR-0082, proposte).** Le voci «grafici modificabili» e «tabelle pivot» di «Da fare dopo la v1» sono state consegnate nell'ondata 3: i grafici si inseriscono e si modificano ([ADR-0081](0081-grafici-e-sparkline.md), M46; le sparkline si leggono e si disegnano, non si creano), le tabelle pivot si leggono, si ricalcolano, si creano e si modificano ([ADR-0082](0082-tabelle-pivot.md), M47). Il perimetro di conservazione di questo ADR vale per tutto il resto. La formattazione condizionale modificabile è di M45 ([ADR-0080](0080-parita-suite-di-riferimento.md)).

## Contesto

ADR-0074 decide la suite documenti e il suo impianto: formati nativi, motori Go senza accesso ai file, secondo modulo WebAssembly, una sola finestra. Questo ADR fissa il **perimetro v1** del foglio di calcolo: il sottoinsieme di XLSX che si capisce, il motore di calcolo, il protocollo fra core e interfaccia, i limiti e i casi in sola lettura.

## Decisione

1. **Formato.**
   - **Salvataggio e lettura.** XLSX (SpreadsheetML, ECMA-376, transitional e strict in lettura; si scrive transitional). CSV e TSV si importano in un foglio e si esportano dal foglio attivo, in UTF-8 con separatore scelto.
   - **Cosa si capisce:**
     - cartella e fogli (nome, ordine, visibilità);
     - celle con valore, tipo, formula e formula condivisa, risultato in cache;
     - shared strings, rich text in sola lettura come testo semplice;
     - formati numerici, comprese le sezioni `;`, i colori, le date e le valute;
     - stili: font, riempimento pieno, bordi, allineamento, a capo, rientro;
     - larghezze delle colonne e altezze delle righe;
     - celle unite, riquadri bloccati, nomi definiti, data system 1900/1904.
   - **Cosa si conserva senza modificarlo:** grafici, disegni e immagini, tabelle, formattazione condizionale, validazione, commenti e note, hyperlink, pivot, slicer, sparkline, impostazioni di stampa, `extLst`.
     - Se una modifica sposta celle che questi oggetti citano (inserimento o eliminazione di righe e colonne), i riferimenti si aggiornano dove lo schema è noto: formule, nomi definiti, intervalli di formattazione condizionale e validazione, tabelle.
     - Negli altri casi l'operazione è rifiutata con una spiegazione e la proposta di farla nell'app del sistema.
2. **Motore di calcolo** (`internal/office/sheet/formula`, `calc`).
   - **Formule.** Lexer e parser secondo la grammatica di ECMA-376 Part 1 §18.17, AST, stampa canonica e riaggiustamento dei riferimenti.
   - **Riferimenti.** A1 relativi, assoluti e misti, intervalli, intere colonne e righe, altri fogli, nomi definiti.
   - **Valori ed errori.** Errori `#DIV/0!`, `#N/A`, `#NAME?`, `#REF!`, `#VALUE!`, `#NUM!`, `#NULL!`, `#SPILL!`, `#CALC!`.
   - **Ricalcolo.** Grafo delle dipendenze con ricalcolo incrementale (ordinamento topologico dei soli discendenti), rilevamento dei cicli (`#CYCLE` mostrato come errore, nessun calcolo iterativo nella v1) e funzioni volatili (`NOW`, `TODAY`, `RAND`…) ricalcolate a ogni comando.
   - **Funzioni.** Circa 120 nella v1:
     - matematiche: `SUM`, `SUMIF(S)`, `ROUND*`, `MOD`, `ABS`, `POWER`, `SUMPRODUCT`…;
     - statistiche: `AVERAGE(IF/IFS)`, `COUNT*`, `MIN`/`MAX(IFS)`, `MEDIAN`, `STDEV*`…;
     - logiche: `IF`, `IFS`, `IFERROR`, `AND`, `OR`, `NOT`, `XOR`, `SWITCH`;
     - testo: `CONCAT`, `TEXTJOIN`, `LEFT`/`MID`/`RIGHT`, `LEN`, `FIND`/`SEARCH`, `SUBSTITUTE`, `TEXT`, `VALUE`, `TRIM`, `UPPER`/`LOWER`/`PROPER`;
     - data: `DATE`, `YEAR`/`MONTH`/`DAY`, `EDATE`, `EOMONTH`, `DATEDIF`, `NETWORKDAYS`, `WEEKDAY`;
     - ricerca: `VLOOKUP`, `HLOOKUP`, `XLOOKUP`, `INDEX`, `MATCH`, `XMATCH`, `CHOOSE`, `OFFSET`, `INDIRECT`.
   - **Funzioni non implementate e array dinamici.** Una funzione non implementata dà `#NAME?` **senza** perdere la formula: il valore in cache del file resta, viene mostrato con un indicatore e si riscrive invariato finché non si modificano le sue dipendenze. Gli array dinamici (spill) si leggono; il calcolo dello spill è nella v1 solo per `FILTER`, `SORT`, `UNIQUE` e `SEQUENCE`.
   - **Mai valutati:** `WEBSERVICE`, `FILTERXML`, collegamenti esterni (`[Book.xlsx]Sheet1!A1`) e DDE. Restano il valore in cache e un'icona di avviso.
   - **Formati numerici.** Si applicano in Go; il core restituisce il testo già formattato con le impostazioni della lingua dell'interfaccia.
3. **Protocollo** (`SheetAPI`).
   - **Operazioni.**
     - `Open(bytes, nome) → {sessionId, fogli, sola lettura e motivo}` e `Close`.
     - `Query(sessionId, foglio, righe, colonne) → RenderCell[]`, con valore formattato, indice di stile, flag di formula ed errore.
     - `Apply(sessionId, op[]) → patch`, dove la patch contiene le celle cambiate nella finestra richiesta e le metriche.
     - `Undo` e `Redo`.
     - `Serialize(sessionId) → bytes` per il salvataggio con `WriteBinary`, `ExportCSV`.
   - **Tipi di `op`:**
     - celle: `setCell` (valore o formula), `clear`, `setStyle`;
     - righe e colonne: `insertRows/Cols`, `deleteRows/Cols`, `resize`;
     - struttura: `merge`, `unmerge`, `freeze`;
     - fogli: `addSheet`, `renameSheet`, `moveSheet`, `deleteSheet`;
     - dati: `sort`, `fill` (serie e copia), `paste` (TSV o celle interne con formule riaggiustate).
   - **Finestra visibile.** Il frontend chiede solo le righe e le colonne visibili più un margine di ±20 righe e ±6 colonne.
4. **Interfaccia** (`packages/workbench/src/sheet/`).
   - **Griglia.** Su `<canvas>` con una classe TS fuori dal ciclo di React (`useRef`): intestazioni, celle, selezione, maniglia di riempimento, ridimensionamento. Il campo di modifica è un `<input>` sovrapposto.
   - **Barra della formula.** Con riferimenti colorati in modalità «punta».
   - **Altro.** Schede dei fogli in basso. Ribbon con stile, formato numerico, unisci, blocca, ordina, filtro semplice (nascondere le righe che non corrispondono, salvato come `autoFilter`).
   - **Tastiera.** Scorciatoie usuali: frecce, Tab, Invio, F2, Ctrl/⌘+C/V/X/Z/Y, Ctrl/⌘+frecce. Colori solo da token.
5. **Sola lettura protettiva.**
   - **Casi:**
     - foglio o cartella protetti con password;
     - cartella firmata;
     - XLSB, ODS o XLS (non sono `.xlsx`: non si aprono in-app);
     - fogli che superano i tetti (sotto).
   - **Azioni.** Il banner offre «Apri con l'app di sistema» e, dove ha senso, «Salva una copia modificabile».
6. **Limiti v1.**
   - **Tetti.** 1.048.576 righe e 16.384 colonne come XLSX, ma un tetto operativo di **2 milioni di celle non vuote per cartella**, oltre il quale si apre in sola lettura.
   - **Prestazioni.** Scroll a 60 fps su 100.000 celle; ricalcolo di 50.000 celle dipendenti sotto i 200 ms sul desktop. Il web è circa 4,5 volte più lento (§1).
7. **Test.**
   - **Valutatore.** Tabelle di golden test con i risultati attesi presi da file prodotti da Excel e LibreOffice.
   - **Round-trip.** Su un corpus in `shared/conformance/office/xlsx/`: apri → salva → riapri, con modello identico e parti non toccate identiche byte per byte.
   - **Fuzz.** Sul parser delle formule e sull'apertura dell'archivio.
   - **Altro.** Test WebAssembly e vitest della griglia.

## Alternative considerate

- **Calcolo nel frontend** (TypeScript). Scartata: il motore va condiviso con l'indicizzatore e coperto dai test Go e WebAssembly (ADR-0074).
- **Motore di calcolo di excelize.** Scartata: non incrementale e già scartato per dimensione (ADR-0074).
- **Riscrivere sempre tutto il pacchetto** dal modello. Scartata: perderebbe in silenzio ciò che non si modella.

## Conseguenze

- I file aperti e salvati conservano gli oggetti che la v1 non modifica. Le operazioni strutturali che non si sanno riaggiornare si rifiutano invece di corrompere il file.
- Le funzioni mancanti si vedono (`#NAME?` con il valore in cache) e si aggiungono per uso. L'elenco vive nel codice e nella guida utente.
- **Da fare dopo la v1:** grafici modificabili, formattazione condizionale modificabile, calcolo iterativo, tabelle pivot.
