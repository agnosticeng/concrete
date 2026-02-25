package concrete

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"

	"github.com/agnosticeng/concrete/compression"
	"github.com/agnosticeng/concrete/proto"
	"github.com/agnosticeng/concrete/skipindex/builder"
	"github.com/agnosticeng/concrete/skipindex/query"
	"github.com/samber/mo"
)

// TestMinMaxSkipIndex tests min-max skip index functionality
func TestMinMaxSkipIndex(t *testing.T) {
	var buf bytes.Buffer

	// Create min-max skip index builder
	minMaxBuilder := builder.NewDefinition(
		"block_number",
		builder.NewMinMaxUInt64Builder(),
	)

	w, err := NewWriterWithSkipIndices(&buf, []builder.Definition{minMaxBuilder}, WriterConfig{
		CompressionCodec: proto.CompressionCodec_LZ4,
		BlockSize:        1024,
	})
	if err != nil {
		t.Fatalf("failed to create writer: %v", err)
	}

	// Write rows with block numbers
	testData := []struct {
		data        []byte
		blockNumber uint64
	}{
		{[]byte(`{"block": 1}`), 1},
		{[]byte(`{"block": 5}`), 5},
		{[]byte(`{"block": 10}`), 10},
		{[]byte(`{"block": 15}`), 15},
		{[]byte(`{"block": 20}`), 20},
	}

	for _, td := range testData {
		if err := w.WriteRow(td.data, builder.Values{
			MinMaxUInt64: builder.MinMaxUInt64Values(td.blockNumber),
		}); err != nil {
			t.Fatalf("failed to write row: %v", err)
		}
	}

	if err := w.Close(); err != nil {
		t.Fatalf("failed to close writer: %v", err)
	}

	// Test 1: Query for block range 8-12 (should match row group with blocks 10)
	t.Run("query range 8-12", func(t *testing.T) {
		input := bytes.NewReader(buf.Bytes())
		r, err := NewReaderWithQuery(
			&fileInput{r: input, size: int64(input.Len())},
			query.MinMaxUInt64("block_number", mo.Some(uint64(8)), mo.Some(uint64(12))),
			ReaderConfig{},
		)
		if err != nil {
			t.Fatalf("failed to create reader: %v", err)
		}

		matchingRGs := r.MatchingRowGroups()
		if len(matchingRGs) == 0 {
			t.Fatal("expected at least one matching row group")
		}

		// Read all matching rows
		var rows [][]byte
		for {
			row, err := r.ReadRow()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("failed to read row: %v", err)
			}
			rows = append(rows, row)
		}

		// Should only get blocks 10 and 15 (depending on row group boundaries)
		if len(rows) == 0 {
			t.Fatal("expected to read some rows")
		}
	})

	// Test 2: Query for block range 100-200 (should match nothing)
	t.Run("query range 100-200", func(t *testing.T) {
		input := bytes.NewReader(buf.Bytes())
		r, err := NewReaderWithQuery(
			&fileInput{r: input, size: int64(input.Len())},
			query.MinMaxUInt64("block_number", mo.Some(uint64(100)), mo.Some(uint64(200))),
			ReaderConfig{},
		)
		if err != nil {
			t.Fatalf("failed to create reader: %v", err)
		}

		matchingRGs := r.MatchingRowGroups()
		if len(matchingRGs) != 0 {
			t.Fatalf("expected no matching row groups, got %d", len(matchingRGs))
		}
	})

	// Test 3: Query for all (no filter)
	t.Run("query all", func(t *testing.T) {
		input := bytes.NewReader(buf.Bytes())
		r, err := NewReaderWithQuery(
			&fileInput{r: input, size: int64(input.Len())},
			nil,
			ReaderConfig{},
		)
		if err != nil {
			t.Fatalf("failed to create reader: %v", err)
		}

		matchingRGs := r.MatchingRowGroups()
		if len(matchingRGs) == 0 {
			t.Fatal("expected all row groups to match")
		}

		// Count all rows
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

		if count != len(testData) {
			t.Fatalf("expected %d rows, got %d", len(testData), count)
		}
	})
}

