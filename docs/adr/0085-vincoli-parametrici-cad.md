# ADR-0085 — Vincoli parametrici del CAD

|                       |                                                                                                                                                                                                                                                                                                                                                                      |
| --------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Stato**             | proposta (2026-12-05)                                                                                                                                                                                                                                                                                                                                                |
| **Data**              | 2026-12-05                                                                                                                                                                                                                                                                                                                                                           |
| **Riferimenti spec**  | [ADR-0080](0080-parita-suite-di-riferimento.md) (decisione 4: «i vincoli solo dopo la misura del wasm»; clean-room); [ADR-0074](0074-suite-documenti.md) (decisioni 8, 11, 12); [ADR-0078](0078-disegno-tecnico-dxf.md) (vincoli «fuori perimetro», conservazione per handle); D-04 (nessuna perdita silenziosa); §2.2.1; [ADR-0045](0045-parita-per-costruzione.md) |
| **Devia dallo spec?** | sì, come [ADR-0080](0080-parita-suite-di-riferimento.md): estende il perimetro di §2.2.1. Serve l'aggiornamento di `Specifications.md` da parte dell'owner; questa sessione non lo tocca.                                                                                                                                                                            |
| **Superfici**         | desktop e workbench web: solutore e memorizzazione in Go in `clarae-office.wasm`, interfaccia in TypeScript (stessa UI). Voci di parità nuove (decisione 11) con la prova sul core WASM; console e cloud non cambiano. **Condizionata alla misura del budget** (decisione 7).                                                                                        |

## Contesto

Un vincolo parametrico dice come devono stare le parti di uno schizzo («questa linea è orizzontale», «questi due cerchi sono concentrici», «la distanza è 50») e un solutore muove la geometria perché le condizioni valgano ancora dopo una modifica. È una delle funzioni più richieste dei CAD 2D e la più costosa da fare bene.

Stato del codice:

- **Entità immutabili con handle stabile.** Ogni modifica costruisce un'entità nuova con lo stesso handle (`cad/entity.go`), e un'operazione è atomica con annullamento (`cad/edit.go`, `Apply` con tetto di lavoro `maxWork` in `edit.go:212`). Le coordinate stanno nelle coppie di gruppi del DXF.
- **Tutto ciò che non si modella si conserva.** Gli oggetti sconosciuti, `OBJECTS` e i dati estesi restano nel file e si riscrivono in ordine (`cad/doc.go:13`); un disegno non toccato si serializza byte per byte; i gruppi nuovi si inseriscono prima dei dati estesi (`dxf.Object.TailIndex`, `cad/dxf/dxf.go:119`). Il motore costruisce già un `OBJECTS` con dizionari quando porta un R12 a una versione moderna (`cad/upgrade.go`), e scrive R12 come AC1015 (`cad/doc.go` `writeVersion`).
- **Grip, modifica e annullamento esistono** (`cad/grips.go`, `setGeometry`, M44): un solutore si aggancia lì.
- **Come AutoCAD memorizza i vincoli.** Nel dizionario `ACAD_ASSOCNETWORK` come una rete di oggetti `ASSOC…` (reti, dipendenze, variabili e gruppi di vincoli) che rimandano alle entità per identificatori persistenti di sotto-entità. Il formato è proprietario e la sua semantica non è descritta dalla DXF Reference oltre l'elenco degli oggetti: implementarlo darebbe file che AutoCAD potrebbe rifiutare o «riparare».

ADR-0080 mette i vincoli nell'ondata 3 «solo dopo la misura del wasm». Questo ADR decide il perimetro, la via di memorizzazione senza perdite e il cancello della misura.

## Decisione

