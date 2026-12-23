package column

import (
	"bytes"
	"testing"

	"github.com/ClickHouse/ch-go/proto"
	"github.com/stretchr/testify/require"

	"github.com/ClickHouse/clickhouse-go/v2/lib/chcol"
)

// Issue #2245: the server lists an AggregateFunction type also when no row of the block holds a state.
func TestDynamicAggregateFunctionType(t *testing.T) {
	const aggType = "AggregateFunction(sum, UInt64)"

	layouts := []struct {
		name        string
		writeHeader func(buf *proto.Buffer)
		uint8Disc   uint8
	}{
		{
			name: "flattened",
			writeHeader: func(buf *proto.Buffer) {
				buf.PutUInt64(DynamicSerializationVersion)
				buf.PutUVarInt(2)
				buf.PutString(aggType)
				buf.PutString("UInt8")
			},
			uint8Disc: 1,
		},
		{
			name: "deprecated",
			writeHeader: func(buf *proto.Buffer) {
				buf.PutUInt64(DynamicDeprecatedSerializationVersion)
				buf.PutUVarInt(DefaultMaxDynamicTypes)
				buf.PutUVarInt(2)
				buf.PutString(aggType)
				buf.PutString("UInt8")
				buf.PutUInt64(SupportedVariantSerializationVersion)
			},
			uint8Disc: 2, // SharedVariant sorts between the two types
		},
	}

	for _, layout := range layouts {
		decode := func(t *testing.T, discriminators, data []byte) (Interface, error) {
			t.Helper()
			var buf proto.Buffer
			layout.writeHeader(&buf)
			buf.PutRaw(discriminators)
			buf.PutRaw(data)

			col, err := Type("Dynamic").Column("d", &ServerContext{VersionMajor: 25, VersionMinor: 6})
			require.NoError(t, err)
			reader := proto.NewReader(bytes.NewReader(buf.Buf))
			require.NoError(t, col.(*Dynamic).ReadStatePrefix(reader))
			return col, col.Decode(reader, len(discriminators))
		}

		t.Run(layout.name+"/no row holds a state", func(t *testing.T) {
			col, err := decode(t, []byte{layout.uint8Disc, layout.uint8Disc}, []byte{42, 43})
			require.NoError(t, err)
			require.Equal(t, chcol.NewDynamicWithType(uint8(42), "UInt8"), col.Row(0, false))
			require.Equal(t, chcol.NewDynamicWithType(uint8(43), "UInt8"), col.Row(1, false))
		})

		t.Run(layout.name+"/a row holds a state", func(t *testing.T) {
			_, err := decode(t, []byte{0, layout.uint8Disc}, []byte{3, 42})
			var typeErr *UnsupportedColumnTypeError
			require.ErrorAs(t, err, &typeErr)
			require.ErrorContains(t, err, aggType)
		})
	}
}
