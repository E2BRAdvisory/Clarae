# Documenti d'ufficio: fogli di calcolo, documenti, presentazioni e disegni tecnici

Clarae notanda apre e modifica quattro tipi di file d'ufficio, in una scheda come una nota. Sono file ordinari del vault, nei formati che usa anche il resto del mondo, quindi si aprono anche con le applicazioni del sistema:

| Che cosa             | File    | Flag del Config Profile | Nome nell'interfaccia |
| -------------------- | ------- | ----------------------- | --------------------- |
| Foglio di calcolo    | `.xlsx` | `features.sheets`       | Foglio di calcolo     |
| Documento di testo   | `.docx` | `features.documents`    | Documento             |
| Presentazione        | `.pptx` | `features.decks`        | Presentazione         |
| Disegno tecnico (2D) | `.dxf`  | `features.cad`          | Disegno tecnico       |

Le funzioni sono nel desktop e nel workbench del browser, con la stessa interfaccia. Il cloud non cambia: per il server sono file come gli altri.

> **Presentazioni `.pptx` e presentazioni Marp.** Sono due cose diverse. Una _Presentazione_ è un file `.pptx`: un editor visuale con forme, miniature e note, come in PowerPoint. Una _presentazione Marp_ è un file `.marp`: testo Markdown diviso in slide. Le slide ricavate da una nota Markdown sono una terza funzione. Le due ultime sono descritte in [Presentazioni](presentazioni.md). Nei menu i nomi sono separati: _Nuova presentazione_ e _Nuova presentazione Marp_.

Nell'interfaccia non compaiono marchi di terzi: i nomi sono quelli della tabella.

## Crearli e aprirli

- **Creare.** Il comando _Nuovo foglio di calcolo_, _Nuovo documento_, _Nuova presentazione_ o _Nuovo disegno tecnico_ si trova nella palette comandi (`Mod+P`), nel ribbon, nel pannello vuoto e nel menu _Nuovo_ dell'esploratore (tasto destro su una cartella, un file o lo spazio vuoto). Il file nasce senza titolo nella cartella scelta nell'esploratore (o in quella del file aperto), e si apre in una nuova scheda. I comandi sono disabilitati in un vault in sola lettura.
- **Aprire.** Un clic su un file `.xlsx`, `.docx`, `.pptx` o `.dxf` nell'esploratore, o nel selettore rapido (`Mod+O`) lo apre in una scheda. Un'incorporazione `![[…]]` mostra una scheda con il nome e l'icona del file, senza anteprima. Per aprire il file con l'applicazione d'origine, sul desktop, usate _Apri con l'app predefinita_ nel menu contestuale dell'esploratore: Clarae notanda salva prima le modifiche in sospeso, così l'applicazione apre quello che vedete. Sul web la voce è _Download_.
- **Nomi.** Nella scheda e nell'esploratore l'estensione non si mostra; rinominando si conserva ([Il primo vault](primo-vault.md)).
- **Salvataggio.** Le modifiche si salvano da sole. Il salvataggio parte circa un secondo dopo l'ultima modifica. Accanto al percorso lo stato dice _Salvato_, _Modifiche non salvate_, _Salvataggio…_, _Modificato su disco_ o _Non salvato_. Chiudere la scheda o cambiare vault salva prima.
- **Dimensione.** Si aprono file fino a 32 MiB. Un file più grande si apre con l'applicazione del sistema.
- **Flag spenti.** Con il flag del tipo spento il file si apre come prima: con l'applicazione predefinita del sistema (desktop) o scaricandolo (web), e il nome mostra l'estensione. I flag sono accesi di default dal 2.3.0; un profilo può spegnerli.

Un file creato da Clarae notanda è valido: si può aprire con le applicazioni del sistema, e viceversa.

## Fedeltà approssimata

Clarae notanda **non** è un clone dell'applicazione che ha prodotto il file. La resa è approssimata:

