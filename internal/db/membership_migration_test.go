package db

import (
	"path/filepath"
	"testing"
)

func TestMembershipLegacyMixedMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "membership.db")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.DB.Exec(`
		ALTER TABLE users DROP COLUMN pass_tier_id;
		ALTER TABLE orders DROP COLUMN unlock_date;
		ALTER TABLE bets DROP COLUMN pass_order_id;
		INSERT INTO users(id,name,phone,tier_id,level,sub_until,created_at,updated_at) VALUES
			('mixed','test','a','tier_vip',2,'2099-01-01',1,1),
			('manual','test','b','tier_vip',2,'2099-01-01',1,1);
		INSERT INTO orders(id,user_id,user_name,order_type,tier_id,valid_days,provider,channel,amount,status,created_at) VALUES
			('d','mixed','test','month','tier_data',30,'manual_qr','wx',38,'paid',1),
			('p','mixed','test','pass','tier_vip',0,'manual_qr','wx',15,'paid',2),
			('r','manual','test','pass','tier_vip',0,'manual_qr','wx',15,'rejected',3);`)
	_ = store.Close()
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		store, err = Open(path)
		if err != nil {
			t.Fatal(err)
		}
		var n int
		if err := store.DB.QueryRow(`SELECT COUNT(*) FROM users
			WHERE (id='mixed' AND tier_id='tier_data' AND pass_tier_id='tier_vip')
			OR (id='manual' AND tier_id='tier_vip' AND pass_tier_id='')`).Scan(&n); err != nil || n != 2 {
			t.Fatalf("wrong restored membership: count=%d err=%v", n, err)
		}
		if err := store.DB.QueryRow(`SELECT COUNT(*) FROM orders WHERE unlock_date=''`).Scan(&n); err != nil || n != 3 {
			t.Fatalf("legacy orders incorrectly targeted: %v", err)
		}
		if err := store.DB.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('bets') WHERE name='pass_order_id' AND "notnull"=0 AND dflt_value IS NULL`).Scan(&n); err != nil || n != 1 {
			t.Fatalf("missing nullable legacy pass linkage: %v", err)
		}
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
