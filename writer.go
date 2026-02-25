package concrete

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"

	"github.com/agnosticeng/concrete/compression"
	"github.com/agnosticeng/concrete/countingwriter"
	"github.com/agnosticeng/concrete/proto"
	"github.com/agnosticeng/concrete/rowgroup"
	"github.com/agnosticeng/concrete/skipindex/builder"
	"github.com/samber/mo"
	"google.golang.org/protobuf/types/known/structpb"
)

type WriterConfig struct {
	CompressionCodec   proto.CompressionCodec
	CompressionLevel   mo.Option[int]
	CompressionWorkers mo.Option[int]
	BlockSize          uint64
}

type Writer struct {
	conf                   WriterConfig
	w                      io.Writer
	footer                 *proto.Footer
	globalCountingWriter   *countingwriter.CountingWriter
	skipIndices            []builder.Definition
	skipIndexGroupBuilders [][]builder.RowGroupBuilder

	currentRowGroup               *proto.RowGroup
	currentRowGroupWriter         *rowgroup.Writer
	currentSkipIndexGroupBuilders []builder.RowGroupBuilder

	compWriterFactory compression.CompressedWriterFactory
	compressor        compression.Compressor
}

func NewWriter(w io.Writer, conf WriterConfig) (*Writer, error) {
	return NewWriterWithSkipIndices(w, nil, conf)
}

func NewWriterWithSkipIndices(w io.Writer, indices []builder.Definition, conf WriterConfig) (*Writer, error) {
	var (
		res Writer
		err error
	)

	if conf.BlockSize == 0 {
		conf.BlockSize = 10 * 1024 * 1024
	}

	res.w = w
	res.conf = conf
	res.footer = &proto.Footer{}
	res.skipIndices = indices

	res.compWriterFactory, err = compression.NewCompressedWriterFactory(
		conf.CompressionCodec,
		conf.CompressionLevel,
		conf.CompressionWorkers,
	)

	if err != nil {
		return nil, err
	}

	res.compressor, err = compression.NewCompressor(conf.CompressionCodec, conf.CompressionLevel)

	if err != nil {
		return nil, err
	}

	res.footer.CompressionCodec = conf.CompressionCodec
	res.globalCountingWriter = countingwriter.NewCountingWriter(w)

	if _, err := res.globalCountingWriter.Write(MAGIC_NUMBER); err != nil {
		return nil, err
	}

	if err := res.startRowGroup(); err != nil {
		return nil, err
	}

	return &res, nil
}

func (this *Writer) Bytes() uint64 {
	return this.globalCountingWriter.Bytes()
}

func (this *Writer) finishRowGroup() error {
	if err := this.currentRowGroupWriter.Close(); err != nil {
		return err
	}

	this.currentRowGroup.Length = this.currentRowGroupWriter.Bytes()
	this.footer.RowGroups = append(this.footer.RowGroups, this.currentRowGroup)
	this.skipIndexGroupBuilders = append(this.skipIndexGroupBuilders, this.currentSkipIndexGroupBuilders)

	this.currentRowGroup = nil
	this.currentRowGroupWriter = nil
	this.currentSkipIndexGroupBuilders = nil

	return nil
}

func (this *Writer) startRowGroup() error {
	if this.currentRowGroup != nil {
		return fmt.Errorf("current block group is not nil")
	}

	this.currentRowGroup = &proto.RowGroup{
		Offset: this.globalCountingWriter.Bytes(),
	}

	brw, err := rowgroup.NewWriter(this.globalCountingWriter, this.compWriterFactory)

	if err != nil {
		return err
	}

	this.currentRowGroupWriter = brw

	for _, decl := range this.skipIndices {
		var g = decl.Builder.NewRowGroup()
		this.currentSkipIndexGroupBuilders = append(this.currentSkipIndexGroupBuilders, g)
	}

	return nil
}

