package ikoguard

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// Dialect selects a supported SQL database and identifier quoting rules.
type Dialect string

const (
	MySQL      Dialect = "mysql"
	PostgreSQL Dialect = "postgresql"
)

// ColumnMapping describes one source-to-target field mapping and its explicit
// comparison semantics. No type or normalization is inferred.
type ColumnMapping struct {
	Source string
	Target string
	Kind   ValueKind
}

// DatabaseMapping describes one table pair with one integer primary key per side.
type DatabaseMapping struct {
	SourceSchema string
	SourceTable  string
	SourceKey    string
	TargetSchema string
	TargetTable  string
	TargetKey    string
	Columns      []ColumnMapping
}

// DatabaseConfig contains connection and mapping details. DSNs are never
// included in returned error messages.
type DatabaseConfig struct {
	SourceDialect  Dialect
	SourceDSN      string
	TargetDialect  Dialect
	TargetDSN      string
	Mapping        DatabaseMapping
	ConnectTimeout time.Duration
	SourceTimezone string
	TargetTimezone string
}

// CompareDatabases opens read-only repeatable-read transactions, streams the
// selected mapped columns, and closes all resources before returning.
func CompareDatabases(ctx context.Context, config DatabaseConfig, options CompareOptions) (report Report, err error) {
	if ctx == nil {
		return Report{}, errors.New("context must not be nil")
	}
	if options.MaxFindings < 0 {
		return Report{}, errors.New("maximum findings must not be negative")
	}
	source, target, err := openDatabasePair(ctx, config)
	if err != nil {
		return Report{}, err
	}
	defer func() { err = errors.Join(err, source.close()) }()
	defer func() { err = errors.Join(err, target.close()) }()
	return CompareWithOptions(ctx, source, target, options)
}

func openDatabasePair(ctx context.Context, config DatabaseConfig) (source, target *databaseStream, err error) {
	if err := validateDatabaseConfig(config); err != nil {
		return nil, nil, err
	}
	if config.ConnectTimeout <= 0 {
		config.ConnectTimeout = 10 * time.Second
	}
	if config.SourceTimezone == "" {
		config.SourceTimezone = "UTC"
	}
	if config.TargetTimezone == "" {
		config.TargetTimezone = "UTC"
	}
	sourceLocation, _ := time.LoadLocation(config.SourceTimezone)
	targetLocation, _ := time.LoadLocation(config.TargetTimezone)
	source, err = openDatabaseStream(ctx, config.SourceDialect, config.SourceDSN, config.Mapping.SourceSchema, config.Mapping.SourceTable, config.Mapping.SourceKey, mappedNames(config.Mapping.Columns, true), config.Mapping.Columns, sourceLocation, config.ConnectTimeout)
	if err != nil {
		return nil, nil, err
	}
	target, err = openDatabaseStream(ctx, config.TargetDialect, config.TargetDSN, config.Mapping.TargetSchema, config.Mapping.TargetTable, config.Mapping.TargetKey, mappedNames(config.Mapping.Columns, false), config.Mapping.Columns, targetLocation, config.ConnectTimeout)
	if err != nil {
		return nil, nil, errors.Join(err, source.close())
	}
	return source, target, nil
}

func validateDatabaseConfig(config DatabaseConfig) error {
	if strings.TrimSpace(config.SourceDSN) == "" || strings.TrimSpace(config.TargetDSN) == "" {
		return errors.New("source and target DSNs are required")
	}
	return validateDatabaseMapping(config)
}

// ValidateDatabaseMapping validates non-secret mapping settings without
// requiring resolved database credentials.
func ValidateDatabaseMapping(config DatabaseConfig) error { return validateDatabaseMapping(config) }

