package ikoguard

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func integrationConfig(sourceTable, targetTable, sourceKey, targetKey string, columns ...ColumnMapping) DatabaseConfig {
	return DatabaseConfig{
		SourceDialect:  MySQL,
		SourceDSN:      os.Getenv("IKOGUARD_MYSQL_DSN"),
		TargetDialect:  PostgreSQL,
		TargetDSN:      os.Getenv("IKOGUARD_POSTGRES_DSN"),
		ConnectTimeout: 3 * time.Second,
		SourceTimezone: "UTC",
		TargetTimezone: "UTC",
		Mapping:        DatabaseMapping{SourceSchema: "legacy", SourceTable: sourceTable, SourceKey: sourceKey, TargetSchema: "modern", TargetTable: targetTable, TargetKey: targetKey, Columns: columns},
	}
}

func TestDatabaseIntegrationUsesReadOnlyFixtureAccounts(t *testing.T) {
	requireIntegrationDBs(t)
	mysqlDB, err := sql.Open("mysql", os.Getenv("IKOGUARD_MYSQL_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mysqlDB.Close(); err != nil {
			t.Errorf("close MySQL connection: %v", err)
		}
	})
	var mysqlUser string
	if err := mysqlDB.QueryRow("SELECT CURRENT_USER()").Scan(&mysqlUser); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(mysqlUser, "ikoguard_reader@") {
		t.Fatalf("MySQL user = %q, want fixture reader", mysqlUser)
	}
	rows, err := mysqlDB.Query("SHOW GRANTS FOR CURRENT_USER()")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := rows.Close(); err != nil {
			t.Errorf("close MySQL grant rows: %v", err)
		}
	})
	for rows.Next() {
		var grant string
		if err := rows.Scan(&grant); err != nil {
			t.Fatal(err)
		}
		upper := strings.ToUpper(grant)
		if !strings.Contains(upper, "SELECT") && !strings.Contains(upper, "USAGE") {
			t.Fatalf("unexpected MySQL grant: %s", grant)
		}
		if strings.Contains(upper, "ALL PRIVILEGES") || strings.Contains(upper, "INSERT") || strings.Contains(upper, "UPDATE") || strings.Contains(upper, "DELETE") || strings.Contains(upper, "CREATE") {
			t.Fatalf("write-capable MySQL grant: %s", grant)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	postgresDB, err := sql.Open("pgx", os.Getenv("IKOGUARD_POSTGRES_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := postgresDB.Close(); err != nil {
			t.Errorf("close PostgreSQL connection: %v", err)
		}
	})
	var pgUser string
	var canSelect, canInsert bool
	if err := postgresDB.QueryRow("SELECT current_user, has_table_privilege(current_user, 'modern.customers', 'SELECT'), has_table_privilege(current_user, 'modern.customers', 'INSERT')").Scan(&pgUser, &canSelect, &canInsert); err != nil {
		t.Fatal(err)
	}
	if pgUser != "ikoguard_reader" || !canSelect || canInsert {
		t.Fatalf("PostgreSQL account privileges = user %q select %v insert %v", pgUser, canSelect, canInsert)
	}
}

func requireIntegrationDBs(t *testing.T) {
	t.Helper()
	if os.Getenv("IKOGUARD_MYSQL_DSN") == "" || os.Getenv("IKOGUARD_POSTGRES_DSN") == "" {
		t.Skip("set IKOGUARD_MYSQL_DSN and IKOGUARD_POSTGRES_DSN or run through Docker Compose")
	}
}

func TestDatabaseIntegrationSuccessfulMigration(t *testing.T) {
	requireIntegrationDBs(t)
	tests := []struct {
		name   string
		config DatabaseConfig
	}{
		{"customers with Japanese and NULL", integrationConfig("customers", "customers", "customer_id", "id", ColumnMapping{"full_name", "display_name", StringValue}, ColumnMapping{"state", "status", StringValue}, ColumnMapping{"note", "remark", StringValue})},
		{"subscriptions with exact decimals and timestamps", integrationConfig("subscriptions", "subscriptions", "subscription_id", "id", ColumnMapping{"customer_id", "account_id", DecimalValue}, ColumnMapping{"plan_code", "product_code", StringValue}, ColumnMapping{"monthly_fee", "monthly_amount", DecimalValue}, ColumnMapping{"started_at", "begins_at", TimestampValue}, ColumnMapping{"canceled_at", "ends_at", TimestampValue})},
		{"payments with exact monetary values", integrationConfig("payments", "payments", "payment_id", "id", ColumnMapping{"customer_id", "account_id", DecimalValue}, ColumnMapping{"amount", "total", DecimalValue}, ColumnMapping{"currency", "currency_code", StringValue}, ColumnMapping{"paid_at", "occurred_at", TimestampValue}, ColumnMapping{"memo", "description", StringValue})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report, err := CompareDatabases(context.Background(), tt.config, CompareOptions{MaxFindings: 20})
			if err != nil {
				t.Fatal(err)
			}
			if !report.Equal() {
				t.Fatalf("report = %#v", report)
			}
		})
	}
}

