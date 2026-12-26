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
- テーブル名と列名を明示的に対応付け、文字列、厳密な10進数、タイムスタンプ、真偽値の比較方式を指定します。
- SQLのNULLを値として区別します。日本語を含む文字列はUnicode正規化を行わず、完全一致で比較します。
- タイムスタンプは時刻として比較します。オフセット付きの値はその意味を保ち、タイムゾーンのない値は接続ごとに指定したIANAタイムゾーン（既定値UTC）で解釈します。
- `boolean`として対応付けた列では、MySQLの`1`/`0`とPostgreSQLの`true`/`false`を同じ意味の値として比較し、それ以外の値は拒否します（[真偽値の列](#真偽値の列)を参照）。
- 読み取り専用のRepeatable Readトランザクションを使い、接続タイムアウトとコンテキストキャンセルを扱います。
- 入力処理では各ストリームの現在レコードのみを保持します。既定では差分詳細を最大1,000件保持し、差分の総数は全件分を数えます。

Phase 3では、厳格なYAML設定検証、複数テーブルの対応付け、レコード件数と厳密な金額合計の業務ルール、人が読めるレポートとバージョン付きJSONレポートをCLIで利用できます。検証が完全に終わり整合している場合のみ終了コード0、不整合を検出した場合は1、設定または実行エラーで検証が完了しない場合は2を返します。レポートには行キー、行データ、DSN、金額合計を出力しません。本リポジトリのCIでは、合成したMySQL/PostgreSQLフィクスチャを使ってCLIも検証します。

## CLIのインストールと利用

Go 1.25以降を使ってv1.1.0をインストールできます。

```sh
go install github.com/sakib-maho/ikoguard/cmd/ikoguard@v1.1.0
ikoguard version
```

`GOBIN`を設定していない場合、バイナリは`$(go env GOPATH)/bin`に配置されます。このディレクトリを`PATH`に含めてください。

Linux、macOS、Windowsのamd64およびarm64向けビルド済みアーカイブは、[v1.1.0のリリースページ](https://github.com/sakib-maho/ikoguard/releases/tag/v1.1.0)から入手できます。ダウンロード後は、同じページにある`checksums.txt`（SHA-256）で検証してください。アーカイブにはMITライセンスと依存ライセンス通知を含みます。

ソースからビルドする場合:

```sh
git clone https://github.com/sakib-maho/ikoguard.git
cd ikoguard
go test ./...
go build -o ./bin/ikoguard ./cmd/ikoguard
```

実際のデータベースを使う統合テストでは、Docker DesktopなどのDocker Engineを起動してから次を実行します。

```sh
docker compose up -d --wait
IKOGUARD_MYSQL_DSN='ikoguard_reader:ikoguard-readonly-test@tcp(127.0.0.1:33066)/legacy' \
IKOGUARD_POSTGRES_DSN='postgres://ikoguard_reader:ikoguard-readonly-test@127.0.0.1:55432/modern?sslmode=disable' \
go test -count=1 -run 'TestDatabaseIntegration' ./...
docker compose down
```

リポジトリ内でCLIをビルドして実行できます。

```sh
mkdir -p bin
go build -o ./bin/ikoguard ./cmd/ikoguard
./bin/ikoguard version
./bin/ikoguard init --config migration.yaml
./bin/ikoguard validate --config examples/migration.yaml
```

Composeのフィクスチャで成功例と失敗例を再現するには、先に`docker compose up -d --wait`を実行し、次のコマンドを使います。

```sh
export IKOGUARD_MYSQL_DSN='ikoguard_reader:ikoguard-readonly-test@tcp(127.0.0.1:33066)/legacy'
export IKOGUARD_POSTGRES_DSN='postgres://ikoguard_reader:ikoguard-readonly-test@127.0.0.1:55432/modern?sslmode=disable'
./bin/ikoguard verify --config examples/migration.yaml --format json
printf '成功例の終了コード: %s\n' "$?" # 0
./bin/ikoguard verify --config examples/migration-failing.yaml
printf '失敗例の終了コード: %s\n' "$?" # 1
```

最初の検証は終了コード0、2つ目は行データと決済合計に不整合があるため1を返します。行データと金額合計は出力しません。設定不正、接続失敗、キャンセルなど、検証を完了できない場合は2です。`--output report.json`はモード0600の新規ファイルを作成し、既存ファイルを上書きしません。実際の認証情報はYAMLやGitに保存せず、`dsn_env`で指定した環境変数に設定してください。

### CI/CDでの判定例

CIジョブで固定バージョンまたはチェックサム検証済みのCLIを用意し、終了コードでデプロイを制御します。JSONレポートにはマッピング名やルール名が含まれることがあるため、アクセス制限のあるジョブ成果物として扱います。

```sh
set +e
./bin/ikoguard verify --config migration.yaml --format json --output ikoguard-report.json
status=$?
set -e
case "$status" in
  0) echo "検証成功。デプロイを続行できます" ;;
  1) echo "不整合を検出しました。デプロイを停止します" >&2; exit 1 ;;
  2) echo "検証が完了しませんでした。デプロイを停止します" >&2; exit 2 ;;
  *) echo "想定外の終了コード: $status" >&2; exit 2 ;;
esac
```

GitHub Actionsでは、暗号化されたリポジトリまたはEnvironment Secretから認証情報を読み込んだ後に同じブロックを実行します。DSN環境変数をログに出したり、成果物へ含めたりしないでください。

### 本番データベースへの接続

接続先ごとに専用アカウントを作り、対応付けたテーブルの`SELECT`と、接続・スキーマ・メタデータ参照に必要な最小権限だけを付与します。`INSERT`、`UPDATE`、`DELETE`、DDL、管理者権限は付与しません。アダプターは読み取り専用トランザクションを開始しますが、最終的な強制境界はデータベース権限です。MySQLでは、Repeatable Readのスナップショットを安定させるため、InnoDBなどトランザクション対応エンジンを使用してください。非トランザクションエンジンでは同じ保証は得られません。PostgreSQLはMVCCを使用します。サーバー側でもTLSを必須にし、証明書不正時に接続を失敗させてください。

アカウントはSecret Managerなどで作成・管理し、必要なオブジェクトだけに権限を付与します。

```sql
-- MySQL（必要なテーブルごとに設定）
GRANT SELECT ON legacy.customers TO 'ikoguard_verify'@'10.20.30.40';

-- PostgreSQL
GRANT CONNECT ON DATABASE modern TO ikoguard_verify;
GRANT USAGE ON SCHEMA modern TO ikoguard_verify;
GRANT SELECT ON TABLE modern.customers, modern.subscriptions, modern.payments TO ikoguard_verify;
```

MySQLで公開CA発行かつ接続ホスト名と証明書名が一致する場合、DSNに`?tls=true&timeout=5s`を指定できます。ドライバーが証明書チェーンとサーバー名を検証します。PostgreSQLでは`sslmode=verify-full`と`sslrootcert=/secure/path/ca.pem`（または利用するpgxバージョンがサポートするシステム信頼ルート）を指定します。証明書SANと一致するDNS名を使ってください。`skip-verify`、`preferred`、`sslmode=prefer`、`sslmode=require`をホスト名・CA検証の代わりに使わないでください。利用するドライバーのバージョンと設定を確認し、不正な証明書で接続が失敗することをテストしてください。

## 合成データのベンチマーク

Apple M3 MacBook Pro、macOS 27.2、Go 1.27.5、darwin/arm64で、各ケース1回、左右それぞれ100万件を比較しました。ストリームは遅延生成し、数値キーと文字列値を各レコードに1つ使い、差分保持上限は1,000件です。処理速度は両側から読み取ったレコード数の合計で計算し、ピークRSSはコンパイル済みテストバイナリを`/usr/bin/time -l`で測定しました。

| データセット | 不整合 | 実行時間 | スループット | ピークRSS |
| --- | ---: | ---: | ---: | ---: |
| 一致 | 0 | 283.2 ms | 706万件/秒 | 19.5 MiB |
| 疎な差分 | 変更10件 | 261.3 ms | 765万件/秒 | 19.5 MiB |
| 密な差分 | 変更1,000,000件 | 280.3 ms | 714万件/秒 | 19.5 MiB |

`go test -benchmem`の累積割り当ては比較1回あたり約352 MB、約1,200万回でした。これは割り当て総量であり、ピーク常駐メモリではありません。Phase 3の同一ハーネスでは約843〜851 ms、約688 MBでした。整数キーを一度解析して再利用する変更により、今回の単回測定では実行時間が約261〜283 ms、累積割り当てが約352 MBになりました。データベースを含まない合成CPU測定であり、本番性能を保証する数値ではありません。

macOSでの再現コマンド（GNU/LinuxではピークRSS取得に`/usr/bin/time -v`を使用）：

```sh
go test -c -o /tmp/ikoguard-bench.test .
/usr/bin/time -l /tmp/ikoguard-bench.test -test.run '^$' -test.bench '^BenchmarkMillionEqual$' -test.benchtime=1x -test.count=1 -test.benchmem
/usr/bin/time -l /tmp/ikoguard-bench.test -test.run '^$' -test.bench '^BenchmarkMillionSparseDiscrepancies$' -test.benchtime=1x -test.count=1 -test.benchmem
/usr/bin/time -l /tmp/ikoguard-bench.test -test.run '^$' -test.bench '^BenchmarkMillionDenseDiscrepancies$' -test.benchtime=1x -test.count=1 -test.benchmem
```

公開せずにリリース設定とクロスプラットフォームビルドを確認するには、`goreleaser check`と`goreleaser release --snapshot --clean`を実行します。手順は[RELEASING.md](RELEASING.md)を参照してください。

設定は`version: 1`、`source`、`target`、`mappings`、任意の`rules`で構成します。各マッピングには移行元・移行先のスキーマ、テーブル、キーと、比較方式（`string`、`decimal`、`timestamp`、`boolean`）を明示した列対応を記載します。ルールは`record_count`と`expected_count`、または`monetary_total`と移行元・移行先の10進数列および`expected_total`を指定します。未知のYAML項目や複数ドキュメントは拒否します。全項目の例は[examples/migration.yaml](examples/migration.yaml)を参照してください。

### 真偽値の列

`boolean`にはv1.1.0以降が必要です。設定例は`boolean`を使っているため、v1.0.0ではエラーになります。

MySQLの`BOOL`は`TINYINT(1)`であり、`1`または`0`として読み取られます。PostgreSQLの`boolean`は`true`または`false`として読み取られます。意味で比較するには、列の対応を明示します。

```yaml
columns:
  - {source: is_active, target: active, type: boolean}
```

| 接続先 | 真として扱う値 | 偽として扱う値 | その他の値 |
| --- | --- | --- | --- |
| MySQL | `1` | `0` | 拒否 |
| PostgreSQL | `true` | `false` | 拒否 |

NULLはNULLとだけ一致し、`false`とは一致しません。MySQLの`TINYINT(1)`には`2`や`-1`などの整数も格納できます。こうした値や、`Y`/`N`、`t`/`f`、MySQLの`BIT(1)`、PostgreSQLの整数型フラグなどの表現を読み取った場合は、終了コード2で検証を中止します。エラーには移行元・移行先のどちらで発生したかを示しますが、列名、キー、値は含めません。真偽値としての比較を自動的に推測することはなく、`string`で対応付けた列では`1`と`true`を異なる文字列として扱います。判定の対象は読み取った値であり、列の宣言型ではありません。そのため、受け付け可能な値だけを含む文字列型の列も、`boolean`として対応付ければ比較できます。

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

`Stream`の実装は、空でないキーを昇順で返し、終端では`(zero, false, nil)`を返してください。整数キーでは`NumericKey`を指定します。各値には明示的な`ValueKind`を設定します。10進数は浮動小数点を使わず比較し、タイムスタンプはRFC3339Nano、真偽値は`true`または`false`の文字列で指定します（`ikoguard.Boolean`を利用できます）。文字列は完全一致で比較します。`CompareWithOptions`で保持する差分数を制限できます。0を指定した場合の既定値は1,000件です。`SliceStream`は例やテスト向けであり、入力全体をメモリ上に保持します。

## スナップショットと制約

比較エンジンはデータベースのスナップショットを作成・調整しません。テーブルマッピングごとに移行元と移行先で新しいRepeatable Readトランザクションを開始します。両側のスナップショットは独立しており、次のマッピングではさらに新しいトランザクションを開くため、データベース間でも複数テーブル間でも同じ時点のデータとは限りません。カットオーバー判断に一貫した比較が必要な場合は、全マッピングを対象に、IkoGuardの外側で互換性のあるスナップショットまたは更新停止を用意してください。MySQLではInnoDBなどのトランザクション対応テーブルがRepeatable Readの安定性に必要です。PostgreSQLはMVCCを使用します。アダプターはSELECTのみを実行し、修復や移行は行いません。

比較中はストリームごとに現在のレコードを1件保持し、差分詳細は指定した上限まで保持します。集計値は全入力を処理して算出します。重複件数は、同じキーの最初のレコードを除いた余分な出現数です。データベースの主キー制約により通常は発生しませんが、ストリーム境界で検出し、単体テストしています。

アダプターは明示的に指定した列だけを読み取ります。識別子は単純なASCII形式に制限して検証後に各SQL方言でクォートし、未検証のままSQLへ埋め込みません。エラーにはDSNや行データを含めません。10進数の比較と金額集計は通常の10進表記を厳密な有理数として扱い、指数表記を受け付けません。金額集計対象にNULLがある場合、合計を確定できないため検証は未完了になります。タイムスタンプ列は明示的に指定します。タイムゾーンのない値には、接続ごとに指定したIANAタイムゾーンを使います（既定値UTC）。MySQLの`TIMESTAMP`文字列はサーバーセッションのタイムゾーンに依存します。IkoGuardはこのセッション設定を変更しません。データベースアダプターは1列の整数型主キーに限り、設定したキーがデータベースの主キーであることも確認します。複合キーや文字列キーには対応しません。各データベースのスナップショットは独立しているため、同一時点の検証には、IkoGuard外でスナップショットまたは更新停止を調整してください。

## コントリビューション

ローカルでの確認方法と参加方法は[CONTRIBUTING.md](CONTRIBUTING.md)を参照してください。初期段階のプロジェクトです。設計と今後の予定は[ARCHITECTURE.md](ARCHITECTURE.md)および[ROADMAP.md](ROADMAP.md)に記載しています。セキュリティ上の問題は[SECURITY.md](SECURITY.md)をご確認ください。

## ライセンス

MIT Licenseで公開します。詳細は[LICENSE](LICENSE)を参照してください。
