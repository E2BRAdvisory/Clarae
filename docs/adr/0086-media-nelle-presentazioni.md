# ADR-0086 — Media nelle presentazioni: audio e video

|                       |                                                                                                                                                                                                                                                                                                                     |
| --------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Stato**             | proposta (2026-12-05)                                                                                                                                                                                                                                                                                               |
| **Data**              | 2026-12-05                                                                                                                                                                                                                                                                                                          |
| **Riferimenti spec**  | [ADR-0080](0080-parita-suite-di-riferimento.md) (decisione 4, ondata 3; esclusione dei decoder multimediali); [ADR-0074](0074-suite-documenti.md) (decisioni 8, 11, 12); [ADR-0077](0077-presentazione-pptx.md) (media come elementi opachi; una sola finestra); §2.2.1; [ADR-0045](0045-parita-per-costruzione.md) |
| **Devia dallo spec?** | sì, come [ADR-0080](0080-parita-suite-di-riferimento.md): estende il perimetro di §2.2.1. Serve l'aggiornamento di `Specifications.md` da parte dell'owner; questa sessione non lo tocca.                                                                                                                           |
| **Superfici**         | desktop e workbench web: la lettura e la scrittura del file in Go (`clarae-office.wasm`), la riproduzione con gli elementi `<audio>` e `<video>` della WebView o del browser. Voci di parità nuove (decisione 9) con la prova sul core WASM; console e cloud non cambiano.                                          |

## Contesto

Un video o un suono in una slide di PowerPoint è oggi un riquadro segnaposto: il file lo conserva ma la presentazione non lo riproduce.

Stato del codice:

- **Lettura.** Un `p:pic` con `a:videoFile`, `a:audioFile`, `a:wavAudioFile`, `a:quickTimeFile` o con l'estensione `p14:media` in `p:nvPr` diventa una forma opaca con l'etichetta `media` (`pptx/read_shape.go:336`), disegnata come riquadro (`deck/SlideRender.tsx:523`).
- **Dati.** `PptxAPI.ReadMedia` restituisce **solo immagini**: rifiuta ogni altro tipo di contenuto (`pptx/read.go:598`, `pptx/read.go:626`). Il frontend le tiene in `deck/media.ts` (`MediaCache`).
- **Animazioni.** Il modello legge le build dalla sequenza principale e ignora «le chiamate dei media» (`pptx/model.md`, sezione sulle animazioni); il `p:timing` non si riscrive se non per togliere le animazioni delle forme eliminate (`pptx/timing_edit.go`).
- **Copia di slide.** La duplicazione porta già i media: `video`, `audio` e `media` sono tipi di relazione condivisi, non si copiano (`pptx/save.go:597`).
- **Limiti dell'ambiente.** La CSP ammette già `media-src 'self' blob:` (`apps/desktop/internal/app/csp_prod.go:15`). Un file si apre nell'editor fino a `MaxBinaryBytes` (32 MiB, `apps/desktop/internal/app/bindings_meta.go:35`; ADR-0074 decisione 12), quindi i media di una presentazione stanno in quella dimensione. ADR-0080 esclude i decoder multimediali (budget): la riproduzione è quella della WebView o del browser.
- **Formato.** La forma è un `p:pic` con `a:videoFile` o `a:audioFile` che ha una relazione di tipo `video` o `audio` (r:link) verso la parte (`ppt/media/…`), l'estensione `p14:media` con una relazione di tipo `media` (r:embed) verso la stessa parte, l'immagine di anteprima in `p:blipFill` e, per le opzioni di riproduzione, nodi `p:video` e `p:audio` (`p:cMediaNode`) nel `p:timing` (ECMA-376, parte 1, §19.5). Il taglio (`p14:trim`), la dissolvenza e i segnalibri sono estensioni di Microsoft.

## Decisione

