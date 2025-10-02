package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/net/html"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type Anime struct {
	ID          int    `json:"id"`
	ShikimoriID int    `json:"shikimori_id"`
	Title       string `json:"name"`
	Episodes    int    `json:"episodes"`
	URL         string `json:"url"` // для плеера
}

type Backend struct {
	ctx          context.Context
	ClientID     string
	ClientSecret string
	RedirectURI  string
	UserAgent    string

	AccessToken  string
	RefreshToken string
	UserID       int
	AnimeCache   map[int]Anime
	mu           sync.RWMutex // Mutex to protect AnimeCache
	ProjectRoot  string       // Absolute path to the project root
}

// Создаем новый backend
func NewBackend(clientID, clientSecret, redirectURI, userAgent, accessToken, refreshToken, projectRoot string) *Backend {
	app := &Backend{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURI:  redirectURI,
		UserAgent:    userAgent,
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		AnimeCache:   make(map[int]Anime),
		ProjectRoot:  projectRoot,
	}
	if err := app.loadAnimeCache(); err != nil {
		fmt.Printf("Warning: Failed to load anime cache: %v\n", err)
	}
	return app
}

func (b *Backend) startup(ctx context.Context) {
	b.ctx = ctx
}

// Обмен Authorization Code на Access Token
func (b *Backend) ExchangeCodeForToken(code string) error {
	data := map[string]string{
		"grant_type":    "authorization_code",
		"client_id":     b.ClientID,
		"client_secret": b.ClientSecret,
		"code":          code,
		"redirect_uri":  b.RedirectURI,
	}
	form := bytes.NewBufferString("")
	for k, v := range data {
		form.WriteString(fmt.Sprintf("%s=%s&", k, v))
	}

	req, _ := http.NewRequest("POST", "https://shikimori.one/oauth/token", bytes.NewBufferString(form.String()))
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, _ := ioutil.ReadAll(resp.Body)
	var tokenResp struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return err
	}

	b.AccessToken = tokenResp.AccessToken
	b.RefreshToken = tokenResp.RefreshToken

	// Fetch UserID
	req, _ = http.NewRequest("GET", "https://shikimori.one/api/users/whoami", nil)
	req.Header.Set("Authorization", "Bearer "+b.AccessToken)
	req.Header.Set("User-Agent", b.UserAgent)

	resp, err = client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to fetch user info: %w", err)
	}
	defer resp.Body.Close()

	body, _ = ioutil.ReadAll(resp.Body)
	var userInfo struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal(body, &userInfo); err != nil {
		return fmt.Errorf("failed to unmarshal user info: %w", err)
	}
	b.UserID = userInfo.ID

	return nil
}

// Получение списка аниме с прогрессом
func (b *Backend) GetAnimeList() ([]Anime, error) {
	if b.AccessToken == "" {
		return nil, fmt.Errorf("access token is not set")
	}

	url := fmt.Sprintf("https://shikimori.one/api/v2/user_rates?user_id=%d", b.UserID)
	fmt.Println("Fetching user rates from Shikimori...")
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request for user rates: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+b.AccessToken)
	req.Header.Set("User-Agent", b.UserAgent)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := ioutil.ReadAll(resp.Body)

	var userRates []struct {
		ID         int    `json:"id"`
		TargetID   int    `json:"target_id"`
		TargetType string `json:"target_type"`
		Episodes   int    `json:"episodes"`
	}
	if err := json.Unmarshal(body, &userRates); err != nil {
		return nil, err
	}
	fmt.Printf("Successfully fetched %d user rates. Now fetching details for anime...\n", len(userRates))

	result := []Anime{}
	for _, ur := range userRates {
		if ur.TargetType == "Anime" {
			animeName, err := b.getAnimeDetails(ur.TargetID)
			if err != nil {
				fmt.Printf("Warning: Could not fetch details for anime ID %d: %v\n", ur.TargetID, err)
				animeName = fmt.Sprintf("Unknown Anime (ID: %d)", ur.TargetID) // Fallback name
			}
			result = append(result, Anime{
				ID:       ur.ID,
				ShikimoriID: ur.TargetID,
				Title:    animeName,
				Episodes: ur.Episodes,
				URL:      "https://kodikapi.com/" + animeName, // заглушка
			})
		}
	}
	return result, nil
}

