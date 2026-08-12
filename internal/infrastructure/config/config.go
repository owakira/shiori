package config

import "github.com/ilyakaznacheev/cleanenv"

type ServerConfig struct {
	Host  string `env:"HOST" env-required:"true"`
	Port  int    `env:"PORT" env-required:"true"`
	Debug bool   `env:"DEBUG" env-required:"true"`
}

type Config struct {
	Server ServerConfig `env-prefix:"SERVER_"`
}

func New() (Config, error) {
	var cfg Config

	if err := cleanenv.ReadEnv(&cfg); err != nil {
		return Config{}, err
	}

	return cfg, nil
}
