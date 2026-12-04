package main

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

type radioSpiralTheme struct{}

var _ fyne.Theme = (*radioSpiralTheme)(nil)

// return bundled font resource
func (*radioSpiralTheme) Font(s fyne.TextStyle) fyne.Resource {
	michroma := theme.NewColoredResource(resourceMichromaRegularTtf, theme.ColorYellow)
	if s.Monospace {
		return theme.DefaultTheme().Font(s)
	}
	if s.Bold {
		if s.Italic {
			return michroma
		}
		return michroma
	}
	if s.Italic {
		return theme.DefaultTheme().Font(s)
	}
	return theme.DefaultTheme().Font(s)
}

// Return the radio spiral gold in case we ask for yellow
func (*radioSpiralTheme) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	if n == theme.ColorYellow {
		return color.NRGBA{R: 0xda, G: 0xac, B: 0x37, A: 0xff}
	}
	return theme.DefaultTheme().Color(n, v)
}

func (*radioSpiralTheme) Icon(n fyne.ThemeIconName) fyne.Resource {
	return theme.DefaultTheme().Icon(n)
}

func (*radioSpiralTheme) Size(n fyne.ThemeSizeName) float32 {
	return theme.DefaultTheme().Size(n)
}
