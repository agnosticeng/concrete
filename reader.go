package concrete

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/agnosticeng/concrete/compression"
	"github.com/agnosticeng/concrete/proto"
	"github.com/agnosticeng/concrete/rowgroup"
	"github.com/agnosticeng/concrete/skipindex/query"
	"github.com/agnosticeng/concrete/utils"
	"github.com/samber/lo"
	"github.com/sourcegraph/conc/iter"
)

const (
	FIXED_META_SIZE = 10
)

type Input interface {
	io.ReaderAt
	Size() int64
}

type ReaderConfig struct{}

type Reader struct {
	conf              ReaderConfig
	r                 Input
	footer            *proto.Footer
	compReaderFactory compression.CompressedReaderFactory
	decompressor      compression.Decompressor
	matchingRowGroups []int

	currentRowGroupIndex  int
	currentRowGroupReader *rowgroup.Reader
}

func NewReader(r Input, conf ReaderConfig) (*Reader, error) {
	return NewReaderWithQuery(r, nil, conf)
}

func NewReaderWithQuery(r Input, q query.Query, conf ReaderConfig) (*Reader, error) {
	var (
		res = Reader{
			currentRowGroupIndex: -1,
			r:                    r,
		}
		err error
	)

	res.footer, err = res.readFooter(r)

	if err != nil {
		return nil, err
	}

	res.compReaderFactory, err = compression.NewCompReaderFactory(res.footer.CompressionCodec)

	if err != nil {
		return nil, err
	}

	res.decompressor, err = compression.NewDecompressor(res.footer.CompressionCodec)

	if err != nil {
		return nil, err
	}

	res.matchingRowGroups, err = res.evalSkipIndexes(r, res.footer, q)

	if err != nil {
		return nil, err
	}

	return &res, nil
}

func NewReaderWithQueryAndFooter(r Input, q query.Query, footer *proto.Footer, conf ReaderConfig) (*Reader, error) {
	var (
		res = Reader{
			currentRowGroupIndex: -1,
			r:                    r,
		}
		err error
	)

	res.footer = footer

	res.compReaderFactory, err = compression.NewCompReaderFactory(res.footer.CompressionCodec)

	if err != nil {
		return nil, err
	}

	res.decompressor, err = compression.NewDecompressor(res.footer.CompressionCodec)

	if err != nil {
		return nil, err
	}

	res.matchingRowGroups, err = res.evalSkipIndexes(r, res.footer, q)

	if err != nil {
		return nil, err
	}

	return &res, nil
}

func NewReaderWithFooterAndRowGroups(
	r Input,
	footer *proto.Footer,
	rowGroups []int,
	conf ReaderConfig) (*Reader, error) {
	var (
		res = Reader{
			currentRowGroupIndex: -1,
			r:                    r,
		}
		err error
	)

	res.footer = footer
	res.matchingRowGroups = rowGroups

	res.compReaderFactory, err = compression.NewCompReaderFactory(res.footer.CompressionCodec)

	if err != nil {
		return nil, err
	}

	res.decompressor, err = compression.NewDecompressor(res.footer.CompressionCodec)

	if err != nil {
		return nil, err
	}

	return &res, nil
}

func (this *Reader) readFooter(r Input) (*proto.Footer, error) {
	var (
		err  error
		size = r.Size()
	)

	buf, err := utils.ReadNAt(r, uint64(size-FIXED_META_SIZE), FIXED_META_SIZE)

	if err != nil {
		return nil, fmt.Errorf("failed to read section sizes: %w", err)
	}

	if !bytes.Equal(buf[8:], MAGIC_NUMBER) {
		return nil, fmt.Errorf("wrong magic number")
	}

	var footerSize = binary.LittleEndian.Uint64(buf[:8])

	buf, err = utils.ReadNAt(r, uint64(size-FIXED_META_SIZE-int64(footerSize)), footerSize)

	if err != nil {
		return nil, fmt.Errorf("failed to read footer: %w", err)
	}

	var footer proto.Footer

	if err := footer.UnmarshalVT(buf); err != nil {
		return nil, fmt.Errorf("failed to unmarshal footer: %w", err)
	}

	return &footer, nil
}

