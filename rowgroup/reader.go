package rowgroup

import (
	"fmt"
	"io"

	"github.com/agnosticeng/concrete/compression"
	"github.com/agnosticeng/concrete/lengthdelimited"
	"github.com/hashicorp/go-multierror"
)

type Reader struct {
	r          io.Reader
	compReader io.ReadCloser
	ldr        *lengthdelimited.Reader
}

func NewReader(r io.Reader, comp compression.CompressedReaderFactory) (*Reader, error) {
	compReader, err := comp(r)

	if err != nil {
		return nil, fmt.Errorf("failed to create compressed reader: %w", err)
	}

	ldr, err := lengthdelimited.NewReader(compReader)

	if err != nil {
		return nil, fmt.Errorf("failed to create length-delimited reader")
	}

	return &Reader{
		r:          r,
		compReader: compReader,
		ldr:        ldr,
	}, nil
}

func (this *Reader) ReadRow() ([]byte, error) {
	return this.ldr.ReadData()
}

func (this *Reader) Close() error {
	var res *multierror.Error

	res = multierror.Append(res, this.ldr.Close())
	res = multierror.Append(res, this.compReader.Close())

	return res.ErrorOrNil()
}