1. **Perimetro: schizzi 2D nello spazio modello.**
   - **Entità vincolabili:** linee, cerchi, archi, punti e i segmenti e i vertici delle `LWPOLYLINE` (indicati per indice). Ellissi, spline, testi, blocchi, quote e tratteggi non si vincolano.
   - **Vincoli geometrici (9):** coincidente (punto con punto, punto su curva), orizzontale, verticale, parallelo, perpendicolare, tangente (retta con cerchio o arco, cerchio con cerchio), concentrico, uguale (lunghezza di linee, raggio di cerchi e archi), fisso (punto o entità).
   - **Vincoli dimensionali (3):** distanza (fra due punti, o la lunghezza di una linea, in tre varianti: allineata, orizzontale, verticale), raggio (anche come diametro), angolo (fra due linee o l'apertura di un arco). Valore numerico in unità del disegno (o gradi); vincolo «di riferimento» (non guida, mostra la misura).
   - **Fuori dal perimetro:** parametri con nome ed espressioni (`d2 = d1*2`), vincoli collineare, simmetrico, punto medio e liscio, vincoli fra entità di blocchi diversi o dentro un blocco, vincoli 3D, vincoli di assemblaggio, inferenza automatica dei vincoli, simmetria con asse e tabelle di variabili.
2. **Memorizzazione senza perdite: un dizionario dell'applicazione nel DXF, non quello di AutoCAD.**
   - **Dove.** Un `DICTIONARY` di nome `CLARAE_CONSTRAINTS` nel dizionario radice del file (il dizionario degli oggetti con nome), con **un `XRECORD` per vincolo**. Sono oggetti standard del DXF: AutoCAD, QCAD e gli altri li conservano e li ignorano.
   - **Contenuto di un `XRECORD`** (gruppi nell'intervallo consentito agli xrecord): versione del formato, tipo, i riferimenti alle entità con **puntatori a handle** (soft pointer) più per ognuno la parte (inizio, fine, centro, intera, segmento o vertice con indice), il valore dei dimensionali, il bit «di riferimento». Nessun dato esteso (`XDATA`) sulle entità, quindi nessuna voce di tabella `APPID` da aggiungere e nessun rischio di un `APPID` mancante.
   - **Lettura e riscrittura.** Un disegno non modificato si serializza byte per byte, vincoli compresi; uno modificato riscrive solo il dizionario e i suoi xrecord, nella stessa posizione di `OBJECTS`; il resto resta com'è.
   - **Riferimenti rotti.** Se una entità del vincolo non esiste più (cancellata da un altro programma), il vincolo si **conserva** e si mostra «senza riferimento», il solutore lo ignora; non si cancella in silenzio (D-04). Cancellando un'entità in Clarae i suoi vincoli si tolgono nello stesso passo di annullamento e il `Patch` li elenca.
   - **Dichiarazione di interoperabilità.** I vincoli di Clarae **non interoperano** con quelli di AutoCAD: AutoCAD non li vede (li conserva ma non li applica) e Clarae non legge né risolve i vincoli di AutoCAD (gli oggetti `ASSOC…` e il dizionario `ACAD_ASSOCNETWORK` si conservano com'è). Un disegno che contiene oggetti `ASSOC…` si apre con un avviso («contiene vincoli o associazioni di AutoCAD, che Clarae non gestisce: modificando la geometria in Clarae, AutoCAD potrebbe ricalcolarla»); la modifica non si blocca. La stessa frase va nella guida dell'utente e nella consegna.
3. **Solutore clean-room in Go** (nuovo pacchetto `internal/office/cad/solve`, senza dipendenze esterne).
   - **Metodo.** Sistema di equazioni non lineari nelle coordinate dei punti, nei raggi e negli angoli: **Newton–Raphson con smorzamento di Levenberg–Marquardt** sui minimi quadrati, con **derivate analitiche** per tipo di vincolo e matrice jacobiana densa, fattorizzata con eliminazione di Gauss a pivot parziale. La partenza è la geometria attuale, con un termine che la tiene vicina ai valori iniziali: la geometria sotto-vincolata si muove il meno possibile.
   - **Componenti.** Il grafo entità–vincoli si divide in componenti connesse risolte a parte; un'entità fissa è costante.
   - **Analisi.** Dal rango della jacobiana (eliminazione con pivot) si ricavano i **gradi di libertà**, lo stato (sotto-vincolato, completamente vincolato, sovra-vincolato) e i vincoli **ridondanti o in conflitto** (con l'elenco).
   - **Trascinamento.** Un grip o un trascinamento di punto è un vincolo molle temporaneo; la soluzione porta il resto dello schizzo con sé.
   - **Terminazione deterministica.** Contatore di lavoro (voci della jacobiana per iterazione), non il tempo: tetto di 100 iterazioni, tolleranza 1e-10 relativa alla dimensione dello schizzo, come `maxWork` in `edit.go`. Se non converge: `unsolved`, la geometria non cambia e il passo non si applica.
   - **Mai valori non finiti.** Il risultato si controlla (`NaN`, `Inf`, scarto dal vincolo) prima di scriverlo nel file.
4. **Integrazione con le op.**
   - **Op** (un passo di annullamento ciascuna): `addConstraint{type, refs, value?, ref?}`, `setConstraint{id, value}`, `deleteConstraint{id}`, `solve{drag?}`. `addConstraint` risolve subito la componente interessata; se il sistema diventa sovra-vincolato o in conflitto, **non si applica** e l'errore dice quali vincoli confliggono (codice stabile `constraint-conflict`).
   - **Modifiche di entità vincolate.** Dopo ogni op che cambia la geometria di un'entità con vincoli (grip, `setGeometry`, sposta, ruota, scala, specchia, taglia…), il motore risolve la componente; se non si può soddisfare l'op fallisce intera con `constraint-conflict` e non si applica. Tagliare, spezzare o esplodere un'entità vincolata ne toglie i vincoli, con avviso nel `Patch`. Un'entità su un layer bloccato non si sposta: la componente non si risolve.
   - **Interrogazione.** `CadAPI.Constraints()` restituisce i vincoli, le componenti con i gradi di libertà e lo stato, i conflitti.
5. **Interfaccia** (`packages/workbench/src/cad/`, chunk lazy).
   - **Pannello «Vincoli»** con l'elenco (tipo, bersagli, valore, stato), evidenza dei conflitti, eliminazione; indicatore dei gradi di libertà.
   - **Strumenti** come macchine a stati (`cad/tools*.ts`): uno per tipo, con le selezioni richieste e anteprima; dimensionali con campo del valore (doppio clic per cambiarlo); alias di riga di comando.
   - **Segni dei vincoli** vicino alla geometria (un'icona per tipo) e **etichette dei dimensionali** disegnate come sovrapposizione del canvas, non come entità `DIMENSION`; interruttore «Mostra vincoli».
   - **Grip.** Il trascinamento passa dal solutore (richieste limitate in frequenza, risposta per componente).
   - **Tutto con token** e i18n it/en; nessuno stile inline.
6. **Prestazioni** (obiettivi da misurare, con una riga nel benchmark): componente di 100 parametri risolta in meno di 5 ms nel wasm, uno schizzo di 200 entità e 400 vincoli in meno di 50 ms, trascinamento a 60 immagini al secondo sulle componenti piccole. Oltre i tetti la risposta è `unsolved` in tempo breve.
7. **Budget wasm e cancello della misura (obbligatorio).** Misure di partenza: `clarae-core.wasm` 7.309 kB gzip su 8.192, `clarae-office.wasm` circa 4.163 kB su 6.144.
   - **Stima.** Solutore, tipi di vincolo con le derivate, memorizzazione e op: **da 30 a 60 kB gzip** su `clarae-office.wasm`. Il core non cambia. Il TypeScript (pannello, strumenti, segni) sta in un chunk lazy (stimati da 15 a 25 kB gzip).
   - **Prima di scrivere il resto: spike di misura (M50-S0).** Un solutore minimo (un tipo geometrico, uno dimensionale, il rango) compilato con le stesse opzioni di `task wasm-office`; si misura la crescita di `clarae-office.wasm` con `task web-build`. **Cancello:** se la stima sul prototipo supera 80 kB gzip o se l'office, con le misure degli ADR precedenti di M46–M49 già consegnate, supera **5.400 kB** (circa 700 kB di margine), il perimetro si riduce (fuori angolo e tangente) o l'ADR si rinvia; la decisione torna all'owner.
   - **A ogni passo successivo** si ripete la misura e si scrive in roadmap.
8. **Sicurezza** (input non fidato).
   - **Tetti proposti** (da fissare e provare in M50-S1): 10.000 vincoli per disegno, 8 riferimenti per vincolo, 2.000 parametri per componente, 100 iterazioni; valori dimensionali finiti e fra -1e12 e 1e12. Un disegno oltre i tetti si apre con i vincoli in eccesso conservati e non applicati.
   - **Riferimenti.** Handle inesistenti, duplicati, cicli di riferimenti o tipi non vincolabili non sono errori del file: il vincolo si conserva come «senza riferimento» e il solutore lo ignora.
   - **Degeneri.** Linee di lunghezza zero, cerchi di raggio zero, parallelo e perpendicolare con vettori nulli, matrici singolari: `unsolved` o vincolo ignorato con motivo, mai panico, ciclo infinito né valori non finiti nel file.
   - **Fuzz.** Il lettore degli xrecord e il solutore (matrici e sistemi casuali, anche singolari) hanno fuzz in Go.
9. **Parità** (ADR-0045).
   - **Voci nuove,** figlie di `cad.edit`: `cad.constraints` (geometrici) e `cad.dimconstraints` (dimensionali); un comando per tipo (`cad:constraint-coincident`, `cad:constraint-horizontal`, `cad:constraint-vertical`, `cad:constraint-parallel`, `cad:constraint-perpendicular`, `cad:constraint-tangent`, `cad:constraint-concentric`, `cad:constraint-equal`, `cad:constraint-fix`, `cad:constraint-distance`, `cad:constraint-radius`, `cad:constraint-angle`), `cad:constraints-show`, `cad:constraint-delete`; binding `CadAPI.Constraints` e le op.
   - **Prove.** Sul core WASM (`office.spec.ts` su web-core): applicare «orizzontale» e «distanza 50» a una linea, salvare, riaprire, trascinare un estremo e verificare che il vincolo regge; un file con oggetti `ASSOC…` mostra l'avviso.
   - **Flag.** Nessuno nuovo (`cad`).
10. **Test.** Proprietà (ogni soluzione soddisfa i vincoli entro la tolleranza; risolvere due volte non cambia; gradi di libertà = parametri meno rango); casi noti (triangolo 3-4-5, quadrato con diagonale, cerchi tangenti); round-trip dei vincoli e di un file con `ASSOC…` non toccato senza differenze; fuzz; e2e; prova manuale della riapertura in QCAD e, dove disponibile, in AutoCAD (il file si apre, i vincoli di Clarae non si vedono, la geometria è quella salvata).
11. **Sessioni** (M50): S0 spike di misura e cancello; memorizzazione e lettura senza solutore (sola lettura, con avviso); solutore e vincoli geometrici; vincoli dimensionali; interfaccia e grip; revisione avversariale.
12. **Clean-room.** Il solutore è scritto dalla matematica dei sistemi non lineari e dei minimi quadrati; **non si leggono né si portano** codice, nomi o strutture di solutori esistenti (FreeCAD, SolveSpace, gonum): le loro licenze (LGPL, GPL) non sono compatibili con una scelta permissiva e lo sarebbero solo a prezzo di una dipendenza (ADR-0074 decisione 11).

## Alternative considerate

- **Scrivere la rete `ACAD_ASSOCNETWORK` di AutoCAD.** Scartata: formato proprietario senza semantica documentata, rischio di file che AutoCAD rifiuta o «ripara», e lavoro enorme per interoperare con una funzione che Clarae non ha per intero.
- **Dati estesi (`XDATA`) sulle entità, con un `APPID` `CLARAE`.** Scartata: richiede una voce nella tabella `APPID` (senza, AutoCAD segnala l'errore), duplica ogni vincolo su tutte le entità che coinvolge e si perde o si sposta con le copie; un dizionario con gli xrecord tiene tutto in un posto.
- **File laterale in `.clarae/`.** Scartata: il DXF non sarebbe più un file ordinario autosufficiente (A-01, ADR-0074 decisione 2); si perderebbero i vincoli copiando il file.
- **Solo risolutore «a una passata» (propagazione locale).** Scartata: non gestisce i cicli (tangente, concentrico e distanze insieme) né rileva i conflitti.
- **Librerie esistenti (FreeCAD GCS, SolveSpace, gonum).** Scartate: licenze (LGPL, GPL), toolchain C++ o dimensione (gonum), clean-room.
- **Non salvare i vincoli (solo durante la sessione).** Scartata: perdita silenziosa al salvataggio, contro D-04.
- **Vincoli nel solo frontend.** Scartata: la geometria sta nel motore e l'atomicità e l'annullamento vanno insieme.

## Conseguenze

- Si possono vincolare gli schizzi 2D con nove vincoli geometrici e tre dimensionali, e la geometria li rispetta quando si trascina o si modifica; i vincoli sopravvivono al salvataggio e alla sincronizzazione in un file DXF ordinario.
- **Non interoperano con AutoCAD** (dichiarato nell'avviso e nelle guide): un disegno con vincoli di AutoCAD si apre, si conserva, ma quei vincoli non agiscono in Clarae.
- **Rischio.** Un solutore non è mai «finito»: configurazioni degeneri o molto grandi danno `unsolved`; il tetto deterministico e i fuzz limitano il danno, non lo azzerano. Il perimetro piccolo è voluto.
- **Budget.** La stima era 30–60 kB sul modulo office, con il cancello della decisione 7. **Misurato a consegna (2026-12-05):** circa 69 kB, sopra la stima alta e sotto il doppio; il cancello non ha fermato il lavoro. I vincoli sono salvati in `CLARAE_CONSTRAINTS` e non interoperano con AutoCAD; **sospesa** la riapertura in AutoCAD e QCAD.
- **Dipendenze.** Dopo [ADR-0084](0084-layout-e-stampa-in-scala-cad.md) per ordine e per la misura (non per codice). Il pacchetto `solve` non è usato da altri ADR.
- **Da riallineare.** `Specifications.md` (§2.2.1, owner); ADR-0078 («vincoli», da annotare alla consegna); guida dell'utente (frase di interoperabilità); roadmap (sezione M46–M52); [analisi](../analysis/storytold-parity.md).