func validateDatabaseMapping(config DatabaseConfig) error {
	if config.ConnectTimeout < 0 {
		return errors.New("connection timeout must not be negative")
	}
	if config.SourceDialect != MySQL && config.SourceDialect != PostgreSQL {
		return errors.New("source dialect must be mysql or postgresql")
	}
	if config.TargetDialect != MySQL && config.TargetDialect != PostgreSQL {
		return errors.New("target dialect must be mysql or postgresql")
	}
	m := config.Mapping
	for _, name := range []string{m.SourceTable, m.SourceKey, m.TargetTable, m.TargetKey} {
		if !validIdentifier(name) {
			return errors.New("table and key names must be simple SQL identifiers")
		}
	}
	for _, schema := range []string{m.SourceSchema, m.TargetSchema} {
		if schema != "" && !validIdentifier(schema) {
			return errors.New("schema names must be simple SQL identifiers")
		}
	}
	if len(m.Columns) == 0 {
		return errors.New("at least one mapped column is required")
	}
	sourceSeen, targetSeen := map[string]bool{}, map[string]bool{}
	for _, col := range m.Columns {
		if !validIdentifier(col.Source) || !validIdentifier(col.Target) {
			return errors.New("column names must be simple SQL identifiers")
		}
		if sourceSeen[col.Source] || targetSeen[col.Target] {
			return errors.New("column mappings must not repeat source or target columns")
		}
		sourceSeen[col.Source], targetSeen[col.Target] = true, true
		if col.Kind != StringValue && col.Kind != DecimalValue && col.Kind != TimestampValue && col.Kind != BooleanValue {
			return fmt.Errorf("unsupported mapped column kind %q", col.Kind)
		}
	}
	for _, zone := range []string{config.SourceTimezone, config.TargetTimezone} {
		if zone != "" {
			if _, err := time.LoadLocation(zone); err != nil {
				return errors.New("invalid timestamp time zone")
			}
		}
	}
	return nil
}

func validIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' || (i > 0 && r >= '0' && r <= '9') || (i > 0 && r == '$') {
			continue
		}
		return false
	}
	return true
}

func mappedNames(columns []ColumnMapping, source bool) []string {
	names := make([]string, len(columns))
	for i, column := range columns {
		if source {
			names[i] = column.Source
		} else {
			names[i] = column.Target
		}
	}
	return names
}

type databaseStream struct {
	rows     *sql.Rows
	tx       *sql.Tx
	db       *sql.DB
	dialect  Dialect
	columns  []ColumnMapping
	location *time.Location
	done     bool
}

func openDatabaseStream(ctx context.Context, dialect Dialect, dsn, schema, table, key string, names []string, mappings []ColumnMapping, location *time.Location, timeout time.Duration) (*databaseStream, error) {
	driver := ""
	switch dialect {
	case MySQL:
		driver = "mysql"
	case PostgreSQL:
		driver = "pgx"
	}
	var db *sql.DB
	var err error
	if dialect == MySQL {
		mysqlConfig, parseErr := mysql.ParseDSN(dsn)
		if parseErr != nil {
			return nil, errors.New("open mysql database: invalid connection configuration")
		}
		if err := mysql.Charset("utf8mb4", "utf8mb4_general_ci")(mysqlConfig); err != nil {
			return nil, errors.New("open mysql database: invalid character set configuration")
		}
		connector, connectorErr := mysql.NewConnector(mysqlConfig)
		if connectorErr != nil {
			return nil, errors.New("open mysql database: invalid connection configuration")
		}
		db = sql.OpenDB(connector)
	} else {
		db, err = sql.Open(driver, dsn)
	}
	if err != nil {
		return nil, fmt.Errorf("open %s database: invalid connection configuration", dialect)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	connectCtx, cancel := context.WithTimeout(ctx, timeout)
	err = db.PingContext(connectCtx)
	connectCtxErr := connectCtx.Err()
	cancel()
	if err != nil {
		cleanupErr := cleanupOpenDatabase(db, nil)
		if ctx.Err() != nil {
			return nil, errors.Join(ctx.Err(), fmt.Errorf("connect to %s database: connection failed", dialect), cleanupErr)
		}
		if connectCtxErr != nil {
			return nil, errors.Join(connectCtxErr, fmt.Errorf("connect to %s database: connection failed", dialect), cleanupErr)
		}
		return nil, errors.Join(fmt.Errorf("connect to %s database: connection failed", dialect), cleanupErr)
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		beginErr := fmt.Errorf("begin read-only %s transaction: failed", dialect)
		if ctx.Err() != nil {
			beginErr = errors.Join(ctx.Err(), beginErr)
		}
		return nil, errors.Join(beginErr, cleanupOpenDatabase(db, nil))
	}
	if err := verifyNumericPrimaryKey(ctx, tx, dialect, schema, table, key); err != nil {
		return nil, errors.Join(err, cleanupOpenDatabase(db, tx))
	}
	query, err := selectQuery(dialect, schema, table, key, names)
	if err != nil {
		return nil, errors.Join(err, cleanupOpenDatabase(db, tx))
	}
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		queryErr := fmt.Errorf("query %s table: failed", dialect)
		if ctx.Err() != nil {
			queryErr = errors.Join(ctx.Err(), queryErr)
		}
		return nil, errors.Join(queryErr, cleanupOpenDatabase(db, tx))
	}
	return &databaseStream{rows: rows, tx: tx, db: db, dialect: dialect, columns: mappings, location: location}, nil
}

