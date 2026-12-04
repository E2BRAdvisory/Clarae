# ADR-0074 — Suite documenti: fogli di calcolo, documenti, presentazioni e disegni tecnici nel vault

|                       |                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| --------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Stato**             | proposta (2026-12-03)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| **Data**              | 2026-12-03                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| **Riferimenti spec**  | A-01 e A-03 (§0.3); §1 «Build e budget» del workbench web (core ≤ 8 MB gzip); §2.2.1 (tabella delle funzioni, riga «Apertura dei file per tipo»); §2.6.6 (Config Profile); §3.4.5 (strategia di merge per tipo); §4.5 (parità); D-01/V-02 (architettura chiusa), D-04 (collaborazione asincrona), D-07/V-07 (Wails v3); [ADR-0029](0029-web-workbench.md), [ADR-0030](0030-desktop-core-wasm.md), [ADR-0045](0045-parita-per-costruzione.md), [ADR-0047](0047-apertura-file-per-tipo-e-presentazioni-marp.md), [ADR-0063](0063-nomi-file-senza-estensione.md), [ADR-0064](0064-terminale-integrato-e-finestra-separata.md) |
| **Devia dallo spec?** | sì. A-01 riceve quattro tipi di file nuovi. §2.2.1 riceve quattro righe nuove e cambia la riga «Apertura dei file per tipo». §2.6.6 riceve quattro flag. §3.4.5 elenca i tipi nuovi nella riga «Allegati binari e altri file». §1 «Build e budget» riceve un secondo modulo WebAssembly, `clarae-office.wasm`, con un budget proprio. Serve l'aggiornamento di `Specifications.md` da parte dell'owner.                                                                                                                                                                                                                    |
| **Superfici**         | desktop e workbench web, con la stessa UI e gli stessi motori Go; sul web i motori girano in un secondo modulo WebAssembly. Console e cloud no: il server non interpreta il contenuto e non cambia. Nel registro di parità le voci sono `sheets.edit`, `documents.edit`, `decks.edit` e `cad.edit`, oggi `missing` (M36-S1).                                                                                                                                                                                                                                                                                               |

## Contesto

L'owner ha chiesto (2026-12-03) di integrare in Clarae quattro strumenti: foglio di calcolo, elaboratore di testi, presentazioni e disegno tecnico (CAD). Il documento di analisi è `specifications/Conversione_ArtCraft.md`, che prende come riferimento le app della suite ArtCraft (`storytold/gridcraft`, `wordcraft`, `deckcraft`, `cadcraft`).

Il 2026-12-03 si sono verificati i repository (API di GitHub), e il documento parte da premesse che non reggono:

- **Linguaggio e dimensioni.** Le quattro app non sono prototipi in Vanilla JavaScript con `localStorage`. Sono workspace **Rust** con interfaccia **egui** e build WebAssembly, da 500 a 1300 file `.rs` ciascuno, con licenza MIT OR Apache-2.0.
- **Formati.** Leggono e scrivono già XLSX, DOCX, PPTX e DXF/DWG. Hanno centinaia di comandi e un canale di controllo JSON.
- **Integrazione prevista.** I loro build web hanno una «host mode» pensata per stare dentro una pagina ospite.
- **Stime.** Le stime del documento, da 52 a 108 giorni/uomo, valevano per un porting di prototipi JavaScript che non esiste.

Scelte dell'owner (2026-12-03), dopo il confronto fra le strategie:

1. **Riscrittura** in Go e TypeScript con il codice di Clarae, invece di incorporare i build ArtCraft.
2. **Formati nativi** `.xlsx`, `.docx`, `.pptx` e `.dxf` come file del vault, invece dei contenitori `.grid`, `.word`, `.deck` e `.cad`.
3. **Build** dal codice di Clarae come il resto del progetto, senza artefatti di terzi.
4. **Tutti e quattro insieme** in una milestone, su desktop e workbench web.

Vincoli di Clarae che il documento non considera:

- **Una sola finestra principale** (A-03). Restano esclusi il launcher, le finestre per documento, la presenter window su un secondo monitor e i menu nativi per finestra.
- **Il frontend non tocca disco né rete**: tutto passa dai binding.
- **Parità desktop/web per costruzione** (ADR-0045): il core Go è lo stesso sul desktop e nel browser (WebAssembly).
- **Merge garantito solo per `.md`/`.marp`** (D-04).
- **Architettura chiusa** con interfaccia a token (V-02, D-01).