1. **Perimetro.** Riproduzione di audio e video **incorporati** nella presentazione; inserimento di un file del vault come media incorporato; opzioni base: avvio (automatico o al clic), ripetizione, volume. **Fuori:** decoder o conversioni (nessun codec in Go o nel wasm), registrazione, video online e collegati a un indirizzo (si conservano e si mostrano come «non disponibile»), taglio e dissolvenza (si **conservano** e il taglio si rispetta in riproduzione, ma non si modificano), segnalibri, sottotitoli e didascalie, riproduzione a cavallo di più slide, modifica del video, e lo schermo del relatore su un secondo monitor (A-03).
2. **Modello.** Nuova forma `kind: 'media'` al posto dell'opaca `media` (le altre forme opache restano). `Media{kind: video|audio, rId, embedRId, posterRId, contentType, name, trim?, playback{start: click|auto, loop, volume, muted}}`. Il taglio è in sola lettura. Un `p:pic` di media che il modello non riesce a leggere per intero (collegamento esterno, relazioni mancanti, estensioni sconosciute) resta opaco, com'è oggi.
3. **Lettura nel motore.** `read_shape.go` riconosce la forma, risolve le relazioni (r:link e r:embed verso la stessa parte, ignorando i `TargetMode="External"`) e legge le opzioni dal nodo `p:video` o `p:audio` del `p:timing` che cita la forma (`p:cMediaNode`: volume, silenzio, ripetizione, e l'avvio dall'effetto che lo chiama). `PptxAPI.ReadMedia` accetta anche i tipi `video/*` e `audio/*`, con il tetto di `MaxBinaryBytes` e senza cambiare la risposta per le immagini.
4. **Riproduzione** (`packages/workbench/src/deck/`).
   - **Presentazione.** La forma si disegna come `<video>` o `<audio>` posizionato come le altre forme (anteprima dal poster). Avvio **automatico** all'ingresso della slide, **al clic** sulla forma; ripetizione e volume dalle opzioni; il taglio (`p14:trim`) si rispetta con `currentTime` e `timeupdate`; esce con la slide. L'avvio con audio parte dal gesto dell'utente che ha avviato o fatto avanzare la presentazione (nessun suono all'apertura del file).
   - **Editor.** La forma mostra il poster (o un'icona per l'audio) con il pulsante di riproduzione; si può provare il suono o il video dal riquadro Formato; niente avvio automatico.
   - **Dati.** I byte si leggono una volta con `ReadMedia`, diventano un `blob:` nella cache (`office/blobCache.ts`, con `revokeObjectURL` alla chiusura della presentazione); niente streaming parziale: il file intero è in memoria prima di partire (dichiarato).
   - **Formati.** Quelli che la WebView sa riprodurre. Se `canPlayType` o l'elemento segnala un errore, la forma mostra il poster con «Formato non riproducibile: apri con l'app del sistema». La stessa regola per la parità web: il browser decide.
   - **Accessibilità.** Comandi del lettore e testo alternativo (`descr` della forma); la riproduzione rispetta `prefers-reduced-motion` per l'avvio automatico dei video (parte in pausa).
