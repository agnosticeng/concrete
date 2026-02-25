package countingwriter

import (
	"io"
)

type CountingWriter struct {
	w      io.Writer
	bytes  uint64
	writes uint64
}

func NewCountingWriter(w io.Writer) *CountingWriter {
	return &CountingWriter{
		w: w,
	}
}

func (this *CountingWriter) Write(data []byte) (int, error) {
	n, err := this.w.Write(data)

	if err != nil {
		return n, err
	}

	this.bytes += uint64(n)
	this.writes += 1

	return n, err
}

func (this *CountingWriter) Bytes() uint64 {
	return this.bytes
}

func (this *CountingWriter) Writes() uint64 {
	return this.writes
}

func (this *CountingWriter) Close() error {
	return nil
}
