package compression

import (
	"bytes"
	"compress/gzip"
	"fmt"

	"github.com/DataDog/zstd"
	"github.com/agnosticeng/concrete/proto"
	"github.com/pierrec/lz4/v4"
	"github.com/samber/mo"
)

type Compressor func([]byte) ([]byte, error)

func NewCompressor(codec proto.CompressionCodec, level mo.Option[int]) (Compressor, error) {
	switch codec {
	case proto.CompressionCodec_NONE:
		return CompressNone, nil
	case proto.CompressionCodec_LZ4:
		return CompressLZ4, nil
	case proto.CompressionCodec_GZIP:
		return CompressGZIP(level), nil
	case proto.CompressionCodec_ZSTD:
		return CompressZSTD(level), nil
	default:
		return nil, fmt.Errorf("unknown compression codec: %d", codec)
	}
}

func CompressNone(data []byte) ([]byte, error) {
	return data, nil
}

func CompressLZ4(data []byte) ([]byte, error) {
	var (
		buf bytes.Buffer
		w   = lz4.NewWriter(&buf)
	)

	if _, err := w.Write(data); err != nil {
		return nil, err
	}

	if err := w.Close(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func CompressGZIP(level mo.Option[int]) Compressor {
	return func(data []byte) ([]byte, error) {
		var (
			buf    bytes.Buffer
			w, err = gzip.NewWriterLevel(&buf, level.OrElse(-1))
		)

		if err != nil {
			return nil, err
		}

		if _, err := w.Write(data); err != nil {
			return nil, err
		}

		if err := w.Close(); err != nil {
			return nil, err
		}

		return buf.Bytes(), nil
	}
}

func CompressZSTD(level mo.Option[int]) Compressor {
	var ctx = zstd.NewCtx()

	if level.IsAbsent() {
		return func(data []byte) ([]byte, error) {
			return ctx.Compress(nil, data)
		}
	} else {
		return func(data []byte) ([]byte, error) {
			return ctx.CompressLevel(nil, data, level.MustGet())
		}
	}
}
