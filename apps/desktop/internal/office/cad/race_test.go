package cad

import (
	"sync"
	"testing"
)

func TestConcurrentUse(t *testing.T) {
	d := open(t, "ac1015.dxf")
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				switch (g + i) % 5 {
				case 0:
					_, _ = d.QueryViewport(bigView())
				case 1:
					_, _ = d.Apply([]Op{{Op: "move", IDs: []string{"100"}, Dx: 1}})
				case 2:
					_, _ = d.Undo()
				case 3:
					_, _ = d.Snap(1, 1, []string{SnapEndpoint, SnapIntersection}, 2)
				case 4:
					_, _ = d.Serialize()
					_, _ = d.Pick(10, 10, 3)
				}
			}
		}(g)
	}
	wg.Wait()
}

func TestHugeCoordinatesStayJSONSafe(t *testing.T) {
	src := "  0\nSECTION\n  2\nBLOCKS\n  0\nBLOCK\n  8\n0\n  2\nB\n 70\n0\n 10\n0\n 20\n0\n  0\nLINE\n  8\n0\n 10\n0\n 20\n0\n 11\n1e300\n 21\n1\n  0\nENDBLK\n  8\n0\n  0\nENDSEC\n" +
		"  0\nSECTION\n  2\nENTITIES\n  0\nINSERT\n  8\n0\n  2\nB\n 10\n0\n 20\n0\n 41\n1e300\n 42\n1e300\n  0\nCIRCLE\n  8\n0\n 10\n1e308\n 20\n0\n 40\n1e308\n  0\nENDSEC\n  0\nEOF\n"
	d, err := OpenText(src)
	if err != nil {
		t.Fatal(err)
	}
	res, err := d.QueryViewport(ViewportQuery{MinX: -1e12, MinY: -1e12, MaxX: 1e12, MaxY: 1e12, PixelsPerUnit: 1e-9})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Primitives {
		for _, v := range p.Pts {
			if v-v != 0 {
				t.Fatalf("non-finite coordinate in %+v", p)
			}
		}
	}
	if _, err := d.ExportSVG(); err != nil {
		t.Fatal(err)
	}
}
