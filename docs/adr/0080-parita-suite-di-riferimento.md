# ADR-0080 — Parità della suite documenti con la suite di riferimento

|                       |                                                                                                                                                                                                                                                                                                                                                            |
| --------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Stato**             | proposta (2026-12-05)                                                                                                                                                                                                                                                                                                                                      |
| **Data**              | 2026-12-05                                                                                                                                                                                                                                                                                                                                                 |
| **Riferimenti spec**  | [ADR-0074](0074-suite-documenti.md) (suite documenti); [ADR-0075](0075-foglio-di-calcolo-xlsx.md), [ADR-0076](0076-documento-docx.md), [ADR-0077](0077-presentazione-pptx.md), [ADR-0078](0078-disegno-tecnico-dxf.md); A-01 e A-03 (§0.3), §2.2.1, §1 «Build e budget»; D-01/V-02 (architettura chiusa), D-04; [ADR-0045](0045-parita-per-costruzione.md) |
| **Devia dallo spec?** | sì, perché estende il perimetro di §2.2.1 per i quattro tipi di file (fogli, documenti, presentazioni, disegni tecnici) oltre quello fissato da ADR-0075…0078. Serve l'aggiornamento di `Specifications.md` da parte dell'owner; questa sessione non lo tocca.                                                                                             |
| **Superfici**         | desktop e workbench web (stessa UI, motori Go anche in `clarae-office.wasm`); console e cloud non cambiano. Ogni funzione nuova è una voce del registro di parità (`shared/parity/features.yaml`) con la prova sul core WASM (ADR-0045).                                                                                                                   |

## Contesto

L'owner ha chiesto la parità «1:1» fra i quattro editor d'ufficio di Clarae (M36, 2.3.0, ADR-0074…0078) e i repository `storytold/gridcraft`, `storytold/wordcraft`, `storytold/deckcraft` e `storytold/cadcraft`.

L'analisi (2026-12-05, upstream letti con l'API di GitHub, nessuna riga copiata; vedi [`../analysis/storytold-parity.md`](../analysis/storytold-parity.md)) ha trovato quanto segue.

- **Gli upstream non hanno interfacce TypeScript.** Sono workspace **Rust** con interfaccia **egui**, da 520 a 1.500 file `.rs`, con licenza MIT o Apache-2.0.
- **Ognuno insegue la parità con un'applicazione commerciale.** GridCraft dichiara 282 comandi su 296 e 514 funzioni; WordCraft 512 funzioni su 524; DeckCraft l'84% di 191 funzioni; CadCraft 306 voci di menu su 491. Il backlog dichiarato da CadCraft per la parità piena va da 1.300 a 2.100 ore.
- **Clarae ha già i quattro editor**, con un perimetro v1 ristretto. I motori Go (`internal/office/{sheet,docx,pptx,cad}`, circa 30.000 righe) sono solidi. Le interfacce sono molto indietro, e diverse funzioni sono già nel motore ma non nella UI: `setStyle` del foglio, `LayerOp` del CAD, `underline`, `strike` e colore del modello PPTX.
- **Il «1:1» letterale non è compatibile con i vincoli** di Clarae (elenco nella decisione).
- **L'interfaccia ha duplicazioni** fra i quattro editor: toolbar, gestione di Mod-Z, banner, sessioni, mappe dei flag, cache di immagini e media.

## Decisione

