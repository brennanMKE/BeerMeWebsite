package assets

import (
	"context"
	"encoding/json"
	"fmt"

	pstore "github.com/Kolonnade/Poikile/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CopyResult counts what Copy did.
type CopyResult struct {
	Buckets, Assets, Objects int
}

// Copy moves every stored image from one Poikile store to another, for
// example from the development filesystem store to S3: it ensures each
// location's bucket with the baseline template, then copies each asset's
// original and every variant the database records, byte for byte under the
// same keys, so asset ids and URLs do not change. Running it again rewrites
// the same objects.
func Copy(ctx context.Context, pool *pgxpool.Pool, src, dst pstore.Provider, s *Service) (CopyResult, error) {
	var res CopyResult
	rows, err := pool.Query(ctx, `SELECT a.id, c.bucket, a.content_type, a.variants
		FROM assets a JOIN locations c ON c.id = a.location_id ORDER BY c.bucket, a.id`)
	if err != nil {
		return res, err
	}
	type item struct {
		id, bucket, ctype string
		variants          []struct {
			Name        string `json:"name"`
			ContentType string `json:"content_type"`
		}
	}
	var items []item
	for rows.Next() {
		var it item
		var vj []byte
		if err := rows.Scan(&it.id, &it.bucket, &it.ctype, &vj); err != nil {
			rows.Close()
			return res, err
		}
		if err := json.Unmarshal(vj, &it.variants); err != nil {
			rows.Close()
			return res, err
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return res, err
	}
	ensured := map[string]bool{}
	for _, it := range items {
		if !ensured[it.bucket] {
			if err := dst.EnsureBucket(ctx, it.bucket, s.Template); err != nil {
				return res, fmt.Errorf("assets: ensure bucket %s: %w", it.bucket, err)
			}
			ensured[it.bucket] = true
			res.Buckets++
		}
		keys := []string{it.id + "/original"}
		for _, v := range it.variants {
			keys = append(keys, it.id+"/"+v.Name)
		}
		for _, key := range keys {
			if err := copyObject(ctx, src, dst, it.bucket, key); err != nil {
				return res, err
			}
			res.Objects++
		}
		res.Assets++
	}
	return res, nil
}

func copyObject(ctx context.Context, src, dst pstore.Provider, bucket, key string) error {
	r, info, err := src.Get(ctx, bucket, key)
	if err != nil {
		return fmt.Errorf("assets: read %s/%s: %w", bucket, key, err)
	}
	defer r.Close()
	if err := dst.Put(ctx, bucket, key, r, info); err != nil {
		return fmt.Errorf("assets: write %s/%s: %w", bucket, key, err)
	}
	return nil
}
