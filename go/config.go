package starter

//go:generate go run ./cmd/schema settings.schema.json

// Config defines both the portable settings UI schema (settings.schema.json)
// and the strict runtime configuration validated in Plugin.Init.
//
// Whenever you edit fields or tags in this struct:
//  1. Run `go generate ./...` (or `make schema`) to regenerate settings.schema.json.
//  2. Copy the printed SHA-256 into `settings_sha256` in spec.toml.
//  3. Run `sh scripts/verify.sh` to confirm schema/manifest parity.
type Config struct {
	Enabled bool `json:"enabled" title:"Enable auto-tagging" description:"Automatically tag copied or received text that matches any configured keyword." required:"true" default:"true" order:"1" group:"General" i18n:"{\"zh-CN\":{\"title\":\"启用自动打标\",\"description\":\"复制或收到包含关键词的文本时，自动为其添加标签。\",\"group\":\"常规\"}}"`

	Tag string `json:"tag" title:"Tag name" description:"Tag applied when a text item matches one of the configured keywords." required:"true" default:"\"starter:todo\"" minLength:"1" maxLength:"64" order:"2" group:"General" i18n:"{\"zh-CN\":{\"title\":\"标签名称\",\"description\":\"文本命中关键词时自动添加的标签名。\",\"group\":\"常规\"}}"`

	Keywords []string `json:"keywords" title:"Match keywords" description:"Case-insensitive substrings that trigger automatic tagging." required:"true" default:"[\"TODO\",\"FIXME\"]" maxItems:"32" order:"3" group:"Matching" i18n:"{\"zh-CN\":{\"title\":\"匹配关键词\",\"description\":\"不区分大小写的关键词列表，命中任意一项即打标。\",\"group\":\"匹配规则\"}}"`

	Notify bool `json:"notify" title:"Show notification" description:"Show a short host notification when an item is tagged. Clipboard text is never included." required:"true" default:"false" order:"4" group:"General" i18n:"{\"zh-CN\":{\"title\":\"打标时提示\",\"description\":\"命中并打标时展示简短提示（绝不包含剪贴板正文）。\",\"group\":\"常规\"}}"`
}
