package config

import (
	"os"
	"time"
)

type Config struct {
	DBURL     string
	Addr      string
	JWTSecret []byte
	JWTTTL    time.Duration
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func Load() Config {
	db := getenv("DATABASE_URL", "postgres://chatuser:123456@localhost:5432/chatdb?sslmode=disable")
	addr := getenv("ADDR", ":8080")
	secret := []byte(getenv("JWT_SECRET", "dev-secret-change-me"))
	ttlStr := getenv("JWT_TTL", "24h")

	ttl, err := time.ParseDuration(ttlStr)
	if err != nil {
		ttl = 24 * time.Hour
	}

	return Config{
		DBURL:     db,
		Addr:      addr,
		JWTSecret: secret,
		JWTTTL:    ttl,
	}
}
