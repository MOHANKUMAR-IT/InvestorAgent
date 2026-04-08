package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	kiteconnect "github.com/zerodha/gokiteconnect/v4"
)

const accessTokenFile = ".access_token"

var kc *kiteconnect.Client

func main() {
	_ = godotenv.Load()

	apiKey := os.Getenv("KITE_API_KEY")
	apiSecret := os.Getenv("KITE_API_SECRET")
	apiPort := os.Getenv("API_PORT")
	if apiPort == "" {
		apiPort = "9090"
	}

	if apiKey == "" || apiSecret == "" {
		log.Fatal("Set KITE_API_KEY and KITE_API_SECRET in .env")
	}

	kc = kiteconnect.New(apiKey)

	// Authenticate
	if err := authenticate(apiSecret); err != nil {
		log.Fatalf("Authentication failed: %v", err)
	}

	// API routes
	mux := http.NewServeMux()

	// Portfolio
	mux.HandleFunc("/api/holdings", withAuth(handleHoldings))
	mux.HandleFunc("/api/positions", withAuth(handlePositions))
	mux.HandleFunc("/api/portfolio", withAuth(handlePortfolio))

	// Orders
	mux.HandleFunc("/api/orders", withAuth(handleOrders))
	mux.HandleFunc("/api/order/place", withAuth(handlePlaceOrder))
	mux.HandleFunc("/api/order/modify", withAuth(handleModifyOrder))
	mux.HandleFunc("/api/order/cancel", withAuth(handleCancelOrder))

	// Market data
	mux.HandleFunc("/api/quote", withAuth(handleQuote))
	mux.HandleFunc("/api/ltp", withAuth(handleLTP))

	// Account
	mux.HandleFunc("/api/margins", withAuth(handleMargins))
	mux.HandleFunc("/api/profile", withAuth(handleProfile))

	// Health
	mux.HandleFunc("/api/health", handleHealth)

	srv := &http.Server{Addr: "127.0.0.1:" + apiPort, Handler: mux}

	// Graceful shutdown
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		log.Println("Shutting down...")
		srv.Shutdown(context.Background())
	}()

	log.Printf("Kite API server running on http://127.0.0.1:%s", apiPort)
	log.Printf("Endpoints:")
	log.Printf("  GET  /api/holdings     - All holdings")
	log.Printf("  GET  /api/positions    - Open positions")
	log.Printf("  GET  /api/portfolio    - Holdings + positions combined")
	log.Printf("  GET  /api/orders       - Today's orders")
	log.Printf("  POST /api/order/place  - Place new order")
	log.Printf("  PUT  /api/order/modify - Modify existing order")
	log.Printf("  DELETE /api/order/cancel?order_id=X - Cancel order")
	log.Printf("  GET  /api/quote?i=NSE:RELIANCE      - Full quote")
	log.Printf("  GET  /api/ltp?i=NSE:RELIANCE         - Last traded price")
	log.Printf("  GET  /api/margins     - Account margins")
	log.Printf("  GET  /api/profile     - User profile")
	log.Printf("  GET  /api/health      - Health check")

	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

// --- Authentication ---

func authenticate(apiSecret string) error {
	token, err := loadToken()
	if err == nil && token != "" {
		kc.SetAccessToken(token)
		// Verify token is still valid
		if _, err := kc.GetUserProfile(); err == nil {
			log.Println("Using saved access token.")
			return nil
		}
		log.Println("Saved token expired, re-authenticating...")
		os.Remove(accessTokenFile)
	}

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
		fmt.Fprintf(w, "<html><body><h2>Login successful!</h2><p>You can close this tab. API server is starting...</p></body></html>")
		tokenCh <- reqToken
	})

	go func() {
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	loginURL := kc.GetLoginURL()
	log.Println("Opening browser for Kite login...")
	openBrowser(loginURL)

	var requestToken string
	select {
	case requestToken = <-tokenCh:
	case err := <-errCh:
		return fmt.Errorf("callback server: %w", err)
	case <-time.After(2 * time.Minute):
		return fmt.Errorf("login timed out (2 minutes)")
	}

	srv.Shutdown(context.Background())

	data, err := kc.GenerateSession(requestToken, apiSecret)
	if err != nil {
		return fmt.Errorf("generate session: %w", err)
	}

	kc.SetAccessToken(data.AccessToken)
	saveToken(data.AccessToken)
	log.Println("Login complete.")
	return nil
}

