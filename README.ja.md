# IkoGuard（移行ガード）

**Verify your data before migrating with confidence.**<br>
システム移行前のデータ整合性を検証するオープンソースツール。

IkoGuardは、システム移行後のデータが技術面と業務面の整合性要件を満たしているか、独立して確認するためのGo製オープンソースプロジェクトです。日本でのレガシーシステム刷新、データベース移行、決済データの整合性、サービス信頼性に関する実務経験を背景に生まれました。データの検証を行い、移行や修復は実行しません。

## 背景と目的

レガシーシステムのモダナイゼーションでは、業務に必要なデータを保ちながら、スキーマ、アプリケーション、運用方法を変えていく必要があります。経済産業省の2025年「レガシーシステムモダン化委員会総括レポート」は、レガシーシステムがDXの妨げとなる状況を取り上げ、システムの可視化やモダン化を進める必要性を示しています。移行作業が技術的に完了していても、口座残高、決済金額、レコード間の関係といった業務上の不変条件が崩れている可能性があります。

移行フレームワークやデータベース付属のツールは、データの移送や変更管理に役立ちます。一方、それだけで組織固有の業務ルールまで移行後に満たされているとは限りません。カットオーバーの判断前に差分を可視化するため、読み取り専用の独立した検証工程が有用です。また、オンライン移行では二重書き込みの競合や更新中のデータが問題になります。比較結果を信頼するには、入力となるデータの参照時点を適切にそろえる必要があります。整合したスナップショットなしに、稼働中の異なるデータベースを一貫して比較できるとは主張しません。

