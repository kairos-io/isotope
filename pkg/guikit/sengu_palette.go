package guikit

// Sengu's palette (theme/palette.toml), night and day, for the tools that
// follow the desktop's dark or light mode where there is no COSMIC theme to
// read. tools/gen-theme.py writes the values; edit the palette, not this file.

// senguRoles is the palette roles a tool draws with.
type senguRoles struct {
	crust, base, surface, overlay, border, muted, dim, subtext, text uint32
	accent, success, warning, error, on_accent                       uint32
}

var senguNight = senguRoles{
	crust:     0x0d0c0a,
	base:      0x14120f,
	surface:   0x1c1a16,
	overlay:   0x29261f,
	border:    0x3a362d,
	muted:     0x5d574b,
	dim:       0x958d7d,
	subtext:   0xcfc6b4,
	text:      0xefe6d4,
	accent:    0xe6d7b9,
	success:   0x4dbf95,
	warning:   0xf0883a,
	error:     0xff7672,
	on_accent: 0x14120f,
}

var senguDay = senguRoles{
	crust:     0xded5c1,
	base:      0xf3ede0,
	surface:   0xfbf8f1,
	overlay:   0xe9e1d0,
	border:    0xcdc3ae,
	muted:     0x7c7465,
	dim:       0x665f52,
	subtext:   0x4d473c,
	text:      0x191915,
	accent:    0x3d362a,
	success:   0x12735f,
	warning:   0x8a3200,
	error:     0xad1548,
	on_accent: 0xfbf8f1,
}
