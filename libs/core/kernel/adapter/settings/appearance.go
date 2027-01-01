package settings

import (
	"os"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

// Appearance holds the theme, the mode, the tab bar position and the sizes of the window. The declaration of the shell
// gives each its type, its bounds and its default.
type Appearance struct {
	InterfaceScale float64 `json:"interfaceScale"`

	TextScale float64 `json:"textScale"`

	Mode string `json:"mode"`

	Theme string `json:"theme"`

	TabsPosition string `json:"tabsPosition"`
}

// The modes a color pair is read by.
const ()

// AsDesigned is the multiplier that draws everything the size it was drawn at. It is the default
// the declaration of the shell gives both scales.
const AsDesigned = 1

// DefaultTheme is this product's own palette, used by an installation with no
// theme chosen. It is the default the declaration of the shell gives the theme.
const DefaultTheme = "preset:numen"

func (d *AppDeclaration) getDesktopScale() float64 {
	return settings.ResolveDesktopScale(os.Getenv, d.GetInterfaceScaleBounds(), d.getNumber(keyInterfaceScale))
}

// CheckAppearance returns the first of the two scales that is outside the bounds the declaration gives it,
// and nothing where both are within.
func (d *AppDeclaration) CheckAppearance(a Appearance) error {
	return settings.CheckAppearanceScales(
		settings.AppOwner+"."+keyInterfaceScale, d.GetInterfaceScaleBounds(), a.InterfaceScale,
		settings.AppOwner+"."+keyTextScale, d.GetTextScaleBounds(), a.TextScale,
	)
}