5. **Inserimento e opzioni** (op del motore, un passo di annullamento ciascuna).
   - **Op:** `addMedia{kind, data, contentType, name, xfrm, poster}` e `setMediaPlayback{id, start, loop, volume, muted}`; l'eliminazione e lo spostamento sono quelli di ogni forma.
   - **Cosa scrive `addMedia`:** la parte `ppt/media/mediaN.ext`, il tipo di contenuto per estensione in `[Content_Types].xml`, le relazioni (`video` o `audio`, `media`, immagine di anteprima), il `p:pic` e i nodi del `p:timing` per le opzioni. La **forma minima** si fissa nel primo passo di M51 osservando i file che PowerPoint scrive per un video e per un suono (clean-room: comportamento, non codice), e si verifica riaprendo il file in PowerPoint e in LibreOffice.
   - **Formati accettati in inserimento:** video `.mp4` e `.m4v`; audio `.mp3`, `.m4a` e `.wav`, riconosciuti anche dai primi byte (`ftyp`, `ID3` o la sincronia MPEG, `RIFF…WAVE`). Altri tipi (per esempio `.webm`, `.ogg`) sono rifiutati con il motivo («PowerPoint non li riproduce»). La presentazione che supera 32 MiB con il nuovo file non lo accetta.
   - **Poster.** Per un video, il primo fotogramma preso con `<video>` e `<canvas>` in PNG (se non riesce, l'icona); per l'audio un'icona originale di Clarae in PNG, generata dal codice.
   - **Interfaccia.** Comandi «Inserisci video…» e «Inserisci audio…» (scelta di un file del vault), riquadro **Formato** con le opzioni (Avvio, Ripeti, Volume, Silenzio).
6. **Conservazione.** Il taglio, la dissolvenza, i segnalibri, le didascalie, le altre estensioni di `p:pic` e i nodi di `p:timing` che il modello non conosce restano com'erano; riscrivere le opzioni tocca solo il nodo `p:cMediaNode` della forma e i suoi attributi modellati. Round-trip nel corpus (file con video e audio di PowerPoint e LibreOffice) senza differenze.
7. **Budget wasm.** Misure di partenza: `clarae-core.wasm` 7.309 kB gzip su 8.192, `clarae-office.wasm` circa 4.163 kB su 6.144.
   - **Stima.** Lettura, `addMedia` e opzioni: **da 8 a 15 kB gzip** su `clarae-office.wasm`. Nessun decoder: la riproduzione è del browser. Il TypeScript (cache, poster, riquadro) sta in un chunk lazy, poche decine di kB grezzi. Il core non cambia.
   - **Obbligo di misura.** Si misura (`task web-build`) prima di cominciare e alla chiusura; la misura va in roadmap.
8. **Sicurezza** (input non fidato).
   - **I byte del media sono dati non fidati decodificati dallo stack multimediale del sistema**, non da Clarae: si riduce l'esposizione con la lista chiusa di formati in inserimento, il tetto di 32 MiB, nessun avvio senza il gesto dell'utente e nessun caricamento di indirizzi esterni.
   - **Collegamenti.** Una relazione `TargetMode="External"` non si segue mai: la forma si mostra «non disponibile» e si conserva (ADR-0074 decisione 12). I video online (`wavVideo`, `webVideoPr`) restano opachi.
   - **CSP.** Nessun cambiamento: `media-src 'self' blob:` basta (`csp_prod.go:15`), `frame-src 'none'` resta.
   - **Tetti proposti** (da fissare e provare): 256 media per presentazione, 64 per slide; nome file e testo alternativo con la lunghezza massima e senza caratteri di controllo come per le immagini; tipo di contenuto ricavato dall'estensione e dai primi byte, mai dal nome dichiarato nel file.
   - **Fuzz.** Il lettore dei nodi di `p:pic` e `p:timing` dei media ha fuzz in Go, nel test esistente dei parser della presentazione.
9. **Parità** (ADR-0045).
   - **Voce nuova,** figlia di `decks.edit`: `decks.media` (riproduzione, inserimento, opzioni). Comandi `deck:insert-video`, `deck:insert-audio`, `deck:media-options`; binding `PptxAPI.ReadMedia` (esteso) e le op.
   - **Prove.** Sul core WASM (`office.spec.ts` su web-core): aprire una presentazione con un suono (fixture `.wav` di pochi byte generata dal generatore di `shared/conformance/office/gen`), verificare l'elemento `<audio>` e le opzioni; inserire un file `.wav` del vault, salvare, riaprire. Il test non dipende dai codec video del browser di prova (Chromium senza H.264): per il video si verifica la forma e le relazioni, non la riproduzione.
   - **Flag.** Nessuno nuovo (`decks`).
10. **Sessioni** (M51): lettura, modello e `ReadMedia` esteso con la riproduzione in presentazione; inserimento e opzioni con la forma minima verificata in PowerPoint; misure e revisione avversariale.
11. **Clean-room.** Dalla specifica ECMA-376 (§19.5 per i nodi dei media) e dall'osservazione dei file reali; nessun codice o asset degli upstream (ADR-0074 decisione 11).

## Alternative considerate

- **Decoder in Go o nel wasm (ffmpeg, codec).** Scartata (ADR-0080): peso fuori dal budget e superficie d'attacco ben maggiore del lettore del sistema.
- **Servire i media con un URL di flusso dal core (Range).** Rinviata: serve un gestore di risorse nuovo (desktop e web) e non è necessario sotto i 32 MiB; si riconsidera se la latenza di caricamento non è accettabile.
- **Collegare il file del vault senza incorporarlo.** Scartata: la presentazione si romperebbe fuori dal vault; PowerPoint incorpora per impostazione predefinita.
- **Accettare `.webm` e `.ogg` in inserimento.** Scartata: PowerPoint non li riproduce, e il file deve restare un file ordinario (A-01).
- **Modificare il taglio e la dissolvenza.** Rinviata: valore basso rispetto al costo (anteprima del tempo, estensioni da riscrivere); si conservano e si rispettano.
- **Riproduzione in una finestra a parte.** Scartata: A-03.

## Conseguenze

- Una presentazione con video e suoni li riproduce in presentazione, con avvio, ripetizione e volume del file; si inseriscono media del vault nel formato comune a PowerPoint.
- **Limiti dichiarati.** Formati e codec dipendono dalla WebView (WKWebView, WebView2, WebKitGTK) e dal browser; i file molto grandi si caricano per intero; i video online e i collegamenti non si riproducono.
- **Fedeltà.** La forma scritta da Clarae si verifica in PowerPoint e LibreOffice; le opzioni più fini (sequenza di clic mista alle animazioni, dissolvenze) si conservano senza eseguirle.
- **Budget.** La stima era 8–15 kB sul modulo office. **Misurato a consegna (2026-12-05):** circa 58 kB, quasi quattro volte il limite alto della stima e oltre il doppio che fissa la soglia di allarme comune della roadmap: **da valutare dall'owner**. **Sospesa** la riapertura in PowerPoint e LibreOffice.
- **Dipendenze.** Nessuna. Si può fare per primo e in parallelo a [ADR-0087](0087-master-e-layout-modificabili.md), ma i due toccano `pptx/model.go`, `pptx/save.go` e il registro di parità: in worktree separati con il secondo che rinnova `task gen` dopo la fusione del primo.
- **Da riallineare.** `Specifications.md` (§2.2.1, owner); ADR-0077 («media», da annotare alla consegna); roadmap (sezione M46–M52); [analisi](../analysis/storytold-parity.md).
