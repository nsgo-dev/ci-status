package main

import (
	_ "embed"

	"github.com/nsgo-dev/nsgo/core"
)

// logoSVG is the NSGo app icon: the logo from nsgo-dev/nsgo website/src/assets/logo.svg on the rounded blue tile of website/public/icon.png, redrawn as a vector. assets/Icon.png is the same drawing at 1024 pixels, which nsgo build turns into the favicon and the web app icons.
//
//go:embed assets/logo.svg
var logoSVG []byte

// nsgoLogo draws the NSGo logo tile size points wide.
func nsgoLogo(size core.Points) core.Node {
	return core.Image{Source: core.ImageSource{Data: logoSVG, Size: core.Size{Width: size, Height: size}}, Label: "NSGo",
		Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), FlexShrink: core.Shrink(0)}}
}
