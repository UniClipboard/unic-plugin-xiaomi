package xiaomi

//go:generate go run ./cmd/schema settings.schema.json

type Config struct {
	Login bool `json:"login" title:"Start Xiaomi QR login if no identity exists" default:"false"`
}
