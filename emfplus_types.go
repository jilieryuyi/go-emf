package emf

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"
)

// EMF+ object types (MS-EMFPLUS §2.1.1 ObjectType).
const (
	plusObjInvalid       = 0
	plusObjBrush         = 1
	plusObjPen           = 2
	plusObjPath          = 3
	plusObjRegion        = 4
	plusObjImage         = 5
	plusObjFont          = 6
	plusObjStringFormat  = 7
	plusObjImageAttrs    = 8
	plusObjCustomLineCap = 9
)

// EMF+ brush types (MS-EMFPLUS §2.1.1 BrushType).
const (
	plusBrushSolid          = 0
	plusBrushHatch          = 1
	plusBrushTexture        = 2
	plusBrushPathGradient   = 3
	plusBrushLinearGradient = 4
)

// EMF+ bitmap data types (MS-EMFPLUS §2.1.1.2 BitmapDataType).
const (
	plusBitmapDataPixel      = 0
	plusBitmapDataCompressed = 1
)

// EMF+ image data types (MS-EMFPLUS §2.1.1.15 ImageDataType).
const (
	plusImageDataUnknown  = 0
	plusImageDataBitmap   = 1
	plusImageDataMetafile = 2
)

// EMF+ metafile data types (MS-EMFPLUS §2.1.1.20 MetafileDataType).
const (
	plusMetafileDataWmf          = 1
	plusMetafileDataWmfPlaceable = 2
	plusMetafileDataEmf          = 3
	plusMetafileDataEmfPlusOnly  = 4
	plusMetafileDataEmfPlusDual  = 5
)

// EMF+ palette style flags (MS-EMFPLUS §2.1.2.5).
const (
	plusPaletteStyleHasAlpha  = 0x1
	plusPaletteStyleGrayScale = 0x2
	plusPaletteStyleHalftone  = 0x4
	plusPaletteStyleMask      = 0x7
)

// EMF+ combine modes (MS-EMFPLUS §2.1.1 CombineMode).
const (
	plusCombineReplace    = 0
	plusCombineIntersect  = 1
	plusCombineUnion      = 2
	plusCombineXor        = 3
	plusCombineExclude    = 4
	plusCombineComplement = 5
)

// EMF+ unit types (MS-EMFPLUS §2.1.1 UnitType).
const (
	plusUnitWorld      = 0
	plusUnitDisplay    = 1
	plusUnitPixel      = 2
	plusUnitPoint      = 3
	plusUnitInch       = 4
	plusUnitDocument   = 5
	plusUnitMillimeter = 6
)

// EMF+ region node data types (MS-EMFPLUS §2.1.1 RegionNodeDataType).
const (
	plusRegionAnd        = 1
	plusRegionOr         = 2
	plusRegionXor        = 3
	plusRegionExclude    = 4
	plusRegionComplement = 5
	plusRegionRect       = 0x10000000
	plusRegionPath       = 0x10000001
	plusRegionEmpty      = 0x10000002
	plusRegionInfinite   = 0x10000003
)

// EMF+ brush data flags (MS-EMFPLUS §2.1.2.1).
const (
	plusBrushDataPath        = 0x1
	plusBrushDataTransform   = 0x2
	plusBrushDataPreset      = 0x4
	plusBrushDataBlendH      = 0x8
	plusBrushDataBlendV      = 0x10
	plusBrushDataFocus       = 0x40
	plusBrushDataGamma       = 0x80
	plusBrushDataNoTransform = 0x100
)

const (
	plusTextureBrushDataMask = plusBrushDataTransform | plusBrushDataGamma | plusBrushDataNoTransform
	plusPathGradientDataMask = plusBrushDataPath | plusBrushDataTransform | plusBrushDataPreset |
		plusBrushDataBlendH | plusBrushDataFocus | plusBrushDataGamma
	plusLinearGradientDataMask = plusBrushDataTransform | plusBrushDataPreset | plusBrushDataBlendH |
		plusBrushDataBlendV | plusBrushDataGamma
)

