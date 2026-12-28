package emf

import (
	"bytes"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"unicode/utf16"
)

// parsePlusObject decodes one EMF+ object payload (the ObjectData field of an
// EmfPlusObject record) according to its ObjectType.
func parsePlusObject(data []byte, typ int) (plusObject, bool) {
	return parsePlusObjectLimits(data, typ, DefaultLimits())
}

func plusPointLimit(lim Limits) int {
	return lim.normalized().MaxPoints
}

func plusStringLimit(lim Limits) int {
	return lim.normalized().MaxStringLen
}

func plusImageLimits(lim Limits) (pixels int64, bytes int) {
	n := lim.normalized()
	return n.MaxImagePixels, n.MaxImageBytes
}

func parsePlusObjectLimits(data []byte, typ int, lim Limits) (plusObject, bool) {
	lim = lim.normalized()
	obj := plusObject{kind: typ}
	if len(data) < 4 {
		return obj, false
	}
	switch typ {
	case plusObjBrush:
		b, _, ok := parsePlusBrushLimits(data, 0, lim)
		if !ok {
			return obj, false
		}
		obj.brush = &b
	case plusObjPen:
		p, _, ok := parsePlusPenLimits(data, 0, lim)
		if !ok {
			return obj, false
		}
		obj.pen = &p
	case plusObjPath:
		p, _, ok := parsePlusPathLimits(data, 0, len(data), lim)
		if !ok {
			return obj, false
		}
		obj.path = p
	case plusObjRegion:
		r, _, ok := parsePlusRegionLimits(data, 0, len(data), lim)
		if !ok {
			return obj, false
		}
		obj.region = r
	case plusObjImage:
		im, _, ok := parsePlusImageLimits(data, 0, len(data), lim)
		if !ok {
			return obj, false
		}
		obj.image = &im
	case plusObjFont:
		f, _, ok := parsePlusFontLimits(data, 0, len(data), lim)
		if !ok {
			return obj, false
		}
		obj.font = &f
	case plusObjStringFormat:
		f, _, ok := parsePlusStringFormatLimits(data, 0, len(data), lim)
		if !ok {
			return obj, false
		}
		obj.fmt = &f
	case plusObjImageAttrs:
		a, _, ok := parsePlusImageAttrs(data, 0)
		if !ok {
			return obj, false
		}
		obj.imgAttr = &a
	case plusObjCustomLineCap:
		c, _, ok := parsePlusCustomCapLimits(data, 0, len(data), lim)
		if !ok {
			return obj, false
		}
		obj.cap = c
	default:
		return obj, false
	}
	return obj, true
}

// parsePlusBrush decodes an EmfPlusBrush starting at o.
func parsePlusBrush(b []byte, o int) (plusBrush, int, bool) {
	return parsePlusBrushLimits(b, o, DefaultLimits())
}

