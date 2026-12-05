package cad

import "clarae/apps/desktop/internal/office/cad/dxf"

func dxfPairs(code int, v string) []dxf.Pair { return []dxf.Pair{{Code: code, Value: v}} }