// EMF+ pen data flags (MS-EMFPLUS §2.1.2.2).
const (
	plusPenDataTransform    = 0x1
	plusPenDataStartCap     = 0x2
	plusPenDataEndCap       = 0x4
	plusPenDataJoin         = 0x8
	plusPenDataMiterLimit   = 0x10
	plusPenDataLineStyle    = 0x20
	plusPenDataDashedCap    = 0x40
	plusPenDataDashOffset   = 0x80
	plusPenDataDashLine     = 0x100
	plusPenDataAlignment    = 0x200
	plusPenDataCompoundLine = 0x400
	plusPenDataCustomStart  = 0x800
	plusPenDataCustomEnd    = 0x1000
)

const plusPenDataMask = plusPenDataTransform | plusPenDataStartCap | plusPenDataEndCap |
	plusPenDataJoin | plusPenDataMiterLimit | plusPenDataLineStyle | plusPenDataDashedCap |
	plusPenDataDashOffset | plusPenDataDashLine | plusPenDataAlignment | plusPenDataCompoundLine |
	plusPenDataCustomStart | plusPenDataCustomEnd

// EMF+ wrap modes (MS-EMFPLUS §2.1.1.33).
const (
	plusWrapModeTile = iota
	plusWrapModeTileFlipX
	plusWrapModeTileFlipY
	plusWrapModeTileFlipXY
	plusWrapModeClamp
)

// EMF+ path point type flags (MS-EMFPLUS §2.1.2.6). The point type byte packs
// the flags in the high nibble and the PathPointType enumeration value in the
// low nibble.
const (
	plusPathPointTypeDashMode = 0x10
	plusPathPointTypeMarker   = 0x20
	plusPathPointTypeClose    = 0x80
	plusPathPointTypeTypeMask = 0x0F

	plusPathPointTypeStart  = 0x0
	plusPathPointTypeLine   = 0x1
	plusPathPointTypeBezier = 0x3
)

// EMF+ record flag bit masks (MS-EMFPLUS §2.3).
const (
	plusFlagS       = 0x8000 // ARGB color instead of object ID
	plusFlagC       = 0x4000 // compressed data
	plusFlagW       = 0x2000 // FillClosedCurve winding; DrawLines closed; DrawImagePoints extend
	plusFlagL       = 0x2000 // DrawLines closed polyline
	plusFlagE       = 0x2000 // DrawImagePoints
	plusFlagReserve = 0x1000
	plusFlagP       = 0x0800 // relative compressed point data
	plusFlagObjMask = 0x00FF

	// Transform records (2.3.9): bit 13 selects post-multiply instead of
	// pre-multiply.
	plusFlagPostMultiply = 0x2000

	plusPathFlagR = 0x2000 // relative PointR points + RLE point types
	plusPathFlagC = 0x4000 // 16-bit absolute points (when R clear)
)

// EMF+ smoothing / compositing enumerations.
const (
	plusSmoothingDefault      = 0
	plusSmoothingAntiAlias    = 4
	plusSmoothingAntiAlias8x8 = 5
)

const (
	plusCompositingSourceOver = 0
	plusCompositingSourceCopy = 1
)

// EMF+ line caps / joins / styles (MS-EMFPLUS §2.1.1).
const (
	plusCapFlat          = 0
	plusCapSquare        = 1
	plusCapRound         = 2
	plusCapTriangle      = 3
	plusCapNoAnchor      = 0x10
	plusCapSquareAnchor  = 0x11
	plusCapRoundAnchor   = 0x12
	plusCapDiamondAnchor = 0x13
	plusCapArrowAnchor   = 0x14
	plusCapAnchorMask    = 0xF0
	plusCapCustom        = 0xFF
)

const (
	plusJoinMiter        = 0
	plusJoinBevel        = 1
	plusJoinRound        = 2
	plusJoinMiterClipped = 3
)

const (
	plusLineStyleSolid = iota
	plusLineStyleDash
	plusLineStyleDot
	plusLineStyleDashDot
	plusLineStyleDashDotDot
	plusLineStyleCustom
)

const (
	plusDashedCapFlat     = iota
	plusDashedCapRound    = 2
	plusDashedCapTriangle = 3
)

const (
	plusPenAlignmentCenter = iota
	plusPenAlignmentInset
	plusPenAlignmentLeft
	plusPenAlignmentOutset
	plusPenAlignmentRight
)