**Misure di budget (2026-12-03).** Sono state prese con Go 1.27.4, `GOOS=js GOARCH=wasm`, `-trimpath -ldflags "-s -w"` e gzip livello 9, come `web/scripts/esbuild.mjs`:

- `clarae-core.wasm` di `main` pesa 33,3 MB grezzi e **7.225 kB gzip**, contro un limite di 8.192 kB: restano circa 970 kB.
- `github.com/xuri/excelize/v2` v2.11.1 aggiunge da solo circa **2.930 kB gzip**. Il confronto è fra due programmi con la stessa base di librerie standard (`archive/zip`, `encoding/xml`, `net/http`, `image/png`…): 1.616 kB contro 4.615 kB.

I quattro motori non stanno nel core.

## Decisione

1. **Tipi, nomi e flag.**

   | Kind (`EmbedKind`) | Estensione                       | Nome nell'interfaccia (it / en)     | Flag (`features.*`) | Voce di parità   | ADR                                        |
   | ------------------ | -------------------------------- | ----------------------------------- | ------------------- | ---------------- | ------------------------------------------ |
   | `sheet`            | `.xlsx` (+ import/export `.csv`) | Foglio di calcolo / Spreadsheet     | `sheets`            | `sheets.edit`    | [ADR-0075](0075-foglio-di-calcolo-xlsx.md) |
   | `textdoc`          | `.docx`                          | Documento / Document                | `documents`         | `documents.edit` | [ADR-0076](0076-documento-docx.md)         |
   | `deck`             | `.pptx`                          | Presentazione / Slide deck          | `decks`             | `decks.edit`     | [ADR-0077](0077-presentazione-pptx.md)     |
   | `cad`              | `.dxf`                           | Disegno tecnico / Technical drawing | `cad`               | `cad.edit`       | [ADR-0078](0078-disegno-tecnico-dxf.md)    |
   - **Nomi.** Nell'interfaccia non compaiono marchi di terzi: Word, Excel, PowerPoint, AutoCAD e nemmeno i nomi ArtCraft. «Presentazione» (`.pptx`) resta distinta dalle presentazioni Marp (`.marp`, ADR-0047/0048) e dalle slide delle note (ADR-0027). Etichette e voci di menu le separano, per esempio «Nuova presentazione» e «Nuova presentazione Marp».
   - **Flag.** I quattro flag sono **riservati e spenti** (`default: false`) finché la milestone M36 non li accende al rilascio. Seguono il modello di `audio_recorder`: oggi nessun client offre le funzioni, quindi un profilo che li accende non ha effetti visibili.
   - **Apertura in-app.** I tipi entrano in `IN_APP` di `embeds/media.ts` solo con il flag acceso. A flag spento il file si apre come oggi, con l'app del sistema o con il download (ADR-0047). Con il flag acceso il nome non mostra l'estensione (ADR-0063).

2. **File ordinari nei formati nativi.** I documenti sono file del vault che si aprono anche con le applicazioni del sistema e con altri editor, come vuole A-01.
   - Nessun contenitore proprio, nessun `localStorage`, nessun autosalvataggio fuori dal vault.
   - CSV, PDF, SVG e Markdown sono esportazioni, mai il formato di salvataggio.
   - `.xlsm`, `.docm` e `.pptm` (con macro) restano fuori: si aprono con l'app del sistema.

3. **Una sola finestra.** Ogni documento è una scheda del layout (`workspace/layout.ts`).
   - La presentazione va a schermo intero nella finestra principale, come le slide (ADR-0027) e Marp (ADR-0048). Il relatore vede note, slide successiva e tempo **affiancati sullo stesso schermo**.
   - I menu sono la ribbon e la palette. Undo e redo sono comandi del registro (`commands/registry.ts`), con le scorciatoie di sempre.
   - Il `MenuService` e il `WindowService` del documento non servono.

