package ikoguard

import (
	"context"
	"errors"
	"net"
	"os"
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
