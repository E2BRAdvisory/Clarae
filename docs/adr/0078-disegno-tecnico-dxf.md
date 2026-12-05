# ADR-0078 — Disegno tecnico su file DXF

|                       |                                                                                                                       |
| --------------------- | --------------------------------------------------------------------------------------------------------------------- |
| **Stato**             | proposta (2026-12-03)                                                                                                 |
| **Data**              | 2026-12-03                                                                                                            |
| **Riferimenti spec**  | [ADR-0074](0074-suite-documenti.md) (suite documenti); A-01 (§0.3), §2.2.1, §3.4.5; D-04 (nessuna perdita silenziosa) |
| **Devia dallo spec?** | sì, come ADR-0074 (riga nuova di §2.2.1). Serve l'aggiornamento di `Specifications.md` da parte dell'owner.           |
| **Superfici**         | desktop e workbench web (motore Go in `clarae-office.wasm` sul web); voce `cad.edit`, oggi `missing`                  |

**Aggiornamento 2026-12-05 (ADR-0084, ADR-0085, proposte).** Due voci di «Fuori perimetro» e «Da fare dopo la v1» sono state consegnate nell'ondata 3: i layout, i viewport e la stampa in scala dello spazio carta ([ADR-0084](0084-layout-e-stampa-in-scala-cad.md), M49) e i vincoli parametrici, con solutore proprio e dizionario `CLARAE_CONSTRAINTS` ([ADR-0085](0085-vincoli-parametrici-cad.md), M50). I vincoli di Clarae **non interoperano** con quelli di AutoCAD: un disegno con vincoli di AutoCAD si apre e quei vincoli si conservano ma non agiscono. Tratteggi, quote e blocchi modificabili sono di M45 ([ADR-0080](0080-parita-suite-di-riferimento.md)).

## Contesto

Il disegno tecnico è il quarto editor di ADR-0074. Il DXF è un formato **di testo** a coppie gruppo/valore, pubblicato da Autodesk (_DXF Reference_), e si apre con tutti gli strumenti CAD: per questo è il formato del vault, mentre il DWG (binario, proprietario) resta fuori.

Il documento di analisi indica i punti critici: render a 60 fps fuori da React, indice spaziale, culling e livello di dettaglio, precisione.

## Decisione

1. **Formato.**
   - **Lettura.** DXF ASCII dalla R12 alla 2018 (AC1009–AC1032). Il DXF binario si legge ma non si scrive.
   - **Scrittura.** DXF ASCII nella versione del file aperto, se è fra AC1015 (2000) e AC1032. I file nuovi e quelli più vecchi si scrivono come AC1032.
   - **Codifica.** `$DWGCODEPAGE` per i file fino alla R2004, UTF-8 dalla 2007.
   - **Sezioni modellate:** `HEADER` (variabili note, le altre conservate), `TABLES` (`LAYER`, `LTYPE`, `STYLE`, `DIMSTYLE` conservato), `BLOCKS`, `ENTITIES`. `OBJECTS` e `CLASSES` sono conservate.
   - **Il DXF è testo:** si legge e si scrive con `ReadNote`/`WriteNote` e l'hash (ADR-0074).
2. **Entità.**
   - **Si modificano:** `LINE`, `CIRCLE`, `ARC`, `LWPOLYLINE` (con bulge), `POLYLINE` 2D, `ELLIPSE`, `POINT`, `TEXT`, `MTEXT` (testo semplice nella v1; la formattazione inline resta), `INSERT` (sposta, ruota, scala, esplodi no).
   - **Si rendono senza modificarle:** `SPLINE` (valutata come NURBS), `HATCH` (pieno e pattern di base), `DIMENSION` (dal blocco anonimo associato), `LEADER`, `SOLID`, `3DFACE` come proiezione in pianta.
   - **Entità sconosciute** e tutte le proprietà non modellate restano nel file, per handle e in ordine. Un handle nuovo si alloca da `$HANDSEED`.
