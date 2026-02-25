package compression

import (
	"compress/gzip"
	"fmt"
	"io"

	"github.com/agnosticeng/compio"
	"github.com/agnosticeng/concrete/proto"
	"github.com/pierrec/lz4/v4"
)

type CompressedReaderFactory func(io.Reader) (io.ReadCloser, error)

func NewCompReaderFactory(codec proto.CompressionCodec) (CompressedReaderFactory, error) {
	switch codec {
	case proto.CompressionCodec_NONE:
		return NewNoneCompReaderFactory(), nil
	case proto.CompressionCodec_LZ4:
		return NewLZ4CompReaderFactory(), nil
	case proto.CompressionCodec_GZIP:
		return NewGZIPCompReaderFactory(), nil
	case proto.CompressionCodec_ZSTD:
		return NewZSTDCompReaderFactory(), nil
	default:
		return nil, fmt.Errorf("unknown compression codec: %d", codec)
	}
}

func NewNoneCompReaderFactory() CompressedReaderFactory {
	return func(r io.Reader) (io.ReadCloser, error) {
		return io.NopCloser(r), nil
	}
}

func NewLZ4CompReaderFactory() CompressedReaderFactory {
	return func(r io.Reader) (io.ReadCloser, error) {
		return io.NopCloser(lz4.NewReader(r)), nil
	}
}
func NewGZIPCompReaderFactory() CompressedReaderFactory {
	return func(r io.Reader) (io.ReadCloser, error) {
		return gzip.NewReader(r)
	}
}

func NewZSTDCompReaderFactory() CompressedReaderFactory {
	return func(r io.Reader) (io.ReadCloser, error) {
		return compio.NewZSTDReader(r), nil
	}
}
