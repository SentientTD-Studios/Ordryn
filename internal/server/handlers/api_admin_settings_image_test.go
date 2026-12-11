package handlers

import (
	"testing"

	"GoTodo/internal/imagehost"
)

func TestImageHostingChangedIgnoresUnchangedResend(t *testing.T) {
	cur := imagehost.Config{Provider: "s3", S3Endpoint: "https://s3.example.com", S3Bucket: "img", LocalPath: "data/uploads", MaxBytes: 5 << 20}
	str := func(s string) *string { return &s }
	yes := true

	cases := []struct {
		name string
		req  adminSettingsPatch
		want bool
	}{
		{"nothing sent", adminSettingsPatch{}, false},
		{"form resends saved values", adminSettingsPatch{
			ImageHostingProvider: str("s3"), ImageS3Endpoint: str(" https://s3.example.com "),
			ImageS3Bucket: str("img"), ImageLocalPath: str("data/uploads"), ImageS3SecretKey: str(""),
		}, false},
		{"max size resent in MiB", adminSettingsPatch{ImageMaxBytes: func() *int64 { v := int64(5); return &v }()}, false},
		{"new max size", adminSettingsPatch{ImageMaxBytes: func() *int64 { v := int64(1 << 20); return &v }()}, true},
		{"new endpoint", adminSettingsPatch{ImageS3Endpoint: str("http://10.0.0.5:9000")}, true},
		{"new public URL", adminSettingsPatch{ImageS3PublicURL: str("https://cdn.example.com")}, true},
		{"new secret", adminSettingsPatch{ImageS3SecretKey: str("s3cret")}, true},
		{"new provider", adminSettingsPatch{ImageHostingProvider: str("local")}, true},
		{"new local path", adminSettingsPatch{ImageLocalPath: str("data/uploads/other")}, true},
		{"path style flipped", adminSettingsPatch{ImageS3ForcePathStyle: &yes}, true},
	}
	for _, c := range cases {
		if got := imageHostingChanged(&cur, &c.req); got != c.want {
			t.Errorf("%s: changed = %v, want %v", c.name, got, c.want)
		}
	}
}
