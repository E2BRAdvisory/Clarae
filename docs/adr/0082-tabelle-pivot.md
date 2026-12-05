# ADR-0082 — Tabelle pivot nel foglio di calcolo

|                       |                                                                                                                                                                                                                                                                                                                           |
| --------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Stato**             | proposta (2026-12-05)                                                                                                                                                                                                                                                                                                     |
| **Data**              | 2026-12-05                                                                                                                                                                                                                                                                                                                |
| **Riferimenti spec**  | [ADR-0080](0080-parita-suite-di-riferimento.md) (decisione 4, ondata 3; esclusione di DAX e dei motori pesanti); [ADR-0074](0074-suite-documenti.md) (decisioni 8, 11, 12); [ADR-0075](0075-foglio-di-calcolo-xlsx.md) (pivot conservate, «da fare dopo la v1»); §2.2.1; D-04; [ADR-0045](0045-parita-per-costruzione.md) |
| **Devia dallo spec?** | sì, come [ADR-0080](0080-parita-suite-di-riferimento.md): estende il perimetro di §2.2.1. Serve l'aggiornamento di `Specifications.md` da parte dell'owner; questa sessione non lo tocca.                                                                                                                                 |
| **Superfici**         | desktop e workbench web (stessa UI; motore Go in `clarae-office.wasm`). Voci di parità nuove (decisione 10) con la prova sul core WASM; console e cloud non cambiano.                                                                                                                                                     |

## Contesto

Una tabella pivot riassume i dati di un intervallo (somma, conteggio, media, minimo, massimo per righe e colonne). È la funzione di analisi più usata dopo le formule.

Oggi:

- **Conservata, mai letta.** Il motore sa soltanto che il foglio ha una relazione di tipo `pivotTable` (`hasPivot`, `sheet/xlsx/read.go:246`). Le celle del risultato sono celle ordinarie e si vedono; ma non si ricalcolano e non c'è una tabella da creare.
- **Blocchi.** Con una pivot sono bloccati inserire e eliminare righe e colonne (`xlsx/structural.go:67`), ordinare e rimuovere i duplicati (`xlsx/autofilter.go:633`) e, in tutta la cartella, rinominare o eliminare un foglio, perché ogni parte `pivot` conta come riferimento a un nome di foglio (`xlsx/structural.go:33`).
- **Formato.** Tre parti OOXML (ECMA-376, parte 1, §18.10): la definizione della tabella (`xl/pivotTables/pivotTableN.xml`: posizione, campi, campi di riga, di colonna, di pagina e di dati, elementi di riga e di colonna, stile), la definizione della cache (`xl/pivotCache/pivotCacheDefinitionN.xml`: origine e campi con gli elementi condivisi) e i record della cache (`pivotCacheRecordsN.xml`). Il libro le elenca in `pivotCaches` (`xlsx/write.go:29` ne conosce già la posizione).
- **Il motore ha già** l'aggregazione (`calc/funcs_stat*.go`), i valori calcolati degli intervalli, il debordamento delle matrici (`sheet/eval.go:38`: `FILTER`, `SORT`, `UNIQUE`, `SEQUENCE`) e `LAMBDA` (`calc/funcs_lambda.go`).

## Decisione