func (this *Writer) WriteRow(data []byte, skipIndicesValues ...builder.Values) error {
	if len(skipIndicesValues) != len(this.currentSkipIndexGroupBuilders) {
		return fmt.Errorf(
			"%d skip indices declared but %d skip index values given",
			len(this.currentSkipIndexGroupBuilders),
			len(skipIndicesValues),
		)
	}

	if err := this.currentRowGroupWriter.WriteRow(data); err != nil {
		return fmt.Errorf("failed to write block: %w", err)
	}

	for i, g := range this.currentSkipIndexGroupBuilders {
		if err := g.Index(skipIndicesValues[i]); err != nil {
			return fmt.Errorf("failed to build skip index: %w", err)
		}
	}

	this.currentRowGroup.Count = this.currentRowGroup.Count + 1

	if this.currentRowGroupWriter.Bytes() < this.conf.BlockSize {
		return nil
	}

	if err := this.finishRowGroup(); err != nil {
		return fmt.Errorf("failed to finish current row group: %w", err)
	}

	if err := this.startRowGroup(); err != nil {
		return fmt.Errorf("failed to start new row group: %w", err)
	}

	return nil
}
func (this *Writer) finalizeSkipIndices() error {
	if len(this.skipIndices) == 0 {
		return nil
	}

	this.footer.SkipIndex = make(map[string]*proto.SkipIndex)

	for i := 0; i < len(this.skipIndices); i++ {
		var (
			idx proto.SkipIndex
			buf = bytes.NewBuffer(nil)
			w   = countingwriter.NewCountingWriter(buf)
		)

		idx.Type = this.skipIndices[i].Builder.Type()
		idx.Params = this.skipIndices[i].Builder.Params()

		for j := 0; j < len(this.footer.RowGroups); j++ {
			var g = this.skipIndexGroupBuilders[j][i]

			data, err := g.Finalize(w)

			if err != nil {
				return fmt.Errorf("failed to finalize skip index %s: %w", this.skipIndices[i].Name, err)
			}

			idx.Data = append(idx.Data, data)
		}

		this.footer.SkipIndex[this.skipIndices[i].Name] = &idx

		if err := w.Close(); err != nil {
			return err
		}

		if buf.Len() == 0 {
			continue
		}

		compData, err := this.compressor(buf.Bytes())

		if err != nil {
			return fmt.Errorf("failed to compress skip index data for %s: %w", this.skipIndices[i].Name, err)
		}

		var fullSection []byte

		fullSection = append(fullSection, SKIP_INDEX_DATA_MARKER...)
		fullSection = append(fullSection, compData...)
		fullSection = append(fullSection, SKIP_INDEX_DATA_MARKER...)

		var dataSection = proto.SkipIndexDataSection{
			Offset: this.globalCountingWriter.Bytes(),
			Length: uint64(len(fullSection)),
		}

		if _, err := this.globalCountingWriter.Write(fullSection); err != nil {
			return err
		}

		idx.DataSection = &dataSection
	}

	return nil
}

func (this *Writer) WriteMetadata(md map[string]interface{}) error {
	protoMd, err := structpb.NewStruct(md)

	if err != nil {
		return err
	}

	this.footer.Metadata = protoMd
	return nil
}

func (this *Writer) Close() error {
	if err := this.finishRowGroup(); err != nil {
		return err
	}

	if err := this.finalizeSkipIndices(); err != nil {
		return err
	}

	footerData, err := this.footer.MarshalVT()

	if err != nil {
		return fmt.Errorf("failed to serialize footer: %w", err)
	}

	if _, err := this.globalCountingWriter.Write(footerData); err != nil {
		return fmt.Errorf("failed to write footer: %w", err)
	}

	var footerSizeBytes = make([]byte, 8)
	binary.LittleEndian.PutUint64(footerSizeBytes, uint64(len(footerData)))

	if _, err := this.globalCountingWriter.Write(footerSizeBytes); err != nil {
		return fmt.Errorf("failed to write footer size: %w", err)
	}

	if _, err := this.globalCountingWriter.Write(MAGIC_NUMBER); err != nil {
		return fmt.Errorf("failed to write magic number: %w", err)
	}

	return nil
}
