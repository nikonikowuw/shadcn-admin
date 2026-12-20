package database

import "context"

// DefaultDeleteBatchSize bounds rows removed per statement by retention cleanups.
const DefaultDeleteBatchSize = 5000

// DeleteInBatches repeatedly invokes deleteBatch until it removes fewer than
// batchSize rows, returning the total removed.
//
// Each call runs as its own autocommit statement, so retention cleanups on large
// append-only tables never hold one long transaction that blocks VACUUM or
// replicates as a single huge WAL burst.
func DeleteInBatches(ctx context.Context, batchSize int32, deleteBatch func(context.Context, int32) (int64, error)) (int64, error) {
	if batchSize <= 0 {
		batchSize = DefaultDeleteBatchSize
	}
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		n, err := deleteBatch(ctx, batchSize)
		total += n
		if err != nil {
			return total, err
		}
		if n < int64(batchSize) {
			return total, nil
		}
	}
}
