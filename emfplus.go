package emf

import "encoding/binary"

const emfPlusCommentID = 0x2B464D45

// ContainsEMFPlus reports whether data contains an EMR_COMMENT carrying an
// EMF+ payload ("EMF+" comment identifier).
func ContainsEMFPlus(data []byte) bool {
	for off := 0; off+16 <= len(data); {
		typ := binary.LittleEndian.Uint32(data[off:])
		size := int(binary.LittleEndian.Uint32(data[off+4:]))
		if size < 8 || off+size > len(data) {
			break
		}
		if typ == EMR_COMMENT && size >= 16 {
			dataSize := int(binary.LittleEndian.Uint32(data[off+8 : off+12]))
			payload := data[off+12 : off+size]
			if dataSize > len(payload) {
				dataSize = len(payload)
			}
			if dataSize >= 4 && binary.LittleEndian.Uint32(payload[:4]) == emfPlusCommentID {
				return true
			}
		}
		off += size
	}
	return false
}

// EMF+ record types (MS-EMFPLUS §2.1.1 RecordType).
const (
	EmfPlusRecordTypeHeader                  uint16 = 0x4001
	EmfPlusRecordTypeEndOfFile               uint16 = 0x4002
	EmfPlusRecordTypeComment                 uint16 = 0x4003
	EmfPlusRecordTypeGetDC                   uint16 = 0x4004
	EmfPlusRecordTypeMultiFormatStart        uint16 = 0x4005
	EmfPlusRecordTypeMultiFormatSection      uint16 = 0x4006
	EmfPlusRecordTypeMultiFormatEnd          uint16 = 0x4007
	EmfPlusRecordTypeObject                  uint16 = 0x4008
	EmfPlusRecordTypeClear                   uint16 = 0x4009
	EmfPlusRecordTypeFillRects               uint16 = 0x400A
	EmfPlusRecordTypeDrawRects               uint16 = 0x400B
	EmfPlusRecordTypeFillPolygon             uint16 = 0x400C
	EmfPlusRecordTypeDrawLines               uint16 = 0x400D
	EmfPlusRecordTypeFillEllipse             uint16 = 0x400E
	EmfPlusRecordTypeDrawEllipse             uint16 = 0x400F
	EmfPlusRecordTypeFillPie                 uint16 = 0x4010
	EmfPlusRecordTypeDrawPie                 uint16 = 0x4011
	EmfPlusRecordTypeDrawArc                 uint16 = 0x4012
	EmfPlusRecordTypeFillRegion              uint16 = 0x4013
	EmfPlusRecordTypeFillPath                uint16 = 0x4014
	EmfPlusRecordTypeDrawPath                uint16 = 0x4015
	EmfPlusRecordTypeFillClosedCurve         uint16 = 0x4016
	EmfPlusRecordTypeDrawClosedCurve         uint16 = 0x4017
	EmfPlusRecordTypeDrawCurve               uint16 = 0x4018
	EmfPlusRecordTypeDrawBeziers             uint16 = 0x4019
	EmfPlusRecordTypeDrawImage               uint16 = 0x401A
	EmfPlusRecordTypeDrawImagePoints         uint16 = 0x401B
	EmfPlusRecordTypeDrawString              uint16 = 0x401C
	EmfPlusRecordTypeSetRenderingOrigin      uint16 = 0x401D
	EmfPlusRecordTypeSetAntiAliasMode        uint16 = 0x401E
	EmfPlusRecordTypeSetTextRenderingHint    uint16 = 0x401F
	EmfPlusRecordTypeSetTextContrast         uint16 = 0x4020
	EmfPlusRecordTypeSetInterpolationMode    uint16 = 0x4021
	EmfPlusRecordTypeSetPixelOffsetMode      uint16 = 0x4022
	EmfPlusRecordTypeSetCompositingMode      uint16 = 0x4023
	EmfPlusRecordTypeSetCompositingQuality   uint16 = 0x4024
	EmfPlusRecordTypeSave                    uint16 = 0x4025
	EmfPlusRecordTypeRestore                 uint16 = 0x4026
	EmfPlusRecordTypeBeginContainer          uint16 = 0x4027
	EmfPlusRecordTypeBeginContainerNoParams  uint16 = 0x4028
	EmfPlusRecordTypeEndContainer            uint16 = 0x4029
	EmfPlusRecordTypeSetWorldTransform       uint16 = 0x402A
	EmfPlusRecordTypeResetWorldTransform     uint16 = 0x402B
	EmfPlusRecordTypeMultiplyWorldTransform  uint16 = 0x402C
	EmfPlusRecordTypeTranslateWorldTransform uint16 = 0x402D
	EmfPlusRecordTypeScaleWorldTransform     uint16 = 0x402E
	EmfPlusRecordTypeRotateWorldTransform    uint16 = 0x402F
	EmfPlusRecordTypeSetPageTransform        uint16 = 0x4030
	EmfPlusRecordTypeResetClip               uint16 = 0x4031
	EmfPlusRecordTypeSetClipRect             uint16 = 0x4032
	EmfPlusRecordTypeSetClipPath             uint16 = 0x4033
	EmfPlusRecordTypeSetClipRegion           uint16 = 0x4034
	EmfPlusRecordTypeOffsetClip              uint16 = 0x4035
	EmfPlusRecordTypeDrawDriverString        uint16 = 0x4036
	EmfPlusRecordTypeStrokeFillPath          uint16 = 0x4037
	EmfPlusRecordTypeSerializableObject      uint16 = 0x4038
	EmfPlusRecordTypeSetTSGraphics           uint16 = 0x4039
	EmfPlusRecordTypeSetTSClip               uint16 = 0x403A
)

