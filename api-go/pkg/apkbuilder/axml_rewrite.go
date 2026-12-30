package apkbuilder

import (
	"bytes"
	"encoding/binary"
	"errors"
	"unicode/utf16"
)

const (
	resXMLType          = 0x0003
	resStringPoolType   = 0x0001
	resTableType        = 0x0002
	resTablePackageType = 0x0200
	flagUTF8StringPool  = 1 << 8
)

// RewriteAXMLStrings 精确替换二进制 AndroidManifest.xml 字符串池中的占位字符串,
// 自动重算 UTF-8/UTF-16 偏移、4 字节对齐与 chunk 长度。
func RewriteAXMLStrings(data []byte, replacements map[string]string) ([]byte, error) {
	if len(data) < 8 {
		return nil, errors.New("apkbuilder: AXML too short")
	}
	if binary.LittleEndian.Uint16(data[0:2]) != resXMLType {
		return nil, errors.New("apkbuilder: invalid AXML magic")
	}
	rootHeaderSize := int(binary.LittleEndian.Uint16(data[2:4]))
	if rootHeaderSize < 8 || rootHeaderSize+8 > len(data) {
		return nil, errors.New("apkbuilder: invalid AXML header size")
	}

	spStart := rootHeaderSize
	if binary.LittleEndian.Uint16(data[spStart:spStart+2]) != resStringPoolType {
		return nil, errors.New("apkbuilder: first AXML chunk is not string pool")
	}
	spHeaderSize := int(binary.LittleEndian.Uint16(data[spStart+2 : spStart+4]))
	spChunkSize := int(binary.LittleEndian.Uint32(data[spStart+4 : spStart+8]))
	if spHeaderSize < 28 || spChunkSize < spHeaderSize || spStart+spChunkSize > len(data) {
		return nil, errors.New("apkbuilder: invalid string pool chunk bounds")
	}

	sp := data[spStart : spStart+spChunkSize]
	stringCount := int(binary.LittleEndian.Uint32(sp[8:12]))
	styleCount := int(binary.LittleEndian.Uint32(sp[12:16]))
	flags := binary.LittleEndian.Uint32(sp[16:20])
	stringsStart := int(binary.LittleEndian.Uint32(sp[20:24]))
	stylesStart := int(binary.LittleEndian.Uint32(sp[24:28]))

	if spHeaderSize+(stringCount+styleCount)*4 > len(sp) || stringsStart > len(sp) {
		return nil, errors.New("apkbuilder: string pool offsets out of bounds")
	}

	isUTF8 := (flags & flagUTF8StringPool) != 0
	vals := make([]string, stringCount)
	for i := 0; i < stringCount; i++ {
		relOff := int(binary.LittleEndian.Uint32(sp[spHeaderSize+i*4 : spHeaderSize+i*4+4]))
		pos := stringsStart + relOff
		if pos < stringsStart || pos >= len(sp) {
			continue
		}
		if isUTF8 {
			_, n1 := decUTF8Len(sp[pos:])
			pos += n1
			if pos >= len(sp) {
				continue
			}
			bLen, n2 := decUTF8Len(sp[pos:])
			pos += n2
			if pos+bLen <= len(sp) {
				vals[i] = string(sp[pos : pos+bLen])
			}
		} else {
			cLen, n := decUTF16Len(sp[pos:])
			pos += n
			if pos+cLen*2 <= len(sp) {
				u16 := make([]uint16, cLen)
				for j := 0; j < cLen; j++ {
					u16[j] = binary.LittleEndian.Uint16(sp[pos+j*2 : pos+j*2+2])
				}
				vals[i] = string(utf16.Decode(u16))
			}
		}
	}

	for i, s := range vals {
		if rep, ok := replacements[s]; ok {
			vals[i] = rep
		}
	}

	// Re-encode string data (keep original UTF-8 / UTF-16 encoding flag)
	var strBuf bytes.Buffer
	newOffsets := make([]uint32, stringCount)
	for i, s := range vals {
		newOffsets[i] = uint32(strBuf.Len())
		if isUTF8 {
			u16Len := len(utf16.Encode([]rune(s)))
			writeUTF8Len(&strBuf, u16Len)
			writeUTF8Len(&strBuf, len(s))
			strBuf.WriteString(s)
			strBuf.WriteByte(0)
		} else {
			u16 := utf16.Encode([]rune(s))
			writeUTF16Len(&strBuf, len(u16))
			for _, c := range u16 {
				_ = binary.Write(&strBuf, binary.LittleEndian, c)
			}
			_ = binary.Write(&strBuf, binary.LittleEndian, uint16(0))
		}
	}
	for strBuf.Len()%4 != 0 {
		strBuf.WriteByte(0)
	}

	// Preserve existing style offsets & style data if present
	styleOffsets := sp[spHeaderSize+stringCount*4 : spHeaderSize+(stringCount+styleCount)*4]
	var styleData []byte
	if styleCount > 0 && stylesStart > 0 && stylesStart <= len(sp) {
		styleData = sp[stylesStart:]
	}

	newStringsStart := uint32(spHeaderSize + (stringCount+styleCount)*4)
	newStylesStart := uint32(0)
	if styleCount > 0 {
		newStylesStart = newStringsStart + uint32(strBuf.Len())
	}
	newSPChunkSize := int(newStringsStart) + strBuf.Len() + len(styleData)
	for newSPChunkSize%4 != 0 {
		styleData = append(styleData, 0)
		newSPChunkSize++
	}

	var newSP bytes.Buffer
	_ = binary.Write(&newSP, binary.LittleEndian, uint16(resStringPoolType))
	_ = binary.Write(&newSP, binary.LittleEndian, uint16(spHeaderSize))
	_ = binary.Write(&newSP, binary.LittleEndian, uint32(newSPChunkSize))
	_ = binary.Write(&newSP, binary.LittleEndian, uint32(stringCount))
	_ = binary.Write(&newSP, binary.LittleEndian, uint32(styleCount))
	_ = binary.Write(&newSP, binary.LittleEndian, flags)
	_ = binary.Write(&newSP, binary.LittleEndian, newStringsStart)
	_ = binary.Write(&newSP, binary.LittleEndian, newStylesStart)
	if spHeaderSize > 28 {
		newSP.Write(sp[28:spHeaderSize])
	}
	for _, off := range newOffsets {
		_ = binary.Write(&newSP, binary.LittleEndian, off)
	}
	newSP.Write(styleOffsets)
	newSP.Write(strBuf.Bytes())
	newSP.Write(styleData)

	tail := data[spStart+spChunkSize:]
	newTotal := rootHeaderSize + newSP.Len() + len(tail)

	var out bytes.Buffer
	out.Grow(newTotal)
	out.Write(data[:rootHeaderSize])
	outBytes := out.Bytes()
	binary.LittleEndian.PutUint32(outBytes[4:8], uint32(newTotal))
	out.Write(newSP.Bytes())
	out.Write(tail)
	return out.Bytes(), nil
}

