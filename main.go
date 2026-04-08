package main

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
	kiteconnect "github.com/zerodha/gokiteconnect/v4"
)

const accessTokenFile = ".access_token"

func main() {
	_ = godotenv.Load() // load .env if present

	apiKey := os.Getenv("KITE_API_KEY")
	apiSecret := os.Getenv("KITE_API_SECRET")

	if apiKey == "" || apiSecret == "" {
		fmt.Println("Set environment variables KITE_API_KEY and KITE_API_SECRET first.")
		fmt.Println("  $env:KITE_API_KEY = 'your_api_key'")
		fmt.Println("  $env:KITE_API_SECRET = 'your_api_secret'")
		os.Exit(1)
	}

	kc := kiteconnect.New(apiKey)

	// Check for saved access token
	accessToken, err := loadToken()
	if err == nil && accessToken != "" {
		kc.SetAccessToken(accessToken)
		fmt.Println("Using saved access token.")
	} else {
		// Start local server to capture redirect automatically
		tokenCh := make(chan string, 1)
		errCh := make(chan error, 1)

		mux := http.NewServeMux()
		srv := &http.Server{Addr: "127.0.0.1:8080", Handler: mux}

		mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
			reqToken := r.URL.Query().Get("request_token")
			if reqToken == "" {
				http.Error(w, "Missing request_token", http.StatusBadRequest)
				return
			}
			fmt.Fprintf(w, "<html><body><h2>Login successful!</h2><p>You can close this tab.</p></body></html>")
			tokenCh <- reqToken
		})

		go func() {
			if err := srv.ListenAndServe(); err != http.ErrServerClosed {
				errCh <- err
			}
		}()

		loginURL := kc.GetLoginURL()
		fmt.Println("\nOpening browser for Kite login...")
		openBrowser(loginURL)
		fmt.Println("Waiting for login redirect...")

		// Wait for token or error
		var requestToken string
		select {
		case requestToken = <-tokenCh:
		case err := <-errCh:
			fmt.Printf("Server error: %v\n", err)
			os.Exit(1)
		case <-time.After(2 * time.Minute):
			fmt.Println("Timed out waiting for login (2 minutes).")
			os.Exit(1)
		}

		// Shut down the local server
		srv.Shutdown(context.Background())

		data, err := kc.GenerateSession(requestToken, apiSecret)
		if err != nil {
			fmt.Printf("Error generating session: %v\n", err)
			os.Exit(1)
		}

		kc.SetAccessToken(data.AccessToken)
		saveToken(data.AccessToken)
		fmt.Println("Login complete. Access token saved for today's session.\n")
	}

	// Interactive menu
	reader := bufio.NewReader(os.Stdin)
	for {
		fmt.Println("\n" + strings.Repeat("=", 40))
		fmt.Println("  KITE PORTFOLIO MANAGER")
		fmt.Println(strings.Repeat("=", 40))
		fmt.Println("  1. View Holdings")
		fmt.Println("  2. View Positions")
		fmt.Println("  3. View Orders")
		fmt.Println("  4. Place Order")
		fmt.Println("  5. Exit")
		fmt.Print("\nChoice: ")

		choice, _ := reader.ReadString('\n')
		choice = strings.TrimSpace(choice)

		switch choice {
		case "1":
			showHoldings(kc)
		case "2":
			showPositions(kc)
		case "3":
			showOrders(kc)
		case "4":
			placeOrderInteractive(kc, reader)
		case "5":
			fmt.Println("Bye!")
			return
		default:
			fmt.Println("Invalid choice.")
		}
	}
}

func showHoldings(kc *kiteconnect.Client) {
	fmt.Println("\n" + strings.Repeat("=", 60))
	fmt.Println("HOLDINGS (Long-term portfolio)")
	fmt.Println(strings.Repeat("=", 60))

	holdings, err := kc.GetHoldings()
	if err != nil {
		handleAuthError(err)
		return
	}

	var totalInvested, totalCurrent float64
	if len(holdings) == 0 {
		fmt.Println("  No holdings found.")
	} else {
		for _, h := range holdings {
			invested := h.AveragePrice * float64(h.Quantity)
			current := h.LastPrice * float64(h.Quantity)
			pnl := current - invested
			changePct := 0.0
			if h.AveragePrice > 0 {
				changePct = (h.LastPrice - h.AveragePrice) / h.AveragePrice * 100
			}
			totalInvested += invested
			totalCurrent += current

			fmt.Printf("  %-20s Qty: %6d  Avg: %10.2f  LTP: %10.2f  P&L: %+10.2f (%+.1f%%)\n",
				h.Tradingsymbol, h.Quantity, h.AveragePrice, h.LastPrice, pnl, changePct)
		}

		totalPnl := totalCurrent - totalInvested
		totalPct := 0.0
		if totalInvested > 0 {
			totalPct = totalPnl / totalInvested * 100
		}
		fmt.Printf("\n  %-20s Invested: %10.2f  Current: %10.2f  P&L: %+10.2f (%+.1f%%)\n",
			"TOTAL", totalInvested, totalCurrent, totalPnl, totalPct)
	}
}

func showPositions(kc *kiteconnect.Client) {
	fmt.Println("\n" + strings.Repeat("=", 60))
	fmt.Println("POSITIONS (Intraday/short-term)")
	fmt.Println(strings.Repeat("=", 60))

	positions, err := kc.GetPositions()
	if err != nil {
		handleAuthError(err)
		return
	}

	hasPos := false
	for _, p := range positions.Net {
		if p.Quantity == 0 {
			continue
		}
		hasPos = true
		fmt.Printf("  %-20s Qty: %6d  Avg: %10.2f  LTP: %10.2f  P&L: %+10.2f\n",
			p.Tradingsymbol, p.Quantity, p.AveragePrice, p.LastPrice, p.PnL)
	}
	if !hasPos {
		fmt.Println("  No open positions.")
	}
}

