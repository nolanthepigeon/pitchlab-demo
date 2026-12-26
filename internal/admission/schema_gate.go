package admission

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Package admission enforces SQLite durable schema qualification and current
// payload format versioning before protected product or control-plane handlers
// run. Legacy or unclassified schema/format versions fail closed.

const (
	CurrentSchemaVersion = 4
	CurrentFormatVersion = "pitchlab.payload-format.v2"
)

var (
	ErrSchemaMissingTable    = errors.New("ADMISSION_SCHEMA_MISSING_TABLE: required durable owner table absent")
	ErrSchemaFormatDrift     = errors.New("ADMISSION_SCHEMA_FORMAT_DRIFT: unsupported or legacy format version rejected")
	ErrAdmissionDBMissing    = errors.New("ADMISSION_DB_UNAVAILABLE: nil database handle")
	requiredDurableTableList = []string{
		"users",
		"matches",
		"bets",
		"orders",
		"system_config",
		"defense_allowlist",
		"defense_allowlist_audit",
		"cas_readback_receipts",
		"controlplane_change_tickets",
	}
)

type SchemaQualification struct {
	SchemaVersion int      `json:"schema_version"`
	FormatVersion string   `json:"format_version"`
	Qualified     bool     `json:"qualified"`
	TableCount    int      `json:"table_count"`
	MissingTables []string `json:"missing_tables,omitempty"`
	SchemaSHA256  string   `json:"schema_sha256"`
}

// VerifyDurableSchema inspects sqlite_master for every required owner table,
// computes a deterministic SHA-256 over the sorted canonical table DDL, and
// fails closed if any required table is absent.
func VerifyDurableSchema(ctx context.Context, db *sql.DB) (SchemaQualification, error) {
	if db == nil {
		return SchemaQualification{}, ErrAdmissionDBMissing
	}
	rows, err := db.QueryContext(ctx, `SELECT name, COALESCE(sql, '') FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name ASC`)
	if err != nil {
		return SchemaQualification{}, err
	}
	defer rows.Close()

	present := make(map[string]string)
	var names []string
	for rows.Next() {
		var name, ddl string
		if err := rows.Scan(&name, &ddl); err != nil {
			return SchemaQualification{}, err
		}
		present[name] = strings.TrimSpace(ddl)
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		return SchemaQualification{}, err
	}
	sort.Strings(names)

	var missing []string
	for _, req := range requiredDurableTableList {
		if _, ok := present[req]; !ok {
			missing = append(missing, req)
		}
	}

	h := sha256.New()
	h.Write([]byte(fmt.Sprintf("pitchlab-schema-v%d|%s", CurrentSchemaVersion, CurrentFormatVersion)))
	for _, name := range names {
		h.Write([]byte("|" + name + ":" + present[name]))
	}
	res := SchemaQualification{
		SchemaVersion: CurrentSchemaVersion,
		FormatVersion: CurrentFormatVersion,
		Qualified:     len(missing) == 0,
		TableCount:    len(names),
		MissingTables: missing,
		SchemaSHA256:  hex.EncodeToString(h.Sum(nil)),
	}
	if len(missing) > 0 {
		return res, fmt.Errorf("%w: missing=%s", ErrSchemaMissingTable, strings.Join(missing, ","))
	}
	return res, nil
}

// VerifyFormatVersion admits only the exact current format version string.
func VerifyFormatVersion(v string) error {
	if strings.TrimSpace(v) != CurrentFormatVersion {
		return fmt.Errorf("%w: got=%q want=%q", ErrSchemaFormatDrift, v, CurrentFormatVersion)
	}
	return nil
}
