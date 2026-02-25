package lengthdelimited

import (
	"encoding/binary"
	"io"
)

type Writer struct {
	w io.Writer
}

func NewWriter(w io.Writer) (*Writer, error) {
	return &Writer{
		w: w,
	}, nil
}

func (this *Writer) WriteData(data []byte) error {
	var buf [binary.MaxVarintLen64]byte

	lenBytes := binary.PutUvarint(buf[:], uint64(len(data)))

	_, err := this.w.Write(buf[:lenBytes])

	if err != nil {
		return err
	}

	_, err = this.w.Write(data)

	if err != nil {
		return err
	}

	return nil
}

func (this *Writer) Close() error {
	return nil
}