// Увеличение прогресса на +1
func (b *Backend) IncrementEpisode(animeID int) error {
	url := fmt.Sprintf("https://shikimori.one/api/v2/user_rates/%d/increment", animeID)
	req, _ := http.NewRequest("POST", url, nil)
	req.Header.Set("Authorization", "Bearer "+b.AccessToken)
	req.Header.Set("User-Agent", b.UserAgent)

	client := &http.Client{Timeout: 30 * time.Second}
	_, err := client.Do(req)
	return err
}

// loadAnimeCache loads the anime cache from a JSON file.
func (b *Backend) loadAnimeCache() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	cacheFilePath := filepath.Join(b.ProjectRoot, "anime_cache.json")
	data, err := ioutil.ReadFile(cacheFilePath)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Println("Anime cache file not found, starting with empty cache.")
			b.AnimeCache = make(map[int]Anime)
			return nil
		}
		return fmt.Errorf("failed to read anime cache file: %w", err)
	}

	if err := json.Unmarshal(data, &b.AnimeCache); err != nil {
		return fmt.Errorf("failed to unmarshal anime cache: %w", err)
	}
	fmt.Printf("Loaded %d anime items from cache.\n", len(b.AnimeCache))
	return nil
}

// saveAnimeCache saves the anime cache to a JSON file.
func (b *Backend) saveAnimeCache() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	cacheFilePath := filepath.Join(b.ProjectRoot, "anime_cache.json")
	data, err := json.MarshalIndent(b.AnimeCache, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal anime cache: %w", err)
	}

	if err := ioutil.WriteFile(cacheFilePath, data, 0644); err != nil {
		return fmt.Errorf("failed to write anime cache to file: %w", err)
	}
	fmt.Printf("Saved %d anime items to cache.\n", len(b.AnimeCache))
	return nil
}

// getAnimeDetails fetches details for a single anime by its ID.
func (b *Backend) getAnimeDetails(animeID int) (string, error) {
	// Check cache first
	b.mu.RLock()
	if cachedAnime, ok := b.AnimeCache[animeID]; ok {
		b.mu.RUnlock()
		fmt.Printf("Fetching details for anime ID: %d from cache: %s\n", animeID, cachedAnime.Title)
		return cachedAnime.Title, nil
	}
	b.mu.RUnlock()

	fmt.Printf("Fetching details for anime ID: %d from API\n", animeID)
	url := fmt.Sprintf("https://shikimori.one/api/animes/%d", animeID)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create request for anime details: %w", err)
	}
	req.Header.Set("User-Agent", b.UserAgent)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to fetch anime details: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("failed to fetch anime details, status code: %d", resp.StatusCode)
	}

	body, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read anime details response body: %w", err)
	}

	var animeDetails struct {
		ID      int    `json:"id"`
		Russian string `json:"russian"`
	}
	if err := json.Unmarshal(body, &animeDetails); err != nil {
		return "", fmt.Errorf("failed to unmarshal anime details: %w", err)
	}

	// Store in cache
	b.mu.Lock()
	b.AnimeCache[animeID] = Anime{
		ID:          animeDetails.ID,
		ShikimoriID: animeDetails.ID,
		Title:       animeDetails.Russian,
	}
	b.mu.Unlock()

	fmt.Printf("Successfully fetched and cached details for anime ID %d: %s\n", animeID, animeDetails.Russian)
	return animeDetails.Russian, nil
}