func verifyNumericPrimaryKey(ctx context.Context, tx *sql.Tx, dialect Dialect, schema, table, key string) (result error) {
	var resolvedSchema string
	resolveQuery := "SELECT DATABASE()"
	if dialect == PostgreSQL {
		resolveQuery = "SELECT current_schema()"
	}
	if schema == "" {
		if err := tx.QueryRowContext(ctx, resolveQuery).Scan(&resolvedSchema); err != nil {
			if ctx.Err() != nil {
				return errors.Join(ctx.Err(), errors.New("resolve database schema failed"))
			}
			return errors.New("resolve database schema failed")
		}
		schema = resolvedSchema
	}
	var query string
	if dialect == MySQL {
		query = "SELECT k.COLUMN_NAME, c.DATA_TYPE FROM information_schema.KEY_COLUMN_USAGE k JOIN information_schema.COLUMNS c ON c.TABLE_SCHEMA = k.TABLE_SCHEMA AND c.TABLE_NAME = k.TABLE_NAME AND c.COLUMN_NAME = k.COLUMN_NAME WHERE k.TABLE_SCHEMA = ? AND k.TABLE_NAME = ? AND k.CONSTRAINT_NAME = 'PRIMARY' ORDER BY k.ORDINAL_POSITION"
	} else {
		query = "SELECT a.attname, format_type(a.atttypid, a.atttypmod) FROM pg_index i CROSS JOIN LATERAL unnest(i.indkey) WITH ORDINALITY AS k(attnum, position) JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = k.attnum WHERE i.indrelid = format('%I.%I', $1::text, $2::text)::regclass AND i.indisprimary AND k.position <= i.indnkeyatts ORDER BY k.position"
	}
	rows, err := tx.QueryContext(ctx, query, schema, table)
	if err != nil {
		if ctx.Err() != nil {
			return errors.Join(ctx.Err(), fmt.Errorf("verify %s primary key metadata query failed", dialect))
		}
		return fmt.Errorf("verify %s primary key metadata query failed", dialect)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			result = errors.Join(result, errors.New("close primary key metadata rows failed"))
		}
	}()
	count := 0
	keyMatches, numeric := false, false
	for rows.Next() {
		var column, dataType string
		if err := rows.Scan(&column, &dataType); err != nil {
			if ctx.Err() != nil {
				return errors.Join(ctx.Err(), fmt.Errorf("read %s primary key metadata failed", dialect))
			}
			return fmt.Errorf("read %s primary key metadata failed", dialect)
		}
		count++
		keyMatches = column == key
		numeric = isIntegerType(dialect, strings.ToLower(dataType))
	}
	if err := rows.Err(); err != nil {
		if ctx.Err() != nil {
			return errors.Join(ctx.Err(), fmt.Errorf("read %s primary key metadata failed", dialect))
		}
		return fmt.Errorf("read %s primary key metadata failed", dialect)
	}
	if count != 1 || !keyMatches || !numeric {
		return fmt.Errorf("%w: exactly one integer primary key column is required", ErrUnsupportedPrimaryKey)
	}
	return nil
}

func isIntegerType(dialect Dialect, dataType string) bool {
	switch dialect {
	case MySQL:
		switch dataType {
		case "tinyint", "smallint", "mediumint", "int", "integer", "bigint":
			return true
		}
	case PostgreSQL:
		switch dataType {
		case "smallint", "integer", "bigint":
			return true
		}
	}
	return false
}

func cleanupOpenDatabase(db *sql.DB, tx *sql.Tx) error {
	var errs []error
	if tx != nil {
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			errs = append(errs, errors.New("rollback read-only transaction failed"))
		}
	}
	if db != nil {
		if err := db.Close(); err != nil {
			errs = append(errs, errors.New("close database connection failed"))
		}
	}
	return errors.Join(errs...)
}

