package images

import (
	"bytes"
	"encoding/binary"
	"iter"

	"louis14/pkg/graphics"
)

// readExifOrientation returns the orientation recorded in an image's EXIF
// metadata, or the default when there is none: SkExif::Parse's fOrigin
// (EXIF tag 0x0112 in IFD0). For JPEG this is what
// ImageDecoder::ApplyExifMetadata (platform/image-decoders/
// image_decoder.cc:1008-1018 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b)
// reads from the APP1 "Exif\0\0" segment JPEGImageDecoder hands it
// (jpeg_image_decoder.cc:469); for PNG it is the codec origin
// SkiaImageDecoderBase takes from SkPngRustDecoder
// (skia/skia_image_decoder_base.cc:109), read from an eXIf chunk that
// precedes the image data. Other formats keep the default orientation.
func readExifOrientation(data []byte) graphics.ImageOrientation {
	exif := jpegExifPayload(data)
	if exif == nil {
		exif = pngExifPayload(data)
	}
	if exif != nil {
		if o, ok := exifOrigin(exif); ok {
			return graphics.NewImageOrientation(o)
		}
	}
	return graphics.NewImageOrientation(graphics.ImageOrientationDefault)
}

// pngSignature is the 8-byte PNG file signature.
const pngSignature = "\x89PNG\r\n\x1a\n"

// pngChunksBeforeIDAT yields the type and data of each chunk of a PNG that
// precedes its image data, stopping at the first IDAT or IEND chunk or at a
// chunk that runs past the end of data. It yields nothing for other data.
func pngChunksBeforeIDAT(data []byte) iter.Seq2[string, []byte] {
	return func(yield func(string, []byte) bool) {
		if !bytes.HasPrefix(data, []byte(pngSignature)) {
			return
		}
		for i := len(pngSignature); i+8 <= len(data); {
			length := int(binary.BigEndian.Uint32(data[i : i+4]))
			typ := string(data[i+4 : i+8])
			end := i + 12 + length
			if length < 0 || end > len(data) || typ == "IDAT" || typ == "IEND" {
				return
			}
			if !yield(typ, data[i+8:i+8+length]) {
				return
			}
			i = end
		}
	}
}

// pngExifPayload returns the TIFF data of a PNG's eXIf chunk when it comes
// before the first IDAT; an eXIf chunk after the image data is ignored
// (PNG Third Edition §11.3.6.1: "the eXIf chunk shall be before IDAT").
func pngExifPayload(data []byte) []byte {
	for typ, payload := range pngChunksBeforeIDAT(data) {
		if typ == "eXIf" {
			return payload
		}
	}
	return nil
}

// jpegSegments yields the marker and payload of each marker segment of a
// JPEG up to its start of scan, stopping at a segment that runs past the
// end of data. It yields nothing for other data.
func jpegSegments(data []byte) iter.Seq2[byte, []byte] {
	return func(yield func(byte, []byte) bool) {
		if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
			return
		}
		for i := 2; i+4 <= len(data); {
			if data[i] != 0xFF {
				return
			}
			marker := data[i+1]
			if marker == 0xFF { // a fill byte before the marker
				i++
				continue
			}
			if marker == 0xD8 || (marker >= 0xD0 && marker <= 0xD7) || marker == 0x01 { // no length
				i += 2
				continue
			}
			if marker == 0xDA || marker == 0xD9 { // start of scan / end of image
				return
			}
			segLen := int(binary.BigEndian.Uint16(data[i+2 : i+4]))
			end := i + 2 + segLen
			if segLen < 2 || end > len(data) {
				return
			}
			if !yield(marker, data[i+4:end]) {
				return
			}
			i = end
		}
	}
}

// jpegExifPayload returns the TIFF data of a JPEG's first APP1 Exif
// segment.
func jpegExifPayload(data []byte) []byte {
	for marker, payload := range jpegSegments(data) {
		if marker == 0xE1 && bytes.HasPrefix(payload, []byte("Exif\x00\x00")) {
			return payload[6:]
		}
	}
	return nil
}

// exifOrigin reads the Orientation (0x0112) SHORT from IFD0 of TIFF data and
// reports it when it is a valid origin (1..8), as SkExif::Parse does.
func exifOrigin(tiff []byte) (graphics.ImageOrientationEnum, bool) {
	if len(tiff) < 8 {
		return 0, false
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 0, false
	}
	if order.Uint16(tiff[2:4]) != 42 {
		return 0, false
	}
	ifd := int(order.Uint32(tiff[4:8]))
	if ifd+2 > len(tiff) {
		return 0, false
	}
	count := int(order.Uint16(tiff[ifd : ifd+2]))
	for e := 0; e < count; e++ {
		entry := ifd + 2 + 12*e
		if entry+12 > len(tiff) {
			return 0, false
		}
		const tagOrientation, typeShort = 0x0112, 3
		if order.Uint16(tiff[entry:entry+2]) != tagOrientation {
			continue
		}
		if order.Uint16(tiff[entry+2:entry+4]) != typeShort || order.Uint32(tiff[entry+4:entry+8]) < 1 {
			return 0, false
		}
		o := graphics.ImageOrientationEnum(order.Uint16(tiff[entry+8 : entry+10]))
		return o, o >= graphics.OriginTopLeft && o <= graphics.OriginLeftBottom
	}
	return 0, false
}