func parsePlusBrushLimits(b []byte, o int, lim Limits) (plusBrush, int, bool) {
	var br plusBrush
	maxPts := plusPointLimit(lim)
	if o+8 > len(b) {
		return br, o, false
	}
	// Version (4) is ignored; Type (4) selects the brush kind.
	br.kind = int(pU32(b, o+4))
	o += 8
	switch br.kind {
	case plusBrushSolid:
		if o+4 > len(b) {
			return br, o, false
		}
		br.solid = pColor(b, o)
		o += 4
	case plusBrushHatch:
		if o+12 > len(b) {
			return br, o, false
		}
		br.hatchStyle = int(pU32(b, o))
		br.hatchFg = pColor(b, o+4)
		br.hatchBg = pColor(b, o+8)
		o += 12
	case plusBrushTexture:
		if o+8 > len(b) {
			return br, o, false
		}
		flags := pU32(b, o)
		br.wrapMode = int(pU32(b, o+4))
		if flags&^uint32(plusTextureBrushDataMask) != 0 ||
			br.wrapMode < plusWrapModeTile || br.wrapMode > plusWrapModeClamp {
			return br, o, false
		}
		br.noTransform = flags&plusBrushDataNoTransform != 0
		o += 8
		if flags&plusBrushDataTransform != 0 {
			if o+24 > len(b) {
				return br, o, false
			}
			br.matrix = pMatrix(b, o)
			br.hasMatrix = true
			o += 24
		}
		im, no, ok := parsePlusImageLimits(b, o, len(b), lim)
		if !ok {
			return br, o, false
		}
		br.image = &im
		o = no
	case plusBrushPathGradient:
		if o+24 > len(b) {
			return br, o, false
		}
		flags := pU32(b, o)
		br.wrapMode = int(pU32(b, o+4))
		if flags&^uint32(plusPathGradientDataMask) != 0 ||
			flags&plusBrushDataPreset != 0 && flags&plusBrushDataBlendH != 0 ||
			br.wrapMode < plusWrapModeTile || br.wrapMode > plusWrapModeClamp {
			return br, o, false
		}
		br.centerCol = pColor(b, o+8)
		br.centerPt = pPointF(b, o+12)
		nSur := int(pU32(b, o+20))
		if nSur < 0 || nSur > maxPts || uint64(o)+24+uint64(nSur)*4 > uint64(len(b)) {
			return br, o, false
		}
		o += 24
		if nSur > 0 {
			br.surround = make([]color.RGBA, nSur)
			for i := 0; i < nSur; i++ {
				br.surround[i] = pColor(b, o+i*4)
			}
		}
		o += nSur * 4
		if flags&plusBrushDataPath != 0 {
			if o+4 > len(b) {
				return br, o, false
			}
			sz := int(pU32(b, o))
			o += 4
			if sz < 0 || o+sz > len(b) {
				return br, o, false
			}
			p, no, ok := parsePlusPathLimits(b, o, o+sz, lim)
			if !ok {
				return br, o, false
			}
			br.boundaryPath = p
			o = no
		} else {
			if o+4 > len(b) {
				return br, o, false
			}
			n := int(pU32(b, o))
			o += 4
			if n < 0 || n > maxPts || uint64(o)+uint64(n)*8 > uint64(len(b)) {
				return br, o, false
			}
			br.boundaryPts = make([]plusPt, n)
			for i := 0; i < n; i++ {
				br.boundaryPts[i] = pPointF(b, o+i*8)
			}
			o += n * 8
		}
		if flags&plusBrushDataTransform != 0 {
			if o+24 > len(b) {
				return br, o, false
			}
			br.matrix = pMatrix(b, o)
			br.hasMatrix = true
			o += 24
		}
		if flags&plusBrushDataPreset != 0 {
			if o+4 > len(b) {
				return br, o, false
			}
			n := int(pU32(b, o))
			o += 4
			if n < 0 || n > maxPts || uint64(o)+uint64(n)*8 > uint64(len(b)) {
				return br, o, false
			}
			br.blendPos = make([]float64, n)
			br.presetCols = make([]color.RGBA, n)
			for i := 0; i < n; i++ {
				br.blendPos[i] = pF32(b, o+i*4)
				if !validPlusBlendValue(br.blendPos[i]) {
					return br, o, false
				}
				br.presetCols[i] = pColor(b, o+n*4+i*4)
			}
			o += n * 8
		} else if flags&plusBrushDataBlendH != 0 {
			pos, fac, no, ok := parsePlusBlendFactorsLimits(b, o, lim)
			if !ok {
				return br, o, false
			}
			br.blendPos, br.blendFac, o = pos, fac, no
		}
		if flags&plusBrushDataFocus != 0 {
			if o+12 > len(b) {
				return br, o, false
			}
			if pU32(b, o) != 2 {
				return br, o, false
			}
			br.focusX = pF32(b, o+4)
			br.focusY = pF32(b, o+8)
			if !(br.focusX > 0 && br.focusX < 1 && br.focusY > 0 && br.focusY < 1) {
				return br, o, false
			}
			o += 12
		}
	case plusBrushLinearGradient:
		if o+40 > len(b) {
			return br, o, false
		}
		flags := pU32(b, o)
		br.wrapMode = int(pU32(b, o+4))
		if flags&^uint32(plusLinearGradientDataMask) != 0 ||
			flags&plusBrushDataPreset != 0 && flags&(plusBrushDataBlendH|plusBrushDataBlendV) != 0 ||
			br.wrapMode < plusWrapModeTile || br.wrapMode > plusWrapModeClamp {
			return br, o, false
		}
		br.rect = pRectF(b, o+8)
		br.startCol = pColor(b, o+24)
		br.endCol = pColor(b, o+28)
		o += 40
		if flags&plusBrushDataTransform != 0 {
			if o+24 > len(b) {
				return br, o, false
			}
			br.matrix = pMatrix(b, o)
			br.hasMatrix = true
			o += 24
		}
		if flags&plusBrushDataPreset != 0 {
			if o+4 > len(b) {
				return br, o, false
			}
			n := int(pU32(b, o))
			o += 4
			if n < 0 || n > maxPts || uint64(o)+uint64(n)*8 > uint64(len(b)) {
				return br, o, false
			}
			br.blendPos = make([]float64, n)
			br.presetCols = make([]color.RGBA, n)
			for i := 0; i < n; i++ {
				br.blendPos[i] = pF32(b, o+i*4)
				if !validPlusBlendValue(br.blendPos[i]) {
					return br, o, false
				}
				br.presetCols[i] = pColor(b, o+n*4+i*4)
			}
			o += n * 8
		} else if flags&(plusBrushDataBlendH|plusBrushDataBlendV) != 0 {
			if flags&plusBrushDataBlendV != 0 {
				pos, fac, no, ok := parsePlusBlendFactorsLimits(b, o, lim)
				if !ok {
					return br, o, false
				}
				br.blendPosV, br.blendFacV, o = pos, fac, no
			}
			if flags&plusBrushDataBlendH != 0 {
				pos, fac, no, ok := parsePlusBlendFactorsLimits(b, o, lim)
				if !ok {
					return br, o, false
				}
				br.blendPos, br.blendFac, o = pos, fac, no
			}
		}
	default:
		return br, o, false
	}
	return br, o, true
}

func parsePlusBlendFactors(b []byte, o int) ([]float64, []float64, int, bool) {
	return parsePlusBlendFactorsLimits(b, o, DefaultLimits())
}

func parsePlusBlendFactorsLimits(b []byte, o int, lim Limits) ([]float64, []float64, int, bool) {
	if o+4 > len(b) {
		return nil, nil, o, false
	}
	n := int(pU32(b, o))
	o += 4
	if n < 2 || n > plusPointLimit(lim) || uint64(o)+uint64(n)*8 > uint64(len(b)) {
		return nil, nil, o, false
	}
	pos := make([]float64, n)
	fac := make([]float64, n)
	for i := 0; i < n; i++ {
		pos[i] = pF32(b, o+i*4)
		fac[i] = pF32(b, o+n*4+i*4)
		if !validPlusBlendValue(pos[i]) || !validPlusBlendValue(fac[i]) {
			return nil, nil, o, false
		}
	}
	if pos[0] != 0 || pos[n-1] != 1 {
		return nil, nil, o, false
	}
	return pos, fac, o + n*8, true
}