4. **Architettura ibrida.** Il modello sta dove costa meno muoverlo. Ogni scrittura su disco passa dal core.

   | Editor          | Fonte di verità                                                          | Motore Go                                                                        | Interfaccia TS                                            |
   | --------------- | ------------------------------------------------------------------------ | -------------------------------------------------------------------------------- | --------------------------------------------------------- |
   | Foglio          | sessione Go (workbook copy-on-write, grafo delle dipendenze, cronologia) | `internal/office/sheet`: formule, valutatore, ricalcolo incrementale, XLSX e CSV | griglia virtualizzata su `<canvas>`, barra della formula  |
   | Documento       | ProseMirror nel frontend, già presente con Milkdown (ADR-0049)           | `internal/office/docx`: DOCX ↔ documento ProseMirror (JSON)                      | editor impaginato                                         |
   | Presentazione   | store del frontend (zustand) con uno stack di comandi                    | `internal/office/pptx`: PPTX ↔ modello delle slide                               | stage con maniglie, miniature, note                       |
   | Disegno tecnico | sessione Go (database delle entità, R-tree, cronologia)                  | `internal/office/cad`: DXF, geometria, snap, culling e livello di dettaglio      | render loop su `<canvas>` fuori da React, riga di comando |

5. **Motori senza accesso ai file.** I pacchetti `internal/office/*` non importano `vault`, non leggono percorsi e lavorano su byte. I servizi `SheetAPI`, `CadAPI` e `OfficeAPI` (DOCX e PPTX) ricevono e restituiscono contenuti, e il frontend li carica e li salva con il core:
   - **File binari.** `VaultAPI.ReadBinary` restituisce anche l'hash. Il nuovo `VaultAPI.WriteBinary(vaultId, path, base64, expectedHash)` scrive come `WriteNote`: atomico, con `expectedHash` (stringa vuota per creare), `portableName` alla creazione e aggiornamento dell'indice.
   - **DXF.** È testo e usa `ReadNote`/`WriteNote`.
   - **Garanzie.** Così le sessioni non tengono handle aperti, la scrittura protetta dall'hash resta una sola e i motori si possono spostare in un altro modulo WebAssembly senza toccare `vault`.

