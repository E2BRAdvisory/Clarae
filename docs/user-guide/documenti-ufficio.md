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
- **Impaginazione.** Nel documento le pagine si calcolano misurando i blocchi con i font veri: un paragrafo si spezza fra le pagine (con vedove e orfane), le tabelle si spezzano fra le righe, le note stanno in fondo alla pagina e i numeri di pagina sono quelli veri. Non è identica a Word: dipende dai font che il sistema ha e da regole che Word applica a modo suo, quindi un'interruzione di pagina può cadere in un punto diverso. Un documento di oltre 2.000 pagine torna alla stima, con un avviso. Il tipo di taglio dentro un paragrafo dipende dal sistema: dove non è possibile, l'editor taglia fra i paragrafi e l'anteprima e il PDF restano esatti.
- **Presentazione.** L'adattamento del testo alle forme e gli effetti non sono identici a PowerPoint.
- **Disegno tecnico.** Alcuni elementi (tratteggi, quote, curve) si rendono in modo semplificato.

Quello che scrivete in Clarae notanda si apre nelle altre applicazioni con gli stili del file, ma l'aspetto identico non è garantito. Se la resa conta (consegna di un documento, stampa), controllate il file nell'applicazione di destinazione prima di inviarlo.

## Che cosa si modifica, che cosa si conserva

In ogni editor ciò che non si capisce **si conserva**. Le parti del file che non si toccano si riscrivono identiche, byte per byte: macro firmate, temi, transizioni, animazioni, oggetti e proprietà sconosciute, e ciò che di un grafico, di una tabella pivot o di un master l'editor non sa riscrivere. Chi riapre il file nell'applicazione d'origine ritrova quello che c'era.