// EMF+ PixelFormat values (MS-EMFPLUS §2.1.1 PixelFormat).
const (
	plusPixelUndefined     = 0x00000000
	plusPixel1bppIndexed   = 0x00030101
	plusPixel4bppIndexed   = 0x00030402
	plusPixel8bppIndexed   = 0x00030803
	plusPixel16bppGray     = 0x00101004
	plusPixel16bppRGB555   = 0x00021005
	plusPixel16bppRGB565   = 0x00021006
	plusPixel16bppARGB1555 = 0x00061007
	plusPixel24bppRGB      = 0x00021808
	plusPixel32bppRGB      = 0x00022009
	plusPixel32bppARGB     = 0x0026200A
	plusPixel32bppPARGB    = 0x000E200B
	plusPixel48bppRGB      = 0x0010300C
	plusPixel64bppARGB     = 0x0034400D
	plusPixel64bppPARGB    = 0x001A400E
)

// plusPt is a 2D point in EMF+ logical space.
type plusPt struct {
	X, Y float64
}

// plusRectF is an EMF+ rectangle (X, Y, Width, Height in float64).
type plusRectF struct {
	X, Y, W, H float64
}

func (r plusRectF) empty() bool { return r.W <= 0 || r.H <= 0 }

func (r plusRectF) poly() []plusPt {
	return []plusPt{
		{r.X, r.Y},
		{r.X + r.W, r.Y},
		{r.X + r.W, r.Y + r.H},
		{r.X, r.Y + r.H},
	}
}

func (r plusRectF) center() plusPt {
	return plusPt{r.X + r.W/2, r.Y + r.H/2}
}

// plusMatrix is a 2D affine matrix using the column-vector convention used by
// deviceContext.toDevice: x' = M11*x + M21*y + Dx; y' = M12*x + M22*y + Dy.
type plusMatrix struct {
	M11, M12, M21, M22, Dx, Dy float64
}

func plusIdent() plusMatrix { return plusMatrix{M11: 1, M22: 1} }

// mul returns m∘o (apply o first, then m).
func (m plusMatrix) mul(o plusMatrix) plusMatrix {
	return plusMatrix{
		M11: m.M11*o.M11 + m.M21*o.M12,
		M12: m.M12*o.M11 + m.M22*o.M12,
		M21: m.M11*o.M21 + m.M21*o.M22,
		M22: m.M12*o.M21 + m.M22*o.M22,
		Dx:  m.M11*o.Dx + m.M21*o.Dy + m.Dx,
		Dy:  m.M12*o.Dx + m.M22*o.Dy + m.Dy,
	}
}

func (m plusMatrix) apply(p plusPt) plusPt {
	return plusPt{
		X: m.M11*p.X + m.M21*p.Y + m.Dx,
		Y: m.M12*p.X + m.M22*p.Y + m.Dy,
	}
}

func plusTranslate(dx, dy float64) plusMatrix {
	return plusMatrix{M11: 1, M22: 1, Dx: dx, Dy: dy}
}

func plusScale(sx, sy float64) plusMatrix {
	return plusMatrix{M11: sx, M22: sy}
}

// plusRotate builds a rotation matrix for angle degrees (clockwise in the
// Y-down device space, matching GDI+ RotateWorldTransform).
func plusRotate(deg float64) plusMatrix {
	r := deg * math.Pi / 180
	s, c := math.Sin(r), math.Cos(r)
	return plusMatrix{M11: c, M12: s, M21: -s, M22: c}
}

// transformBy applies o to the world matrix: pre-multiply by default, or
// post-multiply when post is true (MS-EMFPLUS 2.3.9 bit 13).
func (m plusMatrix) transformBy(o plusMatrix, post bool) plusMatrix {
	if post {
		return m.mul(o)
	}
	return o.mul(m)
}

func (m plusMatrix) isIdent() bool {
	return m.M11 == 1 && m.M12 == 0 && m.M21 == 0 && m.M22 == 1 && m.Dx == 0 && m.Dy == 0
}