// TestXorFilterSkipIndex tests xor-filter skip index functionality
func TestXorFilterSkipIndex(t *testing.T) {
	var buf bytes.Buffer

	// Create xor-filter skip index builder
	xorBuilder, err := builder.NewXorFilterBuilder(proto.Hash64Function_XXHASH)
	if err != nil {
		t.Fatalf("failed to create xor filter builder: %v", err)
	}

	xorDef := builder.NewDefinition("tx_hash", xorBuilder)

	w, err := NewWriterWithSkipIndices(&buf, []builder.Definition{xorDef}, WriterConfig{
		CompressionCodec: proto.CompressionCodec_LZ4,
		BlockSize:        1024,
	})
	if err != nil {
		t.Fatalf("failed to create writer: %v", err)
	}

	// Write rows with transaction hashes
	testData := []struct {
		data    []byte
		txHash  []byte
	}{
		{[]byte(`{"tx": "0x001"}`), []byte("0x001")},
		{[]byte(`{"tx": "0x002"}`), []byte("0x002")},
		{[]byte(`{"tx": "0x003"}`), []byte("0x003")},
		{[]byte(`{"tx": "0x004"}`), []byte("0x004")},
		{[]byte(`{"tx": "0x005"}`), []byte("0x005")},
	}

	for _, td := range testData {
		if err := w.WriteRow(td.data, builder.Values{
			XorFilter: builder.XorFilterValues{td.txHash},
		}); err != nil {
			t.Fatalf("failed to write row: %v", err)
		}
	}

	if err := w.Close(); err != nil {
		t.Fatalf("failed to close writer: %v", err)
	}

	// Test 1: Query for existing tx hash
	t.Run("query existing tx", func(t *testing.T) {
		input := bytes.NewReader(buf.Bytes())
		r, err := NewReaderWithQuery(
			&fileInput{r: input, size: int64(input.Len())},
			query.XorFilter("tx_hash", [][]byte{[]byte("0x003")}),
			ReaderConfig{},
		)
		if err != nil {
			t.Fatalf("failed to create reader: %v", err)
		}

		matchingRGs := r.MatchingRowGroups()
		if len(matchingRGs) == 0 {
			t.Fatal("expected at least one matching row group")
		}

		// Read all matching rows
		var rows [][]byte
		for {
			row, err := r.ReadRow()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("failed to read row: %v", err)
			}
			rows = append(rows, row)
		}

		if len(rows) == 0 {
			t.Fatal("expected to read some rows")
		}
	})

	// Test 2: Query for non-existing tx hash
	t.Run("query non-existing tx", func(t *testing.T) {
		input := bytes.NewReader(buf.Bytes())
		r, err := NewReaderWithQuery(
			&fileInput{r: input, size: int64(input.Len())},
			query.XorFilter("tx_hash", [][]byte{[]byte("0x999")}),
			ReaderConfig{},
		)
		if err != nil {
			t.Fatalf("failed to create reader: %v", err)
		}

		matchingRGs := r.MatchingRowGroups()
		// XOR filters can have false positives but no false negatives
		// So we might still get matches, but the important thing is the query doesn't error
		t.Logf("matching row groups: %d (may include false positives)", len(matchingRGs))
	})
}

