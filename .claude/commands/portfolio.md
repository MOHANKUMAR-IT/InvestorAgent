Fetch and analyse the portfolio.

Steps:
1. Call `curl -s http://127.0.0.1:9090/api/portfolio` to get holdings + positions.
2. Call `curl -s http://127.0.0.1:9090/api/margins` to get available capital.
3. Present a structured summary:
   - **Holdings** table: Symbol | Qty | Avg Price | LTP | P&L (₹) | P&L (%)
   - **Portfolio totals**: Invested, Current Value, Total P&L, Total Return %
   - **Open positions** (if any): Symbol | Qty | Avg | LTP | P&L
   - **Available margin** (equity)
   - **Top 3 winners** and **Top 3 losers** by % return
   - **Sector/stock concentration** warning if any single stock > 20% of portfolio
4. End with a one-line overall health assessment.
