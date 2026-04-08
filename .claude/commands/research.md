Research a stock and give an investment verdict. Usage: /research SYMBOL

Symbol to research: $ARGUMENTS

Steps:
1. Fetch current market data:
   - `curl -s "http://127.0.0.1:9090/api/quote?i=NSE:$ARGUMENTS"` for OHLC, volume
   - `curl -s "http://127.0.0.1:9090/api/holdings"` to check if already held and at what avg price
2. Search the web for:
   - Latest news about $ARGUMENTS stock (last 7 days)
   - Recent quarterly results / earnings
   - Analyst ratings or target prices
   - Sector/industry outlook
3. Present a structured research note:

**$ARGUMENTS — Research Note**

| Metric | Value |
|---|---|
| Current Price | ₹X |
| Day Range | ₹L – ₹H |
| Volume | X |
| In My Portfolio | Yes/No (avg ₹X, P&L ₹X) |

**Recent News** (3–5 key headlines with dates)

**Fundamentals** (from search: revenue trend, margins, debt, promoter holding if available)

**Analyst View** (consensus rating + target if available)

**Risks** (2–3 specific risks for this stock right now)

**Verdict**: Buy / Hold / Avoid — with a one-paragraph rationale tied to the user's current position (if held).
