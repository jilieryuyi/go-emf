package emf

import (
	"encoding/binary"
	"fmt"
)

// objectRecordSize 返回对象表四条固定记录的完整字段大小（含 8 字节公共头）。
func objectRecordSize(typ uint32) int {
	switch typ {
	case EMR_CREATEBRUSHINDIRECT:
		return 24
	case EMR_CREATEPEN:
		return 28
	case EMR_SELECTOBJECT, EMR_DELETEOBJECT:
		return 12
	}
	return 0
}

// frameObjectRecord 在修改对象表或 DC 选择前校验对象记录。
// MS-EMF §2.3.7/§2.3.8 的 Size 必须四字节对齐；本节四条记录的最小字段本身
// 已四对齐，而 AlignmentPadding 最多 3 字节，因此规范允许的 Size 只能是
// 对应字段总长。声明的对齐多余字段按畸形拒绝；声明外的直接调用尾随字节忽略。
// 返回 nil, nil 表示兼容模式已记录诊断且调用方必须跳过记录。
func (e *EMF) frameObjectRecord(typ uint32, rec []byte) ([]byte, error) {
	required := objectRecordSize(typ)
	if required == 0 {
		if e.opts.Strict {
			return nil, malformed(ErrInvalidEMF, e.off, e.idx, typ, "unknown object table record")
		}
		e.addDiagnostic(typ, "unknown object table record")
		return nil, nil
	}
	fail := func(kind error, msg string) ([]byte, error) {
		if !e.opts.Strict {
			e.addDiagnostic(typ, msg)
			return nil, nil
		}
		return nil, malformed(kind, e.off, e.idx, typ, msg)
	}
	name := RecordName(typ)
	if len(rec) < required {
		return fail(ErrTruncated, name+" record truncated")
	}
	declared := binary.LittleEndian.Uint32(rec[4:8])
	if declared%4 != 0 {
		return fail(ErrInvalidEMF, name+" record Size is not 4-byte aligned")
	}
	if declared < uint32(required) {
		return fail(ErrInvalidEMF, name+" record Size is smaller than its fixed fields")
	}
	if uint64(declared) > uint64(len(rec)) {
		return fail(ErrTruncated, name+" record Size exceeds available data")
	}
	if int(declared) != required {
		return fail(ErrInvalidEMF, name+" record has extra declared bytes beyond its fixed fields")
	}
	return rec[:required], nil
}

func isStockObjectID(id uint32) bool {
	switch id {
	case 0x00, 0x01, 0x02, 0x03, 0x04, 0x05,
		0x06, 0x07, 0x08,
		0x0A, 0x0B, 0x0C, 0x0D, 0x0E,
		0x0F, 0x10, 0x11, 0x12, 0x13:
		return true
	}
	return false
}

