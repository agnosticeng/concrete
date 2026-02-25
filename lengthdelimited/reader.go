package lengthdelimited

import (
	"bufio"
	"encoding/binary"
	"io"
)

type Reader struct {
	r         io.Reader
	bufReader *bufio.Reader
}

func NewReader(r io.Reader) (*Reader, error) {
	return &Reader{
		r:         r,
		bufReader: bufio.NewReader(r),
	}, nil
}

func (this *Reader) ReadData() ([]byte, error) {
	length, err := binary.ReadUvarint(this.bufReader)

	if err != nil {
		return nil, err
	}

	data := make([]byte, int(length))

	if _, err := io.ReadFull(this.bufReader, data); err != nil {
		return nil, err
	}

	return data, nil
}

func (this *Reader) Close() error {
	return nil
}
