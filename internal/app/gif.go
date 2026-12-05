package app

import (
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/egoist/mygo/ui"
)

// gifFrames composes the frames of an animated GIF as a viewer shows them,
// honoring each frame's disposal and browser delay clamping, adaptively
// downscaling or sampling large animations within bounded memory.
func gifFrames(data []byte) ([]*ui.Bitmap, []time.Duration, bool) {
	frames, delays, _, _, ok := editor.DecodeGIFFrames(data)
	return frames, delays, ok
}
