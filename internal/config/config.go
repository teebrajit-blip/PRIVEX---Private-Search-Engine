package config

import (
	"time"
)

// Config represents the master configuration for PRIVEX components.
type Config struct {
	Server   ServerConfig   `json:"server"`
	Crawler  CrawlerConfig  `json:"crawler"`
	Indexer  IndexerConfig  `json:"indexer"`
	Ranking  RankingConfig  `json:"ranking"`
	Database DatabaseConfig `json:"database"`
}

// ServerConfig configures the Serving Plane HTTP service.
type ServerConfig struct {
	ListenAddr      string        `json:"listen_addr"`
	ReadTimeout     time.Duration `json:"read_timeout"`
	WriteTimeout    time.Duration `json:"write_timeout"`
	MaxQueryLength  int           `json:"max_query_length"`
	RateLimitPerMin int           `json:"rate_limit_per_min"`
	CacheTTL        time.Duration `json:"cache_ttl"`
}

// CrawlerConfig configures the Ingestion Plane crawler and frontier.
type CrawlerConfig struct {
	UserAgent       string        `json:"user_agent"`
	MaxDepth        int           `json:"max_depth"`
	MaxPagesPerHost int           `json:"max_pages_per_host"`
	MaxBodyBytes    int64         `json:"max_body_bytes"`
	DefaultDelay    time.Duration `json:"default_delay"`
	RequestTimeout  time.Duration `json:"request_timeout"`
	MaxRedirects    int           `json:"max_redirects"`
	WorkerCount     int           `json:"worker_count"`
}

// IndexerConfig configures index buffer flushing and on-disk segment compaction.
type IndexerConfig struct {
	SegmentDir       string `json:"segment_dir"`
	MaxBufferDocs    int    `json:"max_buffer_docs"`
	MaxSegmentsMerge int    `json:"max_segments_merge"`
}

// RankingConfig defines BM25 and BM25F parameters and boost weights.
type RankingConfig struct {
	K1           float64 `json:"k1"`
	B            float64 `json:"b"`
	TitleWeight  float64 `json:"title_weight"`
	TitleB       float64 `json:"title_b"`
	HeadWeight   float64 `json:"head_weight"`
	HeadB        float64 `json:"head_b"`
	AnchorWeight float64 `json:"anchor_weight"`
	AnchorB      float64 `json:"anchor_b"`
	URLWeight    float64 `json:"url_weight"`
	URLB         float64 `json:"url_b"`
	BodyWeight   float64 `json:"body_weight"`
	BodyB        float64 `json:"body_b"`
	PhraseBoost  float64 `json:"phrase_boost"`
	DomainMaxTop int     `json:"domain_max_top"`
}

// DatabaseConfig configures PostgreSQL connection settings.
type DatabaseConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	Database string `json:"database"`
	SSLMode  string `json:"ssl_mode"`
}

// DefaultConfig provides production-ready defaults adhering to PRIVEX specification.
func DefaultConfig() Config {
	return Config{
		Server: ServerConfig{
			ListenAddr:      ":8080",
			ReadTimeout:     5 * time.Second,
			WriteTimeout:    10 * time.Second,
			MaxQueryLength:  256,
			RateLimitPerMin: 60,
			CacheTTL:        30 * time.Second,
		},
		Crawler: CrawlerConfig{
			UserAgent:       "PRIVEXBot/1.0 (+https://privex.local/bot; privacy-first focused crawler)",
			MaxDepth:        5,
			MaxPagesPerHost: 1000,
			MaxBodyBytes:    2 * 1024 * 1024, // 2 MB limit (Section 2, correction 4)
			DefaultDelay:    1 * time.Second, // 1 req/sec politeness (Section 5.1)
			RequestTimeout:  15 * time.Second,
			MaxRedirects:    5,
			WorkerCount:     4,
		},
		Indexer: IndexerConfig{
			SegmentDir:       "data/segments",
			MaxBufferDocs:    10000,
			MaxSegmentsMerge: 5,
		},
		Ranking: RankingConfig{
			K1:           1.2,
			B:            0.75,
			TitleWeight:  3.0,
			TitleB:       0.75,
			HeadWeight:   2.0,
			HeadB:        0.60,
			AnchorWeight: 2.0,
			AnchorB:      0.75,
			URLWeight:    1.5,
			URLB:         0.50,
			BodyWeight:   1.0,
			BodyB:        0.75,
			PhraseBoost:  0.25,
			DomainMaxTop: 2, // Cap 2-3 per domain on page 1 (Section 5.5)
		},
		Database: DatabaseConfig{
			Host:     "localhost",
			Port:     5432,
			User:     "privex",
			Password: "privex_password",
			Database: "privex",
			SSLMode:  "disable",
		},
	}
}