func (m plusMatrix) inv() (plusMatrix, bool) {
	det := m.M11*m.M22 - m.M12*m.M21
	if math.Abs(det) < 1e-12 {
		return plusIdent(), false
	}
	id := 1 / det
	r := plusMatrix{}
	r.M11 = m.M22 * id
	r.M12 = -m.M12 * id
	r.M21 = -m.M21 * id
	r.M22 = m.M11 * id
	r.Dx = -(r.M11*m.Dx + r.M21*m.Dy)
	r.Dy = -(r.M12*m.Dx + r.M22*m.Dy)
	return r, true
}

// plusPathPoint is one point of an EMF+ path with its point type flags.
type plusPathPoint struct {
	P    plusPt
	Type byte
}

type plusPath struct {
	pts []plusPathPoint
}

// plusRegionNode is a node of the EmfPlusRegion binary expression tree.
type plusRegionNode struct {
	Type  uint32
	Left  *plusRegionNode
	Right *plusRegionNode
	Rect  plusRectF
	Path  *plusPath
}

type plusImage struct {
	img      image.Image
	width    int
	height   int
	isBitmap bool
	isMeta   bool
	// Raw bitmap description for inspection/diagnostics.
	stride      int
	pixelFormat uint32
	bitmapType  int
	metaType    int
	metaData    []byte
}

type plusImageAttrs struct {
	wrapMode    int
	clampColor  color.RGBA
	objectClamp int
}

type plusFont struct {
	emSize float64
	unit   int
	style  int
	family string
}

type plusStringFormat struct {
	flags     int
	language  int
	align     int
	lineAlign int
	digitSub  int
	digitLang int
	tabOffset float64
	hotkey    int
	leading   float64
	trailing  float64
	tracking  float64
	trimming  int
	tabStops  []float64
	ranges    []plusCharRange
}

type plusCharRange struct {
	first  int32
	length int32
}

type plusCustomCap struct {
	capType int
	// Adjustable arrow fields.
	width, height, middleInset float64
	fillState                  int
	lineStartCap, lineEndCap   int
	lineJoin                   int
	lineMiterLimit             float64
	widthScale                 float64
	fillHotSpot, lineHotSpot   plusPt
	// Default cap fields.
	dataFlags          int
	baseCap            int
	baseInset          float64
	strokeStartCap     int
	strokeEndCap       int
	strokeJoin         int
	strokeMiterLimit   float64
	fillPath, linePath *plusPath
}

type plusBrush struct {
	kind        int
	solid       color.RGBA
	hatchStyle  int
	hatchFg     color.RGBA
	hatchBg     color.RGBA
	wrapMode    int
	matrix      plusMatrix
	hasMatrix   bool
	noTransform bool

	image *plusImage

	// Linear gradient.
	rect       plusRectF
	startCol   color.RGBA
	endCol     color.RGBA
	blendPos   []float64
	blendFac   []float64
	blendPosV  []float64
	blendFacV  []float64
	presetCols []color.RGBA

	// Path gradient.
	centerCol    color.RGBA
	centerPt     plusPt
	surround     []color.RGBA
	boundaryPts  []plusPt
	boundaryPath *plusPath
	focusX       float64
	focusY       float64
}

type plusPen struct {
	width       float64
	unit        int
	matrix      plusMatrix
	hasMatrix   bool
	startCap    int
	endCap      int
	join        int
	lineStyle   int
	dashCap     int
	alignment   int
	miterLimit  float64
	dashOffset  float64
	dash        []float64
	compound    []float64
	customStart *plusCustomCap
	customEnd   *plusCustomCap
	brush       plusBrush
}

// plusObject is a stored EMF+ Object Table entry.
type plusObject struct {
	kind    int
	brush   *plusBrush
	pen     *plusPen
	path    *plusPath
	region  *plusRegionNode
	image   *plusImage
	font    *plusFont
	fmt     *plusStringFormat
	imgAttr *plusImageAttrs
	cap     *plusCustomCap
}

// plusClip is a boolean expression tree of clip shapes in device space.
type plusClip struct {
	op                     byte // 0 shape, 1 intersect, 2 union, 3 xor, 4 exclude, 5 complement, 6 empty, 7 infinite
	a, b                   *plusClip
	polys                  [][]plusPt
	evenOdd                bool
	minX, minY, maxX, maxY float64
}

const (
	clipOpShape      = 0
	clipOpIntersect  = 1
	clipOpUnion      = 2
	clipOpXor        = 3
	clipOpExclude    = 4
	clipOpComplement = 5
	clipOpEmpty      = 6
	clipOpInfinite   = 7
)