var emfPlusRecordNames = map[uint16]string{
	EmfPlusRecordTypeHeader:                  "Header",
	EmfPlusRecordTypeEndOfFile:               "EndOfFile",
	EmfPlusRecordTypeComment:                 "Comment",
	EmfPlusRecordTypeGetDC:                   "GetDC",
	EmfPlusRecordTypeMultiFormatStart:        "MultiFormatStart",
	EmfPlusRecordTypeMultiFormatSection:      "MultiFormatSection",
	EmfPlusRecordTypeMultiFormatEnd:          "MultiFormatEnd",
	EmfPlusRecordTypeObject:                  "Object",
	EmfPlusRecordTypeClear:                   "Clear",
	EmfPlusRecordTypeFillRects:               "FillRects",
	EmfPlusRecordTypeDrawRects:               "DrawRects",
	EmfPlusRecordTypeFillPolygon:             "FillPolygon",
	EmfPlusRecordTypeDrawLines:               "DrawLines",
	EmfPlusRecordTypeFillEllipse:             "FillEllipse",
	EmfPlusRecordTypeDrawEllipse:             "DrawEllipse",
	EmfPlusRecordTypeFillPie:                 "FillPie",
	EmfPlusRecordTypeDrawPie:                 "DrawPie",
	EmfPlusRecordTypeDrawArc:                 "DrawArc",
	EmfPlusRecordTypeFillRegion:              "FillRegion",
	EmfPlusRecordTypeFillPath:                "FillPath",
	EmfPlusRecordTypeDrawPath:                "DrawPath",
	EmfPlusRecordTypeFillClosedCurve:         "FillClosedCurve",
	EmfPlusRecordTypeDrawClosedCurve:         "DrawClosedCurve",
	EmfPlusRecordTypeDrawCurve:               "DrawCurve",
	EmfPlusRecordTypeDrawBeziers:             "DrawBeziers",
	EmfPlusRecordTypeDrawImage:               "DrawImage",
	EmfPlusRecordTypeDrawImagePoints:         "DrawImagePoints",
	EmfPlusRecordTypeDrawString:              "DrawString",
	EmfPlusRecordTypeSetRenderingOrigin:      "SetRenderingOrigin",
	EmfPlusRecordTypeSetAntiAliasMode:        "SetAntiAliasMode",
	EmfPlusRecordTypeSetTextRenderingHint:    "SetTextRenderingHint",
	EmfPlusRecordTypeSetTextContrast:         "SetTextContrast",
	EmfPlusRecordTypeSetInterpolationMode:    "SetInterpolationMode",
	EmfPlusRecordTypeSetPixelOffsetMode:      "SetPixelOffsetMode",
	EmfPlusRecordTypeSetCompositingMode:      "SetCompositingMode",
	EmfPlusRecordTypeSetCompositingQuality:   "SetCompositingQuality",
	EmfPlusRecordTypeSave:                    "Save",
	EmfPlusRecordTypeRestore:                 "Restore",
	EmfPlusRecordTypeBeginContainer:          "BeginContainer",
	EmfPlusRecordTypeBeginContainerNoParams:  "BeginContainerNoParams",
	EmfPlusRecordTypeEndContainer:            "EndContainer",
	EmfPlusRecordTypeSetWorldTransform:       "SetWorldTransform",
	EmfPlusRecordTypeResetWorldTransform:     "ResetWorldTransform",
	EmfPlusRecordTypeMultiplyWorldTransform:  "MultiplyWorldTransform",
	EmfPlusRecordTypeTranslateWorldTransform: "TranslateWorldTransform",
	EmfPlusRecordTypeScaleWorldTransform:     "ScaleWorldTransform",
	EmfPlusRecordTypeRotateWorldTransform:    "RotateWorldTransform",
	EmfPlusRecordTypeSetPageTransform:        "SetPageTransform",
	EmfPlusRecordTypeResetClip:               "ResetClip",
	EmfPlusRecordTypeSetClipRect:             "SetClipRect",
	EmfPlusRecordTypeSetClipPath:             "SetClipPath",
	EmfPlusRecordTypeSetClipRegion:           "SetClipRegion",
	EmfPlusRecordTypeOffsetClip:              "OffsetClip",
	EmfPlusRecordTypeDrawDriverString:        "DrawDriverString",
	EmfPlusRecordTypeStrokeFillPath:          "StrokeFillPath",
	EmfPlusRecordTypeSerializableObject:      "SerializableObject",
	EmfPlusRecordTypeSetTSGraphics:           "SetTSGraphics",
	EmfPlusRecordTypeSetTSClip:               "SetTSClip",
}

// EMFPlusRecordName returns the MS-EMFPLUS record type name.
func EMFPlusRecordName(typ uint16) string {
	if name, ok := emfPlusRecordNames[typ]; ok {
		return "EmfPlus" + name
	}
	return "EmfPlusUnknown"
}