- **Font.** Si usano quelli del sistema, con un ripiego se mancano: le righe possono andare a capo in punti diversi.
- **Impaginazione.** Nel documento le pagine si calcolano dalla misura dei blocchi: sono indicative e un paragrafo non si spezza fra due pagine. Le interruzioni di pagina e l'interlinea possono differire da Word. Il contatore dice «circa N pagine».
- **Presentazione.** L'adattamento del testo alle forme e gli effetti non sono identici a PowerPoint.
- **Disegno tecnico.** Alcuni elementi (tratteggi, quote, curve) si rendono in modo semplificato.

Quello che scrivete in Clarae notanda si apre nelle altre applicazioni con gli stili del file, ma l'aspetto identico non è garantito. Se la resa conta (consegna di un documento, stampa), controllate il file nell'applicazione di destinazione prima di inviarlo.

## Che cosa si modifica, che cosa si conserva

In ogni editor ciò che non si capisce **si conserva**. Le parti del file che non si toccano si riscrivono identiche, byte per byte: grafici, tabelle pivot, macro firmate, temi, transizioni, animazioni, oggetti e proprietà sconosciute. Chi riapre il file nell'applicazione d'origine ritrova quello che c'era.

Se una modifica potrebbe rompere qualcosa che l'editor non sa riscrivere, l'operazione è rifiutata con una spiegazione (nel foglio, per esempio, una modifica che sposta celle citate da oggetti che non sa aggiornare) e il file si apre in sola lettura quando serve (sezione [Sola lettura protettiva](#sola-lettura-protettiva)).

### Foglio di calcolo (`.xlsx`)

Si modificano:

- il contenuto delle celle, con valori e formule (circa 150 funzioni; il ricalcolo è incrementale);
- righe e colonne (inserisci, elimina), celle unite, riquadri bloccati, ordinamento (dalla A alla Z e viceversa), riempimento (`Mod+D` verso il basso, `Mod+R` verso destra, e la maniglia);
- i fogli: aggiungere, rinominare, eliminare;
- copia, taglia e incolla da e verso altre applicazioni, come testo con tabulazioni.

Il formato dei numeri, gli stili, le larghezze e le altezze del file si mostrano e si conservano; l'interfaccia non ha ancora comandi per cambiarli. Si conservano senza modificarli: grafici, immagini, tabelle, formattazione condizionale, validazione, commenti, collegamenti, pivot, impostazioni di stampa.

Una formula con una funzione che l'editor non conosce mostra il valore salvato nel file, con un avviso, e la formula non si perde. Le formule che usano fonti esterne non si ricalcolano. Un riferimento circolare è segnalato.

Limiti della versione attuale:

- il filtro delle righe non c'è;
- l'importazione di un CSV in un foglio non ha ancora un comando nell'interfaccia: l'esportazione sì;
- i grafici non si creano né si modificano.

**Scorciatoie.** Frecce, `Tab` e `Invio` (con `Maiusc` all'indietro) per muoversi; `Mod`+frecce salta al margine dei dati; `Home`, `Fine`, `PagSu`, `PagGiù`; `F2` o un carattere per modificare la cella; `Canc` svuota; `Mod+A` seleziona tutto; `Mod+Z` annulla, `Mod+Maiusc+Z` e `Mod+Y` ripetono; `Mod+C`, `Mod+X`, `Mod+V`; `Maiusc+F10` o il tasto Menu aprono il menu contestuale.

### Documento (`.docx`)

Si modificano testo e struttura: stili di paragrafo (dal file), titoli, grassetto, corsivo, sottolineato, barrato, colore, dimensione del carattere, allineamento, elenchi puntati e numerati con livelli, tabelle (righe e colonne), immagini (PNG, JPEG, GIF, BMP, TIFF, da un file del computer), collegamenti (solo `http`, `https` e `mailto`), interruzioni di pagina. Intestazioni, piè di pagina, note, impostazioni di pagina e di sezione, temi e campi si conservano.

**Scorciatoie.** `Mod+Z`, `Mod+Y` e `Mod+Maiusc+Z` per annullare e ripetere; `Mod+B`, `Mod+I`, `Mod+U`; `Mod+Maiusc+X` barra il testo; `Mod+Invio` inserisce un'interruzione di pagina. La vista ha lo zoom nella barra degli strumenti.

### Presentazione (`.pptx`)

Si modificano: aggiunta (da uno dei layout del file), duplicazione, riordino ed eliminazione delle slide; caselle di testo, forme (rettangolo, rettangolo arrotondato, ellisse, triangolo, rombo, esagono, freccia, gallone, stella, linea), immagini (PNG, JPEG, GIF, fino a 20 MB), tabelle semplici e gruppi; spostamento, ridimensionamento, rotazione, ordine di sovrapposizione, riempimento; note del presentatore. Miniature a sinistra, palco al centro, note in basso. Le modifiche ravvicinate dello stesso tipo (un trascinamento, una serie di spostamenti con le frecce) si annullano con un solo passo.

Ciò che non si modella (grafici, diagrammi SmartArt, contenuti multimediali, forme non supportate) si vede come un riquadro e **resta nel file**: si può spostare e ridimensionare. Transizioni e animazioni restano nel file ma **non si eseguono** durante la presentazione: le slide cambiano senza effetti.

**Presentare.** _Presenta dalla prima slide_ e _Presenta dalla slide corrente_ (palette comandi o barra degli strumenti) portano la slide a schermo intero **nella finestra principale**: Clarae notanda non apre una finestra per il relatore. `P` attiva la **vista presentatore** sullo stesso schermo: slide corrente, slide successiva, note, tempo trascorso e numero. Tasti: `→`, `↓`, `PagGiù`, spazio e `Invio` avanti; `←`, `↑`, `PagSu` e `Backspace` indietro; `Home` e `Fine` prima e ultima; un numero seguito da `Invio` va a quella slide; `Esc` esce.

**Scorciatoie sul palco.** Con una forma selezionata le frecce la spostano, `Canc` la elimina, `Mod+D` la duplica, `Mod+A` seleziona tutte le forme, `Invio` o `F2` modificano il testo, `Tab` passa alla forma successiva. `Mod+Z` annulla, `Mod+Maiusc+Z` e `Mod+Y` ripetono.

### Disegno tecnico (`.dxf`)

Si apre il DXF di testo dalla R12 al 2018 e si modifica in 2D: linee, cerchi, archi, polilinee, rettangoli, testi; sposta, copia, ruota, scala, elimina, offset; layer (visibilità, blocco, colore, layer corrente) e proprietà della selezione. Si **mostrano senza modificarle** curve spline, tratteggi, quote, linee guida, solidi piani e blocchi. Entità, blocchi, oggetti e layout che l'editor non conosce restano nel file; un layout o lo spazio carta non si mostra, solo lo spazio modello. Il 3D, il formato DWG, le quote modificabili e i vincoli non ci sono.

Il disegno si muove con il tasto centrale del mouse o con lo spazio premuto; la rotella fa lo zoom sul cursore. La barra di stato mostra le coordinate; `F3` attiva lo snap agli oggetti (fine, medio, centro, intersezione), `F7` la griglia, `F8` il modo ortogonale. `Mod+Z` annulla, `Mod+Maiusc+Z` e `Mod+Y` ripetono; `Esc` annulla il comando; `Canc` elimina la selezione; `Invio` ripete l'ultimo comando.

**Riga di comando.** In basso, come in un programma CAD: scrivete il comando (anche premendo direttamente una lettera con il disegno in primo piano) e rispondete ai suggerimenti. Non distingue maiuscole e minuscole. `↑` e `↓` richiamano i comandi già dati. Gli alias:

| Comando               | Alias                                 |
| --------------------- | ------------------------------------- |
| Linea                 | `L`, `LINE`                           |
| Polilinea             | `PL`, `PLINE`, `POLYLINE`             |
| Cerchio               | `C`, `CIRCLE`                         |
| Arco                  | `A`, `ARC`                            |
| Rettangolo            | `REC`, `RECT`, `RECTANG`, `RECTANGLE` |
| Testo                 | `T`, `TEXT`, `DTEXT`                  |
| Sposta                | `M`, `MOVE`                           |
| Copia                 | `CO`, `CP`, `COPY`                    |
| Ruota                 | `RO`, `ROTATE`                        |
| Scala                 | `SC`, `SCALE`                         |
| Elimina               | `E`, `ERASE`, `DELETE`                |
| Offset                | `O`, `OFFSET`                         |
| Zoom                  | `Z`, `ZOOM`                           |
| Zoom sulle estensioni | `ZE`, `ZOOM E`                        |
| Annulla               | `U`, `UNDO`                           |
| Ripeti                | `REDO`                                |

I punti si danno con un clic o scrivendoli: `x,y` assoluti, `@dx,dy` relativi all'ultimo punto, `distanza<angolo` o `@distanza<angolo` polari (angolo in gradi). Per l'offset e il cerchio si scrive una distanza o un raggio.

## Sola lettura protettiva

Se aprire il file in modifica rischierebbe di perderne una parte, Clarae notanda lo apre **in sola lettura**, con un avviso che dice perché, e non lo riscrive. È una scelta di sicurezza: meglio non modificare che salvare un file danneggiato. Per cambiarlo si usa l'applicazione d'origine: il pulsante dell'avviso è _Apri con l'app predefinita_ sul desktop e _Download_ sul web. Una versione modificabile con le parti che l'editor non riscrive tolte non è ancora disponibile.

| Tipo            | Casi in sola lettura                                                                                                                                                                                                                                 |
| --------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Foglio          | cartella firmata; cartella o foglio protetti da password; fogli che non sono fogli di calcolo; più di 2 milioni di celle; array molto grandi; tabelle di analisi what-if; formule condivise non leggibili                                            |
| Documento       | modifiche tracciate; commenti; documento protetto o firmato; caselle di testo e forme con testo; equazioni; sezioni su più colonne; impostazioni non leggibili                                                                                       |
| Presentazione   | presentazione protetta o firmata. Si può comunque presentare                                                                                                                                                                                         |
| Disegno tecnico | DXF binario; solidi 3D (`3DSOLID`, `REGION`, mesh); oggetti di altre applicazioni; più di 500.000 entità; codifica del testo diversa da UTF-8; vecchi tipi di oggetto. Singole entità disegnate su un piano specchiato o inclinato non si modificano |

Il formato è un altro caso: `.xlsb`, `.xls`, `.ods`, `.doc`, `.odt`, `.ppt`, `.odp` e `.dwg` non sono i formati di questi editor e non si aprono qui.

Si apre in sola lettura anche tutto in un **vault di sola lettura** (per esempio una condivisione ricevuta come lettore): vale anche per un disegno, un foglio o un documento sano. Un'esportazione resta possibile.

## Esportare

Dalla palette comandi e dal ribbon, con il file in primo piano. Si esporta lo stato visibile nella scheda, comprese le modifiche non ancora salvate (una cella ancora in modifica, non confermata, no). Esportare non cambia il vault ed è possibile anche in sola lettura.

| Tipo            | Comandi                                                                                                                   |
| --------------- | ------------------------------------------------------------------------------------------------------------------------- |
| Foglio          | _Esporta il foglio in CSV_ (il foglio attivo, UTF-8, separatore virgola, celle come mostrate); _Esporta il foglio in PDF_ |
| Documento       | _Esporta il documento in PDF_; _Esporta il documento in Markdown_ (titoli, elenchi, tabelle semplici, link)               |
| Presentazione   | _Esporta la presentazione in PDF_ (una slide per pagina)                                                                  |
| Disegno tecnico | _Esporta il disegno tecnico in SVG_; _Esporta il disegno tecnico in PDF_                                                  |

- **PDF.** Si apre la finestra di stampa del sistema: scegliete "Salva come PDF" ([Importare ed esportare](import-export.md)).
- **CSV, Markdown e SVG.** Il sistema chiede dove salvare (sul web, il browser chiede dove salvare o scarica il file).

## Ricerca nel testo

Il testo dei quattro tipi entra nell'indice: la ricerca nel vault ([Ricerca](ricerca.md)) trova una parola dentro un foglio, un documento, una presentazione o un disegno e apre il file.

- **Foglio:** nomi dei fogli, testi delle celle e formule testuali.
- **Documento:** testo, note, intestazioni e piè di pagina.
- **Presentazione:** testo delle slide, in ordine, e note del presentatore.
- **Disegno tecnico:** testi (`TEXT`, `MTEXT`, attributi dei blocchi).

L'indice è ricostruibile e resta sul vostro computer. Il testo estratto di un file è limitato a 1 MiB. I file già presenti in un vault si rileggono da soli dopo l'aggiornamento.

## Sincronizzazione

I quattro tipi sono file «di altro tipo» per la sincronizzazione ([Sincronizzazione e cloud](sync-cloud.md)): **non c'è un merge**. Se due persone (o due dispositivi di utenti diversi) modificano lo stesso file, si crea una **copia di conflitto** e nessuna versione si perde: l'altra resta nella cronologia ([Cronologia e recupero](cronologia-recupero.md)). Con lo stesso autore su due dispositivi vince la modifica più recente. Per ridurre i conflitti, evitate di lavorare in due sullo stesso file.

Se il file cambia **sul disco** mentre lo modificate (un altro programma, un'altra sincronizzazione), la scheda mostra un avviso con tre scelte: _Ricarica_ (perdete le modifiche non salvate), _Sovrascrivi_ (vince la vostra) o _Tieni entrambe_ (la vostra versione va in una copia accanto al file e la scheda ricarica quella su disco). Nessun file si sovrascrive senza questa scelta.

Un client che non ha queste funzioni tratta i file come allegati: li sincronizza, ma non li apre in una scheda.

## Desktop e web

- Stessa interfaccia e stesso motore. Sul web i motori sono in un modulo a parte, scaricato **la prima volta che si apre uno di questi file**. Sul desktop non serve nulla.
- Sul web un'applicazione di sistema non c'è: l'avviso della sola lettura propone _Download_, e le esportazioni passano dal browser.
- Il web è più lento del desktop su file molto grandi (calcolo di un foglio con decine di migliaia di formule, disegni con decine di migliaia di entità).

## Impostazioni dell'amministratore

Quattro flag del Config Profile, in `features`: `sheets`, `documents`, `decks` e `cad`. Ognuno accende un tipo, per tutti gli utenti del profilo o per un gruppo ([Guida dell'amministratore](../admin-guide/profili-quote-audit.md)). Con il flag spento il tipo non compare nei menu e il file si apre come prima, fuori da Clarae notanda. I flag sono accesi di default dalla versione 2.3.0; un profilo può spegnerli.

## Se qualcosa non va

- **Il file si apre in sola lettura.** Leggete l'avviso: dice il motivo. Aprite il file nell'applicazione d'origine.
- **L'impaginazione o i font sono diversi.** È la fedeltà approssimata: vedi sopra.
- **Una cella mostra un valore ma la formula è «strana».** L'editor non conosce la funzione: il valore salvato nel file si mantiene finché non cambiano le celle da cui dipende.
- **Una modifica è stata rifiutata.** Il messaggio dice il motivo; spesso è un'operazione che sposterebbe celle citate da oggetti che l'editor non sa aggiornare. Si fa nell'applicazione d'origine.
- **Altro.** [Risoluzione dei problemi](risoluzione-problemi.md).