6. **Secondo modulo WebAssembly `clarae-office.wasm`.**
   - **Desktop.** I servizi dei motori stanno nel pacchetto `internal/officeapi` (`officeapi.Services()`), che `internal/app` non importa (regola depguard `core-no-office`): `bridge.go` li unisce ai servizi del core nello stesso dispatcher e nello stesso processo, e il generatore dei binding li espone sotto `go/app` come gli altri (con l'elenco `office-services.json`).
   - **Web.** Un comando `cmd/clarae-office` compila solo quei servizi con lo stesso dispatcher `internal/rpc`. La pagina lo carica in un **worker separato e lazy**, alla prima apertura di uno di questi file. Il bridge del workbench instrada al nuovo worker le chiamate ai servizi dei motori, quindi i binding generati non cambiano.
   - **Budget.** Il limite è **6.144 kB gzip**, controllato da `web/scripts/esbuild.mjs` (`wasmGzipKB.office`). Il core resta sotto i suoi 8.192 kB.
   - **Test.** Un test di parità verifica che ogni servizio stia in esattamente uno dei due moduli.
   - **Indice.** L'estrazione del testo per la ricerca (decisione 9) resta nel core, in un pacchetto leggero, e va misurata con il budget del core.

7. **Sessioni e undo.**
   - **Foglio e disegno tecnico.** Hanno un `Manager` di sessioni nel core (modello: `internal/terminal`), una per scheda, chiuse quando la scheda si chiude e con un tetto al numero di sessioni aperte. La cronologia è in Go (copy-on-write). Il protocollo è `Open(bytes) → sessionId`, `Apply(ops) → patch`, `Query(finestra visibile)`, `Undo`, `Redo`, `Serialize() → bytes` e `Close`. Durante i gesti continui (pan, zoom, trascinamento, selezione) il frontend disegna in modo ottimistico senza chiamare il core e manda un solo comando al rilascio. Il canale binario di §3.5 del documento non si fa ora: si aggiunge solo se le misure lo chiedono.
   - **Documento.** Usa la cronologia di ProseMirror.
   - **Presentazione.** Usa uno stack di comandi TS che fonde i comandi con la stessa chiave entro 400 ms, così un trascinamento si annulla con un solo undo.
   - **Salvataggio.** L'autosalvataggio ha un debounce come per disegni e canvas. Lo stato `saved | dirty | saving | conflict | error` è quello di `useNoteDocument`, con un equivalente binario `useBinaryDocument`. Il flush su cambio di vault, chiusura e rinomina passa da `registerNoteFlusher`.

8. **Nessuna perdita silenziosa (D-04).**
   - **Ciò che i motori non modellano si conserva.**
     - Le parti del pacchetto OPC che non si toccano si ricopiano **byte per byte**: grafici, pivot, macro firmate, temi, `customXml`, miniature.
     - Negli XML che si riscrivono si conservano gli elementi e gli attributi sconosciuti, `mc:AlternateContent` ed `extLst`.
     - Nel DXF si conservano le entità e gli oggetti sconosciuti, per handle.
   - **Sola lettura protettiva.** Un file con contenuti che una modifica romperebbe si apre in sola lettura, con un banner e le azioni «Apri con l'app di sistema» e «Salva una copia modificabile». Esempi: revisioni attive, firme digitali, password di protezione, entità 3D. Il dettaglio è negli ADR dei quattro editor.
   - **Sincronizzazione.** I tipi restano `other` per `syncproto.ContentKindOf`: last-write-wins con lo stesso autore, copia di conflitto con autori diversi, e la versione perdente resta nello storico. Non si introduce un merge per questi formati. Un client precedente li tratta allo stesso modo.
   - **Modifiche esterne.** Un file cambiato da fuori con modifiche aperte mostra il banner di conflitto, come le note, e non si sovrascrive mai senza l'hash atteso.

9. **Ricerca e collegamenti.**
   - **Testo nell'indice FTS.** L'indicizzatore (`indexer/indexer.go`, `prepare`) estrae il testo per l'indice FTS, sotto il tetto di 8 MiB che vale già:
     - celle testo e shared strings;
     - paragrafi, tabelle e note;
     - testo delle slide e note del relatore;
     - `TEXT` e `MTEXT` del DXF.
   - **Collegamenti.** I file compaiono nel selettore rapido e come destinazione di `[[link]]`. Gli embed `![[…]]` mostrano una scheda con nome e icona; le anteprime ricche non fanno parte della v1.

10. **Esportazioni.**
    - **PDF.** Passa dalla pipeline di stampa esistente (`api.exporter.print`, `export/css.ts`), senza un generatore PDF in Go. Così si evitano le differenze di `@media print` fra WebView citate dal documento.
    - **CSV, SVG e Markdown.** Passano da `ExportAPI.SaveFile`, con i tipi MIME aggiunti all'elenco ammesso.

11. **Clean-room, dipendenze e licenze.**
    - **Fonti.** I motori si scrivono da specifiche pubbliche: ECMA-376 (Office Open XML), [MS-XLSX]/[MS-OI29500] per le divergenze note, e la _DXF Reference_ di Autodesk. Si osservano anche i file prodotti dalle applicazioni.
    - **ArtCraft.** Le app sono un riferimento funzionale e non se ne copia codice, nemmeno quello permissivo. Un'eventuale eccezione va documentata con l'attribuzione nella sezione «Licenze».
    - **excelize.** Scartata (decisione 6 e misure).
    - **Nuove dipendenze.** Devono essere permissive, a versione esatta, caricate in chunk lazy e registrate nel README («Licenze») e in Impostazioni › Informazioni, come in ADR-0049.

12. **Sicurezza dei parser.** Tutti i parser girano su input non fidato (file arrivati dalla sincronizzazione o da un vault condiviso). Valgono queste regole:
    - **Archivi.** Tetti sul numero di voci dell'archivio, sulla dimensione decompressa e sul rapporto di compressione (zip bomb). Si rifiutano i nomi di parte con `..`, assoluti o duplicati.
    - **XML.** `encoding/xml` senza entità esterne né DTD.
    - **Contenuti esterni.** Nessuna risorsa esterna si carica: immagini collegate, `OLE`, link a cartelle di lavoro esterne e funzioni di rete come `WEBSERVICE` restano non valutati.
    - **Tetti.** Sulla profondità delle formule e sulla dimensione dei fogli, e sulle entità DXF e sulla profondità dei blocchi annidati.
    - **Fuzz.** Test di fuzz in Go per ogni parser.
    - **Dimensione dei file.** Il limite per file resta quello dei binari del frontend (`MaxBinaryBytes`, 32 MiB). Un file più grande si apre con l'app del sistema.

13. **Parità e flag.**
    - Le quattro voci del registro sono `missing` in M36-S1 e diventano `partial` e poi `yes` quando arrivano comandi, binding e prove. Il `yes` sul workbench vuole una prova sul core WebAssembly, cioè sul modulo `clarae-office.wasm`.
    - I comandi nuovi dichiarano `feature` e si abilitano con `canWrite()` e il flag.
    - Il piano è nella roadmap, M36.

## Alternative considerate

- **Incorporare i build WebAssembly di ArtCraft in host mode «page».** Avrebbe dato funzioni complete in poche settimane. Scartata dall'owner: interfaccia egui non a token, dipendenza da repository che cambiano ogni giorno, toolchain Rust nel progetto.
- **Interfaccia React di Clarae sui motori Rust di ArtCraft** (wasm-bindgen). Scartata: richiede comunque una toolchain Rust e un'API JavaScript da mantenere sopra crate instabili, con lo stesso lavoro di interfaccia della riscrittura.
- **Contenitori `.grid/.word/.deck/.cad`** (ZIP con `manifest.json` e `document.json`), come proposto nel documento. Scartata dall'owner: formato proprio, illeggibile da altre applicazioni, contro A-01.
- **I motori dentro `clarae-core.wasm`.** Scartata dalle misure: excelize da sola supera di tre volte il margine che resta, e i motori propri non starebbero nei circa 970 kB.
- **excelize per l'XLSX.** Scartata: circa 2,9 MB gzip, un modello proprio che riscrive le parti e un motore di calcolo non incrementale. Una libreria OPC propria con passthrough controlla meglio la fedeltà.
- **Motore e stato tutti nel frontend (TypeScript).** Scartata per foglio e disegno tecnico: il calcolo e l'indice spaziale su documenti grandi stanno meglio in Go, condiviso con l'indicizzatore e coperto dai test Go e WebAssembly. Adottata per documento e presentazione, dove lo stato è legato all'interazione visiva.
- **Presenter view in una seconda finestra.** Scartata per A-03: l'unica seconda finestra ammessa è quella del terminale (ADR-0064).
- **Generatore PDF in Go.** Scartato per la v1: la pipeline di stampa esiste ed è provata. Si riconsidera se la fedeltà della stampa non basta.

## Conseguenze

- **Effetti positivi.** I documenti d'ufficio smettono di essere file da aprire fuori. Restano file ordinari che il resto del mondo apre, con sincronizzazione, storico e ricerca come ogni altro file del vault.
- **Costo.** Le riscritture sono grandi: con il perimetro v1 servono da 110 a 150 giorni/uomo (roadmap M36). Il perimetro di ogni editor è negli ADR dei quattro editor, e ciò che non c'è si apre in sola lettura o con l'app del sistema.
- **Fedeltà.** Un file prodotto da Office si visualizza in modo **approssimato** (font, impaginazione e interlinea non sono identici). Il salvataggio conserva ciò che non si capisce, ma una modifica in Clarae non garantisce l'aspetto identico in Office. Lo si dichiara nella guida utente.
- **Sincronizzazione.** Nessun merge: due modifiche concorrenti di autori diversi producono una copia di conflitto.
- **Web.** Il workbench scarica `clarae-office.wasm` (fino a 6 MB gzip) solo alla prima apertura di uno di questi file. Il bridge del workbench passa da un worker a due.
- **Da aggiornare nello spec (owner).**
  - A-01: tipi `.xlsx`, `.docx`, `.pptx`, `.dxf`.
  - §2.2.1: quattro righe nuove e la riga «Apertura dei file per tipo».
  - §2.6.6: flag `sheets`, `documents`, `decks`, `cad`.
  - §3.4.5: i tipi nuovi nella riga «Allegati binari e altri file».
  - §1 «Build e budget»: `clarae-office.wasm` ≤ 6 MB gzip; il core misura oggi circa 7,2 MB gzip, non 6,8.
  - §4.5: le quattro voci.
- **Da rivedere.**
  - Il budget del core dopo l'estrazione del testo per l'indice (M36-S9).
  - Il canale binario per viewport densi, se le misure di M36-S11 lo chiedono.
  - Un merge per celle o per entità, se l'uso condiviso lo chiede.
