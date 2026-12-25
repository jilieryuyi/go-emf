package emf

import "encoding/binary"

// EMF+ 标识（MS-EMFPLUS）：嵌在 MS-EMF EMR_COMMENT 的 CommentIdentifier。
// 小端字节为 'E','M','F','+' → 0x2B464D45。
const emfPlusCommentID = 0x2B464D45

// ContainsEMFPlus 报告元文件是否在 EMR_COMMENT 中携带 EMF+ 记录（MS-EMF §2.3.3 / MS-EMFPLUS）。
// 纯 Go 矢量回放目前不解析 EMF+；含 EMF+ 且无嵌入 DIB 时 RenderToImage 常为白底。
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
