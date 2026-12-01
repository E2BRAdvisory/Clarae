# ADR-0071 — Icone personalizzate di file e cartelle e cartelle nascoste per nome nell'albero

|                       |                                                                                                                                                                                                                                 |
| --------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Stato**             | proposta (2026-12-01)                                                                                                                                                                                                           |
| **Data**              | 2026-12-01                                                                                                                                                                                                                      |
| **Riferimenti spec**  | §2.2.1 (esplora file), §3.4.5 e §3.4.6 (file di configurazione del vault e merge), §4.4 (budget del bundle, ADR-0020), V-02 (architettura chiusa), A-05 (offline)                                                               |
| **Devia dallo spec?** | sì: §3.4.6 non elenca `.clarae/icons.json` né la chiave `hiddenFolders` di `editor.json`, e §2.2.1 non descrive icone personalizzate né cartelle nascoste → richiede l'aggiornamento di `Specifications.md` da parte dell'owner |
| **Superfici**         | desktop e workbench web (stessa UI, prove in `apps/desktop/frontend/e2e/explorer.spec.ts` su desktop-mock e sul core WebAssembly); console e cloud no (il cloud vede solo un file di configurazione in più)                     |

## Contesto

L'owner ha chiesto (2026-12-01) tre evolutive dell'esplora file:

1. un'icona scelta dall'utente per una cartella o un documento, da un set di **Material Icons** o **Font Awesome Free**, disponibile **offline**;
2. un riscontro chiaro nel trascinamento (destinazione evidenziata, rilasci non validi rifiutati, apertura e scorrimento automatici);
3. cartelle nascoste in base al **nome** (nome esatto, `startsWith::`, `endsWith::`) con un pulsante per mostrarle al volo, a sinistra del menu di ordinamento.

Vincoli: la CSP del desktop e del web non ammette risorse di altre origini (`connect-src 'self'`, niente CDN), i colori vengono dai token, i file di configurazione del vault stanno in `.clarae/` dietro l'allow-list del core (`vaultConfigFiles`) e si sincronizzano con merge last-write-wins per chiave di primo livello (`shared/go/merge`, `StrategyConfigLWW`).

Il punto 2 non ha bisogno di una decisione (correzione e miglioramento della UI), ma l'esplorazione ha trovato un bug: gli eventi `dragover`/`drop` delle righe risalivano al contenitore dell'albero, così un rilascio su una cartella faceva anche uno spostamento verso la radice, e un rilascio su un file spostava il file nella radice. È corretto con gli stessi cambiamenti.

## Decisione

### Icone personalizzate

- **Dove**: `.clarae/icons.json`, una **mappa piatta** `{ "<percorso>": "<set>:<nome>" }` (per esempio `"Progetti": "mui:RocketLaunch"`, `"Note/a.md": "fa-solid:star"`), chiavi ordinate alla scrittura. La mappa è piatta perché il merge LWW per chiave di primo livello lavori **per singolo file**: due dispositivi che cambiano l'icona di due file diversi le tengono entrambe. Vale per cartelle e per ogni tipo di file (il frontmatter coprirebbe solo i `.md` e cambierebbe il contenuto della nota). Il file è nell'allow-list del core e si sincronizza (non è escluso da `pathrules`).
- **Set**: Material Icons «Outlined» (`@mui/icons-material` 7.3.5, già usato per le icone dell'app, Apache 2.0) e Font Awesome Free **solid** e **regular** (`@fortawesome/free-*-svg-icons` 7.3.1, icone CC BY 4.0, codice MIT). **Niente** Font Awesome Brands (marchi registrati con regole d'uso proprie) né le altre varianti MUI (dimensione).
- **Come**: `packages/workbench/scripts/gen-icon-catalog.mjs` copia solo i dati SVG in tre JSON (`src/icons/catalog/`, 2.140 + 1.422 + 169 icone, circa 1,4 MB non compressi), caricati con `import()` in chunk propri la prima volta che un'icona del set serve o che si apre il selettore. Nessuna richiesta di rete: i chunk sono parte dell'app, fuori dal budget iniziale (desktop: iniziale 1.491/2.000 kB, totale 21.321/23.000 kB; workbench web: iniziale 2.070/2.500 kB). I file generati sono esclusi da Prettier.
- **UI**: «Cambia icona…» e «Rimuovi icona» nel menu contestuale dell'albero (non in un vault in sola lettura); selettore con ricerca per nome, scelta del set, icone usate di recente nella sessione e griglia navigabile da tastiera (al più 240 icone disegnate, la ricerca restringe). L'icona compare nell'albero, nel quick switcher e nei segnalibri; finché il catalogo carica, o se l'id non esiste più, resta l'icona del tipo di file. Le schede non hanno icone e restano così.
- **Rename e cancellazioni**: le icone seguono i rename e le cancellazioni fatti dall'app (`renameEntry`, `deleteEntry`), anche dei contenuti di una cartella. Un rename fatto fuori dall'app o arrivato dalla sincronizzazione arriva come cancellazione più creazione e **non** sposta l'icona: lo stesso limite dei segnalibri.
- **Licenze**: attribuzioni di Material Icons e Font Awesome Free in Impostazioni › Informazioni › Licenze.

