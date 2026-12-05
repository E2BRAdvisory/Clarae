//go:build !js

package mcpserver

// The text of an empty drawing and an empty canvas, as the workbench writes them when the user creates
// one (EMPTY_DRAWING in packages/workbench/src/drawing/scene.ts, EMPTY_CANVAS in
// packages/workbench/src/canvas/commands.ts). TestEmptyContentsMatchTheWorkbench compares them with
// the TypeScript constants: change both together.
const (
	emptyDrawing = `{
  "type": "excalidraw",
  "version": 2,
  "source": "clarae",
  "elements": [],
  "appState": {
    "gridSize": null,
    "viewBackgroundColor": "#ffffff"
  },
  "files": {}
}`
	emptyCanvas = "{\n\t\"nodes\": [],\n\t\"edges\": []\n}"
)
