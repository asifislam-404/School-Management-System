package config

import (
	"errors"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/joho/godotenv"
)

type Config struct {
	Port, DSN, JWTSecret, SuperAdminID, SuperAdminPassword, ClientOrigin string
	LegacySuperAdminEmail                                                string
}

func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, err
	}
	cfg := Config{
		Port: os.Getenv("PORT"), DSN: os.Getenv("MYSQL_DSN"),
		JWTSecret: os.Getenv("JWT_SECRET"), ClientOrigin: os.Getenv("CLIENT_ORIGIN"),
		SuperAdminID:          strings.TrimSpace(os.Getenv("SUPER_ADMIN_ID")),
		SuperAdminPassword:    os.Getenv("SUPER_ADMIN_PASSWORD"),
		LegacySuperAdminEmail: strings.ToLower(strings.TrimSpace(os.Getenv("SUPER_ADMIN_EMAIL"))),
	}
	if cfg.Port == "" {
		cfg.Port = "8080"
	}
	if cfg.SuperAdminID == "" {
		cfg.SuperAdminID = "SUPER-ADMIN"
	}
	if cfg.DSN == "" || len(cfg.JWTSecret) < 32 || utf8.RuneCountInString(cfg.SuperAdminID) > 80 ||
		len(cfg.SuperAdminPassword) < 8 || len(cfg.SuperAdminPassword) > 72 {
		return Config{}, errors.New("set MYSQL_DSN, JWT_SECRET (at least 32 bytes), and SUPER_ADMIN_PASSWORD (8–72 bytes). SUPER_ADMIN_ID may be up to 80 characters")
	}
	return cfg, nil
}
