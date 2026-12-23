package issues

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ClickHouse/clickhouse-go/v2"
	clickhouse_tests "github.com/ClickHouse/clickhouse-go/v2/tests"
)

// Test2245 checks that a Dynamic column is readable when the block lists an
// AggregateFunction type but no row of the result holds a state.
// See https://github.com/ClickHouse/clickhouse-go/issues/2245.
func Test2245(t *testing.T) {
	clickhouse_tests.SkipOnCloud(t, "cannot modify Dynamic settings on cloud")

	for _, protocol := range []clickhouse.Protocol{clickhouse.Native, clickhouse.HTTP} {
		t.Run(protocol.String(), func(t *testing.T) {
			conn, err := clickhouse_tests.GetConnection(testSet, t, protocol, clickhouse.Settings{
				"allow_experimental_dynamic_type": true,
			}, nil, nil)
			require.NoError(t, err)
			clickhouse_tests.CleanupNativeConn(t, conn)
			if !clickhouse_tests.CheckMinServerServerVersion(t, conn, 25, 6, 0) {
				t.Skip("unsupported clickhouse version for flattened Dynamic")
			}

			ctx := context.Background()
			table := fmt.Sprintf("test_2245_%s", protocol)
			require.NoError(t, conn.Exec(ctx, fmt.Sprintf("CREATE TABLE %s (k UInt8, d Dynamic) ENGINE = MergeTree ORDER BY k", table)))
			t.Cleanup(func() {
				require.NoError(t, conn.Exec(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", table)))
			})
			require.NoError(t, conn.Exec(ctx, fmt.Sprintf("INSERT INTO %s SELECT 1, CAST(sumState(number) AS Dynamic) FROM numbers(3) UNION ALL SELECT 2, CAST(42 AS Dynamic)", table)))

			for _, flattened := range []int{0, 1} {
				queryCtx := clickhouse.Context(ctx, clickhouse.WithSettings(clickhouse.Settings{
					"output_format_native_use_flattened_dynamic_and_json_serialization": flattened,
				}))

				var d clickhouse.Dynamic
				require.NoError(t, conn.QueryRow(queryCtx, fmt.Sprintf("SELECT d FROM %s WHERE k = 2", table)).Scan(&d))
				require.Equal(t, clickhouse.NewDynamicWithType(uint8(42), "UInt8"), d)

				err := conn.QueryRow(queryCtx, fmt.Sprintf("SELECT d FROM %s WHERE k = 1", table)).Scan(&d)
				require.ErrorContains(t, err, "unsupported column type \"AggregateFunction(sum, UInt64)\"")
			}
		})
	}
}