func TestDatabaseIntegrationReportsMissingUnexpectedAndJapaneseChange(t *testing.T) {
	requireIntegrationDBs(t)
	config := integrationConfig("customer_delta", "customer_delta", "customer_id", "id", ColumnMapping{"full_name", "display_name", StringValue})
	report, err := CompareDatabases(context.Background(), config, CompareOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Counts.Missing != 1 || report.Counts.Unexpected != 1 || report.Counts.Changed != 1 || report.Counts.Total != 3 {
		t.Fatalf("counts = %#v", report.Counts)
	}
	for _, finding := range report.Findings {
		if finding.Kind == Changed && (finding.SourceValues[0].Text != "山田 太郎" || finding.TargetValues[0].Text != "山田　太郎") {
			t.Fatalf("Japanese values changed during reading: %#v", finding)
		}
	}
}

func TestDatabaseIntegrationDetectsIncorrectMonetaryValue(t *testing.T) {
	requireIntegrationDBs(t)
	config := integrationConfig("payment_delta", "payment_delta", "payment_id", "id", ColumnMapping{"amount", "total", DecimalValue})
	report, err := CompareDatabases(context.Background(), config, CompareOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Counts.Changed != 1 || len(report.Findings) != 1 {
		t.Fatalf("report = %#v", report)
	}
	if report.Findings[0].SourceValues[0].Text == report.Findings[0].TargetValues[0].Text {
		t.Fatalf("decimal mismatch not preserved: %#v", report.Findings[0])
	}
}

func TestDatabaseIntegrationConnectionFailureAndCancellation(t *testing.T) {
	config := integrationConfig("customers", "customers", "customer_id", "id", ColumnMapping{"full_name", "display_name", StringValue})
	config.TargetDSN = "postgres://ikoguard:irrelevant@127.0.0.1:1/modern?sslmode=disable"
	config.SourceDSN = "not a valid connection string"
	if _, err := CompareDatabases(context.Background(), config, CompareOptions{}); err == nil {
		t.Fatal("expected connection failure")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	config.SourceDSN = "root:irrelevant@tcp(127.0.0.1:1)/legacy"
	_, err := CompareDatabases(ctx, config, CompareOptions{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

func TestDatabaseIntegrationConnectionTimeout(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	accepted := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		close(accepted)
		<-release
		_ = conn.Close()
	}()
	config := integrationConfig("customers", "customers", "customer_id", "id", ColumnMapping{"full_name", "display_name", StringValue})
	config.SourceDSN = "root:irrelevant@tcp(" + listener.Addr().String() + ")/legacy"
	config.TargetDSN = "postgres://ikoguard:irrelevant@127.0.0.1:1/modern?sslmode=disable"
	config.ConnectTimeout = 50 * time.Millisecond
	started := time.Now()
	if _, err := CompareDatabases(context.Background(), config, CompareOptions{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context.DeadlineExceeded", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("connection timeout took %s", elapsed)
	}
	select {
	case <-accepted:
	case <-time.After(time.Second):
		t.Fatal("database connection was not attempted")
	}
}

func TestDatabaseConfigRejectsUnsafeIdentifiers(t *testing.T) {
	config := integrationConfig("customers; DROP TABLE customers", "customers", "customer_id", "id", ColumnMapping{"full_name", "display_name", StringValue})
	if _, err := CompareDatabases(context.Background(), config, CompareOptions{}); err == nil {
		t.Fatal("expected unsafe identifier rejection")
	}
}

func TestDatabaseConfigRejectsNegativeTimeoutAndFindingLimit(t *testing.T) {
	config := integrationConfig("customers", "customers", "customer_id", "id", ColumnMapping{"full_name", "display_name", StringValue})
	config.ConnectTimeout = -time.Second
	if _, err := CompareDatabases(context.Background(), config, CompareOptions{}); err == nil {
		t.Fatal("expected negative timeout rejection")
	}
	config.ConnectTimeout = time.Second
	if _, err := CompareDatabases(context.Background(), config, CompareOptions{MaxFindings: -1}); err == nil {
		t.Fatal("expected negative finding limit rejection")
	}
}

func TestDatabaseIntegrationRequiresNumericPrimaryKey(t *testing.T) {
	requireIntegrationDBs(t)
	config := integrationConfig("customers", "customers", "state", "id", ColumnMapping{"full_name", "display_name", StringValue})
	if _, err := CompareDatabases(context.Background(), config, CompareOptions{}); !errors.Is(err, ErrUnsupportedPrimaryKey) {
		t.Fatalf("error = %v, want ErrUnsupportedPrimaryKey", err)
	}
}

func reverseDirection(config DatabaseConfig) DatabaseConfig {
	config.SourceDialect, config.TargetDialect = config.TargetDialect, config.SourceDialect
	config.SourceDSN, config.TargetDSN = config.TargetDSN, config.SourceDSN
	m := config.Mapping
	config.Mapping = DatabaseMapping{SourceSchema: m.TargetSchema, SourceTable: m.TargetTable, SourceKey: m.TargetKey, TargetSchema: m.SourceSchema, TargetTable: m.SourceTable, TargetKey: m.SourceKey}
	for _, column := range m.Columns {
		config.Mapping.Columns = append(config.Mapping.Columns, ColumnMapping{column.Target, column.Source, column.Kind})
	}
	return config
}

func TestDatabaseIntegrationBooleanEquality(t *testing.T) {
	requireIntegrationDBs(t)
	config := integrationConfig("customer_flags", "customer_flags", "customer_id", "id", ColumnMapping{"is_active", "active", BooleanValue}, ColumnMapping{"email_opt_in", "accepts_email", BooleanValue})
	for name, config := range map[string]DatabaseConfig{"MySQL to PostgreSQL": config, "PostgreSQL to MySQL": reverseDirection(config)} {
		t.Run(name, func(t *testing.T) {
			report, err := CompareDatabases(context.Background(), config, CompareOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if !report.Equal() {
				t.Fatalf("report = %#v", report)
			}
		})
	}
}

func TestDatabaseIntegrationBooleanDifferencesPreserveNull(t *testing.T) {
	requireIntegrationDBs(t)
	config := integrationConfig("flag_delta", "flag_delta", "flag_id", "id", ColumnMapping{"enabled", "enabled", BooleanValue})
	report, err := CompareDatabases(context.Background(), config, CompareOptions{})
	if err != nil {
		t.Fatal(err)
	}
	null := NullValue(BooleanValue)
	want := []Finding{
		{Kind: Changed, Key: "2", SourceValues: []Value{Boolean(true)}, TargetValues: []Value{Boolean(false)}},
		{Kind: Changed, Key: "3", SourceValues: []Value{null}, TargetValues: []Value{Boolean(false)}},
		{Kind: Changed, Key: "4", SourceValues: []Value{Boolean(false)}, TargetValues: []Value{null}},
	}
	if !reflect.DeepEqual(report.Findings, want) || report.Counts.Total != 3 {
		t.Fatalf("report = %#v, want findings %#v", report, want)
	}
}

func TestDatabaseIntegrationRejectsUnsupportedBooleans(t *testing.T) {
	requireIntegrationDBs(t)
	tests := []struct {
		name   string
		config DatabaseConfig
		side   string
	}{
		{"MySQL TINYINT(1) holding 2", integrationConfig("flag_invalid", "flag_invalid", "flag_id", "id", ColumnMapping{"tiny_flag", "enabled", BooleanValue}), "source"},
		{"MySQL BIT(1)", integrationConfig("flag_invalid", "flag_invalid", "flag_id", "id", ColumnMapping{"bit_flag", "enabled", BooleanValue}), "source"},
		{"PostgreSQL integer 1", integrationConfig("customer_flags", "flag_invalid", "customer_id", "id", ColumnMapping{"is_active", "int_flag", BooleanValue}), "target"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := CompareDatabases(context.Background(), tt.config, CompareOptions{})
			if !errors.Is(err, ErrInvalidRecord) {
				t.Fatalf("error = %v, want ErrInvalidRecord", err)
			}
			if want := "read " + tt.side + " stream: invalid record: invalid mapped boolean"; err.Error() != want {
				t.Fatalf("error = %q, want fixed message %q", err, want)
			}
		})
	}
}

func TestDatabaseIntegrationStringMappingDoesNotInferBoolean(t *testing.T) {
	requireIntegrationDBs(t)
	config := integrationConfig("customer_flags", "customer_flags", "customer_id", "id", ColumnMapping{"is_active", "active", StringValue})
	report, err := CompareDatabases(context.Background(), config, CompareOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Counts.Changed != 3 || report.Findings[0].SourceValues[0].Text != "1" || report.Findings[0].TargetValues[0].Text != "true" {
		t.Fatalf("string semantics changed: %#v", report)
	}
}
