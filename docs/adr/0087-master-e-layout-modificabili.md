# ADR-0087 — Master e layout modificabili nelle presentazioni

|                       |                                                                                                                                                                                                                                                                                                       |
| --------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Stato**             | proposta (2026-12-05)                                                                                                                                                                                                                                                                                 |
| **Data**              | 2026-12-05                                                                                                                                                                                                                                                                                            |
| **Riferimenti spec**  | [ADR-0080](0080-parita-suite-di-riferimento.md) (decisione 4, ondata 3); [ADR-0074](0074-suite-documenti.md) (decisioni 8, 11, 12); [ADR-0077](0077-presentazione-pptx.md) (master e layout ereditati, in sola lettura; «nuova slide dai layout»); §2.2.1; [ADR-0045](0045-parita-per-costruzione.md) |
| **Devia dallo spec?** | sì, come [ADR-0080](0080-parita-suite-di-riferimento.md): estende il perimetro di §2.2.1. Serve l'aggiornamento di `Specifications.md` da parte dell'owner; questa sessione non lo tocca.                                                                                                             |
| **Superfici**         | desktop e workbench web: stessa UI, motore Go in `clarae-office.wasm`. Voci di parità nuove (decisione 10) con la prova sul core WASM; console e cloud non cambiano.                                                                                                                                  |

## Contesto

In una presentazione il **master** (`slideMaster`) e i **layout** (`slideLayout`) decidono come sono fatte tutte le slide: segnaposto, sfondo, stili del testo per livello, elementi ripetuti. PowerPoint li modifica nella vista «Schema diapositiva». Clarae li legge, li usa per l'ereditarietà e per creare slide, ma non li modifica.

Stato del codice:

- **Modello in sola lettura.** `Master{id, name, background, shapes, layouts}` e `Layout{id, name, type, showMasterShapes, background, shapes, placeholders}` sono «read-only» (`pptx/model.go`). Ogni `Placeholder` ha tipo, indice, nome, geometria risolta, testo di suggerimento, stili per livello e ancoraggio.
- **Lettura.** `masterData` ha gli stili del titolo, del corpo e dell'altro testo per nove livelli (`pptx/read.go:208`: `title`, `body`, `other` come `[9]TextLevel`, cioè `p:txStyles`) e l'elenco dei layout; `layoutData` i segnaposto.
- **Scrittura.** Il salvataggio non tocca master e layout: le loro parti si ricopiano byte per byte e sono relazioni condivise nelle copie di slide (`pptx/save.go:597`). Fanno eccezione le parti `a:theme` dei master, che si cambiano con i temi (`pptx/theme_edit.go`, M45).
- **Strumenti riusabili.** `editSlide` (`pptx/save.go:658`) applica un elenco di forme a un albero `p:spTree` con le patch (`pptx/patch*.go`, `pptx/newshape.go`); `clonePart` copia una parte con le relazioni (`pptx/save.go:613`); `uniqueName` e `nextPart` danno nomi di parte nuovi; `remapPlaceholders` e `resetPlaceholders` già collegano le slide ai segnaposto del layout (`pptx/patch_layout.go`); il riquadro Progettazione (`deck/DesignPane.tsx`) e la galleria dei layout (`deck/LayoutGallery.tsx`) esistono.

## Decisione

1. **Perimetro: la vista «Schema diapositiva».** Si modificano:
   - **Master:** sfondo, forme che non sono segnaposto (loghi, linee, testi fissi), segnaposto (posizione, dimensione, testo di suggerimento, riempimento e linea), **stili del testo per livello** (titolo, corpo, altro: carattere, dimensione, grassetto, corsivo, colore, allineamento, rientri, elenco, interlinea e spaziature dei nove livelli).
   - **Layout:** sfondo (o «segui il master»), «mostra le forme del master», forme, segnaposto (**aggiunta**, eliminazione, posizione, dimensione, testo di suggerimento, tipo), nome.
   - **Elenco dei layout:** **aggiunta** (da un layout esistente), **duplicazione**, **rinomina**, **eliminazione**, **riordino**.
   - **Tipi di segnaposto che si aggiungono:** titolo, sottotitolo, testo, contenuto, immagine, tabella, data, piè di pagina, numero di slide.
   - **Fuori:** creare o eliminare un master, modificare il master delle note e il master dei volantini, animazioni e transizioni di master e layout (si conservano), temi (già M45), segnaposto di grafici, SmartArt, media e clip, layout con `mc:AlternateContent` non leggibili (sola lettura con il motivo), forme con testo verticale e modifica dell'ordine dei segnaposto per tabulazione.
