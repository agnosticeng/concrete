package concrete

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"

	"github.com/agnosticeng/concrete/compression"
	"github.com/agnosticeng/concrete/proto"
	"github.com/agnosticeng/concrete/skipindex/builder"
	"github.com/samber/mo"
)

// TestWriterAndReader tests basic write and read operations
func TestWriterAndReader(t *testing.T) {
	tests := []struct {
		name             string
		compressionCodec proto.CompressionCodec
		compressionLevel mo.Option[int]
		rows             [][]byte
		blockSize        uint64
	}{
		{
			name:             "no compression",
			compressionCodec: proto.CompressionCodec_NONE,
			rows: [][]byte{
				[]byte(`{"block": 1, "transactions": [...]}`),
				[]byte(`{"block": 2, "transactions": [...]}`),
				[]byte(`{"block": 3, "transactions": [...]}`),
			},
			blockSize: 10 * 1024 * 1024,
		},
		{
			name:             "lz4 compression",
			compressionCodec: proto.CompressionCodec_LZ4,
			rows: [][]byte{
				[]byte(`{"block": 1, "transactions": [...]}`),
				[]byte(`{"block": 2, "transactions": [...]}`),
				[]byte(`{"block": 3, "transactions": [...]}`),
			},
			blockSize: 10 * 1024 * 1024,
		},
		{
			name:             "small block size to force multiple row groups",
			compressionCodec: proto.CompressionCodec_LZ4,
			rows: func() [][]byte {
				var rows [][]byte
				for i := 0; i < 100; i++ {
					rows = append(rows, []byte(`{"block": `+string(rune(i))+`}`))
				}
				return rows
			}(),
			blockSize: 100, // Force multiple row groups
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer

			// Write
			w, err := NewWriter(&buf, WriterConfig{
				CompressionCodec: tt.compressionCodec,
				CompressionLevel: tt.compressionLevel,
				BlockSize:        tt.blockSize,
			})
			if err != nil {
				t.Fatalf("failed to create writer: %v", err)
			}

			for _, row := range tt.rows {
				if err := w.WriteRow(row); err != nil {
					t.Fatalf("failed to write row: %v", err)
				}
			}

			if err := w.Close(); err != nil {
				t.Fatalf("failed to close writer: %v", err)
			}

			// Read
			input := bytes.NewReader(buf.Bytes())
			r, err := NewReader(&fileInput{r: input, size: int64(input.Len())}, ReaderConfig{})
			if err != nil {
				t.Fatalf("failed to create reader: %v", err)
			}

			var readRows [][]byte
			for {
				row, err := r.ReadRow()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatalf("failed to read row: %v", err)
				}
				readRows = append(readRows, row)
			}

			if len(readRows) != len(tt.rows) {
				t.Fatalf("expected %d rows, got %d", len(tt.rows), len(readRows))
			}

			for i, expected := range tt.rows {
				if !bytes.Equal(readRows[i], expected) {
					t.Fatalf("row %d mismatch: expected %s, got %s", i, string(expected), string(readRows[i]))
				}
			}
		})
	}
}

// TestReaderWithFooter tests reading with pre-loaded footer
func TestReaderWithFooter(t *testing.T) {
	var buf bytes.Buffer

	// Write a file first
	w, err := NewWriter(&buf, WriterConfig{
		CompressionCodec: proto.CompressionCodec_LZ4,
		BlockSize:        1024,
	})
	if err != nil {
		t.Fatalf("failed to create writer: %v", err)
	}

	for i := 0; i < 10; i++ {
		if err := w.WriteRow([]byte(`{"block": ` + string(rune(i)) + `}`)); err != nil {
			t.Fatalf("failed to write row: %v", err)
		}
	}

	if err := w.Close(); err != nil {
		t.Fatalf("failed to close writer: %v", err)
	}

	// Read footer first
	data := buf.Bytes()
	footerSize := binary.LittleEndian.Uint64(data[len(data)-10 : len(data)-2])
	footerData := data[len(data)-10-int(footerSize) : len(data)-10]

	var footer proto.Footer
	if err := footer.UnmarshalVT(footerData); err != nil {
		t.Fatalf("failed to unmarshal footer: %v", err)
	}

	// Create reader with footer
	input := bytes.NewReader(data)
	r, err := NewReaderWithFooterAndRowGroups(
		&fileInput{r: input, size: int64(input.Len())},
		&footer,
		[]int{0}, // Read only first row group
		ReaderConfig{},
	)
	if err != nil {
		t.Fatalf("failed to create reader with footer: %v", err)
	}

	if r.Footer() == nil {
		t.Fatal("expected footer to be set")
	}
}