func clipInfinite() *plusClip { return &plusClip{op: clipOpInfinite} }

func clipShape(polys [][]plusPt, evenOdd bool) *plusClip {
	c := &plusClip{op: clipOpShape, polys: polys, evenOdd: evenOdd}
	c.computeBounds()
	return c
}

func (c *plusClip) clone() *plusClip {
	if c == nil {
		return nil
	}
	n := *c
	n.a = c.a.clone()
	n.b = c.b.clone()
	return &n
}

func (c *plusClip) computeBounds() {
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, poly := range c.polys {
		for _, p := range poly {
			if p.X < minX {
				minX = p.X
			}
			if p.Y < minY {
				minY = p.Y
			}
			if p.X > maxX {
				maxX = p.X
			}
			if p.Y > maxY {
				maxY = p.Y
			}
		}
	}
	if math.IsInf(minX, 0) {
		c.minX, c.minY, c.maxX, c.maxY = 0, 0, 0, 0
		return
	}
	c.minX, c.minY, c.maxX, c.maxY = minX, minY, maxX, maxY
}

func combineClip(cur *plusClip, mode int, add *plusClip) *plusClip {
	if add == nil {
		return cur
	}
	switch mode {
	case plusCombineReplace:
		return add
	case plusCombineIntersect:
		return &plusClip{op: clipOpIntersect, a: cur, b: add}
	case plusCombineUnion:
		return &plusClip{op: clipOpUnion, a: cur, b: add}
	case plusCombineXor:
		return &plusClip{op: clipOpXor, a: cur, b: add}
	case plusCombineExclude:
		return &plusClip{op: clipOpExclude, a: cur, b: add}
	case plusCombineComplement:
		return &plusClip{op: clipOpComplement, a: cur, b: add}
	default:
		return add
	}
}

// contains reports whether the device-space point lies inside the clip region.
func (c *plusClip) contains(x, y float64) bool {
	if c == nil || c.op == clipOpInfinite {
		return true
	}
	switch c.op {
	case clipOpEmpty:
		return false
	case clipOpShape:
		if x < c.minX || x > c.maxX || y < c.minY || y > c.maxY {
			return false
		}
		return pointInPolys(c.polys, c.evenOdd, x, y)
	case clipOpIntersect:
		return c.a.contains(x, y) && c.b.contains(x, y)
	case clipOpUnion:
		return c.a.contains(x, y) || c.b.contains(x, y)
	case clipOpXor:
		return c.a.contains(x, y) != c.b.contains(x, y)
	case clipOpExclude:
		return c.a.contains(x, y) && !c.b.contains(x, y)
	case clipOpComplement:
		return !c.a.contains(x, y) && c.b.contains(x, y)
	}
	return true
}

// bounds returns the bounding box of a clip expression. An unbounded
// expression reports ok=false.
func (c *plusClip) bounds() (float64, float64, float64, float64, bool) {
	if c == nil || c.op == clipOpInfinite {
		return 0, 0, 0, 0, false
	}
	switch c.op {
	case clipOpEmpty:
		return 0, 0, 0, 0, true
	case clipOpShape:
		if len(c.polys) == 0 {
			return 0, 0, 0, 0, true
		}
		return c.minX, c.minY, c.maxX, c.maxY, true
	case clipOpExclude:
		return c.a.bounds()
	case clipOpComplement:
		return c.b.bounds()
	default:
		ax0, ay0, ax1, ay1, aok := c.a.bounds()
		bx0, by0, bx1, by1, bok := c.b.bounds()
		if !aok && !bok {
			return 0, 0, 0, 0, false
		}
		if !aok {
			return bx0, by0, bx1, by1, true
		}
		if !bok {
			return ax0, ay0, ax1, ay1, true
		}
		if c.op == clipOpIntersect {
			return math.Max(ax0, bx0), math.Max(ay0, by0), math.Min(ax1, bx1), math.Min(ay1, by1), true
		}
		return math.Min(ax0, bx0), math.Min(ay0, by0), math.Max(ax1, bx1), math.Max(ay1, by1), true
	}
}

