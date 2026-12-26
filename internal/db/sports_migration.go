package db

import "database/sql"

// MigrateSports runs after schema.sql. Existing team memberships are rebuilt
// from the source lists because the legacy slug retained only the last write.
func MigrateSports(conn *sql.DB) error {
	var hasSides bool
	if err := conn.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('sports_lineups') WHERE name='home_source')`).Scan(&hasSides); err != nil || hasSides {
		return err
	}
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec(`ALTER TABLE sports_lineups ADD COLUMN home_source TEXT NOT NULL DEFAULT '';
	ALTER TABLE sports_lineups ADD COLUMN away_source TEXT NOT NULL DEFAULT '';
	ALTER TABLE sports_lineups ADD COLUMN home_confirmed INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE sports_lineups ADD COLUMN away_confirmed INTEGER NOT NULL DEFAULT 0;
	UPDATE sports_lineups SET
	home_source=CASE WHEN json_array_length(home_xi_json)>0 THEN source ELSE '' END,
	away_source=CASE WHEN json_array_length(away_xi_json)>0 THEN source ELSE '' END,
	home_confirmed=CASE WHEN json_array_length(home_xi_json)=11 THEN confirmed ELSE 0 END,
	away_confirmed=CASE WHEN json_array_length(away_xi_json)=11 THEN confirmed ELSE 0 END;
	UPDATE sports_lineups SET confirmed=home_confirmed AND away_confirmed;`)
	if err != nil {
		return err
	}
	return tx.Commit()
}