1. **Perimetro: la pivot sui dati di un intervallo del libro.** Origine = un intervallo o una tabella del libro (`cacheSource type="worksheet"`, con `ref` e foglio o `name`).
   - **Campi.** Righe, colonne, valori e filtri di pagina. Più campi di riga o di colonna (annidati); più campi valore.
   - **Funzioni dei valori:** somma, conteggio, media, minimo, massimo. Con i testi: la somma e la media ignorano i testi, il conteggio conta le celle non vuote; un errore nella sorgente arriva nel risultato.
   - **Filtri.** Filtro di pagina con una voce o tutte; voci di un campo nascoste (`h="1"` negli elementi).
   - **Ordinamento** delle etichette (crescente, decrescente, nell'ordine della sorgente).
   - **Totali.** Totali generali di riga e di colonna e subtotali dei campi esterni (anche spenti).
   - **Raggruppamento di date,** di base: anni, trimestri, mesi e giorni (`fieldGroup` con `rangePr groupBy`).
   - **Layout.** Compatto (quello di Excel) in scrittura; compatto e tabulare in lettura.
   - **Formato dei numeri** del campo valore e nome del campo valore («Somma di Importo»).
2. **Cosa resta fuori (sola lettura: si conserva, non si ricalcola).** Una pivot con una di queste cose si mostra con le celle del file e il motivo, e non si può aggiornare né cambiare; il resto del file non è toccato.
   - Modello di dati e DAX (`dataModel`, Power Pivot), misure, cubi e origini OLAP; origini esterne (`cacheSource type="external"`, `consolidation`, connessioni).
   - Campi ed elementi calcolati; valori «mostra come» diversi da «normale»; raggruppamento di numeri o di testi; filtri di etichetta e di valore; ordinamento manuale per elemento; elenchi di campi in cascata.
   - Segmentazioni dei dati (slicer) e linee del tempo, che citano gli elementi della pivot.
   - **Grafici pivot** (grafici legati a una pivot): si leggono come grafici ordinari secondo [ADR-0081](0081-grafici-e-sparkline.md); non si creano.
3. **Motore** (nuovi file in `internal/office/sheet` e `sheet/xlsx`; nessun pacchetto nuovo, il lavoro passa dal modello del foglio).
   - **Lettura.** `xlsx` legge le tre parti in un modello (`Pivot{name, source, cache, fields[], rows[], cols[], data[], pages[], location, options}`) con `encoding/xml` senza DTD. `SheetAPI.Pivots(sheet)` lo restituisce; una pivot non supportata porta `readOnlyReason`.
   - **Calcolo.** `sheet.RefreshPivot` legge i valori calcolati dell'origine, costruisce la cache (elementi condivisi per campo, record), aggrega per le chiavi di riga e di colonna e **scrive il risultato come celle ordinarie** nella `location`, con lo stile del file (come fa Excel): anche chi apre il file in un altro lettore vede i numeri. Le celle del risultato non si modificano a mano (op rifiutata con il motivo).
   - **Cache e definizione.** Il salvataggio riscrive `pivotCacheRecords` e `pivotCacheDefinition` e rigenera `rowItems` e `colItems` della tabella; per una pivot creata o ricalcolata si scrive `refreshOnLoad="1"`, così Excel e LibreOffice la ricalcolano comunque all'apertura e il file non finisce in «riparazione» se un dettaglio non coincide. Il costo è che Excel mostra la richiesta di aggiornare i dati se il file ha altre connessioni.
   - **Op.** `addPivot{source, dest, rows, cols, data[{field, fn, name, numFmt}], pages[], layout, grandTotals}`, `setPivot{id, patch}` (campi, funzioni, filtri, ordinamento, raggruppamento, totali, nome), `refreshPivot{id}`, `deletePivot{id}` (toglie le parti e le celle). Un passo di annullamento ciascuna; il ricalcolo è parte del passo.
   - **Quando si aggiorna.** Su richiesta («Aggiorna», «Aggiorna tutto») e dopo ogni `setPivot`; non a ogni modifica della sorgente (come in Excel). Un indicatore dice che i dati della sorgente sono cambiati dopo l'ultimo aggiornamento (confronto con l'impronta dei valori di origine).
   - **Blocchi.** Restano bloccati inserire e eliminare righe e colonne sul foglio della pivot e della sua origine, e ordinare l'area: la pivot è ancorata alle celle. Il blocco sui nomi dei fogli (`xlsx/structural.go:33`) si restringe alle pivot che citano davvero il foglio nella loro origine.