// translateClip returns a copy of the clip translated by (dx,dy).
func translateClip(c *plusClip, dx, dy float64) *plusClip {
	if c == nil || c.op == clipOpInfinite || c.op == clipOpEmpty {
		return c
	}
	n := *c
	n.a = translateClip(c.a, dx, dy)
	n.b = translateClip(c.b, dx, dy)
	if len(c.polys) > 0 {
		n.polys = make([][]plusPt, len(c.polys))
		for i, poly := range c.polys {
			np := make([]plusPt, len(poly))
			for j, p := range poly {
				np[j] = plusPt{p.X + dx, p.Y + dy}
			}
			n.polys[i] = np
		}
	}
	if c.op == clipOpShape {
		n.minX += dx
		n.maxX += dx
		n.minY += dy
		n.maxY += dy
	}
	return &n
}

// transformClip applies m to every shape in a clip expression.
func transformClip(c *plusClip, m plusMatrix) *plusClip {
	if c == nil || c.op == clipOpInfinite || c.op == clipOpEmpty || m.isIdent() {
		return c
	}
	n := *c
	n.a = transformClip(c.a, m)
	n.b = transformClip(c.b, m)
	if len(c.polys) > 0 {
		n.polys = make([][]plusPt, len(c.polys))
		for i, poly := range c.polys {
			np := make([]plusPt, len(poly))
			for j, p := range poly {
				np[j] = m.apply(p)
			}
			n.polys[i] = np
		}
	}
	if c.op == clipOpShape {
		n.computeBounds()
	}
	return &n
}

// plusState is the EMF+ graphics state maintained across records and comments.
type plusState struct {
	version    uint32
	dual       bool
	video      bool
	dpiX, dpiY float64

	pageUnit  int
	pageScale float64
	world     plusMatrix
	clip      *plusClip

	smoothing    int
	textHint     int
	textContrast int
	interp       int
	pixelOffset  int
	compositing  int
	compQuality  int
	originX      int
	originY      int

	objects     map[int]plusObject
	objCount    int
	recordCount int

	saves      []plusSaveEntry
	containers []plusContainer
	pending    *plusPendingObj

	tsActive bool
	tsWorld  plusMatrix

	// EmfPlusSetTSGraphics state (MS-EMFPLUS 2.3.8.1).
	tsAntiAlias    int
	tsTextHint     int
	tsCompositing  int
	tsCompQuality  int
	tsTextContrast int
	tsFilter       int
	tsPixelOffset  int
	tsClip         *plusClip
	tsHasClip      bool

	// Stream reassembly buffer for EMF+ records split across comments.
	streamBuf []byte

	// Mode state machine (MS-EMFPLUS 2.3.3 EmfPlusHeader/EmfPlusGetDC).
	headerSeen        bool
	emfRecordsEnabled bool
}

type plusContainer struct {
	index uint32
	state plusState
}

type plusPendingObj struct {
	typ   int
	flags uint16
	id    int
	total int
	data  []byte
}

func newPlusState() *plusState {
	return &plusState{
		dpiX:         96,
		dpiY:         96,
		pageUnit:     plusUnitDisplay,
		pageScale:    1,
		world:        plusIdent(),
		clip:         clipInfinite(),
		interp:       7,
		textContrast: 4,
		tsWorld:      plusIdent(),
		objects:      make(map[int]plusObject),
		// Plain EMF streams play GDI records until an EMF+ header is seen.
		emfRecordsEnabled: true,
	}
}

// clone copies the graphics state without copying the object table. The save
// stack, container stack and pending object belong to the live state, not to a
// snapshot: copying them recursively made every Save duplicate all earlier
// snapshots (exponential growth). Restore/EndContainer put the live stacks back
// after overwriting the state.
func (s *plusState) clone() plusState {
	n := *s
	n.clip = s.clip.clone()
	n.saves = nil
	n.containers = nil
	n.pending = nil
	return n
}

// plusSaveEntry is one entry on the EmfPlusSave stack: the producer-assigned
// level (StackIndex) and the graphics state snapshot.
type plusSaveEntry struct {
	level uint32
	state plusState
}

