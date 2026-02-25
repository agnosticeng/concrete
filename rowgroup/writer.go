package rowgroup

import (
	"bufio"
	"fmt"
	"io"

	"github.com/agnosticeng/concrete/compression"
	"github.com/agnosticeng/concrete/countingwriter"
	"github.com/agnosticeng/concrete/lengthdelimited"
	"github.com/hashicorp/go-multierror"
)

type Writer struct {
	w           io.Writer
	countWriter *countingwriter.CountingWriter
	compWriter  io.WriteCloser
	bufWriter   *bufio.Writer
	ldw         *lengthdelimited.Writer
}

func NewWriter(w io.Writer, comp compression.CompressedWriterFactory) (*Writer, error) {
	var countWriter = countingwriter.NewCountingWriter(w)

	compWriter, err := comp(countWriter)

	if err != nil {
		return nil, err
	}

	var bufWriter = bufio.NewWriterSize(compWriter, 4*1024*1024)

	ldw, err := lengthdelimited.NewWriter(bufWriter)

	if err != nil {
		return nil, fmt.Errorf("failed to create length-delimited writer")
	}

	return &Writer{
		w:           w,
		countWriter: countWriter,
		compWriter:  compWriter,
		bufWriter:   bufWriter,
		ldw:         ldw,
	}, nil
}

func (this *Writer) Bytes() uint64 {
	return this.countWriter.Bytes()
}

func (this *Writer) WriteRow(data []byte) error {
	if err := this.ldw.WriteData(data); err != nil {
		return err
	}

	return nil
}

func (this *Writer) Close() error {
	var res *multierror.Error

	res = multierror.Append(this.ldw.Close())
	res = multierror.Append(this.bufWriter.Flush())
	res = multierror.Append(this.compWriter.Close())
	res = multierror.Append(this.countWriter.Close())

	return res.ErrorOrNil()
}
