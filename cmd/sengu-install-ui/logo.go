package main

// logo is the Sengu mark for a console, the same ART the boot splash's text
// renderer in splash/main.c paints (logo_test.go keeps the two equal), so the
// boot splash and the installer read as the same machine: the line, the
// filled slot in full blocks, the open slot in box-drawing lines. The block
// and box-drawing glyphs need a console font that covers them — see
// rootfs/common/etc/vconsole.conf.
var logo = []string{
	"▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀",
	"████████  ┌──────┐",
	"████████  │      │",
	"████████  │      │",
	"████████  └──────┘",
}

// logoName is the wordmark under the mark, as on the splash.
const logoName = "s e n g u"
