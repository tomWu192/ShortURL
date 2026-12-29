# 短徑 Shortpath

將長網址轉換成可分享的 8 字元短碼。Vue 3 / Vite 提供操作頁面，Go / Gin 提供生成 API 與 HTTP 轉址。SQLite 保存連結，後端啟動時將索引載入記憶體。轉址請求只查記憶體並回傳空本文的 `302`。

## 本機啟動

需要 Go 1.26、Node.js 20.19 以上的 LTS 20 或 Node.js 22.12 以上。開啟兩個終端機。

```sh
cd backend
go run .
```

```sh
cd frontend
npm ci
npm run dev
```

在瀏覽器開啟 <http://localhost:5173>。預設短網址形如 `http://localhost:8080/<短碼>`。跨裝置分享時，請讓使用者可存取後端，並將 `PUBLIC_BASE_URL` 設成該服務的公開來源。

## API

| 方法與路徑 | 行為 |
| --- | --- |
| `POST /api/links` | 接收 `{"url":"https://example.com/a"}`，成功回傳 `201` 與 `code`、`shortUrl`。 |
| `GET /:code` 或 `HEAD /:code` | 回傳帶有 `Location` 的 `302`，未知短碼回傳 `404`。成功回應可快取 300 秒。 |
| `GET /healthz` | 回傳 `204`。 |

## 設定與部署

| 環境變數 | 預設值 | 用途 |
| --- | --- | --- |
| `LISTEN_ADDR` | `127.0.0.1:8080` | 後端監聽位址。 |
| `PUBLIC_BASE_URL` | `http://localhost:8080` | 短網址的公開 HTTP/HTTPS 來源。 |
| `DATABASE_PATH` | `data/links.db` | SQLite 檔案位置。部署時請掛載持久磁碟。 |
| `API_PROXY_TARGET` | `http://127.0.0.1:8080` | Vite 開發與預覽伺服器使用的 API 代理目標。 |

在 `frontend` 執行 `npm run build`，將 `dist/` 部署至靜態網站。將前端來源的 `/api/` 代理至 Go 服務，並讓公開短網址來源上的短碼路徑直接由 Go 服務處理。每個 SQLite 資料庫使用一個後端程序，確保記憶體索引與資料庫同步。記憶體用量隨連結總量成長。

## 驗證

```sh
cd backend
go test ./...
go test -run '^$' -bench BenchmarkRedirect -benchmem
```

基準測試量測 Gin 路由與轉址處理，範圍是同一程序內，外部網路、TLS、代理與目的網站另計。