1. **Decisione dell'owner (2026-12-05).** Si persegue la parità **per valore**, non letterale, **a ondate**. Dopo M40 le milestone M41…M44 (un editor ciascuna) procedono **in parallelo**, in worktree separati. Ogni deroga dal perimetro di ADR-0075…0078 passa da un ADR.
2. **Ondata 1 (M40…M44).** Le funzioni più usate e a basso rischio:
   - **Foglio (M41):** formattazione e formati numerici, larghezze e altezze, filtro automatico, ordinamento a più chiavi, rimozione dei duplicati, trova e sostituisci, inserimento di funzione, zoom, schede (sposta, colore), PDF con stili.
   - **Documento (M42):** copia modificabile dei file in sola lettura, trova e sostituisci, carattere e paragrafo, stili, intestazioni e piè, tabelle (unisci, dividi, larghezze), immagini ridimensionabili, struttura e sommario, lingua per run, esportazione HTML.
   - **Presentazione (M43):** formattazione del testo, riquadro Formato forma, allinea, distribuisci e raggruppa, appunti, trova, transizioni e build in presentazione, sfondo, cambio di layout, nascondi slide, vista sequenza, tabelle, catalogo forme esteso.
   - **CAD (M44):** proprietà e layer modificabili, modifica del testo, comandi di modifica (`trim`, `extend`, `fillet`, `chamfer`, `mirror`, `stretch`, `break`, `join`, `explode`), grip, snap e polar, riga di comando con opzioni, nuove primitive, misure, menu contestuale, zoom finestra, PNG.
