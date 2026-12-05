package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// modalTransition is how every dialog's panel comes in, as the settings'.
var modalTransition = ui.ElementTransition{
	Duration: 120 * time.Millisecond,
	Colors:   true,
	Enter:    &ui.Motion{Opacity: 0.92, Scale: 0.97, Y: 6},
}

// styleModalBackdrop dims the window behind every dialog (modalScrim)
// without a full-window realtime backdrop blur, so hover and typing inside
// dialogs do not trigger full-window backdrop re-blurring every frame.
func styleModalBackdrop(backdrop ui.Element, t *ui.Theme, l spaceLook) {
	backdrop.Background(modalScrim(l.Dark || t.Dark))
}

// button is every dialog's and toolbar's text button, as the settings
// draw theirs: sbtnSecondary is a raised face, sbtnPrimary the space's
// accent, sbtnGhost a quiet one and sbtnDanger a red one. It follows the
// lightness of the surface it is on.
func (a *App) button(c *ui.Context, key, label string, variant int, disabled bool) ui.Element {
	t := c.Theme()
	l := a.look
	l.Dark = t.Dark
	return settingsBtn(c, settingsColors(t, l), key, label, variant, disabled)
}
