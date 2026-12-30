package apkmeta

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

func buildSyntheticAXML(utf8Pool bool) []byte {
	poolStrings := []string{"manifest", "package", "versionName", "versionCode", "com.example.demoapp", "2.4.1"}

	// 1. Build string pool payload
	var strData bytes.Buffer
	offsets := make([]uint32, len(poolStrings))
	for i, s := range poolStrings {
		offsets[i] = uint32(strData.Len())
		if utf8Pool {
			strData.WriteByte(byte(len(s)))
			strData.WriteByte(byte(len(s)))
			strData.WriteString(s)
			strData.WriteByte(0)
		} else {
			u16 := utf16.Encode([]rune(s))
			_ = binary.Write(&strData, binary.LittleEndian, uint16(len(u16)))
			for _, c := range u16 {
				_ = binary.Write(&strData, binary.LittleEndian, c)
			}
			_ = binary.Write(&strData, binary.LittleEndian, uint16(0))
		}
	}
	for strData.Len()%4 != 0 {
		strData.WriteByte(0)
	}

	var sp bytes.Buffer
	spHeaderSize := uint16(28)
	stringsStart := uint32(28 + len(poolStrings)*4)
	spTotalSize := stringsStart + uint32(strData.Len())
	flags := uint32(0)
	if utf8Pool {
		flags = flagUTF8StringPool
	}
	_ = binary.Write(&sp, binary.LittleEndian, uint16(resStringPoolType))
	_ = binary.Write(&sp, binary.LittleEndian, spHeaderSize)
	_ = binary.Write(&sp, binary.LittleEndian, spTotalSize)
	_ = binary.Write(&sp, binary.LittleEndian, uint32(len(poolStrings)))
	_ = binary.Write(&sp, binary.LittleEndian, uint32(0)) // styleCount
	_ = binary.Write(&sp, binary.LittleEndian, flags)
	_ = binary.Write(&sp, binary.LittleEndian, stringsStart)
	_ = binary.Write(&sp, binary.LittleEndian, uint32(0)) // stylesStart
	for _, off := range offsets {
		_ = binary.Write(&sp, binary.LittleEndian, off)
	}
	sp.Write(strData.Bytes())

	// 2. Build StartElement chunk for <manifest package="com.example.demoapp" versionName="2.4.1" versionCode=20401>
	var se bytes.Buffer
	seHeaderSize := uint16(16)
	attrCount := uint16(3)
	seTotalSize := uint32(16 + 20 + int(attrCount)*20)
	_ = binary.Write(&se, binary.LittleEndian, uint16(resXMLStartElement))
	_ = binary.Write(&se, binary.LittleEndian, seHeaderSize)
	_ = binary.Write(&se, binary.LittleEndian, seTotalSize)
	_ = binary.Write(&se, binary.LittleEndian, uint32(1))  // lineNumber
	_ = binary.Write(&se, binary.LittleEndian, int32(-1))  // comment
	_ = binary.Write(&se, binary.LittleEndian, int32(-1))  // ns
	_ = binary.Write(&se, binary.LittleEndian, uint32(0))  // name = "manifest"
	_ = binary.Write(&se, binary.LittleEndian, uint16(20)) // attrStart
	_ = binary.Write(&se, binary.LittleEndian, uint16(20)) // attrSize
	_ = binary.Write(&se, binary.LittleEndian, attrCount)  // attrCount
	_ = binary.Write(&se, binary.LittleEndian, uint16(0))  // idIndex
	_ = binary.Write(&se, binary.LittleEndian, uint16(0))  // classIndex
	_ = binary.Write(&se, binary.LittleEndian, uint16(0))  // styleIndex

	writeAttr := func(nameIdx uint32, rawVal int32, typ byte, val uint32) {
		_ = binary.Write(&se, binary.LittleEndian, int32(-1)) // ns
		_ = binary.Write(&se, binary.LittleEndian, nameIdx)
		_ = binary.Write(&se, binary.LittleEndian, rawVal)
		_ = binary.Write(&se, binary.LittleEndian, uint16(8))
		_ = binary.Write(&se, binary.LittleEndian, byte(0))
		_ = binary.Write(&se, binary.LittleEndian, typ)
		_ = binary.Write(&se, binary.LittleEndian, val)
	}
	writeAttr(1, 4, attrTypeString, 4)
	writeAttr(2, 5, attrTypeString, 5)
	writeAttr(3, -1, attrTypeIntDec, 20401)

	// 3. Wrap in RES_XML_TYPE root
	var root bytes.Buffer
	total := uint32(8 + sp.Len() + se.Len())
	_ = binary.Write(&root, binary.LittleEndian, uint16(resXMLType))
	_ = binary.Write(&root, binary.LittleEndian, uint16(8))
	_ = binary.Write(&root, binary.LittleEndian, total)
	root.Write(sp.Bytes())
	root.Write(se.Bytes())
	return root.Bytes()
}

func TestParseAPKUTF8AndUTF16(t *testing.T) {
	for _, utf8Pool := range []bool{false, true} {
		var zbuf bytes.Buffer
		zw := zip.NewWriter(&zbuf)
		fw, err := zw.Create("AndroidManifest.xml")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write(buildSyntheticAXML(utf8Pool))
		_ = zw.Close()

		meta, err := ParseReaderAt(bytes.NewReader(zbuf.Bytes()), int64(zbuf.Len()))
		if err != nil {
			t.Fatalf("utf8=%v ParseReaderAt failed: %v", utf8Pool, err)
		}
		if meta.PackageName != "com.example.demoapp" || meta.VersionName != "2.4.1" || meta.VersionCode != 20401 {
			t.Fatalf("utf8=%v unexpected meta: %+v", utf8Pool, meta)
		}
	}

	// Malformed input must return error cleanly, never panic
	if _, err := ParseBinaryManifest([]byte("not-an-axml")); err == nil {
		t.Fatalf("expected error on invalid axml")
	}
}