3. **Ondata 2 (M45).** Revisioni e commenti (DOCX, PPTX, note del foglio) con un pannello comune, che tolgono le cause più frequenti di sola lettura; convalida, formattazione condizionale e nomi del foglio; lotti di funzioni (finanziarie, `LET`/`LAMBDA`, array) con la misura del wasm a ogni lotto; per il CAD tratteggi, quote, blocchi e array; temi PPTX; note a piè. Si scrive un ADR di dettaglio dove serve.
4. **Ondata 3 (M46 e successive).** Grafici e sparkline (prima resa SVG in sola lettura), pivot, impaginazione reale del documento, layout e stampa in scala del CAD, vincoli CAD, media, master modificabili. **Ogni elemento ha il suo ADR**, con le misure del budget, prima di essere implementato.
5. **Esclusioni.** Restano fuori in ogni caso:

   | Esclusione                                                                                                                                                   | Vincolo che la esclude                                                                       |
   | ------------------------------------------------------------------------------------------------------------------------------------------------------------ | -------------------------------------------------------------------------------------------- |
   | Più finestre; presentazione del relatore su un secondo monitor                                                                                               | A-03 (una finestra principale; l'unica seconda finestra è il terminale, ADR-0064)            |
   | Macro, script, AutoLISP, Python nelle celle, add-in                                                                                                          | V-02/D-01 (architettura chiusa, niente plugin)                                               |
   | Funzioni di rete: Get Data, immagini e modelli online, traduzione, contenuti online, Zotero                                                                  | Local-first: i file del vault non dipendono dalla rete                                       |
   | DWG; importazione binaria di `.doc`, `.ppt`, `.xls`; XLS, XLSB e ODS come formati del vault; ODT e RTF restano in coda e non sono nel perimetro delle ondate | ADR-0074 (formati aperti dal vault: XLSX, DOCX, PPTX, DXF)                                   |
   | Motori pesanti: DAX, Solver, impaginazione Go, Hunspell, decoder multimediali                                                                                | Budget di `clarae-office.wasm` (6.144 kB gzip, ADR-0074) e del core (8.192 kB)               |
   | Stampa unione, modelli 3D, SpaceMouse, xref scrivibili                                                                                                       | Fuori dal perimetro dell'architettura chiusa e dei formati; da riconsiderare solo con un ADR |
   | Copia di codice upstream                                                                                                                                     | Clean-room (ADR-0074 §11)                                                                    |

6. **Interfacce condivise (M40, nuovo `packages/workbench/src/office/`).**
   - **Controller.** `OfficeController` (generalizza `deck/controller.ts`): `kind`, `readOnly`, `canUndo`/`canRedo`, `undo`/`redo`, `find` (`OfficeFind`: `search`, `next`, `prev`, `replace`), `clipboard` e `selectionInfo` facoltativi. Registrazione per scheda con `registerOfficeController`, ricerca con `activeOffice`.
   - **Comandi generici** nel registro: `office:undo`, `office:redo`, `office:find`, `office:replace`, `office:copy`, `office:cut`, `office:paste`, instradati sulla scheda attiva. Scorciatoie: `Mod-z` per `office:undo`, `Mod-Shift-z` e `Mod-y` per `office:redo`, `Mod-Alt-f` per `office:replace`; `office:find` non ha un tasto proprio (Ctrl+F lo dà la vista). `deck:undo` e `deck:redo` restano come alias, senza tasto. Le scorciatoie globali sono bloccate quando un campo di testo ha il fuoco (`hotkeyBlocked`, solo da tastiera), così l'annulla del campo non si perde. Eccezione documentata: il documento tiene `Mod-z` e `Mod-y` anche nel keymap ProseMirror, per la cronologia dell'editor, con gli stessi tasti. Ogni comando ha `feature` e `requires` ed è una voce di parità.
   - **Componenti** in `office/ui/`: `OfficeToolbar`, `TextFormatBar` (documento e presentazione), `FindBar`, `DocumentBanners` (conflitto, sola lettura con «Salva una copia modificabile», errore). Solo token, nessuno stile inline. **Nessun `SidePane` a schede comune:** ogni editor ha i suoi pannelli (`textdoc/Panes.tsx`, `deck/FormatPane.tsx`, `deck/SelectionPane.tsx`, `cad/CadPanels.tsx`); un riquadro comune si introduce solo dall'ondata 2, per commenti e revisioni.
   - **Sessione del motore.** `office/useEngineSession.ts` estrae da `useCadSession.ts` e da `SheetView` il ciclo apertura, applicazione delle op, annulla e ripeti, serializzazione in debounce e chiusura.
   - **Altro.** `office/flags.ts` come unica mappa tipo → flag (oggi duplicata in `office/commands.ts` e `office/exportCommands.ts`); `office/blobCache.ts` al posto di `ImageStore` e `MediaCache`.
7. **Aggiunte ai contratti Go (ondata 1).** I tipi esistenti non cambiano; i principi di ADR-0074 restano (motori su byte, scritture solo con `WriteBinary`/`WriteNote` e `expectedHash`, servizi in `officeapi.Services()`, ciò che non si modella si conserva, fuzz per ogni parser nuovo).

   | Servizio    | Aggiunte                                                                                                                                                                                                                      |
   | ----------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
   | `officeapi` | helper generici in `internal/officeapi/call.go` (`sessionAs`, `withSession`, `withSessionGuarded`) per cercare e verificare la sessione, che tolgono la ripetizione fra i quattro servizi                                     |
   | `SheetAPI`  | `Find`, `Functions`; op `autofit`, `hide`/`unhide`, `filter`/`clearFilter`, `removeDuplicates`, `replace`, `tabColor`, `hideSheet`                                                                                            |
   | `DocxAPI`   | `EditableCopy(token) → {data, lost}`; schema con `spacing`, `keepNext`, `tabs`, `fontFamily` in scrittura; `headers` e `footers` in `OpenDocx`/`SaveDocx`; stili scrivibili                                                   |
   | `PptxAPI`   | `Line` e `Fill.alpha`/sfumature in lettura e scrittura; `Slide.background` e `layoutId` scrivibili; `hidden`; transizioni e build in sola lettura per la presentazione                                                        |
   | `CadAPI`    | `Grips`, `Measure`; op `trim`, `extend`, `fillet`, `chamfer`, `mirror`, `stretch`, `break`, `join`, `explode`, `setGeometry`; `add` con ellisse, punto, spline, poligono, mtext; `LayerOp` `freeze`/`delete`; snap aggiuntivi |

   Dopo ogni modifica Go si esegue `task gen`; le funzioni nuove entrano in `shared/parity/features.yaml` come voci figlie di `sheets.edit`, `documents.edit`, `decks.edit`, `cad.edit` con la prova sul core WASM.

8. **Effetto su ADR-0075…0078.** Questo ADR **ne estende il perimetro** senza sostituirli: restano la base per formato, modello e protocollo. Dove una funzione dell'ondata 1 o 2 cambia una scelta di un ADR (per esempio il blocco delle op strutturali del foglio con commenti), la modifica si annota nell'ADR interessato alla consegna. Ogni elemento dell'ondata 3 ha un ADR proprio.
9. **Clean-room invariato (ADR-0074 §11).** Si usano come riferimento le specifiche pubbliche (ECMA-376, `DXF Reference`) e il comportamento osservabile. Nessuna riga, nessun testo, nessun asset degli upstream entra nel repository; nomi, gruppi di comandi e icone sono propri, senza marchi.
10. **Verifiche di ogni milestone.** `task gen`, `task lint`, `task test`, `task parity`, `task test-wasm`, la matrice e2e `office.spec.ts` (desktop e web), il budget `wasmGzipKB.office`, la revisione avversariale e infine `task ci`.

## Stato dell'ondata 2 e limiti noti (2026-12-05)

L'ondata 2 (M45) è fatta nello stesso lavoro non ancora committato dell'ondata 1. Revisione avversariale fatta per foglio, documento e presentazione, con i rilievi corretti; il CAD è in revisione. Registro di parità al 2026-12-05: 150 funzioni, 483 comandi, 242 binding, 83 operazioni (`node scripts/parity.mjs --check`). Il dettaglio per editor è nella [roadmap](../roadmap.md) (sezione M40–M46) e nell'[analisi](../analysis/storytold-parity.md); le prove manuali in [`docs/qa/m45-checklist.md`](../qa/m45-checklist.md).

**Differenze rispetto alla decisione.**

- **Riquadro comune.** Non c'è un `SidePane` a schede: c'è `CommentsPane` (`office/ui`), comune a documento e presentazione; revisioni, stili, struttura, formato e selezione restano pannelli dell'editor (`textdoc/RevisionsPane.tsx`, `textdoc/Panes.tsx`, `deck/FormatPane.tsx`, `deck/DesignPane.tsx`). Il foglio ha note, non un riquadro dei commenti.
- **Sola lettura.** Un documento con revisioni o commenti che il motore modella si apre in modifica. Restano in sola lettura le revisioni di sezione, tabella, celle e griglia (`sectPrChange`, `tblPrChange`, `tcPrChange`, `trPrChange`, `tblGridChange`, `numberingChange`, `cellMerge`) e una parte dei commenti che il motore non legge (`docx/readonly.go`); la copia modificabile accetta o toglie soltanto quelle.
- **Blocco delle op strutturali del foglio.** Come previsto dal punto 8, la scelta di ADR-0075 cambia: le note non bloccano più inserimento ed eliminazione di righe e colonne, perché si spostano con le celle (`sheet/notes.go`, `xlsx/read.go`). Le bloccano ancora i commenti a thread (`xlsx/structural.go`).

**Stati noti.**

- **Commenti a thread del foglio:** si mostrano e si conservano, ma sono in sola lettura (`ThreadDTO` in `sheet/notes.go`).
- **Regole `x14`:** la formattazione condizionale e la convalida delle liste di estensione `x14` sono conservate ma non valutate; l'interfaccia le mostra come tali. Se l'elenco di estensione ha intervalli che non si possono spostare, righe e colonne non si inseriscono né si eliminano (`xlsx/structural.go`).
- **Revisioni del documento:** i cambi di formato (`formatChange`) del file si mostrano e si accettano, ma quelli fatti dall'utente con «Rileva modifiche» acceso non sono registrati. I commenti dentro le note non sono gestiti.
- **Commenti della presentazione:** i commenti moderni sono scritti dal motore ma non sono ancora verificati aprendo il file con PowerPoint.
- **CAD:** BLOCK non crea definizioni di attributo (`ATTDEF`); un R12 con `ATTDEF` si apre in sola lettura; a 1280 px la barra del disegno è troppo alta. La revisione è in corso.
- **Tetti (input ostile).** Costanti dei motori, da rivedere se i file reali le raggiungono. Foglio: `maxCfRules` 5.000 regole di formattazione condizionale (`sheet/cf.go`); `maxListItems` 10.000 voci e `maxListLiteral` 255 caratteri per un elenco di convalida (`sheet/validation.go`); `maxLambdaSteps` 2.000.000 chiamate di LAMBDA per valutazione, `maxLambdaDepth` 400 e `maxMakeArray` 1.000.000 celle (`sheet/calc/funcs_lambda.go`). Documento: `maxComments` 20.000 e `maxCommentTextBytes` 256 KiB (`docx/comments.go`). Presentazione: `maxComments` 5.000, `maxCommentBytes` 32 KiB e `maxAuthorBytes` 256 (`pptx/comments.go`). CAD: `maxArrayItems` 20.000 e `maxArrayEntities` 200.000 (`cad/array.go`), `maxBlockEntities` 100.000 (`cad/blocks.go`), e per la ricerca del contorno di un tratteggio `maxHatchEntities` 50.000, `maxHatchSegments` 400.000 e `maxHatchLoops` 5.000 (`cad/hatchgen.go`). Il comportamento oltre il tetto è nel codice di ciascun motore.

## Alternative considerate

- **Parità letterale 1:1.** Scartata: incompatibile con A-03, V-02/D-01 e con il budget wasm, e corrisponde a un backlog di migliaia di ore (da 1.300 a 2.100 solo per CadCraft).
- **Un solo editor per volta, in sequenza.** Scartata: i quattro editor sono indipendenti dopo la fondazione comune e il lavoro si divide in worktree, come in M36.
- **Interfacce separate per editor, senza fondazione comune.** Scartata: aumenterebbe le duplicazioni trovate (toolbar, undo, banner, sessioni) a ogni funzione aggiunta.
- **Portare il codice upstream o compilarlo in WebAssembly.** Scartata: gli upstream sono Rust/egui, non riusabili nell'interfaccia di Clarae, e il clean-room lo vieta.

## Conseguenze

- **Perimetro.** Le quattro righe di §2.2.1 si estendono: l'owner aggiorna `Specifications.md`. Fino ad allora vale il perimetro di ADR-0075…0078 più le funzioni consegnate da ogni milestone.
- **Budget.** Prima dell'ondata 1 `clarae-office.wasm` pesava circa 3,2 MB gzip su 6,1 (6.144 kB) e il core circa 7,3 su 8,2 MB (8.192 kB). **Misure del 2026-12-05 dopo l'ondata 1:** `clarae-core.wasm` 7.309 kB gzip su 8.192; `clarae-office.wasm` 3.617 kB su 6.144. I lotti di funzioni e i nuovi motori si misurano a ogni consegna; il core ha poco margine, quindi ciò che pesa va nel modulo office.
- **Fedeltà.** Più funzioni modificabili significano più parti OOXML e DXF da leggere e riscrivere: la regola di conservazione e il corpus di round-trip (`internal/office/corpus`) restano il controllo, e i file salvati vanno riaperti in LibreOffice, Office e QCAD.
- **Parità web.** Ogni funzione ha la prova sul core WASM; `task parity` rifiuta il resto.
- **Rischio di perimetro.** L'ondata 3 non ha misure: ogni elemento può essere ridotto o rinviato dal proprio ADR.
- **Misure dopo l'ondata 2.** In una compilazione locale del 2026-12-05 (gzip a livello 9, senza la versione nel core): `clarae-office.wasm` circa 4.130 kB su 6.144 e `clarae-core.wasm` circa 7.250 kB su 8.192. La misura ufficiale è quella di `task web-build`; il margine del modulo office si è ridotto di circa 500 kB rispetto all'ondata 1 (3.617 kB).
- **Da riallineare.** `Specifications.md` (§2.2.1, owner); roadmap (sezione M40–M46) e [analisi](../analysis/storytold-parity.md).