2. **Modello e protocollo Go** (`internal/office/pptx`, `PptxAPI`).
   - **Master e layout diventano modificabili nel modello:** `Master` guadagna `textStyles{title, body, other: [9]TextLevel}` e `layouts` ordinati; `Layout` i campi già letti, scrivibili. Il salvataggio confronta ogni master e ogni layout con l'originale come fa per le slide (impronta del valore normalizzato, `Slide.hash` in `model.go`): **solo le parti cambiate si riscrivono**.
   - **Scrittura per patch sull'albero.** Come `editSlide`: si cambiano gli elementi modellati di `p:cSld` (sfondo, `p:spTree`), di `p:txStyles` e gli attributi (`showMasterSp`, `name`); tutto il resto (`p:transition`, `p:timing`, `p:hf`, `p:extLst`, `mc:AlternateContent`, `p:clrMap`, `p:clrMapOvr`, estensioni di Microsoft) si conserva com'è. Un master o un layout con parti che la patch non può riscrivere senza perdere informazioni si apre in sola lettura con il motivo.
   - **Elenco dei layout.** `addLayout`, `duplicateLayout` e `deleteLayout` scrivono: la parte `slideLayoutN.xml` (nome da `nextPart`), le sue relazioni (master, immagini condivise; le parti non condivise si copiano con `clonePart`), il tipo di contenuto, la voce `p:sldLayoutId` nel master con un **id unico** (maggiore o uguale a 2³¹, distinto da ogni altro id di master e di layout del file) e la relazione del master verso il layout. L'eliminazione toglie parte, relazioni, voce e tipo di contenuto, e **si rifiuta se una slide usa il layout** (il messaggio dice quante; l'utente cambia prima il layout di quelle slide: «Cambia layout» c'è dal M43).
   - **Dopo il salvataggio** il motore rilegge il file e restituisce la presentazione (come `SaveDeck`, `pptx/save.go:61`): le slide ereditano la geometria e gli stili nuovi senza altri passaggi.
   - **Slide e segnaposto.** Aggiungere un segnaposto a un layout non lo aggiunge alle slide che lo usano (come PowerPoint, finché non si reimposta la slide); eliminarlo lascia i segnaposto delle slide dov'erano, con l'ereditarietà che manca (restano con la loro geometria).
3. **Interfaccia** (`packages/workbench/src/deck/`, chunk lazy).
   - **Vista «Schema diapositiva»** (comando `deck:master-view`; chiusura con «Chiudi la vista schema»): a sinistra la struttura (master e layout con miniatura, trascinamento per riordinare, menu per aggiungere, duplicare, rinominare, eliminare), al centro il palco con le stesse maniglie, guide e modifica del testo in posto delle slide, a destra i riquadri **Formato**, **Selezione** e la barra del testo (`TextFormatBar`) già esistenti.
   - **Segnaposto.** Menu «Inserisci segnaposto» con i tipi della decisione 1; il segnaposto mostra il nome del tipo e il testo di suggerimento.
   - **Stili dei livelli.** Il testo del master si modifica per livello con la barra e un riquadro «Stili del testo» (nove livelli per titolo, corpo e altro).
   - **Un solo annulla.** La cronologia della presentazione (`deck/history.ts`) comprende le modifiche di master e layout; il passaggio fra vista slide e vista schema non la svuota. Il salvataggio scrive slide e schema insieme.
   - **Tutto con token** e i18n it/en; nessuno stile inline: i colori di master e layout sono contenuto del file.
4. **Budget wasm.** Misure di partenza: `clarae-core.wasm` 7.309 kB gzip su 8.192, `clarae-office.wasm` circa 4.163 kB su 6.144.
   - **Stima.** Impronta e patch di master e layout, scrittura di `p:txStyles`, `addLayout`, `duplicateLayout`, `deleteLayout` e il riordino: **da 15 a 30 kB gzip** su `clarae-office.wasm` (si riusano le patch delle forme e `clonePart`). Il core non cambia. Il TypeScript sta in un chunk lazy.
   - **Obbligo di misura.** Si misura (`task web-build`) prima di cominciare e alla chiusura di ogni passo con modifiche Go; la misura va in roadmap.
5. **Sicurezza** (input non fidato).
   - **Tetti proposti** (da fissare e provare in M52-S1): 64 master e 1.000 layout per presentazione in lettura; 256 layout per master e 256 segnaposto per layout in creazione; un layout o un master con più forme dei tetti delle slide si apre in sola lettura; le parti che una duplicazione copia contano per `maxCloneParts` (`pptx/save.go`).
   - **Identificatori.** Gli id `p:sldLayoutId` e `p:sldMasterId` del file si leggono come interi a 32 bit senza segno; un id duplicato o fuori intervallo apre il master in sola lettura con il motivo, e non si genera mai un id che collida.
   - **Nomi.** Nome del layout: al massimo 255 caratteri, senza caratteri di controllo; i nomi delle parti si generano da `nextPart`, mai dal nome scelto dall'utente.
   - **Relazioni esterne.** `TargetMode="External"` in master e layout non si segue né si scrive; le immagini restano relazioni incorporate.
   - **Fuzz.** Il lettore dei master e dei layout e la scrittura dell'elenco dei layout hanno fuzz in Go; test di proprietà: dopo un'op qualsiasi sull'elenco i layout sono raggiungibili dal master e gli id sono unici.
