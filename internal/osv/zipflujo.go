package osv

import (
	"bufio"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// ---- Reading a dump as it arrives (encargo 169, Seguridad 4) ----
//
// OSV publishes each ecosystem as one zip (all.zip), npm's over 200 MB.
// The platform's pods have little memory and no disk to write it to, so
// the zip is read in one pass from its start, file by file, without its
// central directory at the end: each file's local header says its name and
// how it is compressed, and a deflated file ends by itself.

// Zip signatures.
const (
	firmaLocal      = 0x04034b50
	firmaCentral    = 0x02014b50
	firmaFin        = 0x06054b50
	firmaDescriptor = 0x08074b50
	maxArchivo      = 64 << 20 // one advisory's JSON is a few KB
)

// recorrerZip calls fn with each file of the zip read from r, in order,
// until the central directory. fn must read what it wants of the file;
// what it leaves is skipped.
func recorrerZip(r io.Reader, fn func(nombre string, contenido io.Reader) error) error {
	br := bufio.NewReaderSize(r, 64<<10)
	for {
		var firma uint32
		if err := binary.Read(br, binary.LittleEndian, &firma); err != nil {
			if errors.Is(err, io.EOF) {
				return nil // an empty zip, or one cut right after a file
			}
			return fmt.Errorf("zip: %w", err)
		}
		switch firma {
		case firmaCentral, firmaFin:
			return nil
		case firmaLocal:
		default:
			return fmt.Errorf("zip: this is not an OSV dump (all.zip): unexpected signature %#x", firma)
		}
		var h struct {
			Version, Flags, Metodo, Hora, Fecha uint16
			CRC, Comprimido, Tamano             uint32
			LargoNombre, LargoExtra             uint16
		}
		if err := binary.Read(br, binary.LittleEndian, &h); err != nil {
			return fmt.Errorf("zip: a file's header: %w", err)
		}
		nombre := make([]byte, h.LargoNombre)
		if _, err := io.ReadFull(br, nombre); err != nil {
			return fmt.Errorf("zip: a file's name: %w", err)
		}
		extra := make([]byte, h.LargoExtra)
		if _, err := io.ReadFull(br, extra); err != nil {
			return fmt.Errorf("zip: a file's header: %w", err)
		}
		conDescriptor := h.Flags&0x8 != 0
		comprimido := int64(h.Comprimido)
		zip64 := h.Comprimido == 0xffffffff
		if zip64 {
			if c, ok := tamanoZip64(extra); ok {
				comprimido = c
			} else if !conDescriptor {
				return fmt.Errorf("zip: %s: its size is missing", nombre)
			}
		}
		var cont io.Reader
		var crudo io.Reader // what is left of the file's bytes, to skip
		switch h.Metodo {
		case 8: // deflate: it ends by itself, also when the header says no size
			if conDescriptor {
				f := flate.NewReader(br)
				cont, crudo = f, nil
			} else {
				lr := io.LimitReader(br, comprimido)
				cont, crudo = flate.NewReader(lr), lr
			}
		case 0: // stored
			if conDescriptor {
				return fmt.Errorf("zip: %s: a stored file with no size is not supported", nombre)
			}
			lr := io.LimitReader(br, comprimido)
			cont, crudo = lr, lr
		default:
			return fmt.Errorf("zip: %s: compression method %d is not supported", nombre, h.Metodo)
		}
		limitado := io.LimitReader(cont, maxArchivo)
		if err := fn(string(nombre), limitado); err != nil {
			return err
		}
		// Skip what fn left, to the end of the file's data.
		if _, err := io.Copy(io.Discard, cont); err != nil {
			return fmt.Errorf("zip: %s: %w", nombre, err)
		}
		if crudo != nil {
			if _, err := io.Copy(io.Discard, crudo); err != nil {
				return fmt.Errorf("zip: %s: %w", nombre, err)
			}
		}
		if conDescriptor {
			if err := saltarDescriptor(br, zip64); err != nil {
				return fmt.Errorf("zip: %s: %w", nombre, err)
			}
		}
	}
}

// tamanoZip64 is the compressed size in a zip64 extra field.
func tamanoZip64(extra []byte) (int64, bool) {
	for len(extra) >= 4 {
		id := binary.LittleEndian.Uint16(extra)
		n := int(binary.LittleEndian.Uint16(extra[2:]))
		if len(extra) < 4+n {
			return 0, false
		}
		if id == 0x0001 && n >= 16 {
			return int64(binary.LittleEndian.Uint64(extra[12:])), true
		}
		extra = extra[4+n:]
	}
	return 0, false
}

// saltarDescriptor skips the data descriptor after a file: an optional
// signature, the CRC and both sizes (8 bytes each in zip64).
func saltarDescriptor(br *bufio.Reader, zip64 bool) error {
	b, err := br.Peek(4)
	if err != nil {
		return err
	}
	if binary.LittleEndian.Uint32(b) == firmaDescriptor {
		if _, err := br.Discard(4); err != nil {
			return err
		}
	}
	n := 12
	if zip64 {
		n = 20
	}
	_, err = br.Discard(n)
	return err
}
