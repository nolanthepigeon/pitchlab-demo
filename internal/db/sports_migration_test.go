package db

import (
	"database/sql"
	"testing"
)

func TestSportsIdentityLegacyLineups(t *testing.T) {
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, err = conn.Exec(`CREATE TABLE sports_lineups (match_id INTEGER PRIMARY KEY,home_xi_json TEXT,away_xi_json TEXT,source TEXT,confirmed INTEGER);
 INSERT INTO sports_lineups VALUES(1,'[1,2,3,4,5,6,7,8,9,10,11]','null','espn',1)`)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err = MigrateSports(conn); err != nil {
			t.Fatal(err)
		}
		var h, a, all bool
		var hs, as string
		err = conn.QueryRow("SELECT home_confirmed,away_confirmed,confirmed,home_source,away_source FROM sports_lineups").Scan(&h, &a, &all, &hs, &as)
		if err != nil || !h || a || all || hs != "espn" || as != "" {
			t.Fatalf("migrated %t %t %t %s %s %v", h, a, all, hs, as, err)
		}
	}
}