4. **Interfaccia** (`packages/workbench/src/sheet/`, chunk lazy).
   - **Creazione.** Comando «Tabella pivot» (da selezione o da tabella; destinazione: nuovo foglio o cella indicata).
   - **Riquadro Campi** (stile di `deck/FormatPane`): elenco dei campi con le quattro zone (Filtri, Colonne, Righe, Valori), spostamento con trascinamento e con tastiera (obbligatorio: accessibilità), impostazioni del campo valore (funzione, nome, formato), filtro e ordinamento delle voci, raggruppamento delle date, totali.
   - **Griglia.** Le celle del risultato si disegnano come le altre (`sheet/paint.ts`), con l'indicatore dei campi di filtro e il menu contestuale «Aggiorna».
   - **Tutto con i token** e con le etichette i18n it/en; nessuno stile inline.
5. **Funzioni `GROUPBY` e `PIVOTBY` come complemento, non in alternativa.** Le pivot servono per aprire i file di Excel e per chi le usa; le funzioni danno lo stesso riassunto con una formula, senza una tabella da aggiornare.
   - **Contratto.** `GROUPBY(campi_riga, valori, funzione, [intestazioni], [profondità_totali], [ordine], [filtro])` e `PIVOTBY(campi_riga, campi_colonna, valori, funzione, [intestazioni], [totali_riga], [ordine_riga], [totali_colonna], [ordine_colonna], [filtro])`. La funzione è una `LAMBDA` o il nome di una funzione di aggregazione (SUM, AVERAGE, COUNT, MIN, MAX). Il risultato è una matrice che deborda (`spillRoots` in `sheet/eval.go`).
   - **Nucleo comune.** Stesse routine di aggregazione della pivot, nel pacchetto `calc`, quindi un solo punto da provare e da misurare.
   - **Ultimo passo e rinviabile.** Si fa dopo le pivot e si rinvia se la misura del wasm lo chiede. **Compatibilità:** un file che usa `GROUPBY` o `PIVOTBY` mostra `#NOME?` nelle versioni di Excel che non le hanno; il dialogo di inserimento lo dice.
6. **Budget wasm.** Misure di partenza: `clarae-core.wasm` 7.309 kB gzip su 8.192, `clarae-office.wasm` circa 4.163 kB su 6.144.
   - **Stima.** Lettura e scrittura delle tre parti: da 40 a 70 kB gzip; cache e aggregazione: da 25 a 40 kB; raggruppamento di date e op: da 10 a 20 kB; `GROUPBY` e `PIVOTBY`: da 15 a 25 kB. In tutto **da 90 a 155 kB gzip** (da 75 a 130 senza le funzioni) su `clarae-office.wasm`. Il core non cambia.
   - **Obbligo di misura.** Misura (`task web-build`) prima di cominciare, dopo la lettura, dopo il calcolo e a ogni passo successivo; la misura va in roadmap. Soglia di allarme come in ADR-0081: crescita misurata oltre il doppio del limite alto della stima (310 kB) o modulo oltre 5.400 kB; in quel caso si rinviano prima le funzioni `GROUPBY` e `PIVOTBY` e poi si rivede il perimetro.
7. **Sicurezza** (input non fidato).
   - **Tetti proposti** (da fissare e provare in M47-S1): 256 campi per cache, 100.000 elementi condivisi per campo, 1.000.000 di record per cache (`xlsx.MaxCells` resta il tetto delle celle: 8.000.000), 64 pivot per libro, 8 campi di riga, di colonna o di valore per pivot, un'area di risultato di al più `xlsx.MaxArrayCells` (1.000.000) celle. Oltre il tetto la pivot si conserva in sola lettura con il motivo; il file non si rifiuta.
   - **Contenuti esterni.** Le origini esterne e le connessioni non si seguono né si caricano (ADR-0074 decisione 12).
   - **Coerenza.** Un file in cui la cache non corrisponde alla definizione (indici fuori dagli elementi condivisi, campi mancanti) si apre con la pivot in sola lettura, mai con un errore o con un accesso fuori dai limiti; fuzz `FuzzPivot` per il parser e per il calcolo.
