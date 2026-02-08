package pkg

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/mmcdole/gofeed"
)

type Feed struct {
	Source     string     `json:"source"`
	Id         string     `json:"id"`
	Title      string     `json:"title"`
	Link       string     `json:"link"`
	Categories []string   `json:"categories"`
	Published  *time.Time `json:"published"`
	Created    time.Time  `json:"created_at"`
}

type SourceResponse struct {
	Source string
	Feeds  []Feed
	Error  error
}

type FeedOptions struct {
	Since             time.Time
	MaxItemsPerSource int
	Timeout           time.Duration
	IncludeUndated    bool
}

func Sources(opts FeedOptions) []SourceResponse {
	sources := sourceParse()
	c := make(chan []SourceResponse, 1)
	go FeedHandler(sources, opts, c)
	log.Println("Sources parsing...")
	return <-c
}

func FeedHandler(sources []string, opts FeedOptions, c chan []SourceResponse) {
	c1 := make(chan SourceResponse, len(sources))
	var wg sync.WaitGroup
	for _, source := range sources {
		wg.Add(1)
		go func(source string) {
			defer wg.Done()
			feeds, err := getFeeds(source, opts)
			log.Println("Source url: ", source)
			c1 <- SourceResponse{
				Source: source,
				Feeds:  feeds,
				Error:  err,
			}
		}(source)
	}
	go func() {
		wg.Wait()
		close(c1)
	}()

	var feeds []SourceResponse
	for i := range c1 {
		feeds = append(feeds, i)
	}
	c <- feeds
}

type SourceConfig struct {
	Name  string   `json:"name"`
	URL   []string `json:"url"`
	Image *string  `json:"image"`
	RSS   string   `json:"rss"`
}

func sourceParse() []string {
	dat, err := os.ReadFile("./source.json")
	if err != nil {
		panic(err)
	}

	// Try new format: []SourceConfig
	var sources []SourceConfig
	if err := json.Unmarshal(dat, &sources); err == nil && len(sources) > 0 && sources[0].RSS != "" {
		rssUrls := make([]string, len(sources))
		for i, s := range sources {
			rssUrls[i] = s.RSS
		}
		return rssUrls
	}

	// Try legacy format: []string
	var legacy []string
	if err := json.Unmarshal(dat, &legacy); err != nil {
		panic(fmt.Errorf("unable to parse source.json: %v", err))
	}
	return legacy
}

func FlattenFeeds(responses []SourceResponse) []Feed {
	total := 0
	for _, res := range responses {
		total += len(res.Feeds)
	}
	feeds := make([]Feed, 0, total)
	for _, res := range responses {
		feeds = append(feeds, res.Feeds...)
	}
	return feeds
}

func getFeeds(url string, opts FeedOptions) ([]Feed, error) {
	fp := gofeed.NewParser()
	if opts.Timeout > 0 {
		fp.Client = &http.Client{
			Timeout: opts.Timeout,
		}
	}
	feed, err := fp.ParseURL(url)
	if err != nil {
		return nil, err
	}
	if feed.Items != nil {
		maxItems := opts.MaxItemsPerSource
		if maxItems <= 0 || maxItems > len(feed.Items) {
			maxItems = len(feed.Items)
		}

		feeds := make([]Feed, 0, maxItems)
		for _, item := range feed.Items {
			if item == nil || item.Link == "" {
				continue
			}
			published := pickPublished(item)
			if !opts.IncludeUndated && published == nil {
				continue
			}
			if !opts.Since.IsZero() && published != nil && published.Before(opts.Since) {
				continue
			}
			feeds = append(feeds, Feed{
				Source:     url,
				Id:         item.GUID,
				Title:      item.Title,
				Link:       item.Link,
				Categories: item.Categories,
				Published:  published,
				Created:    time.Now(),
			})
			if len(feeds) >= maxItems {
				break
			}
		}
		return feeds, nil
	}
	return nil, nil
}

func pickPublished(item *gofeed.Item) *time.Time {
	if item == nil {
		return nil
	}
	if item.PublishedParsed != nil {
		return item.PublishedParsed
	}
	if item.UpdatedParsed != nil {
		return item.UpdatedParsed
	}
	return nil
}