// unitScale converts one logical unit into device pixels along each axis.
func (s *plusState) unitScale() (float64, float64) {
	fx, fy := 1.0, 1.0
	switch s.pageUnit {
	case plusUnitPoint:
		fx = s.dpiX / 72
		fy = s.dpiY / 72
	case plusUnitInch:
		fx = s.dpiX
		fy = s.dpiY
	case plusUnitDocument:
		fx = s.dpiX / 300
		fy = s.dpiY / 300
	case plusUnitMillimeter:
		fx = s.dpiX / 25.4
		fy = s.dpiY / 25.4
	}
	if s.pageScale <= 0 {
		return fx, fy
	}
	return fx * s.pageScale, fy * s.pageScale
}

// matrix returns the user-to-device transform (world then page unit scale).
func (s *plusState) matrix() plusMatrix {
	sx, sy := s.unitScale()
	page := plusMatrix{M11: sx, M22: sy}
	if s.tsActive && !s.tsWorld.isIdent() {
		// The terminal-server world transform is applied after the page
		// transform and the regular world transform (MS-EMFPLUS 2.3.8.1).
		return page.mul(s.world.mul(s.tsWorld))
	}
	return page.mul(s.world)
}

// dev maps an EMF+ logical point into metafile device coordinates.
func (s *plusState) dev(p plusPt) plusPt {
	return s.matrix().apply(p)
}

// applyTo maps an EMF+ logic point to device pixels, including the raster
// supersampling scale carried on the GDI device context.
func (s *plusState) applyTo(dc *deviceContext, p plusPt) plusPt {
	q := s.dev(p)
	if dc != nil && dc.pixelScale > 1 {
		q.X *= dc.pixelScale
		q.Y *= dc.pixelScale
	}
	return q
}

// Little-endian readers with bounds checks (return 0 / 0,0 when short).

func pU16(b []byte, o int) uint16 {
	if o < 0 || o+2 > len(b) {
		return 0
	}
	return binary.LittleEndian.Uint16(b[o:])
}

func pU32(b []byte, o int) uint32 {
	if o < 0 || o+4 > len(b) {
		return 0
	}
	return binary.LittleEndian.Uint32(b[o:])
}

func pI32(b []byte, o int) int32 { return int32(pU32(b, o)) }

func pF32(b []byte, o int) float64 {
	return float64(math.Float32frombits(pU32(b, o)))
}

func pARGB(v uint32) color.RGBA {
	return color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: uint8(v >> 24)}
}

func pColor(b []byte, o int) color.RGBA { return pARGB(pU32(b, o)) }

func pMatrix(b []byte, o int) plusMatrix {
	return plusMatrix{
		M11: pF32(b, o),
		M12: pF32(b, o+4),
		M21: pF32(b, o+8),
		M22: pF32(b, o+12),
		Dx:  pF32(b, o+16),
		Dy:  pF32(b, o+20),
	}
}

func pRect(b []byte, o int) plusRectF {
	return plusRectF{X: float64(int16(pU16(b, o))), Y: float64(int16(pU16(b, o+2))),
		W: float64(int16(pU16(b, o+4))), H: float64(int16(pU16(b, o+6)))}
}

func pRectF(b []byte, o int) plusRectF {
	return plusRectF{X: pF32(b, o), Y: pF32(b, o+4), W: pF32(b, o+8), H: pF32(b, o+12)}
}

func pPointF(b []byte, o int) plusPt { return plusPt{pF32(b, o), pF32(b, o+4)} }

// pPointRDelta reads one EmfPlusPointR delta value (MS-EMFPLUS §2.2.2.37).
// Bit 7 clear selects a 1-byte signed 7-bit value; set selects a 2-byte signed
// 15-bit value.
func pPointRDelta(b []byte, o int) (int32, int, bool) {
	if o >= len(b) {
		return 0, 0, false
	}
	c := b[o]
	if c&0x80 == 0 {
		v := int32(c & 0x7f)
		if v >= 64 {
			v -= 128
		}
		return v, 1, true
	}
	if o+2 > len(b) {
		return 0, 0, false
	}
	v := int32(c&0x7f)<<8 | int32(b[o+1])
	if v >= 16384 {
		v -= 32768
	}
	return v, 2, true
}