func validPlusBlendValue(v float64) bool {
	return v >= 0 && v <= 1
}

func validPlusLineCap(v int) bool {
	switch v {
	case plusCapFlat, plusCapSquare, plusCapRound, plusCapTriangle,
		plusCapNoAnchor, plusCapSquareAnchor, plusCapRoundAnchor,
		plusCapDiamondAnchor, plusCapArrowAnchor, plusCapAnchorMask, plusCapCustom:
		return true
	default:
		return false
	}
}

// parsePlusPen decodes an EmfPlusPen starting at o.
func parsePlusPen(b []byte, o int) (plusPen, int, bool) {
	return parsePlusPenLimits(b, o, DefaultLimits())
}

func parsePlusPenLimits(b []byte, o int, lim Limits) (plusPen, int, bool) {
	var p plusPen
	maxPts := plusPointLimit(lim)
	if o+20 > len(b) {
		return p, o, false
	}
	flags := pU32(b, o+8)
	if pU32(b, o+4) != 0 || flags&^uint32(plusPenDataMask) != 0 {
		return p, o, false
	}
	p.unit = int(pU32(b, o+12))
	if p.unit < plusUnitWorld || p.unit > plusUnitMillimeter {
		return p, o, false
	}
	p.width = pF32(b, o+16)
	o += 20
	if flags&plusPenDataTransform != 0 {
		if o+24 > len(b) {
			return p, o, false
		}
		p.matrix = pMatrix(b, o)
		p.hasMatrix = true
		o += 24
	}
	readU32 := func() (int, bool) {
		if o+4 > len(b) {
			return 0, false
		}
		v := int(pU32(b, o))
		o += 4
		return v, true
	}
	readF32 := func() (float64, bool) {
		if o+4 > len(b) {
			return 0, false
		}
		v := pF32(b, o)
		o += 4
		return v, true
	}
	if flags&plusPenDataStartCap != 0 {
		v, ok := readU32()
		if !ok {
			return p, o, false
		}
		if !validPlusLineCap(v) {
			return p, o, false
		}
		p.startCap = v
	}
	if flags&plusPenDataEndCap != 0 {
		v, ok := readU32()
		if !ok {
			return p, o, false
		}
		if !validPlusLineCap(v) {
			return p, o, false
		}
		p.endCap = v
	}
	if flags&plusPenDataJoin != 0 {
		v, ok := readU32()
		if !ok || v < plusJoinMiter || v > plusJoinMiterClipped {
			return p, o, false
		}
		p.join = v
	}
	if flags&plusPenDataMiterLimit != 0 {
		v, ok := readF32()
		if !ok {
			return p, o, false
		}
		p.miterLimit = v
	}
	if flags&plusPenDataLineStyle != 0 {
		v, ok := readU32()
		if !ok || v < plusLineStyleSolid || v > plusLineStyleCustom {
			return p, o, false
		}
		p.lineStyle = v
	}
	if flags&plusPenDataDashedCap != 0 {
		v, ok := readU32()
		if !ok || v != plusDashedCapFlat && v != plusDashedCapRound && v != plusDashedCapTriangle {
			return p, o, false
		}
		p.dashCap = v
	}
	if flags&plusPenDataDashOffset != 0 {
		v, ok := readF32()
		if !ok {
			return p, o, false
		}
		p.dashOffset = v
	}
	if flags&plusPenDataDashLine != 0 {
		n, ok := readU32()
		if !ok || n < 0 || n > maxPts || uint64(o)+uint64(n)*4 > uint64(len(b)) {
			return p, o, false
		}
		p.dash = make([]float64, n)
		for i := 0; i < n; i++ {
			p.dash[i] = pF32(b, o+i*4)
		}
		o += n * 4
	}
	if flags&plusPenDataAlignment != 0 {
		v, ok := readU32()
		if !ok || v < plusPenAlignmentCenter || v > plusPenAlignmentRight {
			return p, o, false
		}
		p.alignment = v
	}
	if flags&plusPenDataCompoundLine != 0 {
		n, ok := readU32()
		if !ok || n < 0 || n > maxPts || uint64(o)+uint64(n)*4 > uint64(len(b)) {
			return p, o, false
		}
		p.compound = make([]float64, n)
		last := float64(-1)
		for i := 0; i < n; i++ {
			v := pF32(b, o+i*4)
			if !(v >= 0 && v <= 1) || i > 0 && v <= last {
				return p, o, false
			}
			p.compound[i] = v
			last = v
		}
		o += n * 4
	}
	if flags&plusPenDataCustomStart != 0 {
		if o+4 > len(b) {
			return p, o, false
		}
		sz := int(pU32(b, o))
		o += 4
		if sz < 0 || o+sz > len(b) {
			return p, o, false
		}
		c, no, ok := parsePlusCustomCapLimits(b, o, o+sz, lim)
		if !ok {
			return p, o, false
		}
		p.customStart = c
		o = no
	}
	if flags&plusPenDataCustomEnd != 0 {
		if o+4 > len(b) {
			return p, o, false
		}
		sz := int(pU32(b, o))
		o += 4
		if sz < 0 || o+sz > len(b) {
			return p, o, false
		}
		c, no, ok := parsePlusCustomCapLimits(b, o, o+sz, lim)
		if !ok {
			return p, o, false
		}
		p.customEnd = c
		o = no
	}
	if o+8 > len(b) {
		return p, o, false
	}
	br, no, ok := parsePlusBrushLimits(b, o, lim)
	if !ok {
		return p, o, false
	}
	p.brush = br
	o = no
	return p, o, true
}

