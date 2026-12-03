package config

import (
	"errors"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Port, DSN, JWTSecret, SuperAdminEmail, SuperAdminPassword, ClientOrigin string
}

func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, err
	}
	cfg := Config{
		Port: os.Getenv("PORT"), DSN: os.Getenv("MYSQL_DSN"),
		JWTSecret: os.Getenv("JWT_SECRET"), ClientOrigin: os.Getenv("CLIENT_ORIGIN"),
		SuperAdminEmail:    strings.ToLower(strings.TrimSpace(os.Getenv("SUPER_ADMIN_EMAIL"))),
		SuperAdminPassword: os.Getenv("SUPER_ADMIN_PASSWORD"),
	}
	if cfg.Port == "" {
		cfg.Port = "8080"
	}
	if cfg.DSN == "" || len(cfg.JWTSecret) < 32 || cfg.SuperAdminEmail == "" ||
		len(cfg.SuperAdminPassword) < 8 || len(cfg.SuperAdminPassword) > 72 {
		return Config{}, errors.New("set MYSQL_DSN, JWT_SECRET (at least 32 bytes), SUPER_ADMIN_EMAIL, and SUPER_ADMIN_PASSWORD (8–72 bytes)")
	}
	return cfg, nil
}