6. **Parità** (ADR-0045).
   - **Voce nuova,** figlia di `decks.edit`: `decks.master` (vista schema, segnaposto, stili, elenco dei layout). Comandi `deck:master-view`, `deck:layout-add`, `deck:layout-duplicate`, `deck:layout-rename`, `deck:layout-delete`, `deck:layout-move`, `deck:placeholder-add`, `deck:master-text-styles`; binding: i campi nuovi di `SavePptx` e `SaveDeck` (l'API non cambia di forma, i tipi sì: `task gen`).
   - **Prove.** Sul core WASM (`office.spec.ts` su web-core): aprire una presentazione, entrare nella vista schema, aggiungere un segnaposto a un layout, duplicare e rinominare un layout, salvare, riaprire e controllare che una slide con quel layout abbia la geometria nuova.
   - **Flag.** Nessuno nuovo (`decks`).
7. **Test.** Round-trip di presentazioni con master e layout non toccati senza differenze (corpus esteso con file di PowerPoint e LibreOffice con più master e layout con `p:timing` ed estensioni); test dell'unicità degli id e della raggiungibilità; test dell'ereditarietà dopo la modifica; fuzz; prova manuale della riapertura in PowerPoint e LibreOffice (checklist in `docs/qa/`: file senza avviso di riparazione).
8. **Sessioni** (M52): impronta e patch di master e layout con la vista schema per sfondo, forme e segnaposto esistenti; stili del testo per livello; elenco dei layout (aggiungi, duplica, rinomina, elimina, riordina); misure, prova in PowerPoint e revisione avversariale.
9. **Clean-room.** Dalla specifica ECMA-376 (§19.3.1: master, layout, `p:txStyles`, `p:sldLayoutIdLst`) e dall'osservazione dei file reali; nessun codice o asset degli upstream (ADR-0074 decisione 11).

## Alternative considerate

- **Solo «cambia i temi»** (già in M45). Insufficiente: i temi cambiano colori e caratteri, non segnaposto né layout.
- **Modificare master e layout come slide qualsiasi, senza vista a parte.** Scartata: il modello e i comandi sono diversi (segnaposto di layout, stili per livello, ereditarietà verso le slide) e la vista dedicata evita di confondere la modifica di una slide con quella di tutte.
- **Riscrivere master e layout dal modello.** Scartata: perde `p:timing`, `p:extLst`, `p:hf` e le estensioni; la patch sull'albero conserva ciò che il modello non conosce.
- **Consentire l'eliminazione di un layout in uso e riassegnare le slide.** Rinviata: l'eliminazione rifiutata con il conteggio è più prevedibile; «Cambia layout» esiste già.
- **Creare e eliminare master.** Rinviata: scenario raro e con id e relazioni di presentazione da riscrivere; si cambia l'aspetto con i temi e i layout.
- **Un layout nuovo da zero.** Scartata: si parte da un layout esistente (duplica), che porta le relazioni e gli attributi giusti.

## Conseguenze

- Si può personalizzare l'aspetto di tutte le slide in Clarae senza passare da PowerPoint: segnaposto, sfondo, stili dei livelli, layout propri.
- **Fedeltà.** Master e layout con costrutti che la patch non sa riscrivere restano in sola lettura (motivo mostrato). Il file salvato si verifica in PowerPoint e LibreOffice senza avvisi di riparazione.
- **Il salvataggio tocca più parti** (master, layout, relazioni, tipi di contenuto): il rischio di un file danneggiato è più alto di quello delle slide, e per questo la prova di riapertura è un criterio di uscita.
- **Budget.** La stima era 15–30 kB sul modulo office. **Misurato a consegna (2026-12-05):** circa 38 kB, sopra la stima alta e sotto il doppio. **Sospesa** la riapertura del file salvato in PowerPoint e LibreOffice (criterio di uscita dell'ADR).
- **Dipendenze.** Usa le patch delle forme e i temi di M43 e M45; indipendente dagli altri ADR dell'ondata 3. Si può fare in parallelo a [ADR-0086](0086-media-nelle-presentazioni.md) in worktree separati, con la regola dichiarata lì per `pptx/model.go`, `pptx/save.go` e il registro di parità.
- **Da riallineare.** `Specifications.md` (§2.2.1, owner); ADR-0077 («master e layout», da annotare alla consegna); roadmap (sezione M46–M52); [analisi](../analysis/storytold-parity.md).
