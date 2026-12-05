package providers

import (
	"context"
	"roostmail/backend/internal/platform/secretbox"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RotateMasterKey rewraps all saved credentials atomically. Operators must stop
// API and worker and back up both keys plus PostgreSQL before running it.
func RotateMasterKey(ctx context.Context, db *pgxpool.Pool, oldKey, newKey []byte) (int, error) {
	if len(oldKey) != 32 || len(newKey) != 32 {
		return 0, errCode("provider_key_missing")
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `LOCK TABLE provider_connections IN ACCESS EXCLUSIVE MODE`); err != nil {
		return 0, err
	}
	rows, err := tx.Query(ctx, `SELECT id::text,credential FROM provider_connections WHERE credential IS NOT NULL`)
	if err != nil {
		return 0, err
	}
	type item struct {
		id        string
		encrypted []byte
	}
	items := []item{}
	for rows.Next() {
		var cid string
		var encrypted []byte
		if err = rows.Scan(&cid, &encrypted); err != nil {
			rows.Close()
			return 0, err
		}
		secret, e := unseal(oldKey, cid, encrypted)
		if e != nil {
			rows.Close()
			return 0, e
		}
		ciphertext, e := seal(newKey, cid, secret)
		if e != nil {
			rows.Close()
			return 0, e
		}
		items = append(items, item{cid, ciphertext})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, err
	}
	for _, i := range items {
		if _, err = tx.Exec(ctx, `UPDATE provider_connections SET credential=$2 WHERE id=$1::uuid`, i.id, i.encrypted); err != nil {
			return 0, err
		}
	}
	if _, err = tx.Exec(ctx, `LOCK TABLE hostinger_mailboxes IN ACCESS EXCLUSIVE MODE`); err != nil {
		return 0, err
	}
	rows, err = tx.Query(ctx, `SELECT source_id::text,webhook_secret FROM hostinger_mailboxes WHERE webhook_secret IS NOT NULL`)
	if err != nil {
		return 0, err
	}
	callbacks := []item{}
	for rows.Next() {
		var sid string
		var encrypted []byte
		if err = rows.Scan(&sid, &encrypted); err != nil {
			rows.Close()
			return 0, err
		}
		secret, e := secretbox.Open(oldKey, callbackPurpose(sid), encrypted)
		if e != nil {
			rows.Close()
			return 0, e
		}
		ciphertext, e := secretbox.Seal(newKey, callbackPurpose(sid), secret)
		if e != nil {
			rows.Close()
			return 0, e
		}
		callbacks = append(callbacks, item{sid, ciphertext})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, err
	}
	for _, i := range callbacks {
		if _, err = tx.Exec(ctx, `UPDATE hostinger_mailboxes SET webhook_secret=$2 WHERE source_id=$1::uuid`, i.id, i.encrypted); err != nil {
			return 0, err
		}
	}
	return len(items) + len(callbacks), tx.Commit(ctx)
}
