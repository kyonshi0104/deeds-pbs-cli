# 新規素子のカタログ追加ガイド

Deeds-DcS の未登録素子を `build` で使えるようにするための手順です。

---

## 手順

1. **Deeds-DcS 上でサンプル `.pbs` を作成する**
   - 追加したい素子を `orient=0`（標準向き）で配置し、**すべてのピン**に短い 1bit ワイヤー（またはバスワイヤー）を繋いで `.pbs` として保存します。

2. **`extract-pins` で TypeID とピン相対座標を抽出する**
   ```powershell
   .\deeds-pbs.exe extract-pins wired_sample.pbs -o extracted_pins.json
   ```
   - 出力された JSON には `"0xXXXX"` 形式の `type_id` と、各ピンの `pin`, `dx`, `dy`, `is_in`, `is_bus`, `label` が含まれます。
   - 必要に応じて `label` をわかりやすいピン名（例: `in0`, `out`, `en`, `clk` 等）に編集します。

3. **一時適用または本体への組み込み**
   - **一時的に使う場合（再ビルド不要）**:
     ```powershell
     .\deeds-pbs.exe build spec.json -o out.pbs --pins extracted_pins.json
     ```
     `spec.json` 側の `type` には `"0xXXXX"` 形式で TypeID を指定します。
   - **恒久的に追加する場合**:
     1. `internal/catalog/catalog.json` に TypeID・素子名・カテゴリを追記
     2. `internal/catalog/pins.json` にピン定義を追記
     3. 必要に応じて `internal/catalog/catalog.go` の `shortAliases`（短縮エイリアス）と `BoundingBox`（A\* ルータ用の本体矩形）を追記
     4. 再ビルド:
        ```powershell
        go build -o deeds-pbs.exe .\cmd\deeds-pbs
        ```

---

## `BoundingBox` 設定時の注意点
- `BoundingBox` は `orient=0` 時の本体矩形 `{MinX, MinY, MaxX, MaxY}` を返します。
- **ピン座標そのものは本体矩形の外側に置く**のが原則です（ルータはピン座標を `blocked` から除外しますが、本体がピンを覆うと進入方向が制限されます）。
- 未定義の素子はピン座標の最小/最大範囲から自動フォールバック計算されます。
