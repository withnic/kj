![kj](./assets/kj.jpg)

# <img src="./docs/assets/icon.png" width="36" height="36" alt="" align="absmiddle"> kj

Go のテストで入力や操作列を生成し、性質が破れた最初の例を縮小して保存します。標準ライブラリだけで動作します。

[導入](#導入) · [公開 API](#公開-api) · [入力を生成する](#入力を生成する) · [状態遷移を調べる](#状態遷移を調べる) · [設定](#設定) · [失敗を再現する](#失敗を再現する)

## 導入

Go モジュールのルートで実行します。

```sh
go get github.com/withnic/kj@latest
```

入力を変えても常に成り立つ性質を調べるには `kj.Check`、操作の順序で結果が変わる処理には `kj.CheckStateMachine` を使います。
下の例はそれぞれ独立した `*_test.go` ファイルです。`package kj_test` をテスト対象に合わせて変更し、`go test -count=1 ./...` で実行してください。

## 公開 API

| 関数・メソッド | 用途 |
| --- | --- |
| `kj.Check(t, name, cfg, fn)` | `fn(*kj.Gen) error` に入力を生成させ、最初の失敗を縮小する |
| `kj.CheckStateMachine(t, name, cfg, initModel, actions, invariant)` | 操作列を生成し、各操作の成功直後に不変条件を検査する |
| `g.Bool(name)` | `bool` を生成する |
| `g.IntRange(name, min, max)` | 両端を含む範囲の `int` を生成する。`min <= max` が必要 |
| `g.String(name, maxLen)` | 0〜`maxLen` ルーンの UTF-8 文字列を生成する |
| `kj.SliceOf(g, name, maxLen, elem)` | `elem(*kj.Gen) T` で各要素を作り、長さ 0〜`maxLen` の `[]T` を返す |

`g` は試行ごとにコールバックへ渡される `*kj.Gen` です。`maxLen` には 0 以上の値を指定します。
保存した反例は Go のテスト名と検査名（`name`）の組で識別されます。同じテスト内で複数の検査を行う場合は、それぞれに異なる名前を付けます。

## 入力を生成する

整数を十進数の文字列に変換してから読み戻すと、元の整数に戻るはずです。この性質を、空のスライスや負数を含むさまざまな入力で調べます。

```go
package kj_test

import (
    "errors"
    "strconv"
    "testing"

    "github.com/withnic/kj"
)

func TestRoundTrip(t *testing.T) {
    kj.Check(t, "decimal", kj.Config{}, func(g *kj.Gen) error {
        values := kj.SliceOf(g, "values", 16, func(g *kj.Gen) int {
            return g.IntRange("x", -999, 999)
        })
        for _, x := range values {
            y, err := strconv.Atoi(strconv.Itoa(x))
            if err != nil || y != x {
                return errors.New("decimal round trip failed")
            }
        }
        return nil
    })
}
```

性質が成り立てば `nil`、破れたら `error` を返します。失敗時は kj が入力を小さくしながら検査を繰り返します。縮小と再生ができるように、同じ入力には同じ結果を返してください。

## 状態遷移を調べる

次の例は、残高があるときだけ出金を許可し、入出金のたびに残高が負になっていないかを確認します。

```go
package kj_test

import (
    "errors"
    "testing"

    "github.com/withnic/kj"
)

func TestBalance(t *testing.T) {
    actions := []kj.Action[*int]{
        {
            Name: "deposit",
            Gen:  func(g *kj.Gen) any { return g.IntRange("amount", 1, 5) },
            Run: func(balance *int, arg any) error {
                *balance += arg.(int)
                return nil
            },
        },
        {
            Name: "withdrawOne",
            Pre:  func(balance *int) bool { return *balance > 0 },
            Gen:  func(*kj.Gen) any { return 1 },
            Run: func(balance *int, arg any) error {
                *balance -= arg.(int)
                return nil
            },
        },
    }
    kj.CheckStateMachine(t, "balance", kj.SMConfig{},
        func() *int { return new(int) },
        actions,
        func(balance *int) error {
            if *balance < 0 {
                return errors.New("negative balance")
            }
            return nil
        })
}
```

各試行は `initModel` が返す新しい状態から始まります。`kj.Action[M]` には操作ごとに一意な `Name` を付けます。

1. `Pre` が真の操作から 1 つ選びます。省略した操作は常に候補です。候補がなければその試行を終了します。
2. `Gen` が引数を生成し、`Run` がその引数で状態を更新します。引数が不要な場合も `Gen` を指定し、`nil` を返せます。
3. `Run` が成功したら `invariant` を呼びます。`Run` または `invariant` がエラーを返すと、同じ失敗を再現できるように操作列を縮めます。

## 設定

`kj.Config` は入力の検査用、`kj.SMConfig` は状態遷移用です。どちらも空の構造体で始められます。

| フィールド | 既定値 | 使い方 |
| --- | --- | --- |
| `Iterations` | `100` | 新しい入力や操作列を試す回数 |
| `MaxSteps` | `30` | 1 試行の最大操作数（`SMConfig` のみ） |
| `MaxShrinkSteps` | `100` | 失敗を縮小するために候補を試す回数の上限 |
| `Seed`, `HasSeed` | 自動選択 | `HasSeed: true` で `Seed` を固定し、保存例を飛ばす |
| `RegressionFile` | `.kuji-regressions.json` | 反例の保存先となるファイル名 |
| `Format` | `"text"` | 失敗報告を JSON にするには `"json"` を指定 |

回数の設定に 0 を指定すると既定値を使います。例えば、探索を 1,000 回に増やすには `kj.Config{Iterations: 1000}` を渡します。

## 失敗を再現する

テストのあるディレクトリで実行します（POSIX シェル）。通常実行では保存済みの反例を先に再生します。失敗報告の `rerun` には再実行用のコマンドが表示されます。

```sh
go test -count=1 .
# 報告の seed を指定して保存例を飛ばし、探索を再現
KUJI_SEED=0 go test -count=1 -run '^TestRoundTrip$' .
# 修正後に保存例だけを直接再生
unset KUJI_SEED
KUJI_ONLY_REGRESSIONS=1 go test -count=1 .
```

失敗報告を JSON で確認するには `KUJI_FORMAT=json go test -count=1 .` を使います。環境変数は設定より優先されます。コードで固定する場合は両設定とも `Seed: 0, HasSeed: true` のように指定します。明示シードと回帰専用は併用できません。再現には同じ実装・int 幅・設定・保存状態と決定的なコールバックが必要です。回帰専用では保存例がなくても成功するので、最後に通常実行で探索を再開してください。

## 機密と並列実行

反例はパッケージ直下の `.kuji-regressions.json` に平文で残ります。入力、名前、エラー、panic に秘密を含めず、ログや保存ファイルを共有する前に内容を確認してください。出力の要約は機密を消しません。Unix の新規ファイルは 0600、Windows では親の ACL を確認してください。

同一プロセスの独立したテストは `t.Parallel()` で保存先を共有できます。別プロセスでは `RegressionFile` に別々の直下の JSON ファイル名を指定してください。パスやシンボリックリンクは使えません。信頼できる作業ディレクトリを使い、実行中にファイルを差し替えたり、作業ディレクトリや共有環境変数を変更したりしないでください。