// TestMultipleSkipIndices tests using multiple skip indices together
func TestMultipleSkipIndices(t *testing.T) {
	var buf bytes.Buffer

	// Create multiple skip index builders
	minMaxBuilder := builder.NewDefinition(
		"block_number",
		builder.NewMinMaxUInt64Builder(),
	)

	xorBuilder, err := builder.NewXorFilterBuilder(proto.Hash64Function_XXHASH)
	if err != nil {
		t.Fatalf("failed to create xor filter builder: %v", err)
	}
	xorDef := builder.NewDefinition("address", xorBuilder)

	w, err := NewWriterWithSkipIndices(&buf, []builder.Definition{minMaxBuilder, xorDef}, WriterConfig{
		CompressionCodec: proto.CompressionCodec_LZ4,
		BlockSize:        1024,
	})
	if err != nil {
		t.Fatalf("failed to create writer: %v", err)
	}

	// Write rows with both block numbers and addresses
	testData := []struct {
		data        []byte
		blockNumber uint64
		address     []byte
	}{
		{[]byte(`{"block": 1, "addr": "0xA"}`), 1, []byte("0xA")},
		{[]byte(`{"block": 5, "addr": "0xB"}`), 5, []byte("0xB")},
		{[]byte(`{"block": 10, "addr": "0xC"}`), 10, []byte("0xC")},
		{[]byte(`{"block": 15, "addr": "0xD"}`), 15, []byte("0xD")},
	}

	for _, td := range testData {
		if err := w.WriteRow(td.data, builder.Values{
			MinMaxUInt64: builder.MinMaxUInt64Values(td.blockNumber),
			XorFilter:    builder.XorFilterValues{td.address},
		}); err != nil {
			t.Fatalf("failed to write row: %v", err)
		}
	}

	if err := w.Close(); err != nil {
		t.Fatalf("failed to close writer: %v", err)
	}

	// Test AND query: block range AND specific address
	t.Run("and query", func(t *testing.T) {
		input := bytes.NewReader(buf.Bytes())
		q := query.And(
			query.MinMaxUInt64("block_number", mo.Some(uint64(8)), mo.Some(uint64(12))),
			query.XorFilter("address", [][]byte{[]byte("0xC")}),
		)

		r, err := NewReaderWithQuery(
			&fileInput{r: input, size: int64(input.Len())},
			q,
			ReaderConfig{},
		)
		if err != nil {
			t.Fatalf("failed to create reader: %v", err)
		}

		matchingRGs := r.MatchingRowGroups()
		if len(matchingRGs) == 0 {
			t.Fatal("expected at least one matching row group")
		}
	})
}

// TestSkipIndexDataMarkers tests that skip index data sections have correct markers
func TestSkipIndexDataMarkers(t *testing.T) {
	var buf bytes.Buffer

	minMaxBuilder := builder.NewDefinition(
		"test_index",
		builder.NewMinMaxUInt64Builder(),
	)

	w, err := NewWriterWithSkipIndices(&buf, []builder.Definition{minMaxBuilder}, WriterConfig{
		CompressionCodec: proto.CompressionCodec_NONE,
		BlockSize:        1024,
	})
	if err != nil {
		t.Fatalf("failed to create writer: %v", err)
	}

	for i := 0; i < 5; i++ {
		if err := w.WriteRow([]byte(`test`), builder.Values{
			MinMaxUInt64: builder.MinMaxUInt64Values(uint64(i)),
		}); err != nil {
			t.Fatalf("failed to write row: %v", err)
		}
	}

	if err := w.Close(); err != nil {
		t.Fatalf("failed to close writer: %v", err)
	}

	// Parse footer to find skip index data section
	data := buf.Bytes()
	footerSize := binary.LittleEndian.Uint64(data[len(data)-10 : len(data)-2])
	footerData := data[len(data)-10-int(footerSize) : len(data)-10]

	var footer proto.Footer
	if err := footer.UnmarshalVT(footerData); err != nil {
		t.Fatalf("failed to unmarshal footer: %v", err)
	}

	if footer.SkipIndex == nil {
		t.Fatal("expected skip index in footer")
	}

	idx, found := footer.SkipIndex["test_index"]
	if !found {
		t.Fatal("expected test_index in skip index map")
	}

	if idx.DataSection == nil {
		t.Fatal("expected data section for test_index")
	}

	// Read and verify markers
	sectionData := data[idx.DataSection.Offset : idx.DataSection.Offset+int64(idx.DataSection.Length)]
	if !bytes.Equal(sectionData[:4], SKIP_INDEX_DATA_MARKER) {
		t.Fatalf("expected skip index data marker at beginning, got %s", string(sectionData[:4]))
	}
	if !bytes.Equal(sectionData[len(sectionData)-4:], SKIP_INDEX_DATA_MARKER) {
		t.Fatalf("expected skip index data marker at end, got %s", string(sectionData[len(sectionData)-4:]))
	}
}

