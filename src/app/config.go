package app

type Config struct {
	BaseURL  string `json:"base_url"`
	HTTPPort int    `json:"http_port"`
	DB       struct {
		Dsn         string `json:"dsn"`
		Automigrate bool   `json:"automigrate"`
	} `json:"db"`
	Import struct {
		FieldSeparator string `json:"field_separator"`
	} `json:"import"`
}
