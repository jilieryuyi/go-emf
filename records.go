package emf

// EMR record types (MS-EMF §2.1.1 RecordType Enumeration).
const (
	EMR_HEADER                  = 1
	EMR_POLYBEZIER              = 2
	EMR_POLYGON                 = 3
	EMR_POLYLINE                = 4
	EMR_POLYBEZIERTO            = 5
	EMR_POLYLINETO              = 6
	EMR_POLYPOLYLINE            = 7
	EMR_POLYPOLYGON             = 8
	EMR_SETWINDOWEXTEX          = 9
	EMR_SETWINDOWORGEX          = 10
	EMR_SETVIEWPORTEXTEX        = 11
	EMR_SETVIEWPORTORGEX        = 12
	EMR_SETBRUSHORGEX           = 13
	EMR_EOF                     = 14
	EMR_SETPIXELV               = 15
	EMR_SETMAPPERFLAGS          = 16
	EMR_SETMAPMODE              = 17
	EMR_SETBKMODE               = 18
	EMR_SETPOLYFILLMODE         = 19
	EMR_SETROP2                 = 20
	EMR_SETSTRETCHBLTMODE       = 21
	EMR_SETTEXTALIGN            = 22
	EMR_SETCOLORADJUSTMENT      = 23
	EMR_SETTEXTCOLOR            = 24 // MS-EMF: 0x18
	EMR_SETBKCOLOR              = 25 // MS-EMF: 0x19
	EMR_OFFSETCLIPRGN           = 26
	EMR_MOVETOEX                = 27
	EMR_SETMETARGN              = 28
	EMR_EXCLUDECLIPRECT         = 29
	EMR_INTERSECTCLIPRECT       = 30
	EMR_SCALEVIEWPORTEXTEX      = 31
	EMR_SCALEWINDOWEXTEX        = 32
	EMR_SAVEDC                  = 33
	EMR_RESTOREDC               = 34
	EMR_SETWORLDTRANSFORM       = 35
	EMR_MODIFYWORLDTRANSFORM    = 36
	EMR_SELECTOBJECT            = 37
	EMR_CREATEPEN               = 38
	EMR_CREATEBRUSHINDIRECT     = 39
	EMR_DELETEOBJECT            = 40
	EMR_ANGLEARC                = 41
	EMR_ELLIPSE                 = 42
	EMR_RECTANGLE               = 43
	EMR_ROUNDRECT               = 44
	EMR_ARC                     = 45
	EMR_CHORD                   = 46
	EMR_PIE                     = 47
	EMR_SELECTPALETTE           = 48
	EMR_CREATEPALETTE           = 49
	EMR_SETPALETTEENTRIES       = 50
	EMR_RESIZEPALETTE           = 51
	EMR_REALIZEPALETTE          = 52
	EMR_EXTFLOODFILL            = 53
	EMR_LINETO                  = 54
	EMR_ARCTO                   = 55
	EMR_POLYDRAW                = 56
	EMR_SETARCDIRECTION         = 57
	EMR_SETMITERLIMIT           = 58
	EMR_BEGINPATH               = 59
	EMR_ENDPATH                 = 60
	EMR_CLOSEFIGURE             = 61
	EMR_FILLPATH                = 62
	EMR_STROKEANDFILLPATH       = 63
	EMR_STROKEPATH              = 64
	EMR_FLATTENPATH             = 65
	EMR_WIDENPATH               = 66
	EMR_SELECTCLIPPATH          = 67
	EMR_ABORTPATH               = 68
	EMR_COMMENT                 = 70
	EMR_FILLRGN                 = 71
	EMR_FRAMERGN                = 72
	EMR_INVERTRGN               = 73
	EMR_PAINTRGN                = 74
	EMR_EXTSELECTCLIPRGN        = 75
	EMR_BITBLT                  = 76
	EMR_STRETCHBLT              = 77
	EMR_MASKBLT                 = 78
	EMR_PLGBLT                  = 79
	EMR_SETDIBITSTODEVICE       = 80
	EMR_STRETCHDIBITS           = 81
	EMR_EXTCREATEFONTINDIRECTW  = 82
	EMR_EXTTEXTOUTA             = 83
	EMR_EXTTEXTOUTW             = 84
	EMR_POLYBEZIER16            = 85
	EMR_POLYGON16               = 86
	EMR_POLYLINE16              = 87
	EMR_POLYBEZIERTO16          = 88
	EMR_POLYLINETO16            = 89
	EMR_POLYPOLYLINE16          = 90
	EMR_POLYPOLYGON16           = 91
	EMR_POLYDRAW16              = 92
	EMR_CREATEMONOBRUSH         = 93
	EMR_CREATEDIBPATTERNBRUSHPT = 94
	EMR_EXTCREATEPEN            = 95
	EMR_POLYTEXTOUTA            = 96
	EMR_POLYTEXTOUTW            = 97
	EMR_SETICMMODE              = 98
	EMR_CREATECOLORSPACE        = 99
	EMR_SETCOLORSPACE           = 100
	EMR_DELETECOLORSPACE        = 101
	EMR_GLSRECORD               = 102
	EMR_GLSBOUNDEDRECORD        = 103
	EMR_PIXELFORMAT             = 104
	EMR_DRAWESCAPE              = 105
	EMR_EXTESCAPE               = 106
	EMR_SMALLTEXTOUT            = 108
	EMR_FORCEUFIMAPPING         = 109
	EMR_NAMEDESCAPE             = 110
	EMR_COLORCORRECTPALETTE     = 111
	EMR_SETICMPROFILEA          = 112
	EMR_SETICMPROFILEW          = 113
	EMR_ALPHABLEND              = 114
	EMR_SETLAYOUT               = 115
	EMR_TRANSPARENTBLT          = 116
	EMR_GRADIENTFILL            = 118
	EMR_SETLINKEDUFIS           = 119
	EMR_SETTEXTJUSTIFICATION    = 120
	EMR_COLORMATCHTOTARGETW     = 121
	EMR_CREATECOLORSPACEW       = 122
)