Se una modifica potrebbe rompere qualcosa che l'editor non sa riscrivere, l'operazione è rifiutata con una spiegazione (nel foglio, per esempio, una modifica che sposta celle citate da oggetti che non sa aggiornare) e il file si apre in sola lettura quando serve (sezione [Sola lettura protettiva](#sola-lettura-protettiva)).

### Foglio di calcolo (`.xlsx`)

Si modificano:

- il contenuto delle celle, con valori e formule (circa 220 funzioni, tra cui le finanziarie, `LET` e `LAMBDA`, le funzioni di array e le statistiche, `AGGREGATE` e `SUBTOTAL`; il ricalcolo è incrementale);
- righe e colonne (inserisci, elimina), celle unite, riquadri bloccati, ordinamento (dalla A alla Z e viceversa, anche su più chiavi), riempimento (`Mod+D` verso il basso, `Mod+R` verso destra, e la maniglia);
- i fogli: aggiungere, rinominare, eliminare, riordinare trascinando la scheda, darle un colore, nasconderla (e mostrarla di nuovo dall'elenco dei nascosti);
- copia, taglia e incolla da e verso altre applicazioni, come testo con tabulazioni;
- **formattazione.** La barra sopra la griglia imposta carattere, dimensione, grassetto, corsivo, sottolineato, barrato, colore del testo e di riempimento, bordi (lati, stile e colore), allineamento orizzontale e verticale, a capo, rientro e _Unisci e centra_, e mostra lo stato della cella corrente. Il selettore rapido dei numeri, i pulsanti dei decimali e il dialogo **Formato celle** (`Mod+1`, con codice personalizzato) cambiano il formato dei numeri. Ogni scelta è un solo passo di annullamento;
- **righe e colonne.** Trascinate il bordo di un'intestazione per ridimensionare, con doppio clic adattate al testo; dal menu delle intestazioni si nascondono e si mostrano (un indicatore segna dove sono nascoste). Lo zoom (50–200%) è sulla barra di stato; _Mostra formule_ visualizza le formule al posto dei valori;
- **dati.** _Filtro_ mette i pulsanti a tendina sulle intestazioni: ricerca, elenco dei valori con caselle, ordinamento, condizioni con _e_ e _o_, rimozione. Un criterio che il motore non sa valutare è mostrato come tale e resta com'è nel file. _Ordina_ lavora su più chiavi, per righe o per colonne; _Rimuovi duplicati_ dice quante righe ha tolto;
- **cerca e sostituisci.** La barra di ricerca (maiuscole, parola intera, espressione regolare) trova e sostituisce una cella o tutte: dice quante celle ha cambiato e quali ha lasciato stare (per esempio le formule);
- **Inserisci funzione.** Un elenco per categoria con ricerca, dal catalogo delle funzioni del motore. Mentre scrivete una formula, la firma della funzione mostra l'argomento corrente;
- **nomi definiti.** _Gestione nomi_ (`Mod+F3`) elenca i nomi con filtro e permette di crearli, modificarli ed eliminarli, con ambito cartella o foglio e un commento. Rinominare un nome riscrive le formule che lo usano. _Definisci nome dalla selezione_ (`Mod+Maiusc+F3`); la casella dei riferimenti accetta e mostra i nomi. Un nome può essere anche una funzione `LAMBDA`;
- **convalida dei dati.** Il dialogo imposta tipo, operatore, valori o intervallo, un messaggio di input mostrato alla selezione e un avviso di errore (stop, avviso o informazione). Le celle con un elenco hanno una tendina (anche con `Alt+Giù`). Scrivendo in una cella il valore è controllato: _stop_ lo rifiuta e lascia la cella in modifica, _avviso_ chiede conferma, _informazione_ avvisa e accetta. _Cerchia i dati non validi_ e _Cancella cerchi_ mostrano e tolgono i cerchi;
- **formattazione condizionale.** Il menu rapido evidenzia le celle maggiori, minori, comprese tra due valori, uguali, con un testo, con una data o duplicate, i primi e gli ultimi N valori o N%, i valori sopra e sotto la media, e aggiunge barre dei dati, scale di colori e set di icone. _Gestione regole_ elenca le regole del foglio o della selezione: nuova, modifica, elimina, ordine e «interrompi se vera». Una regola che il motore non sa valutare è mostrata come tale e resta nel file;
- **note.** Una nota ha un indicatore rosso nell'angolo e un suggerimento al passaggio e alla selezione; si crea e si modifica con `Maiusc+F2`, si elimina o si mostra sopra la griglia dal menu contestuale. Le note seguono le celle quando si inseriscono o si eliminano righe e colonne;
- **grafici.** I grafici del file (colonne, barre, linee, aree, torta, anello, dispersione) si disegnano sopra la griglia con titolo, assi, legenda e i colori del file, e i valori seguono le celle. _Inserisci grafico…_ (`Alt+F1`) dalla selezione apre la galleria dei 18 tipi, ognuno disegnato con i numeri selezionati, con l'anteprima. Un grafico si sposta e si ridimensiona trascinando o con la tastiera (frecce; con `Maiusc` cambia la dimensione) e si elimina con `Canc`; il riquadro del grafico cambia tipo, titolo, legenda, titoli degli assi, trattamento delle celle vuote e le serie (intervalli e colore). La stampa e il PDF portano i grafici sotto la tabella. La resa non è identica a quella di Excel (caratteri, tacche degli assi, effetti);
- **sparkline.** Le sparkline del file (linea, colonna, vittoria/sconfitta) si disegnano nella cella e seguono i valori; non si creano né si modificano;
- **tabelle pivot.** _Inserisci tabella pivot…_ dalla selezione crea la tabella in un foglio nuovo o in una cella, con i primi campi scelti dalle intestazioni. Il riquadro _Campi della tabella pivot_ mette i campi in filtri, colonne, righe e valori (con select e pulsanti, quindi anche da tastiera) e per ogni campo cambia la funzione (somma, conteggio, media, minimo, massimo), il nome, il formato dei valori, l'ordinamento, i subtotali, le voci nascoste e i totali generali; ogni modifica ricalcola la tabella nello stesso passo. _Aggiorna_ e _Aggiorna tutte_ ricalcolano dalla sorgente; se la sorgente è cambiata il pulsante accanto alla tabella lo segnala. Le celle di una pivot sono protette: si cambiano dal riquadro. Una pivot con costrutti che l'editor non modella mostra il motivo e non cambia.

Gli stili, le larghezze e le altezze del file si mostrano, si conservano e ora si cambiano. Si conservano senza modificarli: immagini, tabelle, commenti a thread (si mostrano, in sola lettura), collegamenti, impostazioni di stampa e le regole di formattazione condizionale e di convalida che il file tiene nelle liste di estensione `x14`.

Una formula con una funzione che l'editor non conosce mostra il valore salvato nel file, con un avviso, e la formula non si perde. Le formule che usano fonti esterne non si ricalcolano. Un riferimento circolare è segnalato.

Limiti della versione attuale:

- i commenti a thread non si modificano, e finché un foglio li ha inserire o eliminare righe e colonne è rifiutato (con le sole note non lo è);
- le regole `x14` di formattazione condizionale e di convalida non si valutano;
- l'importazione di un CSV in un foglio non ha ancora un comando nell'interfaccia: l'esportazione sì;
- i grafici combinati e quelli di un tipo che l'editor non disegna restano nel file e si mostrano come riquadro con il motivo; le sparkline non si creano;
- non ci sono `GROUPBY` e `PIVOTBY`, e la pivot non raggruppa le date;
- inserire o eliminare righe e colonne è rifiutato in un foglio con grafici o immagini ancorate alle celle, con una pivot o che è la sorgente di una pivot; rinominare o eliminare un foglio a cui un grafico o una pivot si riferisce, o eliminare quello che contiene una pivot, è rifiutato: si fa nell'applicazione d'origine.

**Scorciatoie.** Frecce, `Tab` e `Invio` (con `Maiusc` all'indietro) per muoversi; `Mod`+frecce salta al margine dei dati; `Home`, `Fine`, `PagSu`, `PagGiù`; `F2` o un carattere per modificare la cella; `Canc` svuota; `Mod+A` seleziona tutto; `Mod+Z` annulla, `Mod+Maiusc+Z` e `Mod+Y` ripetono; `Mod+C`, `Mod+X`, `Mod+V`; `Maiusc+F10` o il tasto Menu aprono il menu contestuale.

Formattazione e vista (con la griglia in primo piano): `Mod+B`, `Mod+I`, `Mod+U`, `Mod+5` (barrato); `Mod+1` apre _Formato celle_; `Mod+Maiusc+1` … `6` applicano numero, ora, data, valuta, percentuale e scientifico, `Mod+Maiusc+~` il formato generale; `Mod+Maiusc+L` attiva il filtro; `Mod+F` cerca, `Mod+Alt+F` sostituisce; `Maiusc+F3` apre _Inserisci funzione_; `Mod+=`, `Mod+-` e `Mod+0` ingrandiscono, riducono e riportano al 100%; `Mod+Alt+L` mostra o nasconde le formule; `Mod+F3` apre _Gestione nomi_, `Mod+Maiusc+F3` _Definisci nome dalla selezione_, `Maiusc+F2` crea o modifica la nota; `Alt+F1` inserisce un grafico. Sul Mac `Mod` è `Cmd`: per sostituire si usa `Cmd+Alt+F`, perché `Cmd+H` nasconde l'applicazione.

### Documento (`.docx`)

Si modificano testo e struttura:

- **carattere.** La barra di formattazione ha il selettore del carattere (i font comuni e quelli già usati nel documento), la dimensione, grassetto, corsivo, sottolineato, barrato, apice, pedice, colore, evidenziatore, _Cancella formattazione_, aumenta e diminuisci la dimensione e l'allineamento;
- **paragrafo.** Il menu rapido imposta interlinea (1, 1,15, 1,5, 2), spazio prima e dopo, _Mantieni con il successivo_, _Mantieni le righe insieme_ e _Interruzione di pagina prima_; il dialogo **Paragrafo** aggiunge rientri, rientro speciale, interlinea multipla, esatta o minima, tabulazioni con riempimento, bordi e sfondo;
- **stili.** Il riquadro _Stili_ elenca gli stili di paragrafo e di carattere del file: si applicano, si creano o si aggiornano dalla selezione e si modificano con un dialogo. Uno stile di carattere si applica come formattazione diretta;
- **intestazioni e piè di pagina.** Si modificano in una zona sopra e sotto la pagina (doppio clic o `Invio` per entrare, `Esc` per uscire), con le opzioni _Prima pagina diversa_ e _Pagine pari e dispari diverse_ e i campi numero di pagina e numero di pagine. Le parti che l'editor non sa modificare si mostrano in sola lettura;
- **tabelle e immagini.** Unisci e dividi celle, riga di intestazione ripetuta, larghezza delle colonne trascinando il bordo. Le immagini si ridimensionano con le maniglie (le proporzioni si conservano, con `Maiusc` il ridimensionamento è libero) o dal campo della larghezza, e hanno il testo alternativo. Immagini: PNG, JPEG, GIF, BMP, TIFF, da un file del computer;
- **struttura e sommario.** Il riquadro _Struttura_ elenca i titoli (un clic porta al titolo). Il comando _Sommario_ inserisce o aggiorna un sommario come paragrafi di stile `TOC1`…`TOC6` con il numero di pagina stimato; _Aggiorna i campi_ aggiorna numero di pagina e numero di pagine. Un sommario creato da Word resta com'è;
- **cerca e sostituisci.** Con maiuscole, parola intera ed espressione regolare (nella sostituzione `$1` è il primo gruppo); sostituire tutto è un solo passo di annullamento;
- **commenti.** Il riquadro _Commenti_ mostra i thread con autore, data, risposta, _Risolvi_ e _Riapri_ ed _Elimina_; un clic porta al testo commentato. Un commento nuovo nasce sulla selezione (`Mod+Alt+M`) ed evidenzia il testo. L'autore è il nome del vostro account o, se manca, il _Nome autore_ che scrivete una volta (comando _Nome autore…_);
- **modifiche tracciate.** _Rileva modifiche_ (`Mod+Alt+R`) trasforma ciò che scrivete e cancellate in inserimenti e cancellazioni con autore e data (il testo cancellato resta, barrato). Il riquadro _Modifiche tracciate_ accetta o rifiuta una modifica o tutte, va alla precedente e alla successiva e passa da _Tutte le modifiche_ a _Testo finale_. Si mostrano e si accettano anche i cambi di formato e le righe di tabella inserite o eliminate;
- **note a piè di pagina e di chiusura.** _Inserisci una nota a piè di pagina_ (`Mod+Alt+K`) e _Inserisci una nota di chiusura_ (`Mod+Alt+E`) aprono un'area sotto il testo, modificabile come il corpo e numerata in ordine di riferimento (numeri arabi; romani per le note di chiusura). Si elimina una nota eliminando il suo riferimento. Le note bloccate sono in sola lettura;
- **pagine e sezioni.** _Imposta la pagina della sezione_ (`textdoc:page-setup`) cambia, per la sezione del cursore, formato della carta, orientamento, margini, colonne (numero, spazio e linea), il modo in cui la sezione comincia (pagina successiva, continua, pagina pari o dispari) e la numerazione (ripartenza, primo numero, formato). Quattro comandi inseriscono un'interruzione di sezione (pagina successiva con `Mod+Alt+Invio`, continua, pagina pari, pagina dispari); l'interruzione si toglie dal dialogo. I tagli di pagina si vedono nell'editor, con il numero di pagina;
- **anteprima impaginata.** _Anteprima impaginata_ (`textdoc:print-preview`) mostra le pagine, di formato diverso per ogni sezione, con intestazioni, piè di pagina e note e le colonne riempite in ordine; è in sola lettura. Il PDF, il sommario e _Aggiorna i campi_ usano la stessa impaginazione;
- elenchi puntati e numerati con livelli, collegamenti (solo `http`, `https` e `mailto`), interruzioni di pagina.

Gli stili del file sono resi nella pagina (con quelli da cui derivano); la formattazione diretta vince sempre. Impostazioni di pagina che il dialogo non tocca, temi e campi che l'editor non modella si conservano. Un documento a colonne si modifica: l'editor mostra una colonna, con un avviso, e il file conserva le colonne; l'anteprima e il PDF le riempiono.

Limiti: le modifiche di formato (grassetto, stile) fatte con _Rileva modifiche_ acceso non sono registrate come cambi di formato; i commenti dentro le note non sono gestiti; un sommario di Word resta com'è. Nell'editor tutte le sezioni sono disegnate alla larghezza della prima (l'anteprima e il PDF usano quella vera); le colonne non si bilanciano prima di un'interruzione continua; l'intestazione e il piè della zona modificabile sono quelli dell'ultima sezione, e quelli delle sezioni intermedie si mostrano in sola lettura.

**Scorciatoie.** `Mod+Z`, `Mod+Y` e `Mod+Maiusc+Z` per annullare e ripetere; `Mod+B`, `Mod+I`, `Mod+U`; `Mod+Maiusc+X` barra il testo; `Mod+Maiusc+>` e `Mod+Maiusc+<` aumentano e diminuiscono la dimensione; `Mod+=` è il pedice, `Mod+Maiusc++` l'apice; `Mod+F` cerca, `Mod+Alt+F` sostituisce; `Mod+Invio` inserisce un'interruzione di pagina e `Mod+Alt+Invio` un'interruzione di sezione (pagina successiva); `Mod+Alt+M` aggiunge un commento, `Mod+Alt+R` attiva le modifiche tracciate, `Mod+Alt+K` e `Mod+Alt+E` inseriscono una nota a piè di pagina e di chiusura; `Mod+Alt+Maiusc+freccia destra` e `sinistra` allargano e restringono la colonna di tabella corrente. La vista ha lo zoom nella barra degli strumenti.

### Presentazione (`.pptx`)

Si modificano: aggiunta (da uno dei layout del file), duplicazione, riordino ed eliminazione delle slide; caselle di testo, forme, immagini (PNG, JPEG, GIF, fino a 20 MB), tabelle e gruppi; spostamento, ridimensionamento, rotazione, ordine di sovrapposizione, riempimento; note del presentatore. Miniature a sinistra, palco al centro, note in basso. Le modifiche ravvicinate dello stesso tipo (un trascinamento, una serie di spostamenti con le frecce) si annullano con un solo passo.

- **Testo.** La barra ha carattere, dimensione, grassetto, corsivo, sottolineato, barrato, colore, allineamento, elenchi puntati e numerati e livelli (`Tab` e `Maiusc+Tab`). Agisce sul testo selezionato nella casella in modifica o su tutto il testo delle forme selezionate.
- **Riquadro Formato** (a destra, `Mod+Alt+O`): riempimento (nessuno, pieno con trasparenza, sfumatura lineare o radiale), linea (colore, trasparenza, spessore, tratteggio, estremità, frecce), dimensioni, posizione e rotazione numeriche, capovolgi, ritaglio numerico e _Cambia immagine_.
- **Disposizione.** Allinea (alle forme o alla slide), distribuisci, raggruppa (`Mod+G`) e separa (`Mod+Maiusc+G`), porta avanti e indietro; il riquadro _Selezione_ (`Mod+Alt+S`) elenca le forme, le rinomina, le mostra e nasconde e le riordina.
- **Appunti.** `Mod+C`, `Mod+X` e `Mod+V` copiano forme e slide, anche fra due presentazioni aperte (le immagini vanno con i loro byte).
- **Forme.** Circa 60 forme (rettangoli, frecce, stelle, fumetti, diagrammi di flusso, simboli, linee e connettori) con le maniglie gialle di regolazione. Una forma che il catalogo non ha si vede come prima.
- **Slide.** Sfondo (eredita, nessuno, pieno, sfumatura), _Cambia layout_ con galleria, _Reimposta slide_, _Nascondi slide_ (saltata in presentazione e segnata nelle miniature) e la vista **Sequenza**, con selezione multipla e riordino a blocchi.
- **Tabelle.** Riempimento e bordi per cella, unisci e dividi, righe e colonne, _Tabella_ per inserirne una.
- **Cerca e sostituisci** sul testo di slide, tabelle e note; sostituire tutto è un solo passo di annullamento.
- **Commenti.** Il riquadro _Commenti_ mostra i commenti della slide in primo piano, con autore, data, risposta, _Risolvi_ e _Riapri_; eliminare un thread elimina anche le sue risposte. Un commento nuovo (`Mod+Alt+C`) nasce sulla forma selezionata o sulla slide, con un segnaposto numerato sul palco che apre il thread. L'autore è il nome del vostro account o il _Nome autore_ che scrivete una volta. I commenti sono un formato recente: se vi servono in PowerPoint, controllate il file lì.
- **Progettazione.** Il riquadro _Progettazione_ offre quattro temi originali (Aurora, Terra, Granite e Meadow) con l'anteprima di colori e caratteri, i dodici colori dello schema e i caratteri dei titoli e del testo. Applicare un tema salva il file e ricarica la presentazione: la cronologia di annullamento riparte. Accanto al colore del testo, del riempimento e della linea c'è la tavolozza dei colori del tema, che li lega al tema invece di fissarli.
- **Grafici.** I grafici della presentazione (colonne, barre, linee, aree, torta, anello, dispersione) si disegnano sulla slide con i colori del tema della slide. _Inserisci un grafico_ (`deck:insert-chart`, dalla barra) apre la galleria dei 18 tipi, ognuno con i dati d'esempio da cui parte il grafico nuovo. Il riquadro del grafico (sezione _Grafico_ del riquadro _Formato_) cambia tipo, titolo, titoli degli assi e legenda, e ha l'editor della tabella dati: categorie e serie in una griglia, con righe e serie da aggiungere e togliere; al salvataggio la tabella è scritta nel grafico e nel suo foglio di calcolo incorporato. Tetti: 256 serie, 20.000 valori e 500 grafici per slide. Un grafico combinato, di un altro tipo o senza foglio incorporato non si disegna o non si modifica nei dati: si vede con il motivo, e si può spostare, ridimensionare ed eliminare. Cambiando il tipo di un grafico si perdono i colori scelti per le singole serie.
- **Video e suoni.** I media incorporati si mostrano sul palco con un'anteprima e il segno di riproduzione, e in presentazione si riproducono: avvio automatico all'ingresso della slide o al clic, ripetizione, volume e silenzio del file, taglio del file rispettato. _Inserisci video…_ (`.mp4`, `.m4v`) e _Inserisci audio…_ (`.mp3`, `.m4a`, `.wav`) incorporano un file del computer; la sezione _Riproduzione_ del riquadro _Formato_ prova il media e cambia avvio, ripetizione e volume. Il file intero va in memoria prima di partire (tetto di 32 MiB per presentazione, 64 media per slide). Il taglio si legge ma non si modifica. I formati che il sistema non sa riprodurre mostrano l'anteprima con «Formato non riproducibile»; con la preferenza _Riduci movimento_ un video non parte da solo. I media collegati a un indirizzo restano riquadri.
- **Schema diapositiva.** La vista _Schema diapositiva_ (`Mod+Alt+J`; si chiude con _Chiudi la vista schema_) mostra a sinistra il master e i layout, al centro la parte sul palco, a destra _Formato_, _Selezione_ e _Stili del testo_. Si modificano sfondo, forme e segnaposto (titolo, sottotitolo, testo, contenuto, immagine, tabella, data, piè di pagina, numero di slide), gli stili del testo per livello (dimensione, grassetto, corsivo, colore, carattere, allineamento, rientri, elenco, interlinea e spaziature) e l'elenco dei layout: nuovo, duplica, rinomina, elimina e riordina. Un layout usato da una slide non si elimina. Un master o un layout con costrutti che l'editor non sa riscrivere è in sola lettura e dice perché. La cronologia di annullamento è una sola, anche passando dalla vista slide alla vista schema.
- **Testo e immagini.** L'interlinea e la spaziatura che il livello del segnaposto dà al paragrafo si vedono sul palco e nella barra come _Ereditata_. Le celle delle tabelle si scrivono in posto (doppio clic, `Invio` o `F2`; `Tab` passa alla cella dopo). Le immagini hanno le maniglie di ritaglio sul palco (_Ritaglia sulla slide_), anche se ruotate o capovolte.

Ciò che non si modella (diagrammi SmartArt, grafici di un tipo che l'editor non disegna, media collegati a un indirizzo, forme non supportate) si vede come un riquadro e **resta nel file**: si può spostare e ridimensionare. Le **transizioni** (dissolvenza, spingi, cancella, dividi, copri, scopri, zoom, taglio; le altre sono una dissolvenza) e le **animazioni in sequenza** (appare, dissolvenza, entra, zoom, cancella, al clic o con ritardo) del file si eseguono durante la presentazione, con l'avanzamento automatico dopo il tempo del file. Con la preferenza di sistema _Riduci movimento_ la transizione è una breve dissolvenza e gli elementi compaiono subito. Eseguirle non riscrive il file. Se eliminate una forma che ha animazioni, anche i suoi effetti escono dal file e la sequenza che resta è coerente.

**Presentare.** _Presenta dalla prima slide_ e _Presenta dalla slide corrente_ (palette comandi o barra degli strumenti) portano la slide a schermo intero **nella finestra principale**: Clarae notanda non apre una finestra per il relatore. `P` attiva la **vista presentatore** sullo stesso schermo: slide corrente, slide successiva, note, tempo trascorso e numero. Tasti: `→`, `↓`, `PagGiù`, spazio e `Invio` avanti; `←`, `↑`, `PagSu` e `Backspace` indietro; `Home` e `Fine` prima e ultima; un numero seguito da `Invio` va a quella slide; `Esc` esce.

**Scorciatoie sul palco.** Con una forma selezionata le frecce la spostano, `Canc` la elimina, `Mod+D` la duplica, `Mod+A` seleziona tutte le forme, `Invio` o `F2` modificano il testo, `Tab` passa alla forma successiva. `Mod+Z` annulla, `Mod+Maiusc+Z` e `Mod+Y` ripetono. Sul palco: `Mod+B`, `Mod+I`, `Mod+U` e `Mod+E`, `Mod+R`, `Mod+L`, `Mod+J` (centra, destra, sinistra, giustifica); `Mod+Maiusc+<` e `>` cambiano la dimensione; `Mod+Alt+Su` e `Mod+Alt+Giù` portano la forma avanti e indietro di un livello, con `Maiusc` in primo e ultimo piano; `Mod+Alt+C` aggiunge un commento.

### Disegno tecnico (`.dxf`)

Si apre il DXF di testo dalla R12 al 2018 e si modifica in 2D:

- **disegno.** Linea, polilinea, cerchio (centro e raggio, 2 punti, 3 punti, tangente-tangente-raggio), arco (anche per 3 punti), rettangolo, ellisse (per centro o per asse), punto, spline (per punti di controllo o per interpolazione), poligono (inscritto, circoscritto o dal lato), testo, testo su più righe (`MTEXT`), retta infinita (`XLINE`) e semiretta (`RAY`);
- **modifica.** Sposta, copia, ruota, scala, elimina, offset e, in più, `TRIM`, `EXTEND`, `FILLET`, `CHAMFER`, `MIRROR`, `STRETCH`, `BREAK`, `JOIN` ed `EXPLODE`, tutti con l'anteprima e le richieste sulla riga di comando; le entità che un comando salta sono elencate sulla riga di comando;
- **misure.** `DIST`, `AREA`, `LIST` e `ID` rispondono sulla riga di comando, con il pulsante _Copia_;
- **grip.** Con una selezione, i punti di controllo compaiono sul disegno: trascinarne uno cambia la geometria in un solo passo di annullamento;
- **layer e proprietà.** Il pannello dei layer crea, rinomina, colora (indice colore ACI), imposta tipo e spessore di linea, rende corrente, mostra o nasconde, blocca, congela e scongela, elimina e ripulisce (_purge_); un layer in uso, il corrente o uno protetto non si elimina e un messaggio dice perché. Il pannello Proprietà cambia layer, colore (ACI o reale), tipo e spessore di linea della selezione (valori misti indicati come tali). Il testo di `TEXT` e `MTEXT` si modifica con doppio clic, dal pannello o con `DDEDIT`.

- **tratteggi.** `HATCH` (`H`, `BH`) riempie un'area da un punto interno (il motore trova il contorno, isole comprese) o dagli oggetti chiusi selezionati. Il riquadro del tratteggio ha la galleria dei pattern del motore, la scala e l'angolo; un tratteggio selezionato si cambia dal pannello Proprietà. Senza un contorno chiuso compare l'errore _hatch-no-boundary_, tradotto;
- **quote.** `DIMLINEAR` (la direzione si sceglie con la posizione o con le opzioni Orizzontale, Verticale e Ruotata), `DIMALIGNED`, `DIMANGULAR` (due linee o tre punti), `DIMRADIUS`, `DIMDIAMETER` e `DIMORDINATE`, con l'anteprima delle linee di quota. L'opzione Testo dà un testo sostitutivo (`<>` è la misura). La barra ha il selettore dello stile di quota corrente; testo e stile della quota selezionata si cambiano dal pannello Proprietà, e le quote hanno i grip (l'ultimo è il testo);
- **blocchi e serie.** `BLOCK` (`B`) crea un blocco da oggetti, punto base e nome, con le modalità conserva, converti ed elimina gli oggetti; `INSERT` (`I`) lo inserisce con scala, rotazione e valore degli attributi chiesto uno a uno. La palette _Blocchi_ (`Mod+Alt+B`) elenca i blocchi con l'anteprima. Gli attributi di un inserimento si cambiano dal pannello Proprietà o con doppio clic. `ARRAYRECT` (`AR`) e `ARRAYPOLAR` fanno serie rettangolari e polari (copie, non serie associative);
- **layout e viewport.** Sotto il disegno le schede _Modello_ e un layout per scheda (menu della scheda: nuovo, rinomina, copia, elimina; `+` aggiunge). Il layout è il foglio di carta: mostra i margini stampabili, le entità del foglio e i viewport, cioè il modello in scala, ritagliato e senza i layer congelati in quel viewport. `MVIEW` (`MV`) crea un viewport da due angoli, in millimetri; un clic seleziona un viewport e il suo pannello cambia scala (elenco o `N:M`), centro, rotazione, blocco della vista, spegnimento ed eliminazione; la colonna «nel viewport» del pannello dei layer congela e scongela i layer di quel viewport soltanto; con un doppio clic si entra nel viewport (la rotella ne cambia la scala, il tasto centrale lo sposta). Sul foglio funziona solo `MVIEW`;
- **stampa in scala.** _Imposta pagina e stampa_ (`Mod+Alt+P`, o la voce PDF dell'esportazione) sceglie formato della carta, orientamento, margini, l'area (layout, estensioni, limiti, vista o una finestra disegnata), la scala (adatta, dall'elenco o «N mm = M unità»), gli spessori di linea in millimetri con il minimo e il colore (a colori, grigi, monocromatico), con l'anteprima della pagina. Da un layout _Mantieni come impostazione di pagina_ salva le scelte nel file. La stampa e il PDF escono in scala: in Chromium un quadrato di 100 mm a 1:1 misura 100 mm. **Attenzione:** la misura esatta dipende dal dialogo di stampa del sistema: imposta la scala al 100%, non «adatta alla pagina»; il PDF lo scrive il sistema;
- **vincoli parametrici.** Il pannello _Vincoli_ (pulsante della barra) elenca tipo, oggetti, valore e stato di ogni vincolo, i gradi di libertà rimasti e i gruppi sovra-vincolati, in conflitto o non risolti; cambia il valore di una quota, sceglie un vincolo (e ne seleziona gli oggetti), lo elimina e mostra o nasconde i segni sul disegno. Nove vincoli geometrici (`GCCOINCIDENT`, `GCCONCENTRIC`, `GCHORIZONTAL`, `GCVERTICAL`, `GCPARALLEL`, `GCPERPENDICULAR`, `GCTANGENT`, `GCEQUAL`, `GCFIX`) e tre dimensionali (`DCLINEAR` o `DCALIGNED` per la distanza, `DCRADIUS`, `DCANGULAR`) si danno scegliendo gli oggetti con un clic o con un punto; le quote prendono il valore digitato, `Invio` per la misura attuale o l'opzione _Riferimento_. Trascinare un grip di una geometria vincolata passa dal solutore: la geometria resta dove i vincoli lo permettono, altrimenti torna al posto più vicino che li soddisfa (durante il gesto non c'è anteprima). Un conflitto o un sistema non risolto si leggono, in italiano, nella riga di comando e nel pannello. **I vincoli di Clarae notanda non interoperano con quelli di AutoCAD:** un disegno con vincoli di AutoCAD si apre e quelli si conservano, ma non agiscono (l'avviso nel banner lo dice). La riapertura in AutoCAD di un disegno con vincoli di Clarae non è ancora provata;
- **ordine e proprietà.** `DRAWORDER` (`DR`) porta un oggetto davanti, dietro, sopra o sotto un altro (anche dal menu contestuale); `MATCHPROP` (`MA`) copia layer, colore, tipo e spessore di linea da un oggetto ad altri.

Si **mostrano senza modificarle** le curve spline già nel file (le nuove si possono creare), le linee guida e i solidi piani. Entità, blocchi e oggetti che l'editor non conosce restano nel file. Limiti: `BLOCK` non crea definizioni di attributo (`ATTDEF`), che si leggono dai file; un DXF R12 con `ATTDEF` si apre in sola lettura; il 3D e il formato DWG non ci sono; i caratteri SHX di AutoCAD non ci sono (il testo usa il ripiego di sempre), né gli stili di stampa `.ctb`. A 1280 px di larghezza la barra del disegno è molto alta.

Il disegno si muove con il tasto centrale del mouse o con lo spazio premuto; la rotella fa lo zoom sul cursore. La barra di stato mostra le coordinate. Il menu degli snap attiva, oltre a fine, medio, centro e intersezione, anche quadrante, perpendicolare, tangente, nodo, inserimento, estensione e parallelo, con un marcatore per ciascun tipo; `Tab` scorre i candidati. Tasti: `F3` attiva o spegne lo snap agli oggetti, `F7` la griglia, `F8` il modo ortogonale, `F10` il tracciamento polare (a 15, 30, 45 o 90°; è alternativo all'ortogonale). Zoom: finestra e precedente dalla riga di comando (`ZOOM W`, `ZOOM P`), `Mod+Alt+0` sulle estensioni e `Mod+Alt+9` sulla vista precedente. Il tasto destro apre il menu contestuale del disegno. `Mod+Z` annulla, `Mod+Maiusc+Z` e `Mod+Y` ripetono; `Esc` annulla il comando; `Canc` elimina la selezione; `Invio` ripete l'ultimo comando.

**Riga di comando.** In basso, come in un programma CAD: scrivete il comando (anche premendo direttamente una lettera con il disegno in primo piano) e rispondete ai suggerimenti. Non distingue maiuscole e minuscole. `Tab` completa il nome del comando, `↑` e `↓` richiamano i comandi già dati. Le opzioni di una richiesta sono tra parentesi quadre: si cliccano o si scrivono (per nome, per lettera o col nome tradotto). Ogni strumento è anche un comando della palette, con nome `cad:<strumento>` per chi assegna i tasti. Gli alias:

| Comando               | Alias                                                                                                                          |
| --------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| Linea                 | `L`, `LINE`                                                                                                                    |
| Polilinea             | `PL`, `PLINE`, `POLYLINE`                                                                                                      |
| Cerchio               | `C`, `CIRCLE`                                                                                                                  |
| Arco                  | `A`, `ARC`                                                                                                                     |
| Rettangolo            | `REC`, `RECT`, `RECTANG`, `RECTANGLE`                                                                                          |
| Testo                 | `T`, `TEXT`, `DTEXT`                                                                                                           |
| Sposta                | `M`, `MOVE`                                                                                                                    |
| Copia                 | `CO`, `CP`, `COPY`                                                                                                             |
| Ruota                 | `RO`, `ROTATE`                                                                                                                 |
| Scala                 | `SC`, `SCALE`                                                                                                                  |
| Elimina               | `E`, `ERASE`, `DELETE`                                                                                                         |
| Offset                | `O`, `OFFSET`                                                                                                                  |
| Zoom                  | `Z`, `ZOOM`                                                                                                                    |
| Zoom sulle estensioni | `ZE`, `ZOOM E`                                                                                                                 |
| Annulla               | `U`, `UNDO`                                                                                                                    |
| Ripeti                | `REDO`                                                                                                                         |
| Taglia                | `TR`, `TRIM`                                                                                                                   |
| Estendi               | `EX`, `EXTEND`                                                                                                                 |
| Raccordo              | `F`, `FILLET`                                                                                                                  |
| Smusso                | `CHA`, `CHAMFER`                                                                                                               |
| Specchio              | `MI`, `MIRROR`                                                                                                                 |
| Stira                 | `S`, `STRETCH`                                                                                                                 |
| Spezza                | `BR`, `BREAK`                                                                                                                  |
| Unisci                | `J`, `JOIN`                                                                                                                    |
| Esplodi               | `X`, `EXPLODE`                                                                                                                 |
| Ellisse               | `EL`, `ELLIPSE`                                                                                                                |
| Punto                 | `PO`, `POINT`                                                                                                                  |
| Spline                | `SPL`, `SPLINE`                                                                                                                |
| Poligono              | `POL`, `POLYGON`                                                                                                               |
| Testo su più righe    | `MT`, `MTEXT`                                                                                                                  |
| Retta infinita        | `XL`, `XLINE`                                                                                                                  |
| Semiretta             | `RAY`                                                                                                                          |
| Distanza              | `DI`, `DIST`                                                                                                                   |
| Area                  | `AA`, `AREA`                                                                                                                   |
| Elenco proprietà      | `LI`, `LIST`                                                                                                                   |
| Identifica punto      | `ID`                                                                                                                           |
| Modifica testo        | `ED`, `DDEDIT`                                                                                                                 |
| Zoom finestra         | `ZW`, `ZOOM W`                                                                                                                 |
| Zoom precedente       | `ZP`, `ZOOM P`                                                                                                                 |
| Tratteggio            | `H`, `HATCH`, `BH`, `BHATCH`                                                                                                   |
| Quota lineare         | `DLI`, `DIMLINEAR`                                                                                                             |
| Quota allineata       | `DAL`, `DIMALIGNED`                                                                                                            |
| Quota angolare        | `DAN`, `DIMANGULAR`                                                                                                            |
| Quota raggio          | `DRA`, `DIMRADIUS`                                                                                                             |
| Quota diametro        | `DDI`, `DIMDIAMETER`                                                                                                           |
| Quota ordinata        | `DOR`, `DIMORDINATE`                                                                                                           |
| Crea blocco           | `B`, `BLOCK`                                                                                                                   |
| Inserisci blocco      | `I`, `INSERT`                                                                                                                  |
| Serie rettangolare    | `AR`, `ARRAYRECT`                                                                                                              |
| Serie polare          | `ARRAYPOLAR`                                                                                                                   |
| Ordine di disegno     | `DR`, `DRAWORDER`                                                                                                              |
| Copia proprietà       | `MA`, `MATCHPROP`                                                                                                              |
| Viewport              | `MV`, `MVIEW`                                                                                                                  |
| Vincoli geometrici    | `GCCOINCIDENT`, `GCCONCENTRIC`, `GCHORIZONTAL`, `GCVERTICAL`, `GCPARALLEL`, `GCPERPENDICULAR`, `GCTANGENT`, `GCEQUAL`, `GCFIX` |
| Vincoli dimensionali  | `DCLINEAR`, `DCALIGNED`, `DCRADIUS`, `DCANGULAR`                                                                               |

I punti si danno con un clic o scrivendoli: `x,y` assoluti, `@dx,dy` relativi all'ultimo punto, `distanza<angolo` o `@distanza<angolo` polari (angolo in gradi). Per l'offset e il cerchio si scrive una distanza o un raggio.

## Sola lettura protettiva

Se aprire il file in modifica rischierebbe di perderne una parte, Clarae notanda lo apre **in sola lettura**, con un avviso che dice perché, e non lo riscrive. È una scelta di sicurezza: meglio non modificare che salvare un file danneggiato. Per cambiarlo si usa l'applicazione d'origine: il pulsante dell'avviso è _Apri con l'app predefinita_ sul desktop e _Download_ sul web. Per un **documento** si può invece usare _Salva una copia modificabile_, nel banner: la finestra elenca ciò che la copia non conserva (le modifiche tracciate che l'editor non modella sono accettate, i commenti che non sa leggere tolti, caselle di testo ed equazioni ridotte al testo, la protezione e le firme rimosse); dopo la conferma la copia è scritta accanto all'originale con un nome libero e si apre in una nuova scheda. L'originale non cambia. Per foglio, presentazione e disegno una copia modificabile non è ancora disponibile.

| Tipo            | Casi in sola lettura                                                                                                                                                                                                                                 |
| --------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Foglio          | cartella firmata; cartella o foglio protetti da password; fogli che non sono fogli di calcolo; più di 2 milioni di celle; array molto grandi; tabelle di analisi what-if; formule condivise non leggibili                                            |
| Documento       | modifiche tracciate che l'editor non modella (di sezione, tabella, celle e griglia); commenti che l'editor non sa leggere; documento protetto o firmato; caselle di testo e forme con testo; equazioni; impostazioni non leggibili                   |
| Presentazione   | presentazione protetta o firmata. Si può comunque presentare                                                                                                                                                                                         |
| Disegno tecnico | DXF binario; solidi 3D (`3DSOLID`, `REGION`, mesh); oggetti di altre applicazioni; più di 500.000 entità; codifica del testo diversa da UTF-8; vecchi tipi di oggetto. Singole entità disegnate su un piano specchiato o inclinato non si modificano |

Il formato è un altro caso: `.xlsb`, `.xls`, `.ods`, `.doc`, `.odt`, `.ppt`, `.odp` e `.dwg` non sono i formati di questi editor e non si aprono qui.

Si apre in sola lettura anche tutto in un **vault di sola lettura** (per esempio una condivisione ricevuta come lettore): vale anche per un disegno, un foglio o un documento sano. Un'esportazione resta possibile.

## Esportare

Dalla palette comandi e dal ribbon, con il file in primo piano. Si esporta lo stato visibile nella scheda, comprese le modifiche non ancora salvate (una cella ancora in modifica, non confermata, no). Esportare non cambia il vault ed è possibile anche in sola lettura.

| Tipo            | Comandi                                                                                                                                                                                                             |
| --------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Foglio          | _Esporta il foglio in CSV_ (il foglio attivo, UTF-8, separatore virgola, celle come mostrate); _Esporta il foglio in PDF_ (con caratteri, colori, riempimenti, bordi, larghezze e unioni; la riga fissa si ripete)  |
| Documento       | _Esporta il documento in PDF_; _Esporta il documento in Markdown_ (titoli, elenchi, tabelle semplici, link); _Esporta il documento in HTML_ (sanificato, senza attributi `style`, immagini incorporate)             |
| Presentazione   | _Esporta la presentazione in PDF_ (una slide per pagina)                                                                                                                                                            |
| Disegno tecnico | _Esporta il disegno tecnico in SVG_; _Esporta il disegno tecnico in PDF_ (apre _Imposta pagina e stampa_: formato, area, scala e spessori in millimetri); _Esporta il disegno tecnico in PNG_ (il disegno visibile) |

- **PDF.** Si apre la finestra di stampa del sistema: scegliete "Salva come PDF" ([Importare ed esportare](import-export.md)).
- **CSV, Markdown, HTML, PNG e SVG.** Il sistema chiede dove salvare (sul web, il browser chiede dove salvare o scarica il file).

## Ricerca nel testo

Il testo dei quattro tipi entra nell'indice: la ricerca nel vault ([Ricerca](ricerca.md)) trova una parola dentro un foglio, un documento, una presentazione o un disegno e apre il file.

- **Foglio:** nomi dei fogli, testi delle celle e formule testuali.
- **Documento:** testo, note, intestazioni e piè di pagina.
- **Presentazione:** testo delle slide, in ordine, e note del presentatore.
- **Disegno tecnico:** testi (`TEXT`, `MTEXT`, attributi dei blocchi).

L'indice è ricostruibile e resta sul vostro computer. Il testo estratto di un file è limitato a 1 MiB. I file già presenti in un vault si rileggono da soli dopo l'aggiornamento.

## Cerca e sostituisci

`Mod+F` apre la barra di ricerca nel foglio, nel documento e nella presentazione; `Mod+Alt+F` apre anche il campo di sostituzione (non c'è in un file in sola lettura). Opzioni: maiuscole, parola intera, espressione regolare. Il comando di sostituzione dice quanti elementi ha cambiato. Nel disegno tecnico la ricerca non c'è: si usa la ricerca nel vault.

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
