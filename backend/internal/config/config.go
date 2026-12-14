package config

import (
	"errors"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Addr, DatabaseURL                                        string
	AllowedOrigins                                           []string
	SecureCookies                                            bool
	AdminEmail, AdminPassword                                string
	YandexClientID, VKClientID                               string
	S3Endpoint, S3Bucket, S3AccessKey, S3SecretKey, MediaURL string
	SMTPAddr, MailFrom                                       string
	SeedDir                                                  string
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func NewConfig() (*Config, error) {
	c := &Config{
		Addr: env("HTTP_ADDR", ":8080"), DatabaseURL: os.Getenv("DATABASE_URL"),
		AdminEmail: os.Getenv("ADMIN_EMAIL"), AdminPassword: os.Getenv("ADMIN_PASSWORD"),
		YandexClientID: os.Getenv("YANDEX_CLIENT_ID"), VKClientID: os.Getenv("VK_CLIENT_ID"),
		S3Endpoint: env("S3_ENDPOINT", "http://127.0.0.1:9000"), S3Bucket: env("S3_BUCKET", "firewood"),
		S3AccessKey: os.Getenv("S3_ACCESS_KEY"), S3SecretKey: os.Getenv("S3_SECRET_KEY"),
		MediaURL: strings.TrimRight(env("PUBLIC_URL", "http://127.0.0.1:8080"), "/") + "/api/v1/media",
		SMTPAddr: env("SMTP_ADDR", "127.0.0.1:1025"), MailFrom: env("MAIL_FROM", "orders@firewood.test"),
		SeedDir: env("SEED_DIR", "../frontend/public/images"),
	}
	if c.DatabaseURL == "" || c.S3AccessKey == "" || c.S3SecretKey == "" {
		return nil, errors.New("set DATABASE_URL, S3_ACCESS_KEY and S3_SECRET_KEY")
	}
	var err error
	c.SecureCookies, err = strconv.ParseBool(env("SECURE_COOKIES", "true"))
	if err != nil {
		return nil, errors.New("invalid SECURE_COOKIES")
	}
	origins := env("ALLOWED_ORIGINS", "http://127.0.0.1:5173,http://localhost:5173,http://127.0.0.1:8080,http://localhost:8080")
	for _, s := range strings.Split(origins, ",") {
		origin := strings.TrimRight(strings.TrimSpace(s), "/")
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || origin != u.Scheme+"://"+u.Host {
			return nil, errors.New("invalid ALLOWED_ORIGINS")
		}
		c.AllowedOrigins = append(c.AllowedOrigins, origin)
	}
	return c, nil
}