// TestWriterMetadata tests writing and reading metadata
func TestWriterMetadata(t *testing.T) {
	var buf bytes.Buffer

	w, err := NewWriter(&buf, WriterConfig{
		CompressionCodec: proto.CompressionCodec_NONE,
		BlockSize:        10 * 1024 * 1024,
	})
	if err != nil {
		t.Fatalf("failed to create writer: %v", err)
	}

	if err := w.WriteRow([]byte(`{"block": 1}`)); err != nil {
		t.Fatalf("failed to write row: %v", err)
	}

	metadata := map[string]interface{}{
		"chain_id":   1,
		"start_block": 1000,
		"end_block":   2000,
		"created_by":  "test",
	}

	if err := w.WriteMetadata(metadata); err != nil {
		t.Fatalf("failed to write metadata: %v", err)
	}

	if err := w.Close(); err != nil {
		t.Fatalf("failed to close writer: %v", err)
	}

	// Read and verify metadata
	input := bytes.NewReader(buf.Bytes())
	r, err := NewReader(&fileInput{r: input, size: int64(input.Len())}, ReaderConfig{})
	if err != nil {
		t.Fatalf("failed to create reader: %v", err)
	}

	if r.Footer().Metadata == nil {
		t.Fatal("expected metadata to be set")
	}

	md := r.Footer().Metadata.AsMap()
	if md["chain_id"] != float64(1) {
		t.Fatalf("expected chain_id=1, got %v", md["chain_id"])
	}
	if md["start_block"] != float64(1000) {
		t.Fatalf("expected start_block=1000, got %v", md["start_block"])
	}
}

// TestMagicNumber tests that files have correct magic number
func TestMagicNumber(t *testing.T) {
	var buf bytes.Buffer

	w, err := NewWriter(&buf, WriterConfig{
		CompressionCodec: proto.CompressionCodec_NONE,
		BlockSize:        1024,
	})
	if err != nil {
		t.Fatalf("failed to create writer: %v", err)
	}

	if err := w.WriteRow([]byte(`test`)); err != nil {
		t.Fatalf("failed to write row: %v", err)
	}

	if err := w.Close(); err != nil {
		t.Fatalf("failed to close writer: %v", err)
	}

	data := buf.Bytes()

	// Check magic number at beginning
	if !bytes.Equal(data[:2], MAGIC_NUMBER) {
		t.Fatalf("expected magic number at beginning, got %s", string(data[:2]))
	}

	// Check magic number at end (last 2 bytes before footer size)
	if !bytes.Equal(data[len(data)-2:], MAGIC_NUMBER) {
		t.Fatalf("expected magic number at end, got %s", string(data[len(data)-2:]))
	}
}

// TestCorruptedFile tests error handling for corrupted files
func TestCorruptedFile(t *testing.T) {
	tests := []struct {
		name        string
		corruptFunc func([]byte) []byte
		expectError string
	}{
		{
			name: "wrong magic number",
			corruptFunc: func(data []byte) []byte {
				data[0] = 'X'
				data[1] = 'X'
				return data
			},
			expectError: "wrong magic number",
		},
		{
			name: "truncated file",
			corruptFunc: func(data []byte) []byte {
				return data[:len(data)/2]
			},
			expectError: "", // Just check it errors
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer

			w, err := NewWriter(&buf, WriterConfig{
				CompressionCodec: proto.CompressionCodec_NONE,
				BlockSize:        1024,
			})
			if err != nil {
				t.Fatalf("failed to create writer: %v", err)
			}

			if err := w.WriteRow([]byte(`test`)); err != nil {
				t.Fatalf("failed to write row: %v", err)
			}

			if err := w.Close(); err != nil {
				t.Fatalf("failed to close writer: %v", err)
			}

			data := tt.corruptFunc(buf.Bytes())

			input := bytes.NewReader(data)
			_, err = NewReader(&fileInput{r: input, size: int64(input.Len())}, ReaderConfig{})

			if err == nil {
				t.Fatal("expected error for corrupted file")
			}

			if tt.expectError != "" && err.Error() != tt.expectError {
				t.Fatalf("expected error %q, got %q", tt.expectError, err.Error())
			}
		})
	}
}