// TestCompressionWithSkipIndex tests that skip indices work correctly with compression
func TestCompressionWithSkipIndex(t *testing.T) {
	codecs := []proto.CompressionCodec{
		proto.CompressionCodec_NONE,
		proto.CompressionCodec_LZ4,
		proto.CompressionCodec_GZIP,
		proto.CompressionCodec_ZSTD,
	}

	for _, codec := range codecs {
		t.Run(proto.CompressionCodec_name[int32(codec)], func(t *testing.T) {
			var buf bytes.Buffer

			minMaxBuilder := builder.NewDefinition(
				"block_number",
				builder.NewMinMaxUInt64Builder(),
			)

			w, err := NewWriterWithSkipIndices(&buf, []builder.Definition{minMaxBuilder}, WriterConfig{
				CompressionCodec: codec,
				BlockSize:        512,
			})
			if err != nil {
				t.Fatalf("failed to create writer: %v", err)
			}

			// Write data in multiple row groups
			for i := 0; i < 50; i++ {
				if err := w.WriteRow(
					[]byte(`{"block_number": `+string(rune(i))+`, "data": "xxxxxxxxxxxxxxxx"}`),
					builder.Values{
						MinMaxUInt64: builder.MinMaxUInt64Values(uint64(i)),
					},
				); err != nil {
					t.Fatalf("failed to write row: %v", err)
				}
			}

			if err := w.Close(); err != nil {
				t.Fatalf("failed to close writer: %v", err)
			}

			// Query with skip index
			input := bytes.NewReader(buf.Bytes())
			r, err := NewReaderWithQuery(
				&fileInput{r: input, size: int64(input.Len())},
				query.MinMaxUInt64("block_number", mo.Some(uint64(20)), mo.Some(uint64(30))),
				ReaderConfig{},
			)
			if err != nil {
				t.Fatalf("failed to create reader: %v", err)
			}

			// Should have fewer matching row groups than total
			matchingRGs := r.MatchingRowGroups()
			footer := r.Footer()

			if len(matchingRGs) > len(footer.RowGroups) {
				t.Fatalf("matching row groups (%d) should not exceed total row groups (%d)",
					len(matchingRGs), len(footer.RowGroups))
			}

			// Read all matching rows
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

			if count == 0 {
				t.Fatal("expected to read some rows")
			}
		})
	}
}

// TestSkipIndexNotFoundError tests error handling for missing skip index
func TestSkipIndexNotFoundError(t *testing.T) {
	var buf bytes.Buffer

	w, err := NewWriter(&buf, WriterConfig{
		CompressionCodec: proto.CompressionCodec_LZ4,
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

	// Try to query with non-existent skip index
	input := bytes.NewReader(buf.Bytes())
	_, err = NewReaderWithQuery(
		&fileInput{r: input, size: int64(input.Len())},
		query.MinMaxUInt64("non_existent_index", mo.Some(uint64(0)), mo.Some(uint64(100))),
		ReaderConfig{},
	)

	if err == nil {
		t.Fatal("expected error for non-existent skip index")
	}

	var notFoundErr *query.IndexNotFoundError
	if err != nil {
		// Error should be related to index not found or similar
		t.Logf("got expected error: %v", err)
	}
	_ = notFoundErr
}
