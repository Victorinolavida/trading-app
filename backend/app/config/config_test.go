package config

import (
	"testing"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
	pkgconfig "github.com/victorinolavida/pkg/config"
)

func loadExample(t *testing.T) *koanf.Koanf {
	t.Helper()
	k := koanf.New(".")
	if err := k.Load(file.Provider("config.example.yaml"), yaml.Parser()); err != nil {
		t.Fatalf("load example config: %v", err)
	}
	return k
}

// A missing or mistyped key silently produces an empty value at runtime.
func TestExampleConfigMatchesTheStruct(t *testing.T) {
	k := loadExample(t)
	declared := make(map[string]bool)
	for _, key := range pkgconfig.KoanfKeys(Config{}) {
		declared[key] = true
		if !k.Exists(key) {
			t.Errorf("config.example.yaml is missing key %q", key)
		}
	}
	for key := range k.All() {
		if !declared[key] {
			t.Errorf("config.example.yaml has unknown key %q", key)
		}
	}
}

func TestExampleConfigIsValidOnlyForDevelopment(t *testing.T) {
	var conf Config
	if err := loadExample(t).Unmarshal("", &conf); err != nil {
		t.Fatal(err)
	}
	if err := conf.Validate(); err != nil {
		t.Errorf("example config must work for local development: %v", err)
	}
	conf.Env = "production"
	if err := conf.Validate(); err == nil {
		t.Error("the example secrets must be rejected in production")
	}
}
