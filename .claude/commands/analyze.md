Deep-dive portfolio analysis. $ARGUMENTS (optional: focus area e.g. "risk", "sectors", "rebalance")

Steps:
1. Call `curl -s http://127.0.0.1:9090/api/holdings` for full holdings data.
2. Call `curl -s http://127.0.0.1:9090/api/positions` for open positions.
3. Call `curl -s http://127.0.0.1:9090/api/margins` for capital.
4. Perform the following analysis:

**Concentration Risk**
- Which stocks are > 15% of total portfolio value?
- Single-sector over-exposure?

**Performance Breakdown**
- Holdings in profit vs loss (count and value)
- Best and worst performer by absolute ₹ and by %
- Unrealised gain/loss total

**Capital Efficiency**
- Idle cash vs deployed capital ratio
- Positions with very small allocation (< 1%) — are they worth keeping?

**Rebalancing Suggestions**
- Stocks to consider trimming (over-allocated or significant profit to book)
- Underweighted quality holdings worth averaging

**Risk Flags**
- Any stock down > 20% from avg price (consider stop-loss review)
- Highly volatile positions (intraday MIS) with large exposure

If $ARGUMENTS specifies a focus area, prioritise that section.
End with 3 specific, actionable recommendations.
