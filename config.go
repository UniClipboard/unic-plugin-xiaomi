package xiaomi

//go:generate go run ./cmd/schema settings.schema.json

type Config struct {
	Login bool `json:"login" title:"Headless sign-in only: write login.png on startup if signed out" default:"false"`
}