// pPoints decodes Count points according to EMF+ point data flags: P means
// relative compressed PointR (cumulative from (0,0)), C means 16-bit absolute,
// otherwise 32-bit float absolute.
func pPoints(b []byte, o, count int, flags uint16) ([]plusPt, int) {
	if count <= 0 {
		return nil, o
	}
	capHint := 0
	if o >= 0 && o < len(b) {
		capHint = minInt(count, (len(b)-o)/2+1)
	}
	pts := make([]plusPt, 0, capHint)
	if flags&plusFlagP != 0 {
		var cx, cy int32
		for i := 0; i < count; i++ {
			dx, n1, ok1 := pPointRDelta(b, o)
			if !ok1 {
				break
			}
			o += n1
			dy, n2, ok2 := pPointRDelta(b, o)
			if !ok2 {
				break
			}
			o += n2
			cx += dx
			cy += dy
			pts = append(pts, plusPt{float64(cx), float64(cy)})
		}
		return pts, o
	}
	if flags&plusFlagC != 0 {
		for i := 0; i < count && o+4 <= len(b); i++ {
			pts = append(pts, plusPt{
				float64(int16(pU16(b, o))),
				float64(int16(pU16(b, o+2))),
			})
			o += 4
		}
		return pts, o
	}
	for i := 0; i < count && o+8 <= len(b); i++ {
		pts = append(pts, plusPt{pF32(b, o), pF32(b, o+4)})
		o += 8
	}
	return pts, o
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// pointInPolys reports whether (x,y) lies inside the union of the closed
// polygons. When evenOdd is false the non-zero winding rule is used.
func pointInPolys(polys [][]plusPt, evenOdd bool, x, y float64) bool {
	inside := false
	winding := 0
	for _, poly := range polys {
		n := len(poly)
		if n < 2 {
			continue
		}
		for i := 0; i < n; i++ {
			p := poly[i]
			q := poly[(i+1)%n]
			if p.Y == q.Y {
				continue
			}
			// Half-open Y range avoids double counting shared vertices.
			if (p.Y <= y && q.Y > y) || (q.Y <= y && p.Y > y) {
				t := (y - p.Y) / (q.Y - p.Y)
				xin := p.X + t*(q.X-p.X)
				if xin > x {
					if q.Y > p.Y {
						winding++
					} else {
						winding--
					}
					inside = !inside
				}
			}
		}
	}
	if evenOdd {
		return inside
	}
	return winding != 0
}

// pPathPointTypes decodes PathPointTypes of an EmfPlusPath. When rle is true
// the data is EmfPlusPathPointTypeRLE runs (MS-EMFPLUS §2.2.2.32); each run is
// two bytes: a header byte {B, 1, RunCount:6} followed by a PointType byte.
func pPathPointTypes(b []byte, o, count int, rle bool) []byte {
	if count <= 0 {
		return nil
	}
	types := make([]byte, 0, count)
	if !rle {
		for i := 0; i < count && o < len(b); i++ {
			types = append(types, b[o])
			o++
		}
		return types
	}
	for len(types) < count && o+2 <= len(b) {
		hdr := b[o]
		pt := b[o+1]
		o += 2
		if hdr&0x40 == 0 {
			// Bit 6 is reserved and MUST be set (MS-EMFPLUS 2.2.2.32).
			break
		}
		if hdr&0x80 != 0 {
			// Bezier points: force the low nibble to PathPointTypeBezier.
			pt = pt&^plusPathPointTypeTypeMask | plusPathPointTypeBezier
		}
		n := int(hdr & 0x3F)
		if n == 0 {
			break
		}
		for i := 0; i < n && len(types) < count; i++ {
			types = append(types, pt)
		}
	}
	return types
}

// pPathPointsR decodes the PathPoints field when the R (relative PointR)
// flag is set; deltas are cumulative from (0,0).
func pPathPointsR(b []byte, o, count int) ([]plusPt, int) {
	pts := make([]plusPt, 0, count)
	var cx, cy int32
	for i := 0; i < count; i++ {
		dx, n1, ok1 := pPointRDelta(b, o)
		if !ok1 {
			break
		}
		o += n1
		dy, n2, ok2 := pPointRDelta(b, o)
		if !ok2 {
			break
		}
		o += n2
		cx += dx
		cy += dy
		pts = append(pts, plusPt{float64(cx), float64(cy)})
	}
	return pts, o
}
