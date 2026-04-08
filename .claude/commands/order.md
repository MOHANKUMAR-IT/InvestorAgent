Place a stock order with guided confirmation. Usage: /order BUY/SELL SYMBOL QUANTITY [PRICE]

Order request: $ARGUMENTS

Parse $ARGUMENTS to extract: transaction_type, symbol, quantity, and optionally price.
Examples:
  "BUY RELIANCE 10" → market buy
  "SELL INFY 5 1800" → limit sell at ₹1800
  "BUY TCS 2 3500" → limit buy at ₹3500

Steps:
1. Fetch current price: `curl -s "http://127.0.0.1:9090/api/ltp?i=NSE:SYMBOL"`
2. Fetch holdings to show current position (if any): `curl -s http://127.0.0.1:9090/api/holdings`
3. Fetch available margin: `curl -s http://127.0.0.1:9090/api/margins`
4. Show a pre-trade summary:

---
**Order Summary**
- Action: BUY / SELL
- Stock: SYMBOL (NSE)
- Quantity: X shares
- Order Type: MARKET / LIMIT @ ₹X
- Product: CNC (delivery)
- Estimated Value: ₹X
- Available Margin: ₹X
- Current Holding: X shares @ avg ₹X (if held)
---

5. Ask: **"Confirm order? (yes/no)"** — wait for the user's reply.
6. If confirmed, place the order:
```
curl -s -X POST http://127.0.0.1:9090/api/order/place \
  -H "Content-Type: application/json" \
  -d '{"symbol":"SYMBOL","exchange":"NSE","transaction_type":"BUY","quantity":X,"order_type":"MARKET","product":"CNC","validity":"DAY"}'
```
7. Show the order ID and status from the response.
8. Call `curl -s http://127.0.0.1:9090/api/orders` and show the order's current status.

If the user says no or anything other than yes, cancel and do not place the order.