設計にあたって、[経済産業省](https://www.meti.go.jp/english/press/2025/0528_001.html)、[Mercari Engineering](https://engineering.mercari.com/en/blog/entry/20241113-designing-a-zero-downtime-migration-solution-with-strong-data-consistency-part-iv/)、[DMM Developers Blog](https://developersblog.dmm.com/entry/2024/12/22/110000)の公開事例と、[Reladiff](https://github.com/erezsh/reladiff)が公開している機能を参考にしています。これらのコードや社内実装は複製していません。

## 想定ユーザー

データベース移行、レガシーシステムのモダナイゼーション、決済などデータの正しさが重要なシステム、リリース前検証を担当するエンジニアやチームを想定しています。IkoGuardは検証ツールであり、移行を実行するツールではありません。

## 現在実装済みの機能

- 合成ストリーム、または対応付けたMySQL/PostgreSQLのテーブルをキー昇順で比較します。
- 欠落、想定外、変更、重複したキーを検出します。
- テーブルごとに1つの整数型主キーを指定します。データベース間でも数値としてキーを並べます。
- テーブル名と列名を明示的に対応付け、文字列、厳密な10進数、タイムスタンプの比較方式を指定します。
- SQLのNULLを値として区別します。日本語を含む文字列はUnicode正規化を行わず、完全一致で比較します。
- タイムスタンプは時刻として比較します。オフセット付きの値はその意味を保ち、タイムゾーンのない値は接続ごとに指定したIANAタイムゾーン（既定値UTC）で解釈します。
- 読み取り専用のRepeatable Readトランザクションを使い、接続タイムアウトとコンテキストキャンセルを扱います。
- 入力処理では各ストリームの現在レコードのみを保持します。既定では差分詳細を最大1,000件保持し、差分の総数は全件分を数えます。

Phase 3では、厳格なYAML設定検証、複数テーブルの対応付け、レコード件数と厳密な金額合計の業務ルール、人が読めるレポートとバージョン付きJSONレポートをCLIで利用できます。検証が完全に終わり整合している場合のみ終了コード0、不整合を検出した場合は1、設定または実行エラーで検証が完了しない場合は2を返します。レポートには行キー、行データ、DSN、金額合計を出力しません。本リポジトリのCIでは、合成したMySQL/PostgreSQLフィクスチャを使ってCLIも検証します。

## インストールと利用（ライブラリ）

現時点ではモジュールを公開していません。リポジトリを取得してローカルでテストを実行できます。

```sh
git clone https://github.com/sakib-maho/ikoguard.git
cd ikoguard
go test ./...
```

実際のデータベースを使う統合テストでは、Docker DesktopなどのDocker Engineを起動してから次を実行します。

```sh
docker compose up -d --wait
IKOGUARD_MYSQL_DSN='root:ikoguard-test-only@tcp(127.0.0.1:33066)/legacy' \
IKOGUARD_POSTGRES_DSN='postgres://ikoguard:ikoguard-test-only@127.0.0.1:55432/modern?sslmode=disable' \
go test -count=1 -run 'TestDatabaseIntegration' ./...
docker compose down
```

リポジトリ内でCLIをビルド・実行できます。

```sh
go run ./cmd/ikoguard version
go run ./cmd/ikoguard init --config migration.yaml
go run ./cmd/ikoguard validate --config examples/migration.yaml
```

Composeのフィクスチャで成功例と失敗例を再現するには、先に`docker compose up -d --wait`を実行し、次のコマンドを使います。

```sh
export IKOGUARD_MYSQL_DSN='root:ikoguard-test-only@tcp(127.0.0.1:33066)/legacy'
export IKOGUARD_POSTGRES_DSN='postgres://ikoguard:ikoguard-test-only@127.0.0.1:55432/modern?sslmode=disable'
go run ./cmd/ikoguard verify --config examples/migration.yaml --format json
go run ./cmd/ikoguard verify --config examples/migration-failing.yaml
```

最初の検証は終了コード0、2つ目は行データと決済合計に不整合があるため1を返します。行データと金額合計は出力しません。設定不正、接続失敗、キャンセルなど、検証を完了できない場合は2です。`--output report.json`はモード0600の新規ファイルを作成し、既存ファイルを上書きしません。実際の認証情報はYAMLやGitに保存せず、`dsn_env`で指定した環境変数に設定してください。

設定は`version: 1`、`source`、`target`、`mappings`、任意の`rules`で構成します。各マッピングには移行元・移行先のスキーマ、テーブル、キーと、比較方式（`string`、`decimal`、`timestamp`）を明示した列対応を記載します。ルールは`record_count`と`expected_count`、または`monetary_total`と移行元・移行先の10進数列および`expected_total`を指定します。未知のYAML項目や複数ドキュメントは拒否します。全項目の例は[examples/migration.yaml](examples/migration.yaml)を参照してください。

Composeのデータは合成データのみで、コンテナ内の一時ファイルシステムに保存します。接続情報はローカルテスト専用です。

合成データを使う例:

```go
package main

import (
	"context"
	"fmt"

	"github.com/sakib-maho/ikoguard"
)

func main() {
	source := &ikoguard.SliceStream{Records: []ikoguard.Record{
		{Key: "account-1", Values: []ikoguard.Value{ikoguard.Decimal("100.00"), ikoguard.String("active")}},
	}}
	target := &ikoguard.SliceStream{Records: []ikoguard.Record{
		{Key: "account-1", Values: []ikoguard.Value{ikoguard.Decimal("100.00"), ikoguard.String("active")}},
	}}
	report, err := ikoguard.Compare(context.Background(), source, target)
	if err != nil {
		panic(err)
	}
	fmt.Println("一致:", report.Equal())
}
```

`Stream`の実装は、空でないキーを昇順で返し、終端では`(zero, false, nil)`を返してください。整数キーでは`NumericKey`を指定します。各値には明示的な`ValueKind`を設定します。10進数は浮動小数点を使わず比較し、タイムスタンプはRFC3339Nanoで指定します。文字列は完全一致で比較します。`CompareWithOptions`で保持する差分数を制限できます。0を指定した場合の既定値は1,000件です。`SliceStream`は例やテスト向けであり、入力全体をメモリ上に保持します。

## スナップショットと制約

比較エンジンはデータベースのスナップショットを作成・調整しません。アダプターはそれぞれ独立したRepeatable Readトランザクションを開きます。各データベース内の参照は安定しますが、サーバー間でスナップショット時点は一致しません。一貫した比較が必要な場合は、IkoGuardの外側で互換性のあるスナップショットまたは更新停止を用意してください。アダプターはSELECTのみを実行し、修復や移行は行いません。

比較中はストリームごとに現在のレコードを1件保持し、差分詳細は指定した上限まで保持します。集計値は全入力を処理して算出します。重複件数は、同じキーの最初のレコードを除いた余分な出現数です。データベースの主キー制約により通常は発生しませんが、ストリーム境界で検出し、単体テストしています。

アダプターは明示的に指定した列だけを読み取ります。識別子は単純なASCII形式に制限して検証後に各SQL方言でクォートし、未検証のままSQLへ埋め込みません。エラーにはDSNや行データを含めません。10進数の比較と金額集計は通常の10進表記を厳密な有理数として扱い、指数表記を受け付けません。金額集計対象にNULLがある場合、合計を確定できないため検証は未完了になります。タイムスタンプ列は明示的に指定します。タイムゾーンのない値には、接続ごとに指定したIANAタイムゾーンを使います（既定値UTC）。MySQLの`TIMESTAMP`文字列はサーバーセッションのタイムゾーンに依存します。IkoGuardはこのセッション設定を変更しません。データベースアダプターは1列の整数型主キーに限り、設定したキーがデータベースの主キーであることも確認します。複合キーや文字列キーには対応しません。各データベースのスナップショットは独立しているため、同一時点の検証には、IkoGuard外でスナップショットまたは更新停止を調整してください。

## コントリビューション

ローカルでの確認方法と参加方法は[CONTRIBUTING.md](CONTRIBUTING.md)を参照してください。初期段階のプロジェクトです。設計と今後の予定は[ARCHITECTURE.md](ARCHITECTURE.md)および[ROADMAP.md](ROADMAP.md)に記載しています。セキュリティ上の問題は[SECURITY.md](SECURITY.md)をご確認ください。

## ライセンス

MIT Licenseで公開します。詳細は[LICENSE](LICENSE)を参照してください。
