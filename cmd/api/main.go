package main

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-co-op/gocron/v2"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/ice777x/haberlendir/internal/database"
	"github.com/ice777x/haberlendir/pkg"
)

func main() {
	loadDotEnv(".env")
	hdb := database.NewConnection()
	app := fiber.New()
	app.Use(cors.New(cors.Config{
		AllowOrigins: "*",
		AllowHeaders: "*",
	}))
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("db", hdb)
		return c.Next()
	})
	s, err := gocron.NewScheduler()
	if err != nil {
		panic("CronJob is not working.")
	}

	lookbackMinutes := getEnvInt("SCRAPE_LOOKBACK_MINUTES", 180)
	maxItemsPerSource := getEnvInt("SCRAPE_MAX_ITEMS_PER_SOURCE", 30)
	workers := getEnvInt("SCRAPE_WORKERS", 8)
	intervalSeconds := getEnvInt("SCRAPE_INTERVAL_SECONDS", 60)
	feedTimeoutSeconds := getEnvInt("FEED_TIMEOUT_SECONDS", 10)
	requestTimeoutSeconds := getEnvInt("SCRAPE_REQUEST_TIMEOUT_SECONDS", 12)
	queueSize := getEnvInt("SCRAPE_QUEUE_SIZE", 10000)
	includeUndated := getEnvBool("SCRAPE_INCLUDE_UNDATED", false)
	userAgent := os.Getenv("SCRAPE_USER_AGENT")

	runScrape := func() {
		feedOpts := pkg.FeedOptions{
			Since:             time.Now().Add(-time.Duration(lookbackMinutes) * time.Minute),
			MaxItemsPerSource: maxItemsPerSource,
			Timeout:           time.Duration(feedTimeoutSeconds) * time.Second,
			IncludeUndated:    includeUndated,
		}
		responses := pkg.Sources(feedOpts)
		for _, res := range responses {
			if res.Error != nil {
				log.Printf("Feed parse error (%s): %v", res.Source, res.Error)
			}
		}

		feeds := pkg.FlattenFeeds(responses)
		feeds = filterExistingFeeds(hdb, feeds)
		if len(feeds) == 0 {
			log.Println("No new feeds to scrape")
			return
		}

		contents := pkg.Parser(feeds, pkg.ScrapeOptions{
			Workers:        workers,
			RequestTimeout: time.Duration(requestTimeoutSeconds) * time.Second,
			MaxQueueSize:   queueSize,
			UserAgent:      userAgent,
		})
		if len(contents) == 0 {
			log.Println("No news contents parsed")
			return
		}
		pks, err := hdb.InsertMany(contents)
		if err != nil {
			log.Printf("InsertMany error: %v", err)
			return
		}
		log.Printf("Inserted news: %d", pks)
	}

	runScrape()
	j, err := s.NewJob(
		gocron.DurationJob(
			time.Duration(intervalSeconds)*time.Second,
		),
		gocron.NewTask(
			runScrape,
		),
		gocron.WithSingletonMode(gocron.LimitModeWait),
	)
	if err != nil {
		log.Println("CronJob: Unable to create job")
	}
	fmt.Println(j.ID())

	s.Start()

	app.Get("/", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"message": "Message from haberlendir v1 API",
		})
	})
	api := app.Group("/api")
	api.Get("/", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"name":        "haberlendir v1 API",
			"description": "RSS kaynaklarından haber içeriklerini kazıyıp arama sağlar.",
			"endpoints": []fiber.Map{
				{
					"method":      "GET",
					"path":        "/api/news/search",
					"description": "Haberleri listeler veya başlıkta arama yapar.",
					"query": fiber.Map{
						"q":     "Opsiyonel arama metni (başlıkta ILIKE).",
						"limit": "Opsiyonel sayı (varsayılan: 10).",
						"skip":  "Opsiyonel sayı (varsayılan: 0).",
					},
				},
			},
		})
	})

	api.Get("/news/search", func(c *fiber.Ctx) error {
		q := c.Query("q")
		lim := c.Query("limit", "10")
		fmt.Println(lim)
		limit, err := strconv.Atoi(lim)
		if err != nil {
			return c.Status(400).JSON(fiber.Map{
				"error": err,
			})
		}
		sk := c.Query("skip", "0")
		skip, err := strconv.Atoi(sk)
		if err != nil {
			return c.Status(400).JSON(fiber.Map{
				"error": err,
			})
		}

		db, ok := c.Locals("db").(database.HaberlendirDB)
		if !ok {
			return c.SendStatus(500)
		}

		news, err := db.Find(q, limit, skip)
		fmt.Printf("len(news): %v\n", len(news))
		if err != nil {
			return c.Status(400).JSON(fiber.Map{
				"error": err,
			})
		}
		return c.JSON(fiber.Map{
			"results": news,
		})
	})
	log.Fatal(app.Listen(":3000"))
}

func loadDotEnv(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		val = strings.Trim(val, `"'`)
		_ = os.Setenv(key, val)
	}
}

func getEnvInt(key string, def int) int {
	if val := os.Getenv(key); val != "" {
		parsed, err := strconv.Atoi(val)
		if err == nil {
			return parsed
		}
	}
	return def
}

func getEnvBool(key string, def bool) bool {
	if val := os.Getenv(key); val != "" {
		parsed, err := strconv.ParseBool(val)
		if err == nil {
			return parsed
		}
	}
	return def
}

func filterExistingFeeds(hdb database.HaberlendirDB, feeds []pkg.Feed) []pkg.Feed {
	if len(feeds) == 0 {
		return feeds
	}

	unique := make(map[string]struct{}, len(feeds))
	urls := make([]string, 0, len(feeds))
	for _, feed := range feeds {
		if feed.Link == "" {
			continue
		}
		if _, ok := unique[feed.Link]; ok {
			continue
		}
		unique[feed.Link] = struct{}{}
		urls = append(urls, feed.Link)
	}

	existing, err := hdb.ExistingURLs(urls)
	if err != nil {
		log.Printf("ExistingURLs error: %v", err)
		return feeds
	}

	filtered := make([]pkg.Feed, 0, len(feeds))
	for _, feed := range feeds {
		if feed.Link == "" {
			continue
		}
		if _, ok := existing[feed.Link]; ok {
			continue
		}
		filtered = append(filtered, feed)
	}
	return filtered
}