func (s *databaseStream) Next(ctx context.Context) (Record, bool, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, false, err
	}
	if !s.rows.Next() {
		if err := s.rows.Err(); err != nil {
			if ctx.Err() != nil {
				return Record{}, false, errors.Join(ctx.Err(), errors.New("read database rows: failed"))
			}
			return Record{}, false, errors.New("read database rows: failed")
		}
		return Record{}, false, nil
	}
	values := make([]sql.NullString, len(s.columns)+1)
	dest := make([]any, len(values))
	for i := range values {
		dest[i] = &values[i]
	}
	if err := s.rows.Scan(dest...); err != nil {
		return Record{}, false, errors.New("scan database row: failed")
	}
	if !values[0].Valid {
		return Record{}, false, fmt.Errorf("%w: numeric primary key was NULL", ErrInvalidRecord)
	}
	key, ok := new(big.Int).SetString(values[0].String, 10)
	if !ok {
		return Record{}, false, fmt.Errorf("%w: primary key is not an integer", ErrInvalidRecord)
	}
	record := Record{Key: key.String(), NumericKey: true, Values: make([]Value, len(s.columns))}
	for i, mapping := range s.columns {
		cell := Value{Kind: mapping.Kind, Null: !values[i+1].Valid}
		if values[i+1].Valid {
			text := values[i+1].String
			if mapping.Kind == TimestampValue {
				canonical, err := normalizeTimestamp(text, s.location)
				if err != nil {
					return Record{}, false, fmt.Errorf("%w: invalid mapped timestamp", ErrInvalidRecord)
				}
				text = canonical
			}
			if mapping.Kind == BooleanValue {
				canonical, err := normalizeBoolean(s.dialect, text)
				if err != nil {
					return Record{}, false, fmt.Errorf("%w: invalid mapped boolean", ErrInvalidRecord)
				}
				text = canonical
			}
			cell.Text = text
		}
		record.Values[i] = cell
	}
	return record, true, nil
}

func (s *databaseStream) close() error {
	if s == nil || s.done {
		return nil
	}
	s.done = true
	var errs []error
	if err := s.rows.Close(); err != nil {
		errs = append(errs, errors.New("close database rows failed"))
	}
	if err := s.tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		errs = append(errs, errors.New("rollback read-only transaction failed"))
	}
	if err := s.db.Close(); err != nil {
		errs = append(errs, errors.New("close database connection failed"))
	}
	return errors.Join(errs...)
}

func selectQuery(dialect Dialect, schema, table, key string, columns []string) (string, error) {
	quote := "`"
	cast := func(identifier string) string { return "CAST(" + identifier + " AS CHAR CHARACTER SET utf8mb4)" }
	if dialect == PostgreSQL {
		quote = `"`
		cast = func(identifier string) string { return "CAST(" + identifier + " AS TEXT)" }
	} else if dialect != MySQL {
		return "", errors.New("unsupported SQL dialect")
	}
	ident := func(name string) string { return quote + name + quote }
	for _, name := range append([]string{schema, table, key}, columns...) {
		if name != "" && !validIdentifier(name) {
			return "", errors.New("SQL identifier is invalid")
		}
	}
	qualified := ident(table)
	if schema != "" {
		qualified = ident(schema) + "." + qualified
	}
	selects := []string{cast(ident(key))}
	for _, column := range columns {
		selects = append(selects, cast(ident(column)))
	}
	return "SELECT " + strings.Join(selects, ", ") + " FROM " + qualified + " ORDER BY " + ident(key) + " ASC", nil
}

func normalizeTimestamp(input string, location *time.Location) (string, error) {
	layouts := []string{
		time.RFC3339Nano,
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05.999999999Z07",
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02 15:04:05Z07",
	}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, input); err == nil {
			return parsed.UTC().Format(time.RFC3339Nano), nil
		}
	}
	for _, layout := range []string{"2006-01-02 15:04:05.999999999", "2006-01-02 15:04:05"} {
		if parsed, err := time.ParseInLocation(layout, input, location); err == nil {
			return parsed.UTC().Format(time.RFC3339Nano), nil
		}
	}
	return "", errors.New("unsupported timestamp text")
}

// normalizeBoolean accepts only the text each dialect produces for a boolean:
// 1/0 for MySQL and true/false for PostgreSQL. The input is never included in
// the error.
func normalizeBoolean(dialect Dialect, input string) (string, error) {
	switch {
	case dialect == MySQL && input == "1", dialect == PostgreSQL && input == "true":
		return "true", nil
	case dialect == MySQL && input == "0", dialect == PostgreSQL && input == "false":
		return "false", nil
	}
	return "", errors.New("unsupported boolean text")
}