// --- Middleware ---

func withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		next(w, r)
	}
}

// --- Handlers ---

func handleHealth(w http.ResponseWriter, r *http.Request) {
	jsonResp(w, 200, map[string]string{"status": "ok"})
}

func handleProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonErr(w, 405, "Method not allowed")
		return
	}
	profile, err := kc.GetUserProfile()
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	jsonResp(w, 200, profile)
}

func handleHoldings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonErr(w, 405, "Method not allowed")
		return
	}
	holdings, err := kc.GetHoldings()
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}

	type holdingItem struct {
		Symbol    string  `json:"symbol"`
		Exchange  string  `json:"exchange"`
		Quantity  int     `json:"quantity"`
		AvgPrice  float64 `json:"avg_price"`
		LastPrice float64 `json:"last_price"`
		PnL       float64 `json:"pnl"`
		ChangePct float64 `json:"change_pct"`
		Invested  float64 `json:"invested"`
		Current   float64 `json:"current_value"`
	}

	var items []holdingItem
	var totalInvested, totalCurrent float64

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

		items = append(items, holdingItem{
			Symbol:    h.Tradingsymbol,
			Exchange:  h.Exchange,
			Quantity:  h.Quantity,
			AvgPrice:  h.AveragePrice,
			LastPrice: h.LastPrice,
			PnL:       pnl,
			ChangePct: changePct,
			Invested:  invested,
			Current:   current,
		})
	}

	jsonResp(w, 200, map[string]any{
		"holdings":       items,
		"count":          len(items),
		"total_invested": totalInvested,
		"total_current":  totalCurrent,
		"total_pnl":      totalCurrent - totalInvested,
	})
}

func handlePositions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonErr(w, 405, "Method not allowed")
		return
	}
	positions, err := kc.GetPositions()
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}

	type posItem struct {
		Symbol    string  `json:"symbol"`
		Exchange  string  `json:"exchange"`
		Product   string  `json:"product"`
		Quantity  int     `json:"quantity"`
		AvgPrice  float64 `json:"avg_price"`
		LastPrice float64 `json:"last_price"`
		PnL       float64 `json:"pnl"`
	}

	var net, day []posItem
	for _, p := range positions.Net {
		net = append(net, posItem{
			Symbol: p.Tradingsymbol, Exchange: p.Exchange, Product: p.Product,
			Quantity: p.Quantity, AvgPrice: p.AveragePrice, LastPrice: p.LastPrice, PnL: p.PnL,
		})
	}
	for _, p := range positions.Day {
		day = append(day, posItem{
			Symbol: p.Tradingsymbol, Exchange: p.Exchange, Product: p.Product,
			Quantity: p.Quantity, AvgPrice: p.AveragePrice, LastPrice: p.LastPrice, PnL: p.PnL,
		})
	}

	jsonResp(w, 200, map[string]any{"net": net, "day": day})
}

