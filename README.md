# Kite Portfolio Manager

Local tools to manage your Zerodha Kite portfolio — interactive CLI + REST API for LLM agents.

## Setup

1. Get API credentials from [Kite Connect Developer Console](https://developers.kite.trade/)
2. Set **Redirect URL** to `http://127.0.0.1:8080/callback` in the console
3. Fill in `.env`:
   ```
   KITE_API_KEY=your_api_key
   KITE_API_SECRET=your_api_secret
   API_PORT=9090
   ```

## Build

```powershell
# CLI
go build -o kite-portfolio.exe .

# API server
cd api
go build -o ../kite-api.exe .
```

## Usage

### CLI (Interactive)
```powershell
.\kite-portfolio.exe
```
Menu-driven: view holdings, positions, orders, and place orders with confirmation.

### API Server (For LLM Agents)
```powershell
.\kite-api.exe
```
Starts a REST API on `http://127.0.0.1:9090`. First run opens browser for Kite login, then caches the token for the day.

## API Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/api/holdings` | All holdings with P&L |
| GET | `/api/positions` | Open intraday/F&O positions |
| GET | `/api/portfolio` | Combined holdings + positions |
| GET | `/api/orders` | Today's orders |
| POST | `/api/order/place` | Place a new order |
| PUT | `/api/order/modify` | Modify an existing order |
| DELETE | `/api/order/cancel?order_id=X` | Cancel an order |
| GET | `/api/ltp?i=NSE:RELIANCE` | Last traded price |
| GET | `/api/quote?i=NSE:RELIANCE` | Full quote with depth |
| GET | `/api/margins` | Account margins |
| GET | `/api/profile` | User profile |
| GET | `/api/health` | Health check |

### Place Order Example

```bash
curl -X POST http://127.0.0.1:9090/api/order/place \
  -H "Content-Type: application/json" \
  -d '{
    "symbol": "RELIANCE",
    "exchange": "NSE",
    "transaction_type": "BUY",
    "quantity": 1,
    "order_type": "MARKET",
    "product": "CNC"
  }'
```

### Order Fields

| Field | Values | Default |
|-------|--------|---------|
| `exchange` | NSE, BSE | NSE |
| `transaction_type` | BUY, SELL | — |
| `order_type` | MARKET, LIMIT, SL, SL-M | MARKET |
| `product` | CNC (delivery), MIS (intraday), NRML (F&O) | CNC |
| `validity` | DAY, IOC | DAY |
| `price` | required for LIMIT, SL | — |
| `trigger_price` | required for SL, SL-M | — |

## Jan AI Integration

Import `jan-assistant.json` as a Jan assistant. It comes pre-configured with tools for all Kite API endpoints. Make sure the API server is running before chatting.

## Auth Flow

1. First run → browser opens Kite login
2. You log in → token is captured automatically (no copy-paste)
3. Token cached in `.access_token` (valid for one trading day)
4. Subsequent runs reuse the cached token
