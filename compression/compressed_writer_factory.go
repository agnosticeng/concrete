package compression

import (
	"compress/gzip"
	"fmt"
	"io"

	"github.com/DataDog/zstd"
	"github.com/agnosticeng/compio"
	"github.com/agnosticeng/concrete/proto"
	"github.com/pierrec/lz4/v4"
	"github.com/samber/mo"
)

type CompressedWriterFactory func(io.Writer) (io.WriteCloser, error)

func NewCompressedWriterFactory(
	codec proto.CompressionCodec,
	level mo.Option[int],
	workers mo.Option[int],
) (CompressedWriterFactory, error) {
	switch codec {
	case proto.CompressionCodec_NONE:
		return NewNoneCompWriterFactory(), nil
	case proto.CompressionCodec_LZ4:
		return NewLZ4CompWriterFactory(), nil
	case proto.CompressionCodec_GZIP:
		return NewGZIPCompWriterFactory(level), nil
	case proto.CompressionCodec_ZSTD:
		return NewZSTDCompWriterFactory(level, workers), nil
	default:
		return nil, fmt.Errorf("unknown compression codec: %d", codec)
	}
}

func NewNoneCompWriterFactory() CompressedWriterFactory {
	return func(w io.Writer) (io.WriteCloser, error) {
		return compio.NewNoopWriter(w), nil
	}
}

func NewLZ4CompWriterFactory() CompressedWriterFactory {
	return func(w io.Writer) (io.WriteCloser, error) {
		return lz4.NewWriter(w), nil
	}
}

func NewGZIPCompWriterFactory(level mo.Option[int]) CompressedWriterFactory {
	var l = level.OrElse(-1)

	return func(w io.Writer) (io.WriteCloser, error) {
		return gzip.NewWriterLevel(w, l)
	}
}

func NewZSTDCompWriterFactory(level mo.Option[int], workers mo.Option[int]) CompressedWriterFactory {
	return func(w io.Writer) (io.WriteCloser, error) {
		var zw *zstd.Writer

		if level.IsAbsent() {
			zw = zstd.NewWriter(w)
		} else {
			zw = zstd.NewWriterLevel(w, level.MustGet())
		}

		if workers.IsPresent() {
			if err := zw.SetNbWorkers(workers.MustGet()); err != nil {
				return nil, err
			}
		}

		return zw, nil
	}
}