// parsePlusPath decodes an EmfPlusPath within b[o:end].
func parsePlusPath(b []byte, o, end int) (*plusPath, int, bool) {
	return parsePlusPathLimits(b, o, end, DefaultLimits())
}

func parsePlusPathLimits(b []byte, o, end int, lim Limits) (*plusPath, int, bool) {
	if end > len(b) {
		end = len(b)
	}
	if o+12 > end {
		return nil, o, false
	}
	ver := pU32(b, o)
	count := int(pU32(b, o+4))
	flags := pU32(b, o+8)
	if count < 0 || count > plusPointLimit(lim) {
		return nil, o, false
	}
	o += 12
	path := &plusPath{}
	if flags&plusPathFlagR != 0 {
		pts, no := pPathPointsR(b[:end], o, count)
		if len(pts) < count {
			return nil, o, false
		}
		ptsNo := no
		types := pPathPointTypes(b[:end], ptsNo, count, true)
		if len(types) < count {
			return nil, o, false
		}
		// RLE types end 4-byte aligned.
		no = (ptsNo + len(types) + 3) &^ 3
		path.pts = make([]plusPathPoint, count)
		for i := 0; i < count; i++ {
			path.pts[i] = plusPathPoint{P: pts[i], Type: types[i]}
		}
		return path, no, true
	}
	// Version 1 paths always carry 16-bit absolute points; version 2 selects
	// 32-bit float points when C is clear.
	// GraphicsVersion1 (low nibble 1) always carries 16-bit absolute points;
	// GraphicsVersion1_1 selects 32-bit floats when the C flag is clear.
	pointFlags := uint16(0)
	if ver&0xFFF == 1 || flags&plusPathFlagC != 0 {
		pointFlags = plusFlagC
	}
	pts, no := pPoints(b[:end], o, count, pointFlags)
	if len(pts) < count {
		return nil, o, false
	}
	types := pPathPointTypes(b[:end], no, count, false)
	if len(types) < count {
		return nil, o, false
	}
	no = (no + count + 3) &^ 3
	path.pts = make([]plusPathPoint, count)
	for i := 0; i < count; i++ {
		path.pts[i] = plusPathPoint{P: pts[i], Type: types[i]}
	}
	return path, no, true
}

// parsePlusRegion decodes an EmfPlusRegion within b[o:end].
func parsePlusRegion(b []byte, o, end int) (*plusRegionNode, int, bool) {
	return parsePlusRegionLimits(b, o, end, DefaultLimits())
}

func parsePlusRegionLimits(b []byte, o, end int, lim Limits) (*plusRegionNode, int, bool) {
	if end > len(b) {
		end = len(b)
	}
	if o+8 > end {
		return nil, o, false
	}
	count := int(pU32(b, o+4))
	if count < 0 || count > plusPointLimit(lim) {
		return nil, o, false
	}
	o += 8
	remaining := count + 1
	node, no, ok := parsePlusRegionNodeLimits(b[:end], o, &remaining, 0, lim)
	if !ok || remaining != 0 {
		return nil, o, false
	}
	return node, no, true
}

const plusRegionMaxDepth = 64

// parsePlusRegionNode is retained for direct callers; see parsePlusRegionNodeLimits.
func parsePlusRegionNode(b []byte, o int, remaining *int) (*plusRegionNode, int, bool) {
	return parsePlusRegionNodeLimits(b, o, remaining, 0, DefaultLimits())
}

func parsePlusRegionNodeLimits(b []byte, o int, remaining *int, depth int, lim Limits) (*plusRegionNode, int, bool) {
	if *remaining <= 0 || o+4 > len(b) || depth > plusRegionMaxDepth {
		return nil, o, false
	}
	*remaining--
	typ := pU32(b, o)
	o += 4
	n := &plusRegionNode{Type: typ}
	switch typ {
	case plusRegionAnd, plusRegionOr, plusRegionXor, plusRegionExclude, plusRegionComplement:
		l, no, ok := parsePlusRegionNodeLimits(b, o, remaining, depth+1, lim)
		if !ok {
			return nil, o, false
		}
		r, no2, ok := parsePlusRegionNodeLimits(b, no, remaining, depth+1, lim)
		if !ok {
			return nil, o, false
		}
		n.Left, n.Right = l, r
		return n, no2, true
	case plusRegionRect:
		if o+16 > len(b) {
			return nil, o, false
		}
		n.Rect = pRectF(b, o)
		return n, o + 16, true
	case plusRegionPath:
		if o+4 > len(b) {
			return nil, o, false
		}
		sz := int(pU32(b, o))
		o += 4
		if sz <= 0 || o+sz > len(b) {
			return nil, o, false
		}
		p, no, ok := parsePlusPathLimits(b, o, o+sz, lim)
		if !ok {
			return nil, o, false
		}
		n.Path = p
		return n, no, true
	case plusRegionEmpty, plusRegionInfinite:
		return n, o, true
	default:
		return nil, o, false
	}
}

