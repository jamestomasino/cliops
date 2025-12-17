package main

type Config struct {
	Leader string
}

func defaultConfig() Config {
	return Config{
		Leader: "`",
	}
}
