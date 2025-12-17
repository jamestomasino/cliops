package main

type Config struct {
	Leader     string
	Animations bool
}

func defaultConfig() Config {
	return Config{
		Leader:     "`",
		Animations: true,
	}
}
