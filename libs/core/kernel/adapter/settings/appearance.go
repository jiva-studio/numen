package settings

import (
	"os"
	"strings"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

// Appearance is the settings section of how the window is drawn: the value of each appearance.* key
// the declaration of the shell holds, by the name below the section. The declaration gives each its
// type, its bounds and its default.
type Appearance map[string]any

const appearanceKeyPrefix = "appearance."

// The names below the section of the two scales, which the window reads as numbers.
const (
	nameInterfaceScale = "interfaceScale"
	nameTextScale      = "textScale"
)

// AsDesigned is the multiplier that draws everything the size it was drawn at. It is the default
// the declaration of the shell gives both scales.
const AsDesigned = 1

// GetInterfaceScaleBounds and GetTextScaleBounds are the allowed range of each of the two scales,
// as the declaration of the shell gives it.
func GetInterfaceScaleBounds() settings.Bounds { return getAppBounds(keyInterfaceScale) }

func GetTextScaleBounds() settings.Bounds { return getAppBounds(keyTextScale) }

// DefaultTheme is this product's own palette, used by an installation with no
// theme chosen. It is the default the declaration of the shell gives the theme.
const DefaultTheme = "preset:numen"

func getDesktopScale() float64 {
	return settings.ResolveDesktopScale(os.Getenv, GetInterfaceScaleBounds(), getAppNumber(keyInterfaceScale))
}

// DefaultAppearance returns the appearance settings the declaration of the shell gives.
func DefaultAppearance() Appearance {
	a := Appearance{}
	for _, declared := range readAppDeclaration() {
		if name, isAppearance := strings.CutPrefix(declared.Key, appearanceKeyPrefix); isAppearance {
			a[name] = declared.Default
		}
	}
	return a
}

func (a *Appearance) reset(key string) {
	name, isAppearance := strings.CutPrefix(key, appearanceKeyPrefix)
	if !isAppearance {
		return
	}
	if *a == nil {
		*a = Appearance{}
	}
	(*a)[name] = getAppDefault(key)
}

func (a *Appearance) setInterfaceScale(scale float64) {
	if *a == nil {
		*a = Appearance{}
	}
	(*a)[nameInterfaceScale] = scale
}

func (a *Appearance) getNumber(name string) float64 {
	if number, isNumber := (*a)[name].(float64); isNumber {
		return number
	}
	return 0
}

// Check returns the first of the two scales that is outside the bounds the declaration gives it,
// and nothing where both are within.
func (a *Appearance) Check() error {
	return settings.CheckAppearanceScales(
		settings.AppOwner+"."+keyInterfaceScale, GetInterfaceScaleBounds(), a.getNumber(nameInterfaceScale),
		settings.AppOwner+"."+keyTextScale, GetTextScaleBounds(), a.getNumber(nameTextScale),
	)
}