func showOrders(kc *kiteconnect.Client) {
	fmt.Println("\n" + strings.Repeat("=", 60))
	fmt.Println("TODAY'S ORDERS")
	fmt.Println(strings.Repeat("=", 60))

	orders, err := kc.GetOrders()
	if err != nil {
		handleAuthError(err)
		return
	}

	if len(orders) == 0 {
		fmt.Println("  No orders today.")
		return
	}

	for _, o := range orders {
		fmt.Printf("  %-12s %-5s %-20s Qty: %6d  Price: %10.2f  Status: %s\n",
			o.OrderID, o.TransactionType, o.TradingSymbol,
			int(o.Quantity), o.Price, o.Status)
	}
}

func placeOrderInteractive(kc *kiteconnect.Client, reader *bufio.Reader) {
	fmt.Println("\n" + strings.Repeat("-", 40))
	fmt.Println("  PLACE ORDER")
	fmt.Println(strings.Repeat("-", 40))

	// Transaction type
	fmt.Print("  Buy or Sell? (BUY/SELL): ")
	txnType, _ := reader.ReadString('\n')
	txnType = strings.ToUpper(strings.TrimSpace(txnType))
	if txnType != "BUY" && txnType != "SELL" {
		fmt.Println("  Invalid. Must be BUY or SELL.")
		return
	}

	// Exchange
	fmt.Print("  Exchange (NSE/BSE) [NSE]: ")
	exchange, _ := reader.ReadString('\n')
	exchange = strings.ToUpper(strings.TrimSpace(exchange))
	if exchange == "" {
		exchange = "NSE"
	}

	// Symbol
	fmt.Print("  Symbol (e.g. RELIANCE, INFY): ")
	symbol, _ := reader.ReadString('\n')
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	if symbol == "" {
		fmt.Println("  Symbol cannot be empty.")
		return
	}

	// Quantity
	fmt.Print("  Quantity: ")
	qtyStr, _ := reader.ReadString('\n')
	qty, err := strconv.Atoi(strings.TrimSpace(qtyStr))
	if err != nil || qty <= 0 {
		fmt.Println("  Invalid quantity.")
		return
	}

	// Order type
	fmt.Print("  Order type (MARKET/LIMIT/SL/SL-M) [MARKET]: ")
	orderType, _ := reader.ReadString('\n')
	orderType = strings.ToUpper(strings.TrimSpace(orderType))
	if orderType == "" {
		orderType = "MARKET"
	}

	var price, triggerPrice float64

	if orderType == "LIMIT" || orderType == "SL" {
		fmt.Print("  Price: ")
		priceStr, _ := reader.ReadString('\n')
		price, err = strconv.ParseFloat(strings.TrimSpace(priceStr), 64)
		if err != nil || price <= 0 {
			fmt.Println("  Invalid price.")
			return
		}
	}

	if orderType == "SL" || orderType == "SL-M" {
		fmt.Print("  Trigger Price: ")
		trigStr, _ := reader.ReadString('\n')
		triggerPrice, err = strconv.ParseFloat(strings.TrimSpace(trigStr), 64)
		if err != nil || triggerPrice <= 0 {
			fmt.Println("  Invalid trigger price.")
			return
		}
	}

	// Product type
	fmt.Print("  Product (CNC/MIS/NRML) [CNC]: ")
	product, _ := reader.ReadString('\n')
	product = strings.ToUpper(strings.TrimSpace(product))
	if product == "" {
		product = "CNC"
	}

	// Confirmation
	fmt.Println("\n  " + strings.Repeat("-", 36))
	fmt.Printf("  %s %d x %s on %s\n", txnType, qty, symbol, exchange)
	fmt.Printf("  Type: %-10s  Product: %s\n", orderType, product)
	if price > 0 {
		fmt.Printf("  Price: %.2f\n", price)
	}
	if triggerPrice > 0 {
		fmt.Printf("  Trigger: %.2f\n", triggerPrice)
	}
	fmt.Println("  " + strings.Repeat("-", 36))
	fmt.Print("  Confirm? (yes/no): ")

	confirm, _ := reader.ReadString('\n')
	confirm = strings.ToLower(strings.TrimSpace(confirm))
	if confirm != "yes" && confirm != "y" {
		fmt.Println("  Order cancelled.")
		return
	}

	// Place order
	orderParams := kiteconnect.OrderParams{
		Exchange:        exchange,
		Tradingsymbol:   symbol,
		TransactionType: txnType,
		Quantity:        qty,
		OrderType:       orderType,
		Product:         product,
		Validity:        "DAY",
	}
	if price > 0 {
		orderParams.Price = price
	}
	if triggerPrice > 0 {
		orderParams.TriggerPrice = triggerPrice
	}

	resp, err := kc.PlaceOrder("regular", orderParams)
	if err != nil {
		fmt.Printf("\n  Order FAILED: %v\n", err)
		return
	}
	fmt.Printf("\n  Order placed! Order ID: %s\n", resp.OrderID)
}

func loadToken() (string, error) {
	data, err := os.ReadFile(accessTokenFile)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

func saveToken(token string) {
	os.WriteFile(accessTokenFile, []byte(token), 0600)
}

func handleAuthError(err error) {
	errStr := err.Error()
	if strings.Contains(errStr, "Token") || strings.Contains(errStr, "Invalid") || strings.Contains(errStr, "expired") {
		fmt.Println("\nSession expired or invalid. Delete '.access_token' and re-run.")
		os.Remove(accessTokenFile)
	} else {
		fmt.Printf("Error: %v\n", err)
	}
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	cmd.Start()
}
