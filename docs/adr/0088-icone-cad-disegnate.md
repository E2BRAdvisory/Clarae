# ADR-0088 — Icone disegnate per gli strumenti del disegno tecnico

|                       |                                                                                                                             |
| --------------------- | --------------------------------------------------------------------------------------------------------------------------- |
| **Stato**             | proposta                                                                                                                    |
| **Data**              | 2026-12-08                                                                                                                  |
| **Riferimenti spec**  | D-01 (architettura chiusa, set di icone unico); ADR-0078 (editor del disegno tecnico)                                       |
| **Devia dallo spec?** | sì (D-01, eccezione al set Material «Two tone») → richiede aggiornamento di `Specifications.md` da parte dell'owner         |
| **Superfici**         | desktop · workbench web (stesso `CadView` di `packages/workbench`); prove in `cad/CadIcon.test.tsx` e nei test di `CadView` |

## Contesto

La barra del disegno tecnico mostrava una cinquantina di pulsanti testuali (Linea, Polilinea, … Zoom precedente) su quattro righe, e il pannello dei layer due pulsanti testuali («Nuovo layer», «Elimina inutilizzati»). L'owner ha chiesto di sostituirli con icone. L'interfaccia usa solo il set Material «Two tone» (`shell/iconData.ts`, generato da `scripts/gen-icons.mjs`), che non ha un glifo per la maggior parte degli strumenti di disegno (raccordo, smusso, taglia, estendi, spline, semiretta, le sei quote, serie polare…): un'approssimazione con icone generiche avrebbe reso la barra illeggibile.

## Decisione

- I glifi del CAD sono **disegnati a mano** in `packages/workbench/src/cad/CadIcon.tsx` (`CAD_ICONS`, componente `CadIcon`): griglia 24×24 come il set Material, stesso «secondo tono» (aree a opacità 0.3, geometria esistente in tratto attenuato o tratteggiato), solo `path` con `currentColor` e nessun attributo `style` (CSP). Seguono il colore del testo e quindi i temi chiaro e scuro.
- L'eccezione vale **solo** per gli strumenti del disegno tecnico (barra e pannello dei layer). Ovunque esista un'icona Material adatta (annulla, ripeti, adatta, stampa, pannelli) si usa quella.
- I glifi si caricano con il chunk lazy del CAD: nessun costo sul primo paint.
- Ogni pulsante conserva il nome accessibile (`aria-label`) e il tooltip con l'alias della riga di comando (es. «Linea (L)»).

## Alternative considerate

- **Solo icone Material approssimate** — scartata dall'owner: troppi strumenti senza un equivalente riconoscibile.
- **Un set CAD di terze parti** — più asset e licenze da verificare, stile diverso dal resto dell'interfaccia.

## Conseguenze

- La barra del CAD sta su una o due righe e diventa riconoscibile per chi conosce gli strumenti di disegno; il nome resta nel tooltip e nei lettori di schermo.
- Un nuovo strumento della barra richiede un nuovo glifo in `CAD_ICONS` (il tipo della barra lo impone: `ToolName & CadIconName`).
- Da recepire in D-01 dall'owner come eccezione limitata al disegno tecnico.