// RewriteARSCPackageName 同步修改 resources.arsc 内 ResTable_package 的 128-UTF16 包名字段。
func RewriteARSCPackageName(data []byte, newPkg string) []byte {
	if len(data) < 12 || binary.LittleEndian.Uint16(data[0:2]) != resTableType {
		return data
	}
	rootHeader := int(binary.LittleEndian.Uint16(data[2:4]))
	if rootHeader < 12 || rootHeader > len(data) {
		return data
	}
	out := make([]byte, len(data))
	copy(out, data)

	offset := rootHeader
	for offset+8 <= len(out) {
		chunkType := binary.LittleEndian.Uint16(out[offset : offset+2])
		chunkSize := int(binary.LittleEndian.Uint32(out[offset+4 : offset+8]))
		if chunkSize < 8 || offset+chunkSize > len(out) {
			break
		}
		if chunkType == resTablePackageType && chunkSize >= 12+256 {
			// ResTable_package: header(8) + id(4) + name(256 bytes = 128 uint16)
			nameOff := offset + 12
			for i := 0; i < 256; i++ {
				out[nameOff+i] = 0
			}
			u16 := utf16.Encode([]rune(newPkg))
			if len(u16) > 127 {
				u16 = u16[:127]
			}
			for i, c := range u16 {
				binary.LittleEndian.PutUint16(out[nameOff+i*2:nameOff+i*2+2], c)
			}
		}
		offset += chunkSize
	}
	return out
}

func decUTF8Len(b []byte) (int, int) {
	if len(b) == 0 {
		return 0, 0
	}
	v := int(b[0])
	if (v & 0x80) == 0 {
		return v, 1
	}
	if len(b) < 2 {
		return 0, 1
	}
	return ((v & 0x7F) << 8) | int(b[1]), 2
}

func decUTF16Len(b []byte) (int, int) {
	if len(b) < 2 {
		return 0, len(b)
	}
	v := int(binary.LittleEndian.Uint16(b[0:2]))
	if (v & 0x8000) == 0 {
		return v, 2
	}
	if len(b) < 4 {
		return 0, 2
	}
	lo := int(binary.LittleEndian.Uint16(b[2:4]))
	return ((v & 0x7FFF) << 16) | lo, 4
}

func writeUTF8Len(w *bytes.Buffer, n int) {
	if n > 0x7F {
		w.WriteByte(byte(0x80 | ((n >> 8) & 0x7F)))
		w.WriteByte(byte(n & 0xFF))
	} else {
		w.WriteByte(byte(n))
	}
}

func writeUTF16Len(w *bytes.Buffer, n int) {
	if n > 0x7FFF {
		_ = binary.Write(w, binary.LittleEndian, uint16(0x8000|((n>>16)&0x7FFF)))
		_ = binary.Write(w, binary.LittleEndian, uint16(n&0xFFFF))
	} else {
		_ = binary.Write(w, binary.LittleEndian, uint16(n))
	}
}