const (
	MM_TEXT        = 1
	MM_LOMETRIC    = 2
	MM_HIMETRIC    = 3
	MM_LOENGLISH   = 4
	MM_HIENGLISH   = 5
	MM_TWIPS       = 6
	MM_ISOTROPIC   = 7
	MM_ANISOTROPIC = 8
)

const (
	BS_SOLID        = 0
	BS_NULL         = 1
	BS_HOLLOW       = BS_NULL
	BS_HATCHED      = 2
	BS_PATTERN      = 3
	BS_DIBPATTERN   = 5
	BS_DIBPATTERNPT = 6
)

// Binary raster ops for EMR_SETROP2（MS-EMF / GDI BinaryRasterOperation）.
const (
	R2_BLACK       = 1
	R2_NOTMERGEPEN = 2
	R2_MASKNOTPEN  = 3
	R2_NOTCOPYPEN  = 4
	R2_MASKPENNOT  = 5
	R2_NOT         = 6
	R2_XORPEN      = 7
	R2_NOTMASKPEN  = 8
	R2_MASKPEN     = 9
	R2_NOTXORPEN   = 10
	R2_NOP         = 11
	R2_MERGENOTPEN = 12
	R2_COPYPEN     = 13
	R2_MERGEPENNOT = 14
	R2_MERGEPEN    = 15
	R2_WHITE       = 16
)

const (
	PS_COSMETIC      = 0x00000000
	PS_SOLID         = 0
	PS_DASH          = 1
	PS_DOT           = 2
	PS_DASHDOT       = 3
	PS_DASHDOTDOT    = 4
	PS_NULL          = 5
	PS_INSIDEFRAME   = 6
	PS_USERSTYLE     = 7
	PS_ALTERNATE     = 8
	PS_STYLE_MASK    = 0x0000000F
	PS_ENDCAP_ROUND  = 0x00000000
	PS_ENDCAP_SQUARE = 0x00000100
	PS_ENDCAP_FLAT   = 0x00000200
	PS_ENDCAP_MASK   = 0x00000F00
	PS_JOIN_ROUND    = 0x00000000
	PS_JOIN_BEVEL    = 0x00001000
	PS_JOIN_MITER    = 0x00002000
	PS_JOIN_MASK     = 0x0000F000
	PS_GEOMETRIC     = 0x00010000
)