3. **Motore** (`internal/office/cad`).
   - **Geometria** in `float64` con tolleranze esplicite: intersezioni linea, arco e cerchio; offset di linee, archi e polilinee; distanza punto-entità per la selezione.
   - **Indice spaziale.** R-tree per selezione, snap e culling.
   - **Culling.** La query del viewport usa una guard band del 25% e il livello di dettaglio: sotto 1,5 pixel un'entità diventa un punto.
   - **Hash di versione** per entità, così il frontend non riceve ciò che ha già.
   - **Protocollo** (`CadAPI`):
     - `Open(testo) → {sessionId, layer, estensione, sola lettura e motivo}` e `Close`;
     - `QueryViewport(sessionId, bounds, pixelPerUnit, knownHashes)`;
     - `Apply(op[]) → patch`, con le operazioni:
       - creazione: `add` (linea, polilinea, cerchio, arco, rettangolo come polilinea, testo);
       - trasformazione: `move`, `copy`, `rotate`, `scale`, `erase`, `offset`;
       - proprietà: `setProps` (layer, colore ACI, tipo di linea, spessore);
       - layer: `layer` (nuovo, rinomina, visibilità, blocco, colore);
     - `Snap(punto, modalità) → punto`, `Undo`, `Redo`, `Serialize → testo`, `ExportSVG`.
4. **Interfaccia** (`packages/workbench/src/cad/`).
   - **Render loop.** Su `<canvas>` 2D con una classe TS fuori da React (`useRef`): camera (pan con il tasto centrale o lo spazio, zoom alla rotella sul cursore), cache di render con le primitive del viewport, anteprima ottimistica dei trascinamenti con una traslazione senza chiamare il core, commit al rilascio.
   - **Riga di comando** in basso con i comandi consueti (`L`, `PL`, `C`, `A`, `REC`, `T`, `M`, `CO`, `RO`, `SC`, `E`, `O`, `Z`), coordinate assolute, relative (`@dx,dy`) e polari (`@d<angolo`), Invio per ripetere.
   - **Snap ad oggetto** su estremo, punto medio, centro e intersezione, con il marcatore. Ortogonale, griglia e snap alla griglia.
   - **Pannelli.** Layer (visibilità, blocco, colore, corrente) e proprietà della selezione.
   - **Barra di stato** con le coordinate.
   - **Colori.** Lo sfondo scuro o chiaro segue il tema; il colore ACI 7 si inverte sullo sfondo come è d'uso. Colori dell'interfaccia solo da token.
   - **Esportazione** in SVG con `ExportAPI.SaveFile`; stampa e PDF dell'estensione o della vista con la pipeline di stampa.
5. **Sola lettura protettiva.**
   - **Casi:**
     - file con entità 3D di solido o mesh (`3DSOLID`, `BODY`, `REGION`, `MESH`), che si rendono come estensione;
     - file con proxy entity di applicazioni terze;
     - DXF binario;
     - file oltre i tetti.
   - **Azione.** «Apri con l'app di sistema».
6. **Limiti v1.**
   - **Tetti.** 500.000 entità, profondità dei blocchi annidati 16, 32 MiB di testo.
   - **Prestazioni.** Pan e zoom a 60 fps con 50.000 entità sul desktop.
   - **Fuori perimetro:** 3D, DWG, layout e spazio carta (si conservano ma si mostra solo lo spazio modello), quote associative modificabili, vincoli.
7. **Test.**
   - **Round-trip.** Su un corpus in `shared/conformance/office/dxf/` (file da AutoCAD, LibreCAD, QCAD e DraftSight), con le entità non toccate identiche riga per riga.
   - **Unit test** della geometria.
   - **Fuzz** del lettore.
   - **e2e** di disegno, snap, salvataggio ed esportazione SVG.
   - **Benchmark** di `QueryViewport`.

## Alternative considerate

- **DWG come formato del vault.** Scartata: formato binario proprietario, senza specifica pubblica completa.
- **Rendering WebGL.** Rimandato: il canvas 2D con culling e livello di dettaglio basta per la v1. WebGL su WebKitGTK è il punto debole citato dal documento (§1.4.4).
- **Tutto nel frontend.** Scartata: indice spaziale e geometria su disegni grandi stanno meglio in Go e sono testati anche in WebAssembly (ADR-0074).

## Conseguenze

- I DXF di altri strumenti si aprono, si modificano in 2D e conservano ciò che la v1 non capisce (handle, oggetti, layout).
- Il testo del DXF si può confrontare riga per riga, ma la sincronizzazione resta `other` (ADR-0074): niente merge, copia di conflitto con autori diversi.
- **Da fare dopo la v1:** quote modificabili, `HATCH` modificabile, layout e spazio carta, blocchi (inserimento da libreria), WebGL se le misure lo chiedono.