// GetKodikPlayerURL fetches the Kodik player URL for a given Shikimori ID and episode.
func (b *Backend) GetKodikPlayerURL(shikimoriID int, episode int) (string, error) {
	playerURL := fmt.Sprintf("https://kodik.cc/find-player?shikimoriID=%d&episode=%d", shikimoriID, episode)
	fmt.Printf("Fetching Kodik player URL for Shikimori ID %d, episode %d from: %s\n", shikimoriID, episode, playerURL)

	req, err := http.NewRequest("GET", playerURL, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create request for Kodik player: %w", err)
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64; rv:143.0) Gecko/20100101 Firefox/143.0")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "ru-RU,ru;q=0.8,en-US;q=0.5,en;q=0.3")
	req.Header.Set("Accept-Encoding", "gzip, deflate, br, zstd")
	req.Header.Set("Referer", "https://shikimori.one/")
	req.Header.Set("Connection", "keep-alive")
	req.Header.Set("Upgrade-Insecure-Requests", "1")
	req.Header.Set("Sec-Fetch-Dest", "iframe")
	req.Header.Set("Sec-Fetch-Mode", "navigate")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.Header.Set("Priority", "u=4")
	req.Header.Set("TE", "trailers")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to fetch Kodik player page: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("failed to fetch Kodik player page, status code: %d", resp.StatusCode)
	}

	doc, err := html.Parse(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to parse HTML response from Kodik: %w", err)
	}

	var iframeSrc string
	var f func(*html.Node)
	f = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "iframe" {
			for _, a := range n.Attr {
				if a.Key == "src" {
					iframeSrc = a.Val
					return // Found the iframe, stop searching
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			f(c)
		}
	}
	f(doc)

	if iframeSrc == "" {
		return "", fmt.Errorf("could not find iframe src in Kodik response")
	}

	fmt.Printf("Successfully extracted Kodik player URL: %s\n", iframeSrc)
	return iframeSrc, nil
}

// StreamAnimeList fetches the anime list and streams each item to the frontend.
func (b *Backend) StreamAnimeList() error {
	fmt.Println("Starting to stream the full anime list...")
	animeList, err := b.GetAnimeList() // Fetch full list (no limit parameter)
	if err != nil {
		return fmt.Errorf("failed to get anime list for streaming: %w", err)
	}

	if len(animeList) == 0 {
		fmt.Println("No anime found to stream.")
		runtime.EventsEmit(b.ctx, "anime_list_complete", "No anime found.")
		return nil
	}

	for i, anime := range animeList {
		fmt.Printf("Streaming anime item %d/%d: %s\n", i+1, len(animeList), anime.Title)
		runtime.EventsEmit(b.ctx, "anime_item_loaded", anime)
		sleepTime := 100 * time.Millisecond // Small delay to allow frontend to process events
		if i < len(animeList)-1 {
			time.Sleep(sleepTime)
		}
	}

	fmt.Println("Anime list streaming complete.")
	runtime.EventsEmit(b.ctx, "anime_list_complete", "All anime loaded.")
	return nil
}

// Authorize initiates the OAuth2 authorization process.
func (b *Backend) Authorize() {
	// Start a local server to handle the redirect
	mux := http.NewServeMux()
	server := &http.Server{Addr: ":8080", Handler: mux}
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		code := r.URL.Query().Get("code")
		if code != "" {
			fmt.Println("Authorization code received:", code)
			err := b.ExchangeCodeForToken(code)
			if err != nil {
				fmt.Println("Error exchanging code for token:", err)
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprintln(w, "Ошибка обмена кода на токен:", err)
			} else {
				fmt.Fprintln(w, "Авторизация прошла успешно! Можете закрыть эту вкладку.")
				runtime.EventsEmit(b.ctx, "auth_success")
			}
		} else {
			fmt.Println("No authorization code received.")
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprintln(w, "Код авторизации не получен.")
		}

		// Shutdown the server once the code is handled
		go func() {
			time.Sleep(1 * time.Second) // Restored delay
			server.Shutdown(context.Background())
		}()
	})

	go func() {
		if err := server.ListenAndServe(); err != http.ErrServerClosed {
			fmt.Println("Error starting server:", err)
		}
		fmt.Println("Server stopped.")
	}()

	// Open the authorization URL in the user's browser
	encodedRedirectURI := url.QueryEscape(b.RedirectURI)
	authURL := fmt.Sprintf("https://shikimori.one/oauth/authorize?client_id=%s&redirect_uri=%s&response_type=code&scope=user_rates", b.ClientID, encodedRedirectURI)
	runtime.BrowserOpenURL(b.ctx, authURL)
}
