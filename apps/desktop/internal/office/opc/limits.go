package opc

// Limits bound what Open accepts (ADR-0074 §12). The zero value of a field means its default.
type Limits struct {
	MaxEntries   int   // entries of the archive
	MaxTotalSize int64 // sum of the declared uncompressed sizes
	MaxPartSize  int64 // declared uncompressed size of one part
	// MaxRatio is the largest uncompressed:compressed ratio of a part (and of the whole archive)
	// whose uncompressed size is above RatioFloor: small parts compress very well and are harmless.
	MaxRatio   int
	RatioFloor int64
}

// DefaultLimits are the limits the engines use: 10,000 entries, 512 MiB in all, 256 MiB for a part,
// and a ratio of 200:1 for anything above 1 MiB.
func DefaultLimits() Limits {
	return Limits{
		MaxEntries:   10_000,
		MaxTotalSize: 512 << 20,
		MaxPartSize:  256 << 20,
		MaxRatio:     200,
		RatioFloor:   1 << 20,
	}
}

func (l Limits) withDefaults() Limits {
	d := DefaultLimits()
	if l.MaxEntries <= 0 {
		l.MaxEntries = d.MaxEntries
	}
	if l.MaxTotalSize <= 0 {
		l.MaxTotalSize = d.MaxTotalSize
	}
	if l.MaxPartSize <= 0 {
		l.MaxPartSize = d.MaxPartSize
	}
	if l.MaxRatio <= 0 {
		l.MaxRatio = d.MaxRatio
	}
	if l.RatioFloor <= 0 {
		l.RatioFloor = d.RatioFloor
	}
	return l
}