### Cartelle nascoste per nome

- **Regole**: chiave `hiddenFolders` (`string[]`) di `.clarae/editor.json`, una regola per riga in Impostazioni › File e link: nome esatto (`_Library`), `startsWith::<prefisso>`, `endsWith::<suffisso>`. Confronto **sensibile al maiuscolo** (decisione dell'owner), sul nome di ogni segmento del percorso: una cartella che corrisponde nasconde tutto il suo contenuto; i file con quei nomi restano visibili. Righe non valide (un tipo sconosciuto, un prefisso vuoto, un percorso con `/`) ignorate e segnalate.
- **Ambito**: **solo l'albero** (decisione dell'owner). Ricerca, quick switcher, link, grafo, indice e sincronizzazione vedono tutto.
- **Pulsante**: icona a occhio a sinistra del menu di ordinamento, con `aria-pressed`, il numero di cartelle nascoste nel tooltip e disattivato senza regole; comando `explorer:toggle-hidden-folders`. Con l'occhio attivo le cartelle compaiono attenuate. Lo stato del pulsante, e l'ordinamento dell'albero che prima si perdeva, restano per vault e per dispositivo nella sezione `explorer` di `.clarae/workspace.json` (non sincronizzato).
- **Non ancora**: le regole non si possono bloccare dal Config Profile (servirebbe una chiave nello schema).

## Alternative considerate

- **Icona nel frontmatter (`icon:`)** — scartata: solo per le note, cambia il contenuto e quindi l'hash e la sincronizzazione della nota, e non vale per le cartelle.
- **Un oggetto annidato in `icons.json` (`{ "version": 1, "items": {…} }`)** — scartata: con il merge LWW per chiave di primo livello due dispositivi perderebbero l'uno le icone dell'altro.
- **Le librerie a runtime (`@mui/icons-material`, `@fortawesome/react-fontawesome`)** — scartate: componenti React per migliaia di icone nel bundle, nessun vantaggio sui soli dati SVG.
- **Tutte le varianti MUI e i Brands di Font Awesome** — scartate (owner): circa 10.000 icone e 6–8 MB in più, marchi registrati.
- **Cartelle nascoste anche nella ricerca o esclusione nel core (come `pathrules`)** — scartate (owner): l'esigenza è di vista, e un'esclusione nel core toccherebbe indice e sincronizzazione.

## Conseguenze

- Un file di configurazione in più nel vault e nella sincronizzazione; nessuna migrazione.
- I cataloghi si rigenerano con `yarn workspace @clarae/workbench run gen:icon-catalog` quando si aggiornano i pacchetti; gli id restano stabili finché i pacchetti non rinominano un'icona (un id sconosciuto ripiega sull'icona del tipo di file).
- Da aggiornare nello spec (owner): §2.2.1 (icone personalizzate, cartelle nascoste, riscontro del trascinamento), §3.4.6 (`icons.json` sincronizzato, `hiddenFolders` in `editor.json`, sezione `explorer` di `workspace.json`), C.4.