// parsePlusImage decodes an EmfPlusImage within b[o:end].
func parsePlusImage(b []byte, o, end int) (plusImage, int, bool) {
	return parsePlusImageLimits(b, o, end, DefaultLimits())
}

func parsePlusImageLimits(b []byte, o, end int, lim Limits) (plusImage, int, bool) {
	var im plusImage
	if end > len(b) {
		end = len(b)
	}
	if o < 0 || end < o || o+8 > end {
		return im, o, false
	}
	maxPixels, maxBytes := plusImageLimits(lim)
	typ := pU32(b, o+4)
	o += 8
	switch typ {
	case plusImageDataBitmap:
		if o+20 > end {
			return im, o, false
		}
		im.isBitmap = true
		im.width = int(pI32(b, o))
		im.height = int(pI32(b, o+4))
		im.stride = int(pI32(b, o+8))
		im.pixelFormat = pU32(b, o+12)
		im.bitmapType = int(pU32(b, o+16))
		o += 20
		switch im.bitmapType {
		case plusBitmapDataCompressed:
			raw := b[o:end]
			if len(raw) > maxBytes {
				return im, o, false
			}
			cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
			if err != nil {
				return im, end, false
			}
			if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 1<<16 || cfg.Height > 1<<16 ||
				uint64(cfg.Width)*uint64(cfg.Height) > uint64(maxPixels) {
				return im, end, false
			}
			img, _, err := image.Decode(bytes.NewReader(raw))
			if err != nil {
				return im, end, false
			}
			im.img = img
			im.width = img.Bounds().Dx()
			im.height = img.Bounds().Dy()
			return im, end, true
		case plusBitmapDataPixel:
		default:
			return im, o, false
		}
		if im.width <= 0 || im.height <= 0 || im.width > 1<<16 || im.height > 1<<16 {
			return im, o, false
		}
		if uint64(im.width)*uint64(im.height) > uint64(maxPixels) {
			return im, o, false
		}
		// Pixel data: optional palette when the I (indexed) flag is set.
		var pal color.Palette
		// Bit 16 is the I flag: pixel values are palette indexes.
		if im.pixelFormat&0x10000 != 0 {
			if o+8 > end {
				return im, o, false
			}
			style := pU32(b, o)
			if style&^uint32(plusPaletteStyleMask) != 0 {
				return im, o, false
			}
			cntPos := o + 4
			n := int(pU32(b, cntPos))
			if n < 0 || n > 256 {
				return im, o, false
			}
			o += 8
			if o+n*4 > end {
				return im, o, false
			}
			pal = make(color.Palette, n)
			for i := 0; i < n; i++ {
				pal[i] = pARGB(pU32(b, o+i*4))
			}
			o += n * 4
		}
		img, no, ok := decodePlusBitmapLimits(b, o, end, im.width, im.height, im.stride, im.pixelFormat, pal, lim)
		if !ok {
			return im, o, false
		}
		im.img = img
		return im, no, true
	case plusImageDataMetafile:
		if o+8 > end {
			return im, o, false
		}
		im.isMeta = true
		im.metaType = int(pU32(b, o))
		if im.metaType < plusMetafileDataWmf || im.metaType > plusMetafileDataEmfPlusDual {
			return im, o, false
		}
		sz := int(pU32(b, o+4))
		o += 8
		if sz < 0 || sz > end-o {
			return im, o, false
		}
		if sz > maxBytes {
			return im, o, false
		}
		im.metaData = append([]byte(nil), b[o:o+sz]...)
		im.width = 1
		im.height = 1
		return im, o + sz, true
	default:
		return im, o, false
	}
}

// decodePlusBitmap converts raw EMF+ bitmap pixel data into an image.
func decodePlusBitmap(b []byte, o, end, width, height, stride int, pf uint32, pal color.Palette) (image.Image, int, bool) {
	return decodePlusBitmapLimits(b, o, end, width, height, stride, pf, pal, DefaultLimits())
}

