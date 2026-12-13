package main

import "encoding/binary"

// selectICOFrame parses a standard Windows .ico container and returns the raw
// payload bytes (typically PNG or DIB) for the best frame matching targetSize.
// It prefers the smallest frame whose width is >= targetSize, falling back to
// the largest available frame if all frames are smaller.
func selectICOFrame(ico []byte, targetSize int) (frame []byte, width int, height int, ok bool) {
	if len(ico) < 6 {
		return nil, 0, 0, false
	}
	reserved := binary.LittleEndian.Uint16(ico[0:2])
	imgType := binary.LittleEndian.Uint16(ico[2:4])
	count := int(binary.LittleEndian.Uint16(ico[4:6]))
	if reserved != 0 || imgType != 1 || count <= 0 {
		return nil, 0, 0, false
	}
	if len(ico) < 6+count*16 {
		return nil, 0, 0, false
	}

	if targetSize <= 0 {
		targetSize = 16
	}

	type candidate struct {
		w, h   int
		offset uint32
		size   uint32
	}

	var bestGE *candidate
	var bestMax *candidate

	for i := 0; i < count; i++ {
		entry := ico[6+i*16 : 6+(i+1)*16]
		w := int(entry[0])
		if w == 0 {
			w = 256
		}
		h := int(entry[1])
		if h == 0 {
			h = 256
		}
		size := binary.LittleEndian.Uint32(entry[8:12])
		offset := binary.LittleEndian.Uint32(entry[12:16])
		if size == 0 || uint64(offset)+uint64(size) > uint64(len(ico)) {
			continue
		}
		c := candidate{w: w, h: h, offset: offset, size: size}
		if bestMax == nil || c.w > bestMax.w {
			cc := c
			bestMax = &cc
		}
		if c.w >= targetSize {
			if bestGE == nil || c.w < bestGE.w {
				cc := c
				bestGE = &cc
			}
		}
	}

	chosen := bestGE
	if chosen == nil {
		chosen = bestMax
	}
	if chosen == nil {
		return nil, 0, 0, false
	}
	return ico[chosen.offset : chosen.offset+chosen.size], chosen.w, chosen.h, true
}
