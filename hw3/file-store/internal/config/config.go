package config

import (
	"fmt"
	"os"
	"strconv"

	"file-store/internal/storage/s3"
)

type Config struct {
	HTTPAddress string
	DatabaseURL string
	S3          s3.Config
}

func Load() (Config, error) {
	names := []string{"DATABASE_URL", "S3_ENDPOINT", "S3_ACCESS_KEY", "S3_SECRET_KEY", "S3_BUCKET"}
	for _, name := range names {
		if os.Getenv(name) == "" {
			return Config{}, fmt.Errorf("environment variable %s is required", name)
		}
	}

	useSSL := false
	if value := os.Getenv("S3_USE_SSL"); value != "" {
		var err error
		useSSL, err = strconv.ParseBool(value)
		if err != nil {
			return Config{}, fmt.Errorf("S3_USE_SSL must be a boolean")
		}
	}

	address := os.Getenv("HTTP_ADDR")
	if address == "" {
		address = ":8081"
	}

	return Config{
		HTTPAddress: address,
		DatabaseURL: os.Getenv("DATABASE_URL"),
		S3: s3.Config{
			Endpoint:  os.Getenv("S3_ENDPOINT"),
			AccessKey: os.Getenv("S3_ACCESS_KEY"),
			SecretKey: os.Getenv("S3_SECRET_KEY"),
			Bucket:    os.Getenv("S3_BUCKET"),
			UseSSL:    useSSL,
		},
	}, nil
}
