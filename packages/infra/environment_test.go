package infra

import "testing"

// # Main Flux
func TestSwaggerRequiresExplicitDevelopment(t *testing.T) {
	tests := []struct {
		appEnv string
		want   bool
	}{
		{"dev", true},
		{"test", false},
		{"prod", false},
		{"", false},
		{"DEV", false},
		{"production", false},
	}

	for _, test := range tests {
		t.Run("APP_ENV="+test.appEnv, func(t *testing.T) {
			t.Setenv("APP_ENV", test.appEnv)

			if got := GetEnvs().IsSwaggerEnabled; got != test.want {
				t.Fatalf("IsSwaggerEnabled = %v, want %v", got, test.want)
			}
		})
	}
}