8. **Parità** (ADR-0045).
   - **Voci nuove,** figlie di `sheets.edit`: `sheets.pivot` (e `sheets.groupby` con le funzioni), comandi `sheet:pivot-*`, binding `SheetAPI.Pivots`, `RefreshPivot` e le op.
   - **Prove.** Sul core WASM (`office.spec.ts` su web-core): aprire un file con pivot, aggiornarla, crearne una da un intervallo, salvare e riaprire.
   - **Flag.** Nessuno nuovo (`sheets`).
9. **Test.** Round-trip delle pivot non toccate senza differenze (corpus esteso con pivot di Excel e LibreOffice); confronto dei risultati con quelli del file (la cache del file contiene i valori di riferimento: il ricalcolo deve riprodurre le celle che Excel ha scritto); fuzz; prova manuale della riapertura in Excel e LibreOffice (checklist in `docs/qa/`).
10. **Sessioni** (M47): lettura e modello con riquadro in sola lettura; calcolo e `refreshPivot` sul corpus di confronto; creazione e modifica con l'interfaccia; `GROUPBY` e `PIVOTBY` se la misura lo consente; revisione avversariale.
11. **Clean-room.** Dalla specifica ECMA-376 (§18.10) e dall'osservazione di file reali (ADR-0074 decisione 11).

## Alternative considerate

- **Solo `GROUPBY` e `PIVOTBY`, senza pivot.** Scartata: i file di Excel con pivot non avrebbero nessun modo di essere aggiornati o letti, e le funzioni non hanno un equivalente nel formato di LibreOffice e di Excel meno recenti. Le funzioni restano come complemento (decisione 5).
- **Aggiornare solo le celle e non la cache.** Scartata: la pivot si riaprirebbe in Excel con valori e cache diversi; `refreshOnLoad` senza cache coerente rischia la «riparazione» del file.
- **Modello di dati, DAX, Power Pivot.** Fuori per ADR-0080 (motori pesanti): un motore DAX da solo supera il margine del budget.
- **Pivot come foglio «virtuale» non scritto nel file.** Scartata: ADR-0074 vuole file ordinari che si aprono ovunque; i numeri devono stare nelle celle.
- **Ricalcolo a ogni modifica della sorgente.** Scartata: Excel non lo fa, e su sorgenti grandi sarebbe il costo di una pivot per ogni battuta.

## Conseguenze

- Un foglio con pivot si apre, si vede, si aggiorna e si può modificare nei campi; si crea una pivot dai dati del foglio senza uscire da Clarae.
- **Fedeltà.** Le pivot con cose fuori dal perimetro restano di sola lettura (motivo mostrato); la regola di conservazione e il corpus restano il controllo. Il risultato scritto nelle celle ha lo stile della pivot del file ma non è identico a quello di Excel per tutti i layout.
- **Blocchi che restano:** righe e colonne e ordinamento nell'area della pivot.
- **Budget.** La stima era 90–155 kB sul modulo office (75–130 senza `GROUPBY`/`PIVOTBY`). **Misurato a consegna (2026-12-05):** circa 43 kB, senza `GROUPBY` e `PIVOTBY`, che restano sospesi, come il raggruppamento delle date. Insieme a [ADR-0081](0081-grafici-e-sparkline.md) e agli altri la misura dell'ondata 3 è nella tabella di riepilogo in roadmap.
- **Dipendenze.** Nessun'altra ADR ne dipende. Usa `calc` e il valutatore; i grafici pivot dipendono da ADR-0081 in lettura.
- **Da riallineare.** `Specifications.md` (§2.2.1, owner); roadmap (sezione M46–M52); ADR-0075 («tabelle pivot» da annotare alla consegna); [analisi](../analysis/storytold-parity.md).
