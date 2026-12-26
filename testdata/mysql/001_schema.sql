SET NAMES utf8mb4;
CREATE DATABASE legacy CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_cs;
USE legacy;

CREATE TABLE customers (
  customer_id BIGINT PRIMARY KEY,
  full_name VARCHAR(120) CHARACTER SET utf8mb4 NOT NULL,
  state VARCHAR(20) NOT NULL,
  note VARCHAR(120) CHARACTER SET utf8mb4 NULL
);
INSERT INTO customers VALUES
  (1, '山田 太郎', 'active', NULL),
  (2, '佐藤 花子', 'active', '東京'),
  (3, '林 健', 'inactive', NULL);

CREATE TABLE subscriptions (
  subscription_id BIGINT PRIMARY KEY,
  customer_id BIGINT NOT NULL,
  plan_code VARCHAR(30) NOT NULL,
  monthly_fee DECIMAL(20, 4) NOT NULL,
  started_at DATETIME(6) NOT NULL,
  canceled_at DATETIME(6) NULL
);
INSERT INTO subscriptions VALUES
  (101, 1, 'standard', 12800.0000, '2025-01-01 00:00:00.000000', NULL),
  (102, 2, 'premium', 25000.5000, '2025-02-10 09:30:00.123456', '2025-05-01 00:00:00.000000');

CREATE TABLE payments (
  payment_id BIGINT PRIMARY KEY,
  customer_id BIGINT NOT NULL,
  amount DECIMAL(24, 8) NOT NULL,
  currency CHAR(3) NOT NULL,
  paid_at DATETIME(6) NOT NULL,
  memo VARCHAR(120) NULL
);
INSERT INTO payments VALUES
  (1001, 1, 9007199254740993.10000000, 'JPY', '2025-03-01 12:00:00.000000', NULL),
  (1002, 2, 0.00010000, 'USD', '2025-03-02 18:45:12.654321', '返金済み');

CREATE TABLE customer_delta (
  customer_id BIGINT PRIMARY KEY,
  full_name VARCHAR(120) CHARACTER SET utf8mb4 NOT NULL
);
INSERT INTO customer_delta VALUES
  (1, '一致'), (2, '旧データのみ'), (4, '山田 太郎');

CREATE TABLE payment_delta (
  payment_id BIGINT PRIMARY KEY,
  amount DECIMAL(24, 8) NOT NULL
);
INSERT INTO payment_delta VALUES (9001, 0.10000000);

CREATE TABLE customer_flags (
  customer_id BIGINT PRIMARY KEY,
  is_active TINYINT(1) NOT NULL,
  email_opt_in TINYINT(1) NULL
);
INSERT INTO customer_flags VALUES (1, 1, NULL), (2, 1, 0), (3, 0, 1);

CREATE TABLE flag_delta (
  flag_id BIGINT PRIMARY KEY,
  enabled TINYINT(1) NULL
);
INSERT INTO flag_delta VALUES (1, 1), (2, 1), (3, NULL), (4, 0), (5, NULL);

CREATE TABLE flag_invalid (
  flag_id BIGINT PRIMARY KEY,
  tiny_flag TINYINT(1) NOT NULL,
  bit_flag BIT(1) NOT NULL
);
INSERT INTO flag_invalid VALUES (1, 2, b'1');

CREATE USER 'ikoguard_reader'@'%' IDENTIFIED BY 'ikoguard-readonly-test';
GRANT SELECT ON legacy.customers TO 'ikoguard_reader'@'%';
GRANT SELECT ON legacy.subscriptions TO 'ikoguard_reader'@'%';
GRANT SELECT ON legacy.payments TO 'ikoguard_reader'@'%';
GRANT SELECT ON legacy.customer_delta TO 'ikoguard_reader'@'%';
GRANT SELECT ON legacy.payment_delta TO 'ikoguard_reader'@'%';
GRANT SELECT ON legacy.customer_flags TO 'ikoguard_reader'@'%';
GRANT SELECT ON legacy.flag_delta TO 'ikoguard_reader'@'%';
GRANT SELECT ON legacy.flag_invalid TO 'ikoguard_reader'@'%';
