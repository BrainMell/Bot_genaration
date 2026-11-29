package main

import (
        "bytes"
        "encoding/json"
        "fmt"
        "io"
        "log"
        "net/http"
	"net/http/httputil"
        "net/url"
        "os"
        "strings"
        "syscall"
        "time"

        "github.com/gin-gonic/gin"

        // 💡 Register image decoders so imaging.Open can load PNG, JPEG, AND GIF.
        // Without these blank imports, imaging.Open returns "format: not supported"
        // for GIF files (used by sparklinlabs summon sprites).
        _ "image/gif"
        _ "image/png"
        _ "image/jpeg"

        "image-service/pkg/cards"
        "image-service/pkg/chess"
        "image-service/pkg/combat"
        "image-service/pkg/economy"
        "image-service/pkg/ludo"
        "image-service/pkg/profile"
        "image-service/pkg/scraper"
        "image-service/pkg/ttt"
        "image-service/pkg/utils"
)

// =============================================================================
// CONFIG (VDAP Core)
// =============================================================================

var (
        mode         string
        upstashURL   string
        upstashToken string
        proxyClient  = &http.Client{Timeout: 120 * time.Second}
)

var cacheTTL = map[string]int{
        "pinterest":  3600,
        "pornpics":   3600,
        "rule34":     3600,
        "powerscale": 86400,
        "anikai":     86400,
        "news":       1800,
        "audio":      86400,
        "gif":        86400,
}

// =============================================================================
// REDIS LAYER (Upstash REST API)
// =============================================================================

type cacheEntry struct {
        ContentType string `json:"contentType"`
        Data        string `json:"data"`
        IsBinary    bool   `json:"binary"`
}

func cacheGet(key string) (*cacheEntry, error) {
        if upstashURL == "" {
                return nil, nil
        }
        req, err := http.NewRequest("GET", upstashURL+"/get/"+url.PathEscape(key), nil)
        if err != nil {
                return nil, err
        }
        req.Header.Set("Authorization", "Bearer "+upstashToken)

        resp, err := proxyClient.Do(req)
        if err != nil {
                return nil, err
        }
        defer resp.Body.Close()

        var result struct {
                Result *string `json:"result"`
        }
        if err := json.NewDecoder(resp.Body).Decode(&result); err != nil || result.Result == nil {
                return nil, nil
        }

        var entry cacheEntry
        if err := json.Unmarshal([]byte(*result.Result), &entry); err != nil {
                return nil, nil
        }
        return &entry, nil
}

func cacheSet(key string, entry cacheEntry, ttlSecs int) {
        if upstashURL == "" {
                return
        }
        data, _ := json.Marshal(entry)
        reqURL := fmt.Sprintf("%s/set/%s?ex=%d", upstashURL, url.PathEscape(key), ttlSecs)

        req, err := http.NewRequest("POST", reqURL, bytes.NewReader(data))
        if err != nil {
                return
        }
        req.Header.Set("Authorization", "Bearer "+upstashToken)
        req.Header.Set("Content-Type", "text/plain")

        resp, err := proxyClient.Do(req)
        if err != nil {
                fmt.Printf("[VDAP_CACHE] SET error: %v\n", err)
                return
        }
        resp.Body.Close()
}

func proxyToScraper(c *gin.Context) {
        scraperPort := os.Getenv("SCRAPER_PORT")
        if scraperPort == "" {
                scraperPort = "7861"
        }

        targetURL := "http://localhost:" + scraperPort + c.Request.URL.Path
        if c.Request.URL.RawQuery != "" {
                targetURL += "?" + c.Request.URL.RawQuery
        }

        fmt.Printf("[PROXY] Forwarding to Scraper: %s\n", targetURL)

        req, err := http.NewRequestWithContext(c.Request.Context(), c.Request.Method, targetURL, c.Request.Body)
        if err != nil {
                c.JSON(500, gin.H{"error": "Failed to create proxy request"})
                return
        }

        for k, v := range c.Request.Header {
                req.Header[k] = v
        }

        resp, err := proxyClient.Do(req)
        if err != nil {
                c.JSON(502, gin.H{"error": "Scraper unreachable", "details": err.Error()})
                return
        }
        defer resp.Body.Close()

        body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
        if err != nil {
                c.JSON(502, gin.H{"error": "Scraper read failed", "details": err.Error()})
                return
        }
        c.Data(resp.StatusCode, resp.Header.Get("Content-Type"), body)
}

// =============================================================================
// MAIN ENGINE
// =============================================================================