func (e *EMF) playObjectRecord(typ uint32, rec []byte) error {
	framed, err := e.frameObjectRecord(typ, rec)
	if err != nil || framed == nil {
		return err
	}
	rec = framed
	// 校验通过后只读取完整的固定字段；声明外尾随数据不进入对象状态。
	switch typ {
	case EMR_CREATEBRUSHINDIRECT:
		style := binary.LittleEndian.Uint32(rec[12:16])
		color := readColorRef(rec, 16)
		hatch := binary.LittleEndian.Uint32(rec[20:24])
		switch style {
		case BS_SOLID, BS_HATCHED:
			if color.Reserved != 0 {
				return e.objectSemanticFailure(typ, ErrInvalidEMF, "brush ColorRef.Reserved must be 0x00")
			}
			// [MS-WMF] §2.1.1.12 的 0..5 与 MS-EMF §2.1.17 扩展的 6..11。
			if style == BS_HATCHED && hatch > HS_DITHEREDBKCLR {
				return e.objectSemanticFailure(typ, ErrInvalidEMF, "invalid EMR_CREATEBRUSHINDIRECT hatch style")
			}
		case BS_NULL:
			// MS-EMF §2.2.12：BS_NULL 的 Color 与 BrushHatch 应被忽略；
			// 保留线格式值供状态观察，但不得把它们当作绘制约束。
		default:
			return e.objectSemanticFailure(typ, ErrInvalidEMF, "EMR_CREATEBRUSHINDIRECT supports only BS_SOLID, BS_HATCHED, or BS_NULL")
		}
		obj := &brushObj{brush: LogBrush{Style: style, Color: color, Hatch: hatch}}
		if err := e.dc.createObject(binary.LittleEndian.Uint32(rec[8:12]), obj, e.opts.Limits.normalized().MaxObjects); err != nil {
			return e.limitError(typ, "MaxObjects exceeded")
		}
	case EMR_CREATEPEN:
		style := binary.LittleEndian.Uint32(rec[12:16])
		rawWidth := binary.LittleEndian.Uint32(rec[16:20])
		color := readColorRef(rec, 24)
		lineStyle := style & PS_STYLE_MASK
		geometric := style&PS_GEOMETRIC != 0
		if lineStyle > PS_ALTERNATE {
			return e.objectSemanticFailure(typ, ErrInvalidEMF, "invalid EMR_CREATEPEN line style")
		}
		if geometric && lineStyle == PS_ALTERNATE {
			return e.objectSemanticFailure(typ, ErrInvalidEMF, "PS_ALTERNATE requires PS_COSMETIC")
		}
		if !geometric && rawWidth != 1 {
			return e.objectSemanticFailure(typ, ErrInvalidEMF, "cosmetic pen width must be 1")
		}
		if color.Reserved != 0 {
			return e.objectSemanticFailure(typ, ErrInvalidEMF, "pen ColorRef.Reserved must be 0x00")
		}
		// Width.y 按 §2.2.19 忽略；这里既不读取也不校验它。几何笔宽保留为
		// 原始 u32 数值，不裁剪负位型或超出有符号范围的值；单位/消费语义未审计。
		width := float64(rawWidth)
		if !geometric {
			width = 1
		}
		obj := &penObj{width: width, color: color, style: style}
		if err := e.dc.createObject(binary.LittleEndian.Uint32(rec[8:12]), obj, e.opts.Limits.normalized().MaxObjects); err != nil {
			return e.limitError(typ, "MaxObjects exceeded")
		}
	case EMR_SELECTOBJECT:
		ih := binary.LittleEndian.Uint32(rec[8:12])
		if ih == 0 {
			return e.objectSemanticFailure(typ, ErrInvalidEMF, "EMR_SELECTOBJECT object index must not be zero")
		}
		if ih&stockObjectFlag != 0 {
			stockID := ih &^ stockObjectFlag
			if !isStockObjectID(stockID) {
				return e.objectSemanticFailure(typ, ErrInvalidEMF, fmt.Sprintf("invalid StockObject id %#x", stockID))
			}
			// 私有 selectObject 的旧分派把低位 0xA 当作 SYSTEM_FONT 近似，
			// 但规范中 0xA 是 OEM_FIXED_FONT。新线格式入口不得沿用这一别名。
			if stockID == 0x0A || (stockID > 0x08 && stockID != 0x0D && stockID != defaultPaletteStockID && stockID != stockDCBrushID && stockID != stockDCPenID) {
				return e.clipUnsupported(typ, fmt.Sprintf("StockObject %#x selection is not implemented", stockID))
			}
			if !e.dc.selectObject(ih) {
				return e.clipUnsupported(typ, fmt.Sprintf("StockObject %#x selection is not implemented", stockID))
			}
			return nil
		}
		if e.dc.selectObject(ih) {
			return nil
		}
		if _, ok := e.dc.objects[ih]; ok {
			return e.clipUnsupported(typ, "selection of this object type is not implemented")
		}
		return e.objectSemanticFailure(typ, ErrInvalidEMF, fmt.Sprintf("EMR_SELECTOBJECT references missing object %d", ih))
	case EMR_DELETEOBJECT:
		ih := binary.LittleEndian.Uint32(rec[8:12])
		if ih == 0 {
			return e.objectSemanticFailure(typ, ErrInvalidEMF, "EMR_DELETEOBJECT object index must not be zero")
		}
		if ih&stockObjectFlag != 0 {
			return e.objectSemanticFailure(typ, ErrInvalidEMF, "stock objects cannot be deleted")
		}
		// 保留既有私有生命周期契约：缺失或重复删除普通句柄是无害的。
		// 规范未在已读条款中明确该错误类别，本批不把它提升为 malformed。
		e.dc.deleteObject(ih)
		return nil
	}
	return nil
}

// objectSemanticFailure 区分结构诊断与规范字段约束：两者都不提交任何状态。
func (e *EMF) objectSemanticFailure(typ uint32, kind error, msg string) error {
	if !e.opts.Strict {
		e.addDiagnostic(typ, msg)
		return nil
	}
	return malformed(kind, e.off, e.idx, typ, msg)
}
