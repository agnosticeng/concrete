package builder

import (
	"fmt"

	"github.com/FastFilter/xorfilter"
	"github.com/agnosticeng/concrete/hash"
	"github.com/agnosticeng/concrete/proto"
	mapset "github.com/deckarep/golang-set/v2"
)

type XorFilterBuilder struct {
	hashFunction proto.Hash64Function
	hasher       hash.Hasher64
	values       mapset.Set[uint64]
}

func NewXorFilterBuilder(hashFunction proto.Hash64Function) (*XorFilterBuilder, error) {
	var (
		res XorFilterBuilder
		err error
	)

	res.hashFunction = hashFunction
	res.hasher, err = hash.NewHasher64(hashFunction)

	if err != nil {
		return nil, err
	}

	return &res, nil
}

func MustNewXorFilterBuilder(hashFunction proto.Hash64Function) *XorFilterBuilder {
	b, err := NewXorFilterBuilder(hashFunction)

	if err != nil {
		panic(err)
	}

	return b
}

func (this *XorFilterBuilder) Type() proto.SkipIndexType {
	return proto.SkipIndexType_XOR_FILTER
}

func (this *XorFilterBuilder) Params() *proto.SkipIndexParams {
	return &proto.SkipIndexParams{
		XorFilter: &proto.XorFilterSkipIndexParams{
			HashFunction: this.hashFunction,
		},
	}
}

func (this *XorFilterBuilder) NewRowGroup() RowGroupBuilder {
	return NewXorFilterRowGroupBuilder(this.hasher)
}

type XorFilterRowGroupBuilder struct {
	hashFunction hash.Hasher64
	values       mapset.Set[uint64]
}

func NewXorFilterRowGroupBuilder(hashFunction hash.Hasher64) *XorFilterRowGroupBuilder {
	return &XorFilterRowGroupBuilder{
		hashFunction: hashFunction,
		values:       mapset.NewSet[uint64](),
	}
}

type XorFilterValues [][]byte

func (this *XorFilterRowGroupBuilder) Index(values Values) error {
	for _, v := range values.XorFilter {
		this.values.Add(this.hashFunction(v))
	}

	return nil
}

func (this *XorFilterRowGroupBuilder) Finalize(w CountingWriter) (*proto.SkipIndexData, error) {
	filter, err := xorfilter.PopulateBinaryFuse8(this.values.ToSlice())

	if err != nil {
		return nil, fmt.Errorf("failed to build xor filter: %w", err)
	}

	var protoFilter proto.XorFilterSkipIndexContent

	protoFilter.Seed = filter.Seed
	protoFilter.SegmentLength = filter.SegmentLength
	protoFilter.SegmentLengthMask = filter.SegmentLengthMask
	protoFilter.SegmentCount = filter.SegmentCount
	protoFilter.SegmentCountLength = filter.SegmentCountLength
	protoFilter.Fingerprints = filter.Fingerprints

	data, err := protoFilter.MarshalVT()

	if err != nil {
		return nil, fmt.Errorf("failed to serialize xor filter: %w", err)
	}

	var p = proto.XorFilterSkipIndexData{
		Offset: w.Bytes(),
		Length: uint64(len(data)),
	}

	if _, err := w.Write(data); err != nil {
		return nil, err
	}

	return &proto.SkipIndexData{
		XorFilter: &p,
	}, nil
}
