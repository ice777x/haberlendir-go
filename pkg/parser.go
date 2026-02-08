package pkg

import (
	"bytes"
	"log"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/gocolly/colly/v2"
	"github.com/gocolly/colly/v2/queue"
	"golang.org/x/net/html/charset"
	"gorm.io/gorm"
)

type News struct {
	gorm.Model
	Title     string     `json:"title"`
	URL       string     `gorm:"uniqueIndex" json:"url"`
	Nodes     []Node     `gorm:"foreignKey:NewsID;constraint:OnDelete:CASCADE" json:"nodes"`
	Published *time.Time `json:"published"`
}

type Node struct {
	gorm.Model
	NewsID  uint   `json:"news_id"`
	Tag     string `json:"tag"`
	Content string `json:"content"`
}

type ScrapeOptions struct {
	Workers        int
	RequestTimeout time.Duration
	MaxQueueSize   int
	UserAgent      string
}

func Parser(feeds []Feed, opts ScrapeOptions) []News {
	if len(feeds) == 0 {
		return nil
	}

	workers := opts.Workers
	if workers <= 0 {
		workers = 4
	}
	queueSize := opts.MaxQueueSize
	if queueSize <= 0 {
		queueSize = 10000
	}
	requestTimeout := opts.RequestTimeout
	if requestTimeout <= 0 {
		requestTimeout = 12 * time.Second
	}

	publishedByURL := make(map[string]*time.Time, len(feeds))
	uniqueURLs := make(map[string]struct{}, len(feeds))
	for _, feed := range feeds {
		if feed.Link == "" {
			continue
		}
		if _, exists := uniqueURLs[feed.Link]; exists {
			continue
		}
		uniqueURLs[feed.Link] = struct{}{}
		if feed.Published != nil {
			publishedByURL[feed.Link] = feed.Published
		}
	}

	// Instantiate default collector
	c := colly.NewCollector(
		colly.Async(true),
		colly.MaxDepth(1),
	)
	var contents []News
	var contentsMu sync.Mutex
	// create a request queue with worker threads
	q, _ := queue.New(
		workers, // Number of consumer threads
		&queue.InMemoryQueueStorage{MaxSize: queueSize}, // Use default queue storage
	)
	c.SetRequestTimeout(requestTimeout)
	if opts.UserAgent != "" {
		c.UserAgent = opts.UserAgent
	}

	c.OnRequest(func(r *colly.Request) {
		slog.Info("Visiting: ", "url", r.URL)
		r.Headers.Set("Accept-Charset", "utf-8")
	})

	// triggered when the scraper encounters an error
	c.OnError(func(_ *colly.Response, err error) {
		slog.Error("Something went wrong: ", "error", err)
	})

	c.OnHTML("article:first-of-type", func(e *colly.HTMLElement) {
		var nodes []Node
		var date *time.Time
		e.ForEach("time:first-of-type", func(s int, e1 *colly.HTMLElement) {
			dt := strings.TrimSpace(e1.Text)
			t, err := time.Parse(time.RFC3339, dt)
			if err != nil {
				date = nil
				return
			}
			date = &t
		})

		if date == nil {
			e.ForEach(".date span", func(s int, e1 *colly.HTMLElement) {
				dt := strings.TrimSpace(e1.Text)
				t, err := time.Parse(time.RFC3339, dt)
				if err != nil {
					date = nil
					return
				}
				date = &t
			})
		}

		e.ForEach("p,h1,h2,img,video", func(s int, e1 *colly.HTMLElement) {
			if e1.Name == "img" {
				if e1.Attr("src") == "" {
					return
				}
				nodes = append(nodes, Node{
					Tag:     e1.Name,
					Content: e1.Attr("src"),
				})
			} else if e1.Name == "video" {
				if e1.Attr("src") == "" {
					return
				}
				nodes = append(nodes, Node{
					Tag:     e1.Name,
					Content: e1.Attr("src"),
				})
			} else {
				if e1.Text == "" {
					return
				}
				nodes = append(nodes, Node{
					Tag:     e1.Name,
					Content: strings.TrimSpace(e1.Text),
				})
			}
		})

		url := e.Request.URL.String()
		if date == nil {
			date = publishedByURL[url]
		}
		news := News{
			URL:       url,
			Title:     strings.TrimSpace(e.ChildText("h1")),
			Nodes:     nodes,
			Published: date,
		}
		contentsMu.Lock()
		contents = append(contents, news)
		contentsMu.Unlock()
	})

	c.OnScraped(func(r *colly.Response) {
		slog.Info("Scrape Completed! ", "url", r.Request.URL)
	})
	c.OnResponse(func(r *colly.Response) {
		reader, err := charset.NewReader(bytes.NewReader(r.Body), r.Headers.Get("Content-Type"))
		if err != nil {
			log.Printf("Encoding dönüştürme hatası: %v", err)
			return
		}
		buf := new(bytes.Buffer)
		if _, err := buf.ReadFrom(reader); err != nil {
			log.Printf("Body okuma hatası: %v", err)
			return
		}
		r.Body = buf.Bytes()
	})

	for url := range uniqueURLs {
		if err := q.AddURL(url); err != nil {
			slog.Error("Queue add error: ", "url", url, "error", err)
		}
	}

	// Consume URLs
	q.Run(c)
	c.Wait()
	return contents
}