func decodePlusBitmapLimits(b []byte, o, end, width, height, stride int, pf uint32, pal color.Palette, lim Limits) (image.Image, int, bool) {
	if o < 0 || end < o || end > len(b) {
		return nil, o, false
	}
	bpp := int((pf >> 8) & 0xFF)
	if bpp == 0 {
		return nil, o, false
	}
	if width <= 0 || height <= 0 {
		return nil, o, false
	}
	maxPixels, maxBytes := plusImageLimits(lim)
	if uint64(width) > uint64(maxPixels)/uint64(height) {
		return nil, o, false
	}
	if uint64(width) > (^uint64(0)-31)/uint64(bpp) {
		return nil, o, false
	}
	rowBits := uint64(width) * uint64(bpp)
	minStride := (rowBits + 31) / 32 * 4
	stride64 := int64(stride)
	if stride64 == -1<<63 {
		return nil, o, false
	}
	if stride64 < 0 {
		stride64 = -stride64
	}
	if stride64 == 0 {
		stride64 = int64(minStride)
	} else if stride64%4 != 0 || uint64(stride64) < minStride {
		return nil, o, false
	}
	if stride64 > int64(maxBytes) {
		return nil, o, false
	}
	stride = int(stride64)
	if uint64(height) > uint64(maxBytes)/uint64(stride) {
		return nil, o, false
	}
	need64 := uint64(stride) * uint64(height)
	if need64 > uint64(end-o) {
		return nil, o, false
	}
	need := int(need64)
	src := b[o : o+need]
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	// PixelFormat bit 19 is the P (premultiplied alpha) flag.
	isPArgb := pf&0x80000 != 0
	isIndexed := pf&0x10000 != 0
	if isIndexed && len(pal) == 0 {
		pal = defaultPlusPalette(bpp)
	}
	for y := 0; y < height; y++ {
		row := src[y*stride:]
		for x := 0; x < width; x++ {
			var c color.RGBA
			a := uint8(255)
			switch bpp {
			case 1:
				idx := int((row[x/8] >> uint(7-x%8)) & 1)
				c = paletteColor(pal, idx)
			case 4:
				bb := row[x/2]
				idx := int(bb >> 4)
				if x%2 == 1 {
					idx = int(bb & 0x0F)
				}
				c = paletteColor(pal, idx)
			case 8:
				c = paletteColor(pal, int(row[x]))
			case 16:
				if pf == plusPixel16bppGray {
					v := row[x*2]
					c = color.RGBA{v, v, v, 255}
				} else {
					v := uint16(row[x*2]) | uint16(row[x*2+1])<<8
					if pf == plusPixel16bppARGB1555 {
						r := uint8(uint32((v>>10)&0x1F) * 255 / 31)
						g := uint8(uint32((v>>5)&0x1F) * 255 / 31)
						bl := uint8(uint32(v&0x1F) * 255 / 31)
						if v&0x8000 != 0 {
							a = 255
						} else {
							a = 0
						}
						c = color.RGBA{r, g, bl, a}
					} else {
						// RGB555 (or RGB565).
						var r, g, bl uint8
						if pf == plusPixel16bppRGB565 {
							r = uint8(uint32((v>>11)&0x1F) * 255 / 31)
							g = uint8(uint32((v>>5)&0x3F) * 255 / 63)
							bl = uint8(uint32(v&0x1F) * 255 / 31)
						} else {
							r = uint8(uint32((v>>10)&0x1F) * 255 / 31)
							g = uint8(uint32((v>>5)&0x1F) * 255 / 31)
							bl = uint8(uint32(v&0x1F) * 255 / 31)
						}
						c = color.RGBA{r, g, bl, 255}
					}
				}
			case 24:
				c = color.RGBA{row[x*3+2], row[x*3+1], row[x*3], 255}
			case 32:
				c = color.RGBA{row[x*4+2], row[x*4+1], row[x*4], row[x*4+3]}
				if isPArgb && c.A != 0 {
					// Premultiplied alpha: keep as-is (RGBA is straight).
					src := color.RGBA{c.R, c.G, c.B, c.A}
					r, g, bl := unpremultiply(src)
					c = color.RGBA{r, g, bl, c.A}
				}
			case 48:
				// 16 bits per channel, B/G/R in memory order; use the high byte.
				c = color.RGBA{row[x*6+5], row[x*6+3], row[x*6+1], 255}
			case 64:
				// 16 bits per channel, B/G/R/A in memory order; use the high byte.
				c = color.RGBA{row[x*8+5], row[x*8+3], row[x*8+1], row[x*8+7]}
				if isPArgb && c.A != 0 {
					r, g, bl := unpremultiply(c)
					c = color.RGBA{r, g, bl, c.A}
				}
			default:
				return nil, o, false
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img, o + need, true
}

// defaultPlusPalette returns the GDI+ default palette for indexed formats.
func defaultPlusPalette(bpp int) color.Palette {
	switch bpp {
	case 1:
		return color.Palette{color.RGBA{0, 0, 0, 255}, color.RGBA{255, 255, 255, 255}}
	case 4:
		pal := make(color.Palette, 16)
		for i := range pal {
			v := uint8(i * 17)
			pal[i] = color.RGBA{v, v, v, 255}
		}
		return pal
	case 8:
		pal := make(color.Palette, 256)
		for i := range pal {
			pal[i] = color.RGBA{uint8(i), uint8(i), uint8(i), 255}
		}
		return pal
	}
	return nil
}

func paletteColor(pal color.Palette, idx int) color.RGBA {
	if idx >= 0 && idx < len(pal) {
		c := pal[idx]
		r, g, b, a := c.RGBA()
		return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
	}
	return color.RGBA{0, 0, 0, 255}
}

func unpremultiply(c color.RGBA) (uint8, uint8, uint8) {
	if c.A == 0 {
		return 0, 0, 0
	}
	if c.A == 255 {
		return c.R, c.G, c.B
	}
	r := uint32(c.R) * 255 / uint32(c.A)
	g := uint32(c.G) * 255 / uint32(c.A)
	b := uint32(c.B) * 255 / uint32(c.A)
	if r > 255 {
		r = 255
	}
	if g > 255 {
		g = 255
	}
	if b > 255 {
		b = 255
	}
	return uint8(r), uint8(g), uint8(b)
}

// parsePlusFont decodes an EmfPlusFont within b[o:end].
func parsePlusFont(b []byte, o, end int) (plusFont, int, bool) {
	return parsePlusFontLimits(b, o, end, DefaultLimits())
}

func parsePlusFontLimits(b []byte, o, end int, lim Limits) (plusFont, int, bool) {
	var f plusFont
	if end > len(b) {
		end = len(b)
	}
	if o+24 > end {
		return f, o, false
	}
	f.emSize = pF32(b, o+4)
	f.unit = int(pU32(b, o+8))
	f.style = int(pU32(b, o+12))
	length := int(pU32(b, o+20))
	maxLen := plusStringLimit(lim)
	if maxLen > 1<<16 {
		maxLen = 1 << 16
	}
	if length < 0 || length > maxLen || uint64(o)+24+uint64(length)*2 > uint64(end) {
		return f, o, false
	}
	u := make([]uint16, length)
	for i := 0; i < length; i++ {
		u[i] = pU16(b, o+24+i*2)
	}
	f.family = string(utf16.Decode(u))
	no := o + 24 + length*2
	no = (no + 3) &^ 3
	return f, no, true
}

// parsePlusStringFormat decodes an EmfPlusStringFormat within b[o:end].
func parsePlusStringFormat(b []byte, o, end int) (plusStringFormat, int, bool) {
	return parsePlusStringFormatLimits(b, o, end, DefaultLimits())
}

func parsePlusStringFormatLimits(b []byte, o, end int, lim Limits) (plusStringFormat, int, bool) {
	var f plusStringFormat
	if end > len(b) {
		end = len(b)
	}
	if o+60 > end {
		return f, o, false
	}
	f.flags = int(pU32(b, o+4))
	f.language = int(pU32(b, o+8))
	f.align = int(pU32(b, o+12))
	f.lineAlign = int(pU32(b, o+16))
	f.digitSub = int(pU32(b, o+20))
	f.digitLang = int(pU32(b, o+24))
	f.tabOffset = pF32(b, o+28)
	f.hotkey = int(pU32(b, o+32))
	f.leading = pF32(b, o+36)
	f.trailing = pF32(b, o+40)
	f.tracking = pF32(b, o+44)
	f.trimming = int(pU32(b, o+48))
	nTab := int(pU32(b, o+52))
	nRange := int(pU32(b, o+56))
	o += 60
	maxN := plusPointLimit(lim)
	if maxN > 1<<16 {
		maxN = 1 << 16
	}
	if nTab < 0 || nRange < 0 || nTab > maxN || nRange > maxN || uint64(o)+uint64(nTab)*4+uint64(nRange)*8 > uint64(end) {
		return f, o, false
	}
	f.tabStops = make([]float64, nTab)
	for i := 0; i < nTab; i++ {
		f.tabStops[i] = pF32(b, o+i*4)
	}
	o += nTab * 4
	f.ranges = make([]plusCharRange, nRange)
	for i := 0; i < nRange; i++ {
		f.ranges[i] = plusCharRange{first: pI32(b, o+i*8), length: pI32(b, o+i*8+4)}
	}
	o += nRange * 8
	return f, o, true
}

// parsePlusImageAttrs decodes an EmfPlusImageAttributes (24 bytes).
func parsePlusImageAttrs(b []byte, o int) (plusImageAttrs, int, bool) {
	var a plusImageAttrs
	if o+24 > len(b) {
		return a, o, false
	}
	a.wrapMode = int(pU32(b, o+8))
	a.clampColor = pColor(b, o+12)
	a.objectClamp = int(pU32(b, o+16))
	return a, o + 24, true
}

// parsePlusCustomCap decodes an EmfPlusCustomLineCap within b[o:end].
func parsePlusCustomCap(b []byte, o, end int) (*plusCustomCap, int, bool) {
	return parsePlusCustomCapLimits(b, o, end, DefaultLimits())
}

func parsePlusCustomCapLimits(b []byte, o, end int, lim Limits) (*plusCustomCap, int, bool) {
	if end > len(b) {
		end = len(b)
	}
	if o+8 > end {
		return nil, o, false
	}
	c := &plusCustomCap{}
	c.capType = int(pU32(b, o+4))
	o += 8
	switch c.capType {
	case 0: // AdjustableArrowCap
		if o+60 > end {
			return nil, o, false
		}
		c.width = pF32(b, o)
		c.height = pF32(b, o+4)
		c.middleInset = pF32(b, o+8)
		c.fillState = int(pU32(b, o+12))
		c.lineStartCap = int(pU32(b, o+16))
		c.lineEndCap = int(pU32(b, o+20))
		c.lineJoin = int(pU32(b, o+24))
		c.lineMiterLimit = pF32(b, o+28)
		c.widthScale = pF32(b, o+32)
		c.fillHotSpot = pPointF(b, o+36)
		c.lineHotSpot = pPointF(b, o+44)
		return c, o + 60, true
	case 1: // CustomLineCap
		if o+48 > end {
			return nil, o, false
		}
		c.dataFlags = int(pU32(b, o))
		c.baseCap = int(pU32(b, o+4))
		c.baseInset = pF32(b, o+8)
		c.strokeStartCap = int(pU32(b, o+12))
		c.strokeEndCap = int(pU32(b, o+16))
		c.strokeJoin = int(pU32(b, o+20))
		c.strokeMiterLimit = pF32(b, o+24)
		c.widthScale = pF32(b, o+28)
		c.fillHotSpot = pPointF(b, o+32)
		c.lineHotSpot = pPointF(b, o+40)
		o += 48
		if c.dataFlags&0x1 != 0 {
			if o+4 > end {
				return nil, o, false
			}
			sz := int(pU32(b, o))
			o += 4
			if sz < 0 || o+sz > end {
				return nil, o, false
			}
			p, no, ok := parsePlusPathLimits(b, o, o+sz, lim)
			if !ok {
				return nil, o, false
			}
			c.fillPath, o = p, no
		}
		if c.dataFlags&0x2 != 0 {
			if o+4 > end {
				return nil, o, false
			}
			sz := int(pU32(b, o))
			o += 4
			if sz < 0 || o+sz > end {
				return nil, o, false
			}
			p, no, ok := parsePlusPathLimits(b, o, o+sz, lim)
			if !ok {
				return nil, o, false
			}
			c.linePath, o = p, no
		}
		return c, o, true
	default:
		return nil, o, false
	}
}

// regionClipFromNode converts an EMF+ region tree into a plusClip shape list.
func regionClipFromNode(n *plusRegionNode, m plusMatrix) *plusClip {
	if n == nil {
		return clipInfinite()
	}
	switch n.Type {
	case plusRegionEmpty:
		return &plusClip{op: clipOpEmpty}
	case plusRegionInfinite:
		return clipInfinite()
	case plusRegionRect:
		poly := n.Rect.poly()
		for i := range poly {
			poly[i] = m.apply(poly[i])
		}
		return clipShape([][]plusPt{poly}, false)
	case plusRegionPath:
		if n.Path == nil {
			return &plusClip{op: clipOpEmpty}
		}
		polys := pathPolys(n.Path)
		for i := range polys {
			for j := range polys[i] {
				polys[i][j] = m.apply(polys[i][j])
			}
		}
		return clipShape(polys, false)
	case plusRegionAnd, plusRegionOr, plusRegionXor, plusRegionExclude, plusRegionComplement:
		a := regionClipFromNode(n.Left, m)
		bt := regionClipFromNode(n.Right, m)
		return &plusClip{op: regionOpToClipOp(n.Type), a: a, b: bt}
	}
	return clipInfinite()
}

func regionOpToClipOp(t uint32) byte {
	switch t {
	case plusRegionAnd:
		return clipOpIntersect
	case plusRegionOr:
		return clipOpUnion
	case plusRegionXor:
		return clipOpXor
	case plusRegionExclude:
		return clipOpExclude
	case plusRegionComplement:
		return clipOpComplement
	}
	return clipOpShape
}

// pathPolys flattens an EMF+ path into a list of polygons (curves are
// approximated with line segments).
func pathPolys(p *plusPath) [][]plusPt {
	if p == nil {
		return nil
	}
	var polys [][]plusPt
	var cur []plusPt
	var curBezier []plusPt
	flush := func() {
		if len(cur) >= 2 {
			polys = append(polys, cur)
		}
		cur = nil
	}
	for _, pt := range p.pts {
		typ := pt.Type & plusPathPointTypeTypeMask
		switch typ {
		case plusPathPointTypeStart:
			flush()
			curBezier = nil
			cur = append(cur, pt.P)
		case plusPathPointTypeLine:
			cur = append(cur, pt.P)
		case plusPathPointTypeBezier:
			curBezier = append(curBezier, pt.P)
			if len(curBezier) == 3 && len(cur) > 0 {
				start := cur[len(cur)-1]
				cur = append(cur, flattenCubicF(start, curBezier[0], curBezier[1], curBezier[2])...)
				curBezier = nil
			}
		}
		if pt.Type&plusPathPointTypeClose != 0 {
			flush()
			curBezier = nil
		}
	}
	flush()
	return polys
}

// flattenCubicF approximates a cubic bezier with line segments.
func flattenCubicF(p0, p1, p2, p3 plusPt) []plusPt {
	const n = 8
	out := make([]plusPt, 0, n)
	for i := 1; i <= n; i++ {
		t := float64(i) / n
		u := 1 - t
		x := u*u*u*p0.X + 3*u*u*t*p1.X + 3*u*t*t*p2.X + t*t*t*p3.X
		y := u*u*u*p0.Y + 3*u*u*t*p1.Y + 3*u*t*t*p2.Y + t*t*t*p3.Y
		out = append(out, plusPt{x, y})
	}
	return out
}

// pathCurves returns line and bezier segments of an EMF+ path for stroking.
type plusCurve struct {
	start   plusPt
	c1, c2  plusPt
	end     plusPt
	isCurve bool
}

func pathSegments(p *plusPath) []plusCurve {
	if p == nil {
		return nil
	}
	var segs []plusCurve
	var cur plusPt
	hasCur := false
	var bez []plusPt
	lastStart := plusPt{}
	for _, pt := range p.pts {
		typ := pt.Type & plusPathPointTypeTypeMask
		switch typ {
		case plusPathPointTypeStart:
			cur = pt.P
			hasCur = true
			lastStart = pt.P
			bez = nil
		case plusPathPointTypeLine:
			if hasCur {
				segs = append(segs, plusCurve{start: cur, end: pt.P})
			}
			cur = pt.P
			hasCur = true
		case plusPathPointTypeBezier:
			bez = append(bez, pt.P)
			if len(bez) == 3 && hasCur {
				segs = append(segs, plusCurve{start: cur, c1: bez[0], c2: bez[1], end: bez[2], isCurve: true})
				cur = bez[2]
				bez = nil
			}
		}
		if pt.Type&plusPathPointTypeClose != 0 && hasCur {
			if cur != lastStart {
				segs = append(segs, plusCurve{start: cur, end: lastStart})
			}
		}
	}
	return segs
}

// strokeWidthScaleForUnit converts a pen width from its unit into device pixels.
func plusUnitScale(unit int, sx, sy float64) float64 {
	_ = unit
	_ = sy
	return math.Abs(sx)
}
