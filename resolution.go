package stash

// Tier is the resolution class of a file, judged from its pixel dimensions
// (the longer side) rather than Stash's label.
type Tier int

// Tier values; each is a lower bound on the longer side.
const (
	TierUnknown Tier = iota // no dimensions, or a side of zero
	TierSD                  // longer side under 1280
	Tier720                 // 1280 up to 1920
	Tier1080                // 1920 up to 2560
	Tier1440                // 2560 up to 3840
	Tier4K                  // 3840 up to 7680
	Tier8K                  // 7680 and beyond
)

var tierNames = [...]string{"unknown", "SD", "720p", "1080p", "1440p", "4K", "8K"}

func (t Tier) String() string {
	if t < 0 || int(t) >= len(tierNames) {
		return "unknown"
	}
	return tierNames[t]
}

// TierOf classifies a frame of the given dimensions, either orientation.
func TierOf(width, height int) Tier {
	if width <= 0 || height <= 0 {
		return TierUnknown
	}
	long := max(width, height)
	switch {
	case long >= 7680:
		return Tier8K
	case long >= 3840:
		return Tier4K
	case long >= 2560:
		return Tier1440
	case long >= 1920:
		return Tier1080
	case long >= 1280:
		return Tier720
	default:
		return TierSD
	}
}

// Tier classifies the file by its own width and height.
func (f *File) Tier() Tier {
	return TierOf(f.Width, f.Height)
}
