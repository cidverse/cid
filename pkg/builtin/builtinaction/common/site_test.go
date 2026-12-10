package common

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSiteURL(t *testing.T) {
	tests := []struct {
		name     string
		env      map[string]string
		url      string
		basePath string
	}{
		{"pages url", map[string]string{"NCI_PROJECT_PAGES_URL": "https://cidverse.github.io/test-ssg-hugo"}, "https://cidverse.github.io/test-ssg-hugo/", "/test-ssg-hugo/"},
		{"root site", map[string]string{"NCI_PROJECT_PAGES_URL": "https://cidverse.github.io/"}, "https://cidverse.github.io/", "/"},
		{"override", map[string]string{"NCI_PROJECT_PAGES_URL": "https://cidverse.github.io/test-ssg-hugo/", "CID_SITE_URL": "https://docs.example.com"}, "https://docs.example.com/", "/"},
		{"unknown", map[string]string{}, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.url, SiteURL(tt.env))
			assert.Equal(t, tt.basePath, SiteBasePath(tt.env))
		})
	}
}