// TestCompressionCodecs tests all supported compression codecs
func TestCompressionCodecs(t *testing.T) {
	codecs := []proto.CompressionCodec{
		proto.CompressionCodec_NONE,
		proto.CompressionCodec_LZ4,
		proto.CompressionCodec_GZIP,
		proto.CompressionCodec_ZSTD,
	}

	for _, codec := range codecs {
		t.Run(proto.CompressionCodec_name[int32(codec)], func(t *testing.T) {
			var buf bytes.Buffer

			w, err := NewWriter(&buf, WriterConfig{
				CompressionCodec: codec,
				BlockSize:        1024,
			})
			if err != nil {
				t.Fatalf("failed to create writer: %v", err)
			}

			// Write some compressible data
			for i := 0; i < 10; i++ {
				if err := w.WriteRow([]byte(`{"block_number": ` + string(rune(i)) + `, "data": "aaaaaaaaaaaaaaaa"}`)); err != nil {
					t.Fatalf("failed to write row: %v", err)
				}
			}

			if err := w.Close(); err != nil {
				t.Fatalf("failed to close writer: %v", err)
			}

			// Verify we can read it back
			input := bytes.NewReader(buf.Bytes())
			r, err := NewReader(&fileInput{r: input, size: int64(input.Len())}, ReaderConfig{})
			if err != nil {
				t.Fatalf("failed to create reader: %v", err)
			}

			count := 0
			for {
				_, err := r.ReadRow()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatalf("failed to read row: %v", err)
				}
				count++
			}

			if count != 10 {
				t.Fatalf("expected 10 rows, got %d", count)
			}
		})
	}
}

// TestRowGroupAccess tests direct row group access
func TestRowGroupAccess(t *testing.T) {
	var buf bytes.Buffer

	w, err := NewWriter(&buf, WriterConfig{
		CompressionCodec: proto.CompressionCodec_LZ4,
		BlockSize:        50, // Force multiple row groups
	})
	if err != nil {
		t.Fatalf("failed to create writer: %v", err)
	}

	for i := 0; i < 100; i++ {
		if err := w.WriteRow([]byte(`{"block": ` + string(rune(i)) + `}`)); err != nil {
			t.Fatalf("failed to write row: %v", err)
		}
	}

	if err := w.Close(); err != nil {
		t.Fatalf("failed to close writer: %v", err)
	}

	input := bytes.NewReader(buf.Bytes())
	r, err := NewReader(&fileInput{r: input, size: int64(input.Len())}, ReaderConfig{})
	if err != nil {
		t.Fatalf("failed to create reader: %v", err)
	}

	footer := r.Footer()
	if len(footer.RowGroups) == 0 {
		t.Fatal("expected multiple row groups")
	}

	// Access first row group directly
	rg, err := r.RowGroup(0)
	if err != nil {
		t.Fatalf("failed to get row group: %v", err)
	}
	defer rg.Close()

	count := 0
	for {
		_, err := rg.ReadRow()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("failed to read row: %v", err)
		}
		count++
	}

	if count == 0 {
		t.Fatal("expected to read at least one row from first row group")
	}
}

// fileInput is a test implementation of the Input interface
type fileInput struct {
	r    io.ReaderAt
	size int64
}

func (f *fileInput) ReadAt(p []byte, off int64) (int, error) {
	return f.r.ReadAt(p, off)
}

func (f *fileInput) Size() int64 {
	return f.size
}
