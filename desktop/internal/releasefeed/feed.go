// Package releasefeed describes Silta's public update manifest hosted in object storage.
package releasefeed

const BucketURL = "https://silta-updates.cn-nb2.rains3.com"

type Package struct {
	URL    string `json:"url"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	Format string `json:"format"`
}

type Manifest struct {
	Schema   int                `json:"schema"`
	Version  string             `json:"version"`
	Notes    string             `json:"notes"`
	Packages map[string]Package `json:"packages"`
}
