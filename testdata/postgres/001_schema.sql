CREATE SCHEMA modern;
SET search_path TO modern;

CREATE TABLE customers (
  id BIGINT PRIMARY KEY,
  display_name TEXT NOT NULL,
  status TEXT NOT NULL,
  remark TEXT NULL
);
INSERT INTO customers VALUES
  (1, '山田 太郎', 'active', NULL),
  (2, '佐藤 花子', 'active', '東京'),
  (3, '林 健', 'inactive', NULL);

CREATE TABLE subscriptions (
  id BIGINT PRIMARY KEY,
  account_id BIGINT NOT NULL,
  product_code TEXT NOT NULL,
  monthly_amount NUMERIC(20, 4) NOT NULL,
  begins_at TIMESTAMPTZ NOT NULL,
  ends_at TIMESTAMPTZ NULL
);
INSERT INTO subscriptions VALUES
  (101, 1, 'standard', 12800.0000, '2025-01-01 00:00:00+00', NULL),
  (102, 2, 'premium', 25000.5000, '2025-02-10 18:30:00.123456+09', '2025-05-01 00:00:00+00');

CREATE TABLE payments (
  id BIGINT PRIMARY KEY,
  account_id BIGINT NOT NULL,
  total NUMERIC(24, 8) NOT NULL,
  currency_code CHAR(3) NOT NULL,
  occurred_at TIMESTAMPTZ NOT NULL,
  description TEXT NULL
);
INSERT INTO payments VALUES
  (1001, 1, 9007199254740993.10000000, 'JPY', '2025-03-01 12:00:00+00', NULL),
  (1002, 2, 0.00010000, 'USD', '2025-03-03 03:45:12.654321+09', '返金済み');

CREATE TABLE customer_delta (
  id BIGINT PRIMARY KEY,
  display_name TEXT NOT NULL
);
INSERT INTO customer_delta VALUES
  (1, '一致'), (3, '新データのみ'), (4, '山田　太郎');

CREATE TABLE payment_delta (
  id BIGINT PRIMARY KEY,
  total NUMERIC(24, 8) NOT NULL
);
INSERT INTO payment_delta VALUES (9001, 0.10010000);

CREATE ROLE ikoguard_reader LOGIN PASSWORD 'ikoguard-readonly-test';
GRANT CONNECT ON DATABASE modern TO ikoguard_reader;
GRANT USAGE ON SCHEMA modern TO ikoguard_reader;
GRANT SELECT ON modern.customers, modern.subscriptions, modern.payments,
  modern.customer_delta, modern.payment_delta TO ikoguard_reader;