func main() {
        if cwd, err := os.Getwd(); err == nil {
                path := os.Getenv("PATH")
                os.Setenv("PATH", cwd+"/bin:"+path)
        }

        mode = os.Getenv("MODE")
        upstashURL = strings.TrimRight(os.Getenv("UPSTASH_REDIS_URL"), "/")
        upstashToken = os.Getenv("UPSTASH_REDIS_TOKEN")

        if mode == "" {
                mode = "full"
        }

        fmt.Printf("🧬 Image Generation Microservice (Go Core) - Mode: %s\n", mode)

        if err := os.MkdirAll("downloads", 0755); err != nil {
                log.Fatalf("failed to create downloads dir: %v", err)
        }

        gin.SetMode(gin.ReleaseMode)
        port := os.Getenv("PORT")
        if port == "" {
                port = "7860"
        }

        r := gin.Default()
        r.Static("/downloads", "./downloads")

        r.Use(func(c *gin.Context) {
                c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
                c.Next()
        })

        r.GET("/", func(c *gin.Context) {
                c.JSON(http.StatusOK, gin.H{
                        "status":  "active",
                        "engine":  "Image Generation REST Microservice",
                        "version": "5.2.0-core",
                        "mode":    mode,
                })
        })

        r.HEAD("/", func(c *gin.Context) {
                c.Status(http.StatusOK)
        })

        r.GET("/health", func(c *gin.Context) {
                c.JSON(http.StatusOK, gin.H{"status": "ready", "engine": "synchronous"})
        })

        r.HEAD("/health", func(c *gin.Context) {
                c.Status(http.StatusOK)
        })

        api := r.Group("/api")

        // Core Image Rendering Endpoints
        api.POST("/combat", combat.GenerateCombatImage)
        api.POST("/combat/animated", combat.GenerateAnimatedCombat) // NEW 2026-07-29: animated MP4 with VFX + sprite reactions
        api.POST("/combat/endscreen", combat.GenerateEndScreen)
        api.POST("/combat/splash", combat.GenerateBossSplash)
        api.POST("/hunt/card", combat.GenerateHuntCard) // NEW 2026-07-29: hunting image card
        api.POST("/cards/portrait", combat.GeneratePortraitCard) // NEW 2026-09-12: DUEL/QUEST portrait event cards
        api.POST("/summons/roster", combat.GenerateSummonRosterGIF) // NEW 2026-08-03: animated summon roster GIF
        api.POST("/summons/detail", combat.GenerateSummonDetailGIF) // NEW 2026-08-04: single summon detail GIF
        api.POST("/ludo", ludo.RenderBoard)
        api.POST("/ttt", ttt.RenderBoard)
        api.POST("/ttt/leaderboard", ttt.RenderLeaderboard)
        api.POST("/chess", chess.RenderBoard)
        api.POST("/chess/themes", chess.RenderThemes)           // 2026-11-12: board/piece theme preview sheets
        api.POST("/chess/leaderboard", chess.RenderLeaderboard) // 2026-11-12: Elo leaderboard image
        api.POST("/cards/burn", cards.GenerateBurnGif)
        api.POST("/cards/convert", cards.ConvertCard)
        api.POST("/cards/eshop", cards.GenerateEShopDeck)
        api.POST("/cards/grid", cards.GenerateCollectionGrid)
        api.POST("/cards/hybrid-grid", cards.GenerateHybridGrid) // NEW 2026-07-27: animated hybrid grid MP4
        api.GET("/scrape/stickers", scraper.SearchStickers)
        api.POST("/cards/economy", economy.GenerateEconomyCard)
        api.POST("/cards/transaction", economy.GenerateTransactionCard)
        api.POST("/cards/profile", profile.GenerateProfileCard)
        api.POST("/cards/gif", cards.GenerateCardGif)
        // NEW 2026-09-15 PERF: Go-side WhatsApp preview thumbnails - replaces
        // the bot's 400-900ms jimp full-image decode with a ~10ms localhost
        // call on every image send (see utils.ThumbHandler).
        api.POST("/thumb", utils.ThumbHandler)

        // Scraper API Proxy Endpoints
        scrape := api.Group("/scrape")
        scrape.GET("/rule34", proxyToScraper)
        scrape.GET("/rule34/deep", proxyToScraper)
        scrape.GET("/pinterest", proxyToScraper)
        scrape.GET("/powerscale", proxyToScraper)
        scrape.GET("/powerscale/fetch", proxyToScraper)
        scrape.GET("/pornpics", proxyToScraper)
        scrape.GET("/audio", scraper.ScrapeAudio)
        scrape.GET("/anikai", proxyToScraper)
        scrape.GET("/news", proxyToScraper)

                r.POST("/admin/reload", func(c *gin.Context) {
                c.JSON(http.StatusOK, gin.H{"status": "reloading", "pid": os.Getpid(), "mode": mode})
                go func() {
                        time.Sleep(300 * time.Millisecond)
                        exe, err := os.Executable()
                        if err != nil {
                                fmt.Printf("[ADMIN] reload: executable lookup failed: %v\n", err)
                                os.Exit(0)
                        }
                        fmt.Printf("[ADMIN] reload: self-exec %s\n", exe)
                        if err := syscall.Exec(exe, os.Args, os.Environ()); err != nil {
                                fmt.Printf("[ADMIN] reload: self-exec failed: %v\n", err)
                                os.Exit(0)
                        }
                }()
        })

        // 💡 VISION WORKER (2026-09-27): reverse-proxy /vision/* to the local
        // vision-worker (127.0.0.1:7870) - the Oracle security list only
        // allows this port cross-box, so NSFW verification rides this facade.
        visionTarget, errVP := url.Parse("http://127.0.0.1:7870")
        if errVP == nil {
                visionProxy := httputil.NewSingleHostReverseProxy(visionTarget)
                r.Any("/vision/*path", func(c *gin.Context) {
                        c.Request.URL.Path = c.Param("path")
                        visionProxy.ServeHTTP(c.Writer, c.Request)
                })
        }

log.Printf("🚀 Microservice starting on port %s [MODE=%s]", port, mode)
        if err := r.Run("0.0.0.0:" + port); err != nil {
                log.Fatal("Engine Startup Failed: ", err)
        }
}