func handlePortfolio(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonErr(w, 405, "Method not allowed")
		return
	}

	holdings, hErr := kc.GetHoldings()
	positions, pErr := kc.GetPositions()

	if hErr != nil && pErr != nil {
		jsonErr(w, 500, fmt.Sprintf("holdings: %v, positions: %v", hErr, pErr))
		return
	}

	result := map[string]any{}

	if hErr == nil {
		var totalInvested, totalCurrent float64
		type hItem struct {
			Symbol    string  `json:"symbol"`
			Quantity  int     `json:"quantity"`
			AvgPrice  float64 `json:"avg_price"`
			LastPrice float64 `json:"last_price"`
			PnL       float64 `json:"pnl"`
			ChangePct float64 `json:"change_pct"`
		}
		var hlist []hItem
		for _, h := range holdings {
			invested := h.AveragePrice * float64(h.Quantity)
			current := h.LastPrice * float64(h.Quantity)
			pnl := current - invested
			pct := 0.0
			if h.AveragePrice > 0 {
				pct = (h.LastPrice - h.AveragePrice) / h.AveragePrice * 100
			}
			totalInvested += invested
			totalCurrent += current
			hlist = append(hlist, hItem{h.Tradingsymbol, h.Quantity, h.AveragePrice, h.LastPrice, pnl, pct})
		}
		result["holdings"] = hlist
		result["holdings_summary"] = map[string]float64{
			"total_invested": totalInvested,
			"total_current":  totalCurrent,
			"total_pnl":      totalCurrent - totalInvested,
		}
	}

	if pErr == nil {
		type pItem struct {
			Symbol   string  `json:"symbol"`
			Quantity int     `json:"quantity"`
			AvgPrice float64 `json:"avg_price"`
			LTP      float64 `json:"last_price"`
			PnL      float64 `json:"pnl"`
		}
		var plist []pItem
		for _, p := range positions.Net {
			if p.Quantity != 0 {
				plist = append(plist, pItem{p.Tradingsymbol, p.Quantity, p.AveragePrice, p.LastPrice, p.PnL})
			}
		}
		result["positions"] = plist
	}

	jsonResp(w, 200, result)
}

func handleOrders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonErr(w, 405, "Method not allowed")
		return
	}
	orders, err := kc.GetOrders()
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}

	type orderItem struct {
		OrderID   string  `json:"order_id"`
		Symbol    string  `json:"symbol"`
		Exchange  string  `json:"exchange"`
		TxnType   string  `json:"transaction_type"`
		OrderType string  `json:"order_type"`
		Product   string  `json:"product"`
		Quantity  float64 `json:"quantity"`
		Price     float64 `json:"price"`
		Status    string  `json:"status"`
		Tag       string  `json:"tag,omitempty"`
	}

	var items []orderItem
	for _, o := range orders {
		items = append(items, orderItem{
			OrderID: o.OrderID, Symbol: o.TradingSymbol, Exchange: o.Exchange,
			TxnType: o.TransactionType, OrderType: o.OrderType, Product: o.Product,
			Quantity: o.Quantity, Price: o.Price, Status: o.Status, Tag: o.Tag,
		})
	}

	jsonResp(w, 200, map[string]any{"orders": items, "count": len(items)})
}

func handlePlaceOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "Method not allowed. Use POST.")
		return
	}

	var req struct {
		Exchange    string  `json:"exchange"`     // NSE, BSE
		Symbol      string  `json:"symbol"`       // RELIANCE, INFY
		TxnType     string  `json:"transaction_type"` // BUY, SELL
		Quantity    int     `json:"quantity"`
		OrderType   string  `json:"order_type"`   // MARKET, LIMIT, SL, SL-M
		Product     string  `json:"product"`      // CNC, MIS, NRML
		Price       float64 `json:"price,omitempty"`
		TriggerPrice float64 `json:"trigger_price,omitempty"`
		Validity    string  `json:"validity,omitempty"`    // DAY, IOC
		Tag         string  `json:"tag,omitempty"`         // up to 20 chars
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Invalid JSON: "+err.Error())
		return
	}

	// Validate required fields
	req.TxnType = strings.ToUpper(req.TxnType)
	req.Exchange = strings.ToUpper(req.Exchange)
	req.OrderType = strings.ToUpper(req.OrderType)
	req.Product = strings.ToUpper(req.Product)
	req.Symbol = strings.ToUpper(req.Symbol)

	if req.Symbol == "" || req.Quantity <= 0 {
		jsonErr(w, 400, "symbol and quantity are required")
		return
	}
	if req.TxnType != "BUY" && req.TxnType != "SELL" {
		jsonErr(w, 400, "transaction_type must be BUY or SELL")
		return
	}
	if req.Exchange == "" {
		req.Exchange = "NSE"
	}
	if req.OrderType == "" {
		req.OrderType = "MARKET"
	}
	if req.Product == "" {
		req.Product = "CNC"
	}
	if req.Validity == "" {
		req.Validity = "DAY"
	}

	params := kiteconnect.OrderParams{
		Exchange:        req.Exchange,
		Tradingsymbol:   req.Symbol,
		TransactionType: req.TxnType,
		Quantity:        req.Quantity,
		OrderType:       req.OrderType,
		Product:         req.Product,
		Validity:        req.Validity,
		Tag:             req.Tag,
	}
	if req.Price > 0 {
		params.Price = req.Price
	}
	if req.TriggerPrice > 0 {
		params.TriggerPrice = req.TriggerPrice
	}

	resp, err := kc.PlaceOrder("regular", params)
	if err != nil {
		jsonErr(w, 400, err.Error())
		return
	}

	jsonResp(w, 200, map[string]any{
		"status":   "success",
		"order_id": resp.OrderID,
		"message":  fmt.Sprintf("%s order placed: %s %d x %s", req.OrderType, req.TxnType, req.Quantity, req.Symbol),
	})
}

func handleModifyOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		jsonErr(w, 405, "Method not allowed. Use PUT.")
		return
	}

	var req struct {
		OrderID      string  `json:"order_id"`
		OrderType    string  `json:"order_type,omitempty"`
		Quantity     int     `json:"quantity,omitempty"`
		Price        float64 `json:"price,omitempty"`
		TriggerPrice float64 `json:"trigger_price,omitempty"`
		Validity     string  `json:"validity,omitempty"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Invalid JSON: "+err.Error())
		return
	}

	if req.OrderID == "" {
		jsonErr(w, 400, "order_id is required")
		return
	}

	params := kiteconnect.OrderParams{}
	if req.OrderType != "" {
		params.OrderType = strings.ToUpper(req.OrderType)
	}
	if req.Quantity > 0 {
		params.Quantity = req.Quantity
	}
	if req.Price > 0 {
		params.Price = req.Price
	}
	if req.TriggerPrice > 0 {
		params.TriggerPrice = req.TriggerPrice
	}
	if req.Validity != "" {
		params.Validity = req.Validity
	}

	resp, err := kc.ModifyOrder("regular", req.OrderID, params)
	if err != nil {
		jsonErr(w, 400, err.Error())
		return
	}

	jsonResp(w, 200, map[string]any{
		"status":   "success",
		"order_id": resp.OrderID,
		"message":  "Order modified",
	})
}

func handleCancelOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		jsonErr(w, 405, "Method not allowed. Use DELETE.")
		return
	}

	orderID := r.URL.Query().Get("order_id")
	if orderID == "" {
		jsonErr(w, 400, "order_id query param is required")
		return
	}

	resp, err := kc.CancelOrder("regular", orderID, nil)
	if err != nil {
		jsonErr(w, 400, err.Error())
		return
	}

	jsonResp(w, 200, map[string]any{
		"status":   "success",
		"order_id": resp.OrderID,
		"message":  "Order cancelled",
	})
}

func handleQuote(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonErr(w, 405, "Method not allowed")
		return
	}

	instruments := r.URL.Query()["i"]
	if len(instruments) == 0 {
		jsonErr(w, 400, "Pass instruments as ?i=NSE:RELIANCE&i=NSE:INFY")
		return
	}

	quotes, err := kc.GetQuote(instruments...)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}

	jsonResp(w, 200, quotes)
}

func handleLTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonErr(w, 405, "Method not allowed")
		return
	}

	instruments := r.URL.Query()["i"]
	if len(instruments) == 0 {
		jsonErr(w, 400, "Pass instruments as ?i=NSE:RELIANCE&i=NSE:INFY")
		return
	}

	ltp, err := kc.GetLTP(instruments...)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}

	jsonResp(w, 200, ltp)
}

func handleMargins(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonErr(w, 405, "Method not allowed")
		return
	}
	margins, err := kc.GetUserMargins()
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	jsonResp(w, 200, margins)
}

// --- Helpers ---

func jsonResp(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func jsonErr(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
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
