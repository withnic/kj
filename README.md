# kj

Go のテストで入力や操作列を生成し、性質が破れた最初の例を縮小して保存します。標準ライブラリだけで動作します。

## 最小例

テスト対象のパッケージ名に合わせて次の例を `*_test.go` に置きます。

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
        x := g.IntRange("x", -999, 999)
        y, err := strconv.Atoi(strconv.Itoa(x))
        if err != nil || y != x {
            return errors.New("decimal round trip failed")
        }
        return nil
    })
}

func TestCounter(t *testing.T) {
    add := kj.Action[*int]{
        Name: "add",
        Gen:  func(g *kj.Gen) any { return g.IntRange("delta", 1, 9) },
        Run: func(n *int, delta any) error {
            *n += delta.(int)
            return nil
        },
    }
    kj.CheckStateMachine(t, "counter", kj.SMConfig{},
        func() *int { return new(int) },
        []kj.Action[*int]{add},
        func(n *int) error {
            if *n < 0 {
                return errors.New("negative counter")
            }
            return nil
        })
}
```

通常は保存例を直接再生してから 100 試行します。状態遷移では試行ごとにモデルを作り、最大 30 操作まで各操作の成功直後に不変条件を調べます。縮小や再生でも初期化できるようにし、違反は error で返します。

## 失敗を再現する

テストのあるディレクトリで実行します（POSIX シェル）。失敗報告の `rerun` も確認できます。

```sh
go test -count=1 .
# 報告の seed を指定して保存例を飛ばし、探索を再現
KUJI_SEED=0 go test -count=1 -run '^TestRoundTrip$' .
# 修正後に保存例だけを直接再生
unset KUJI_SEED
KUJI_ONLY_REGRESSIONS=1 go test -count=1 .
```

環境変数は設定より優先されます。コードで固定する場合は両設定とも `Seed: 0, HasSeed: true` のように指定します。明示シードと回帰専用は併用できません。再現には同じ実装・int 幅・設定・保存状態と決定的なコールバックが必要です。回帰専用では保存例がなくても成功するので、最後に通常実行で探索を再開してください。

## 機密と並列実行

反例はパッケージ直下の `.kuji-regressions.json` に平文で残ります。入力、名前、エラー、panic に秘密を含めず、ログや保存ファイルを共有する前に内容を確認してください。出力の要約は機密を消しません。Unix の新規ファイルは 0600、Windows では親の ACL を確認してください。

同一プロセスの独立したテストは `t.Parallel()` で保存先を共有できます。別プロセスでは `RegressionFile` に別々の直下の JSON ファイル名を指定してください。パスやシンボリックリンクは使えません。信頼できる作業ディレクトリを使い、実行中にファイルを差し替えたり、作業ディレクトリや共有環境変数を変更したりしないでください。