// HatchStyle values (MS-WMF §2.1.1.12 BrushStyle hatch patterns 0..5 and
// MS-EMF §2.1.17 extended pen styles 6..11).
const (
	HS_HORIZONTAL      = 0x0000
	HS_VERTICAL        = 0x0001
	HS_FDIAGONAL       = 0x0002
	HS_BDIAGONAL       = 0x0003
	HS_CROSS           = 0x0004
	HS_DIAGCROSS       = 0x0005
	HS_SOLIDCLR        = 0x0006
	HS_DITHEREDCLR     = 0x0007
	HS_SOLIDTEXTCLR    = 0x0008
	HS_DITHEREDTEXTCLR = 0x0009
	HS_SOLIDBKCLR      = 0x000A
	HS_DITHEREDBKCLR   = 0x000B
)

// Text alignment (MS-EMF TextAlignmentMode).
const (
	TA_NOUPDATECP = 0x0000
	TA_LEFT       = 0x0000
	TA_UPDATECP   = 0x0001
	TA_RIGHT      = 0x0002
	TA_CENTER     = 0x0006
	TA_TOP        = 0x0000
	TA_BOTTOM     = 0x0008
	TA_BASELINE   = 0x0018
)

const (
	ALTERNATE = 1
	WINDING   = 2
)

// Arc directions (MS-EMF ArcDirection).
const (
	AD_COUNTERCLOCKWISE = 0x00000001
	AD_CLOCKWISE        = 0x00000002
)

// ExtTextOut options (MS-EMF ExtTextOutOptions).
const (
	ETO_OPAQUE            = 0x0002
	ETO_CLIPPED           = 0x0004
	ETO_GLYPH_INDEX       = 0x0010
	ETO_RTLREADING        = 0x0080
	ETO_NO_RECT           = 0x0100
	ETO_SMALL_CHARS       = 0x0200
	ETO_NUMERICSLOCAL     = 0x0400
	ETO_NUMERICSLATIN     = 0x0800
	ETO_IGNORELANGUAGE    = 0x1000
	ETO_PDY               = 0x2000
	ETO_REVERSE_INDEX_MAP = 0x10000
)

// Graphics modes (MS-EMF GraphicsMode).
const (
	GM_COMPATIBLE = 1
	GM_ADVANCED   = 2
)

// Background modes (MS-EMF BackgroundMode).
const (
	BK_TRANSPARENT = 1
	BK_OPAQUE      = 2
)

// Color adjustment flags (MS-EMF §2.1.5 ColorAdjustment, used in §2.2.2 Values).
const (
	CA_NEGATIVE   = 0x0001
	CA_LOG_FILTER = 0x0002
)

// Illuminant indices (MS-EMF §2.1.19 Illuminant).
const (
	ILLUMINANT_DEVICE_DEFAULT = 0x00
	ILLUMINANT_TUNGSTEN       = 0x01
	ILLUMINANT_B              = 0x02
	ILLUMINANT_DAYLIGHT       = 0x03
	ILLUMINANT_D50            = 0x04
	ILLUMINANT_D55            = 0x05
	ILLUMINANT_D65            = 0x06
	ILLUMINANT_D75            = 0x07
	ILLUMINANT_FLUORESCENT    = 0x08
)

// Flood fill modes (MS-EMF §2.1.13 FloodFill).
const (
	FLOODFILLBORDER  = 0x00000000
	FLOODFILLSURFACE = 0x00000001
)

// Arc kinds for Device.drawArc.
const (
	arcOpen  = 0
	arcChord = 1
	arcPie   = 2
)

const (
	stockObjectFlag = 0x80000000
)

const emfSignature = 0x464D4520 // " EMF"