func (this *Reader) evalSkipIndexes(r Input, footer *proto.Footer, q query.Query) ([]int, error) {
	if q == nil {
		q = query.MatchAll()
	}

	if err := q.Init(this.footer.SkipIndex); err != nil {
		return nil, err
	}

	var (
		dataSections = make(map[string][]byte)
		idxNames     = lo.Uniq(q.SkipIndexNames())
	)

	readers, err := iter.MapErr(idxNames, func(idxName *string) ([]byte, error) {
		idx, found := this.footer.SkipIndex[*idxName]

		if !found {
			return nil, &query.IndexNotFoundError{
				IndexName: *idxName,
			}
		}

		if idx.DataSection == nil {
			return nil, nil
		}

		dataSection, err := utils.ReadNAt(r, idx.DataSection.Offset, idx.DataSection.Length)

		if err != nil {
			return nil, fmt.Errorf("failed to read skip index data section for %s: %w", *idxName, err)
		}

		if len(dataSection) == 0 {
			return nil, fmt.Errorf("skip index data section should not be empty for %s: %w", *idxName, err)
		}

		if !bytes.Equal(dataSection[0:4], SKIP_INDEX_DATA_MARKER) {
			return nil, fmt.Errorf("skip index data section begin marker not found")
		}

		if !bytes.Equal(dataSection[len(dataSection)-4:], SKIP_INDEX_DATA_MARKER) {
			return nil, fmt.Errorf("skip index data section end marker not found")
		}

		dataSection = dataSection[4 : len(dataSection)-4]

		dataSection, err = this.decompressor(dataSection)

		if err != nil {
			return nil, fmt.Errorf("failed to decompress skip index data section for %s: %w", *idxName, err)
		}

		return dataSection, nil
	})

	if err != nil {
		return nil, err
	}

	for i, idxName := range idxNames {
		dataSections[idxName] = readers[i]
	}

	var res []int

	for i := 0; i < len(footer.RowGroups); i++ {
		match, err := q.Match(footer.SkipIndex, dataSections, i)

		if err != nil {
			return nil, err
		}

		if match {
			res = append(res, i)
		}
	}

	return res, nil
}

func (this *Reader) nextRowGroupReader() error {
	if this.currentRowGroupReader != nil {
		if err := this.currentRowGroupReader.Close(); err != nil {
			return err
		}

		this.currentRowGroupReader = nil
	}

	this.currentRowGroupIndex++

	if this.currentRowGroupIndex >= len(this.matchingRowGroups) {
		return io.EOF
	}

	var rowGroup = this.footer.RowGroups[this.matchingRowGroups[this.currentRowGroupIndex]]

	bgr, err := this.newRowGroupReader(this.r, rowGroup)

	if err != nil {
		return err
	}

	this.currentRowGroupReader = bgr
	return nil
}

func (this *Reader) newRowGroupReader(
	r Input,
	rowGroup *proto.RowGroup,
) (*rowgroup.Reader, error) {
	var (
		sectionReader = io.NewSectionReader(this.r, int64(rowGroup.Offset), int64(rowGroup.Length))
	)

	buf, err := io.ReadAll(sectionReader)

	if err != nil {
		return nil, err
	}

	bgr, err := rowgroup.NewReader(
		bytes.NewReader(buf),
		this.compReaderFactory,
	)

	if err != nil {
		return nil, err
	}

	return bgr, nil
}

func (this *Reader) Size() uint64 {
	return uint64(this.r.Size())
}

func (this *Reader) Footer() *proto.Footer {
	return this.footer
}

func (this *Reader) MatchingRowGroups() []int {
	return this.matchingRowGroups
}

func (this *Reader) RowGroup(i int) (*rowgroup.Reader, error) {
	if i < 0 || i >= len(this.footer.RowGroups) {
		return nil, fmt.Errorf("row group index out of range")
	}

	var rowGroup = this.footer.RowGroups[i]
	return this.newRowGroupReader(this.r, rowGroup)
}

func (this *Reader) ReadRow() ([]byte, error) {
	for {
		if this.currentRowGroupReader == nil {
			if err := this.nextRowGroupReader(); err != nil {
				return nil, err
			}
		}

		r, err := this.currentRowGroupReader.ReadRow()

		if errors.Is(err, io.EOF) {
			if err := this.currentRowGroupReader.Close(); err != nil {
				return nil, err
			}

			this.currentRowGroupReader = nil
			continue
		}

		if err != nil {
			return nil, err
		}

		return r, nil
	}
}

func (this *Reader) Close() error {
	if this.currentRowGroupReader != nil {
		return this.currentRowGroupReader.Close()
	}

	return nil
}
