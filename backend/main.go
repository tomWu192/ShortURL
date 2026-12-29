package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/idna"
)

const maxURLLength = 4096

func parseHTTPURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) > maxURLLength || strings.Contains(raw, "\\") {
		return nil, errors.New("invalid URL")
	}
	for _, character := range raw {
		if character <= ' ' || character == 0x7f {
			return nil, errors.New("invalid URL character")
		}
	}
	target, err := url.Parse(raw)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") ||
		target.Hostname() == "" || target.User != nil {
		return nil, errors.New("an absolute HTTP or HTTPS URL is required")
	}
	host := target.Hostname()
	if net.ParseIP(host) == nil {
		ascii, err := idna.Lookup.ToASCII(host)
		if err != nil || ascii == "" || ascii == "." || strings.Contains(ascii, "..") || strings.Contains(host, ":") {
			return nil, errors.New("invalid hostname")
		}
		if port := target.Port(); port != "" {
			target.Host = net.JoinHostPort(ascii, port)
		} else {
			target.Host = ascii
		}
	}
	if port := target.Port(); port != "" {
		number, err := strconv.Atoi(port)
		if err != nil || number > 65535 {
			return nil, errors.New("invalid port")
		}
	}
	return target, nil
}

func newRouter(store *linkStore, publicBase string) *gin.Engine {
	router := gin.New()
	router.RedirectTrailingSlash = false
	router.SetTrustedProxies(nil)
	router.Use(gin.Recovery())
	router.GET("/healthz", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	router.POST("/api/links", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		body := http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
		defer body.Close()

		var request struct {
			URL string `json:"url"`
		}
		decoder := json.NewDecoder(body)
		if err := decoder.Decode(&request); err != nil {
			invalidBody(c, err)
			return
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			invalidBody(c, err)
			return
		}
		target, err := parseHTTPURL(request.URL)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "請輸入有效的 HTTP 或 HTTPS 網址。"})
			return
		}

		code, err := store.create(c.Request.Context(), target.String())
		if err != nil {
			log.Printf("create link: %v", err)
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "暫時無法建立短網址，請稍後重試。"})
			return
		}
		c.JSON(http.StatusCreated, gin.H{"code": code, "shortUrl": publicBase + "/" + code})
	})

	redirect := func(c *gin.Context) {
		code := c.Param("code")
		if len(code) == codeLength {
			if destination, ok := store.lookup(code); ok {
				c.Header("Location", destination)
				c.Header("Cache-Control", "public, max-age=300")
				c.Header("Referrer-Policy", "no-referrer")
				c.Status(http.StatusFound)
				return
			}
		}
		c.Header("Cache-Control", "no-store")
		c.String(http.StatusNotFound, "找不到這個短網址。")
	}
	router.GET("/:code", redirect)
	router.HEAD("/:code", redirect)
	return router
}

func invalidBody(c *gin.Context, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "請求內容過長。"})
		return
	}
	c.JSON(http.StatusBadRequest, gin.H{"error": "請提供包含網址的 JSON。"})
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func run() error {
	publicURL, err := parseHTTPURL(envOr("PUBLIC_BASE_URL", "http://localhost:8080"))
	if err != nil || (publicURL.Path != "" && publicURL.Path != "/") ||
		publicURL.ForceQuery || publicURL.RawQuery != "" || publicURL.Fragment != "" {
		return errors.New("PUBLIC_BASE_URL must be an HTTP or HTTPS origin")
	}
	publicBase := publicURL.Scheme + "://" + publicURL.Host
	path := envOr("DATABASE_PATH", filepath.Join("data", "links.db"))
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	store, err := openStore(path)
	if err != nil {
		return fmt.Errorf("open link store: %w", err)
	}
	defer store.db.Close()

	gin.SetMode(gin.ReleaseMode)
	server := &http.Server{
		Addr:              envOr("LISTEN_ADDR", "127.0.0.1:8080"),
		Handler:           newRouter(store, publicBase),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return err
	}
	log.Printf("short URL service listening on %s", listener.Addr())
	failure := make(chan error, 1)
	go func() { failure <- server.Serve(listener) }()

	select {
	case err := <-failure:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
