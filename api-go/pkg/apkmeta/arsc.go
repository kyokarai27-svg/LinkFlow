package apkmeta

import (
	"encoding/binary"
	"errors"
	"strings"
)

const (
	resTableType        = 0x0002
	resTablePackageType = 0x0200
	resTableTypeType    = 0x0201

	flagEntryComplex = 0x0001
	flagEntryCompact = 0x0008
	flagTypeSparse   = 0x01
	flagTypeOffset16 = 0x02
)

type arscValue struct {
	isRef  bool
	refID  uint32
	strVal string
	lang   string
}

type arscTable struct {
	entries map[uint32][]arscValue
}

func parseARSC(data []byte) (*arscTable, error) {
	if len(data) < 12 {
		return nil, errors.New("apkmeta: resources.arsc too short")
	}
	if binary.LittleEndian.Uint16(data[0:2]) != resTableType {
		return nil, errors.New("apkmeta: invalid resources.arsc header")
	}
	rootHeaderSize := int(binary.LittleEndian.Uint16(data[2:4]))
	if rootHeaderSize < 12 || rootHeaderSize > len(data) {
		return nil, errors.New("apkmeta: invalid resources.arsc header size")
	}

	var globalStrings []string
	tbl := &arscTable{entries: make(map[uint32][]arscValue)}

	offset := rootHeaderSize
	for offset+8 <= len(data) {
		chunkType := binary.LittleEndian.Uint16(data[offset : offset+2])
		headerSize := int(binary.LittleEndian.Uint16(data[offset+2 : offset+4]))
		chunkSize := int(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
		if chunkSize < 8 || headerSize < 8 || offset+chunkSize > len(data) {
			break
		}
		chunk := data[offset : offset+chunkSize]

		switch chunkType {
		case resStringPoolType:
			if globalStrings == nil {
				if p, err := parseStringPool(chunk, headerSize); err == nil {
					globalStrings = p
				}
			}
		case resTablePackageType:
			parseARSCPackage(chunk, headerSize, globalStrings, tbl)
		}
		offset += chunkSize
	}

	return tbl, nil
}

func parseARSCPackage(chunk []byte, headerSize int, globalStrings []string, tbl *arscTable) {
	if len(chunk) < 12 || headerSize > len(chunk) {
		return
	}
	pkgID := binary.LittleEndian.Uint32(chunk[8:12])
	if pkgID > 0xFF {
		return
	}

	offset := headerSize
	for offset+8 <= len(chunk) {
		subType := binary.LittleEndian.Uint16(chunk[offset : offset+2])
		subHeader := int(binary.LittleEndian.Uint16(chunk[offset+2 : offset+4]))
		subSize := int(binary.LittleEndian.Uint32(chunk[offset+4 : offset+8]))
		if subSize < 8 || subHeader < 8 || offset+subSize > len(chunk) {
			break
		}
		if subType == resTableTypeType {
			parseARSCTypeChunk(chunk[offset:offset+subSize], subHeader, uint8(pkgID), globalStrings, tbl)
		}
		offset += subSize
	}
}

func parseARSCTypeChunk(chunk []byte, headerSize int, pkgID uint8, globalStrings []string, tbl *arscTable) {
	// ResTable_type:
	// 0..8: header; 8: id(1); 9: flags(1); 10..12: reserved(2); 12..16: entryCount(4); 16..20: entriesStart(4); 20..: config
	if len(chunk) < 28 || headerSize < 24 || headerSize > len(chunk) {
		return
	}
	typeID := chunk[8]
	flags := chunk[9]
	entryCount := int(binary.LittleEndian.Uint32(chunk[12:16]))
	entriesStart := int(binary.LittleEndian.Uint32(chunk[16:20]))
	if entryCount <= 0 || entryCount > 200000 || entriesStart < headerSize || entriesStart > len(chunk) {
		return
	}

	// ResTable_config language at offset 20 + 8 (size=4, imsi=4, locale=4 -> lang 2 bytes at 28..30)
	lang := ""
	if headerSize >= 30 {
		l0, l1 := chunk[28], chunk[29]
		if l0 >= 'a' && l0 <= 'z' && l1 >= 'a' && l1 <= 'z' {
			lang = string([]byte{l0, l1})
		}
	}

	isSparse := (flags & flagTypeSparse) != 0
	isOffset16 := (flags & flagTypeOffset16) != 0

	for i := 0; i < entryCount; i++ {
		var entryID uint32
		var entryRelOff int

		if isSparse {
			offPos := headerSize + i*4
			if offPos+4 > len(chunk) {
				break
			}
			entryID = uint32(binary.LittleEndian.Uint16(chunk[offPos : offPos+2]))
			rawOff := binary.LittleEndian.Uint16(chunk[offPos+2 : offPos+4])
			if rawOff == 0xFFFF {
				continue
			}
			entryRelOff = int(rawOff) * 4
		} else if isOffset16 {
			offPos := headerSize + i*2
			if offPos+2 > len(chunk) {
				break
			}
			rawOff := binary.LittleEndian.Uint16(chunk[offPos : offPos+2])
			if rawOff == 0xFFFF {
				continue
			}
			entryID = uint32(i)
			entryRelOff = int(rawOff) * 4
		} else {
			offPos := headerSize + i*4
			if offPos+4 > len(chunk) {
				break
			}
			rawOff := binary.LittleEndian.Uint32(chunk[offPos : offPos+4])
			if rawOff == 0xFFFFFFFF {
				continue
			}
			entryID = uint32(i)
			entryRelOff = int(rawOff)
		}

		pos := entriesStart + entryRelOff
		if pos < entriesStart || pos+8 > len(chunk) {
			continue
		}

		resID := (uint32(pkgID) << 24) | (uint32(typeID) << 16) | (entryID & 0xFFFF)
		entryFlags := binary.LittleEndian.Uint16(chunk[pos+2 : pos+4])

		var dataType byte
		var dataVal uint32
		if (entryFlags & flagEntryCompact) != 0 {
			// Compact entry (8 bytes): key(2), flags(2), data(4); dataType is high byte of flags
			dataType = byte(entryFlags >> 8)
			dataVal = binary.LittleEndian.Uint32(chunk[pos+4 : pos+8])
		} else {
			if (entryFlags & flagEntryComplex) != 0 {
				continue
			}
			entrySize := int(binary.LittleEndian.Uint16(chunk[pos : pos+2]))
			if entrySize < 8 || pos+entrySize+8 > len(chunk) {
				continue
			}
			valOff := pos + entrySize
			dataType = chunk[valOff+3]
			dataVal = binary.LittleEndian.Uint32(chunk[valOff+4 : valOff+8])
		}

		switch dataType {
		case attrTypeString:
			if s := getPoolString(globalStrings, int32(dataVal)); s != "" {
				tbl.entries[resID] = append(tbl.entries[resID], arscValue{strVal: s, lang: lang})
			}
		case attrTypeReference:
			if dataVal != 0 && dataVal != resID {
				tbl.entries[resID] = append(tbl.entries[resID], arscValue{isRef: true, refID: dataVal, lang: lang})
			}
		}
	}
}

func (t *arscTable) resolveString(resID uint32) string {
	return t.resolveStringDepth(resID, 0)
}

func (t *arscTable) resolveStringDepth(resID uint32, depth int) string {
	if t == nil || depth > 5 {
		return ""
	}
	vals := t.entries[resID]
	if len(vals) == 0 {
		return ""
	}
	best := ""
	bestScore := -1
	for _, v := range vals {
		s := v.strVal
		if v.isRef {
			s = t.resolveStringDepth(v.refID, depth+1)
		}
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		sc := 10
		if v.lang == "zh" {
			sc = 30
		} else if v.lang == "" {
			sc = 25
		} else if v.lang == "en" {
			sc = 20
		}
		if sc > bestScore {
			bestScore = sc
			best = s
		}
	}
	return best
}

func (t *arscTable) resolveCandidates(resID uint32) []string {
	return t.resolveCandidatesDepth(resID, 0)
}

func (t *arscTable) resolveCandidatesDepth(resID uint32, depth int) []string {
	if t == nil || depth > 5 {
		return nil
	}
	vals := t.entries[resID]
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		if v.isRef {
			out = append(out, t.resolveCandidatesDepth(v.refID, depth+1)...)
		} else if v.strVal != "" {
			out = append(out, v.strVal)
		}
	}
	return out
}
