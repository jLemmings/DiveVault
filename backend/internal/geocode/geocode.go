package geocode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// ErrMissingQuery is returned when the search query is empty.
var ErrMissingQuery = errors.New("Missing search query")

// MaxQueryLength bounds the forwarded search text.
const MaxQueryLength = 256

type Client struct {
	BaseURL   string
	UserAgent string
	Email     string
	HTTP      *http.Client
	Throttle  *Throttle
}

// Throttle spaces upstream requests so the instance respects the public
// Nominatim usage policy (at most one request per second).
type Throttle struct {
	mu       sync.Mutex
	interval time.Duration
	next     time.Time
}

func NewThrottle(interval time.Duration) *Throttle {
	return &Throttle{interval: interval}
}

// Wait blocks until the next upstream request may be sent or ctx ends.
func (t *Throttle) Wait(ctx context.Context) error {
	if t == nil || t.interval <= 0 {
		return nil
	}
	t.mu.Lock()
	now := time.Now()
	start := t.next
	if start.Before(now) {
		start = now
	}
	t.next = start.Add(t.interval)
	t.mu.Unlock()
	delay := time.Until(start)
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

type Result struct {
	Name      string   `json:"name"`
	Display   string   `json:"display_name"`
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	Country   string   `json:"country"`
}

func (c Client) Search(ctx context.Context, query string) (Result, bool, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return Result{}, false, ErrMissingQuery
	}
	if len(query) > MaxQueryLength {
		// Cut at a character boundary so a multibyte character is not split
		// into invalid UTF-8.
		cut := MaxQueryLength
		for cut > 0 && !utf8.RuneStart(query[cut]) {
			cut--
		}
		query = query[:cut]
	}
	if err := c.Throttle.Wait(ctx); err != nil {
		return Result{}, false, err
	}
	baseURL := strings.TrimRight(c.BaseURL, "/")
	if baseURL == "" {
		baseURL = "https://nominatim.openstreetmap.org"
	}
	values := url.Values{}
	values.Set("q", query)
	values.Set("format", "jsonv2")
	values.Set("limit", "1")
	values.Set("addressdetails", "1")
	if c.Email != "" {
		values.Set("email", c.Email)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/search?"+values.Encode(), nil)
	if err != nil {
		return Result{}, false, err
	}
	userAgent := c.UserAgent
	if userAgent == "" {
		userAgent = "DiveVault/1.0"
	}
	request.Header.Set("User-Agent", userAgent)
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	response, err := client.Do(request)
	if err != nil {
		return Result{}, false, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return Result{}, false, fmt.Errorf("geocode upstream returned %d", response.StatusCode)
	}
	var rows []struct {
		Name        string `json:"name"`
		DisplayName string `json:"display_name"`
		Lat         string `json:"lat"`
		Lon         string `json:"lon"`
		Address     struct {
			Country string `json:"country"`
		} `json:"address"`
	}
	if err := json.NewDecoder(response.Body).Decode(&rows); err != nil {
		return Result{}, false, err
	}
	if len(rows) == 0 {
		return Result{}, false, nil
	}
	lat := parseFloat(rows[0].Lat)
	lon := parseFloat(rows[0].Lon)
	return Result{Name: rows[0].Name, Display: rows[0].DisplayName, Latitude: lat, Longitude: lon, Country: rows[0].Address.Country}, true, nil
}

func parseFloat(value string) *float64 {
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return nil
	}
	return &parsed
}
