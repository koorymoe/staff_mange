// Package config — إعدادات التشغيل من البيئة. أي إعداد إجباري ناقص = السيرفر ما يشتغل.
package config

import (
	"errors"
	"os"
)

type Config struct {
	Port        string
	DatabaseURL string
	JWTSecret   string
	FilesDir    string // مجلد المرفقات — برّا الكود، وبالنسخ الاحتياطي
}

func Load() (Config, error) {
	c := Config{
		Port:        env("PORT", "4100"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		JWTSecret:   os.Getenv("JWT_SECRET"),
		FilesDir:    env("FILES_DIR", "./data/files"),
	}
	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL مو معرّف")
	}
	if len(c.JWTSecret) < 32 {
		return c, errors.New("JWT_SECRET لازم 32 حرف أو أكثر")
	}
	return c, nil
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
