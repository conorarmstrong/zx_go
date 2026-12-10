// Package sprite implements the Spectrum Next's hardware-sprite engine:
// 128 sprite slots, 16x16 patterns in 4bpp or 8bpp, mirror/rotate/scale
// 1-8x, anchor groups (composite + unified) and collision detection
// (status in port 0x303B). The per-line clock budget is modelled: a line that
// runs out of time drops the remaining sprites and raises the max-per-line
// flag.
package sprite
